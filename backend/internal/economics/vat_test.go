package economics

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// VAT starts, stops and changes its offered rate only from a month to come; one whose month has begun is not deleted.
func TestVATChangesOnlyFromAMonthToCome(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	for _, m := range []string{"2026-12", "2026-11", "2025-01"} {
		if _, err := SaveVAT(ctx, pool, s, month(t, m), true, "21", now); !errors.Is(err, ErrVATMonth) {
			t.Errorf("from %s: %v, want %v", m, err, ErrVATMonth)
		}
	}
	first, err := SaveVAT(ctx, pool, s, month(t, "2027-01"), true, "20", now)
	if err != nil {
		t.Fatalf("SaveVAT: %v", err)
	}
	again, err := SaveVAT(ctx, pool, s, month(t, "2027-01"), true, "21", now)
	if err != nil || again.ID != first.ID || again.Rate.StringFixed(2) != "21.00" {
		t.Errorf("a second change for a month = %+v %v, want the first replaced", again, err)
	}
	stop, err := SaveVAT(ctx, pool, s, month(t, "2027-03"), false, "", now)
	if err != nil || stop.Pays || !stop.Rate.IsZero() {
		t.Errorf("stopped = %+v %v", stop, err)
	}
	all, current, err := VATSettings(ctx, pool, load(t, pool, viewer), now)
	if err != nil || len(all) != 2 || all[0].ID != stop.ID || current != nil {
		t.Errorf("before it begins: %+v, in force %+v, %v", all, current, err)
	}
	january := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, current, err = VATSettings(ctx, pool, s, january); err != nil || current == nil || current.ID != first.ID {
		t.Errorf("in force in January: %+v %v", current, err)
	}
	if err := DeleteVAT(ctx, pool, s, month(t, "2027-01"), january); !errors.Is(err, ErrVATMonth) {
		t.Errorf("deleting one that has begun: %v, want %v", err, ErrVATMonth)
	}
	if err := DeleteVAT(ctx, pool, s, month(t, "2027-03"), january); err != nil {
		t.Errorf("deleting one to come: %v", err)
	}
	if err := DeleteVAT(ctx, pool, s, month(t, "2027-03"), january); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("deleting a month with none: %v, want %v", err, access.ErrNotFound)
	}
}

func TestTheRightsToVAT(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	january := month(t, "2027-01")
	for _, user := range []string{viewer, reader} {
		s := load(t, pool, user)
		_, save := SaveVAT(ctx, pool, s, january, true, "21", now)
		for _, err := range []error{save, DeleteVAT(ctx, pool, s, january, now)} {
			if !errors.Is(err, access.ErrNotFound) {
				t.Errorf("a change by %s: %v, want %v", user, err, access.ErrNotFound)
			}
		}
	}
	if _, _, err := VATSettings(ctx, pool, load(t, pool, reader), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("the settings without settings.view: %v", err)
	}
	// Whoever sees costs reads what sums are entered by, with no right to the settings.
	if all, err := VATForEntry(ctx, pool, load(t, pool, reader)); err != nil || len(all) != 0 {
		t.Errorf("for an entry with costs.view: %v %v", all, err)
	}
	if _, err := VATForEntry(ctx, pool, load(t, pool, viewer)); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("for an entry without costs.view: %v, want %v", err, access.ErrNotFound)
	}
	// So does whoever changes the catalogue, to say the rate of a product's sales (#1321).
	if _, err := pool.Exec(ctx, `INSERT INTO role_rights (id, role_id, "right")
		SELECT gen_random_uuid(), id, 'org.catalog.edit' FROM roles WHERE org_id = $1 AND name = $2`, orgID, viewer); err != nil {
		t.Fatal(err)
	}
	if _, err := VATForEntry(ctx, pool, load(t, pool, viewer)); err != nil {
		t.Errorf("for an entry with catalog.edit: %v", err)
	}
	for _, rate := range []string{"", "100.01", "-1", "5.555"} {
		if _, err := SaveVAT(ctx, pool, load(t, pool, editor), january, true, rate, now); !errors.Is(err, ErrRate) {
			t.Errorf("a rate %q: %v, want %v", rate, err, ErrRate)
		}
	}
}

// Every change of VAT is in the audit log.
func TestTheChangesOfVATAreRecorded(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	january := month(t, "2027-01")
	if _, err := SaveVAT(ctx, pool, s, january, true, "21", now); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveVAT(ctx, pool, s, january, false, "", now); err != nil {
		t.Fatal(err)
	}
	if err := DeleteVAT(ctx, pool, s, january, now); err != nil {
		t.Fatal(err)
	}
	for what, c := range map[string]struct{ action, where string }{
		"first": {ActionSaveVAT, `NOT payload ? 'before' AND payload->'after'->k->>'rate' = '21.00'
			AND (payload->'after'->k->>'pays')::boolean AND payload->'after'->k->>'starts_on' = '2027-01-01'`},
		"replaced": {ActionSaveVAT, `payload->'before'->k->>'rate' = '21.00'
			AND NOT (payload->'after'->k->>'pays')::boolean`},
		"deleted": {ActionDeleteVAT, `NOT payload ? 'after' AND NOT (payload->'before'->k->>'pays')::boolean`},
	} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM (SELECT payload, target_type || '/' || target_id::text AS k
			FROM audit_records WHERE org_id = $1 AND action = $2 AND target_type = 'org_vat') r WHERE `+c.where,
			orgID, c.action).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s: %d records %v, want 1", what, n, err)
		}
	}
}

// A sum takes a rate when VAT is paid on its date and only then; one entered without a rate gets none.
func TestTheRateOfASum(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	for _, c := range []struct {
		month string
		pays  bool
	}{{"2027-01", true}, {"2027-06", false}} {
		if _, err := SaveVAT(ctx, pool, s, month(t, c.month), c.pays, "21", now); err != nil {
			t.Fatal(err)
		}
	}
	on := func(d string) time.Time {
		x, err := time.Parse(time.DateOnly, d)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	q := db.New(pool)
	given := func(r string) Entry { return Entry{On: true, Rate: &r} }
	none := Entry{On: true}
	nine := decimal.NewFromInt(9)
	for _, c := range []struct {
		what, on string
		entry    Entry
		was      *Entered
		want     string
		err      error
	}{
		{"before VAT", "2026-12-31", none, nil, "", nil},
		{"a rate before VAT", "2026-12-31", given("21"), nil, "", ErrVATNotTaken},
		{"with VAT", "2027-01-01", given("9.5"), nil, "9.50", nil},
		{"no VAT within it", "2027-05-31", given("0"), nil, "0.00", nil},
		{"no rate with VAT", "2027-01-01", none, nil, "", ErrVATRateMissing},
		{"a bad rate", "2027-01-01", given("101"), nil, "", ErrRate},
		{"after it stopped", "2027-06-01", none, nil, "", nil},
		{"corrected, with a rate", "2027-02-01", given("21"), &Entered{Rate: &nine, On: on("2027-01-05")}, "21.00", nil},
		{"entered before it was paid", "2027-02-01", none, &Entered{On: on("2027-01-05")}, "", nil},
		{"a rate for one entered before", "2027-02-01", given("21"), &Entered{On: on("2027-01-05")}, "", ErrVATNotTaken},
		{"moved into VAT", "2027-02-01", given("21"), &Entered{On: on("2026-11-05")}, "21.00", nil},
		{"moved out of VAT", "2026-12-01", none, &Entered{Rate: &nine, On: on("2027-01-05")}, "", nil},
		{"the feature off", "2027-01-01", Entry{}, nil, "", nil},
	} {
		got, err := RateFor(ctx, q, uuid(t, orgID), on(c.on), c.entry, c.was)
		text := ""
		if got != nil {
			text = got.StringFixed(2)
		}
		if !errors.Is(err, c.err) || text != c.want {
			t.Errorf("%s: %q %v, want %q %v", c.what, text, err, c.want, c.err)
		}
	}
	// A recurring cost without a rate gets none, whatever the date of the change.
	if got, err := RateOfRecurring(ctx, q, uuid(t, orgID), on("2027-02-01"), none, nil); err != nil || got != nil {
		t.Errorf("a change of one without a rate: %v %v", got, err)
	}
	if _, err := RateOfRecurring(ctx, q, uuid(t, orgID), on("2027-02-01"), given("21"), nil); !errors.Is(err, ErrVATNotTaken) {
		t.Errorf("a rate for one without: %v, want %v", err, ErrVATNotTaken)
	}
	if got, err := RateOfRecurring(ctx, q, uuid(t, orgID), on("2027-02-01"), given("9"), &nine); err != nil || got == nil {
		t.Errorf("a change of one with a rate: %v %v", got, err)
	}
}
