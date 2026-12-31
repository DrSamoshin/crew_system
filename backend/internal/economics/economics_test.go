package economics

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

var now = time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)

const (
	orgID  = "00000000-0000-0000-0000-00000000ab01"
	editor = "00000000-0000-0000-0000-0000000000d1" // org.settings.edit
	viewer = "00000000-0000-0000-0000-0000000000d2" // org.settings.view
	reader = "00000000-0000-0000-0000-0000000000d3" // org.costs.view, no settings right
)

func uuid(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}

// fixture: an organisation "Coffee" with three employees.
func fixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.New(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ($1, 'Coffee', now(), now())`, orgID)
	for user, right := range map[string]string{editor: "org.settings.edit", viewer: "org.settings.view",
		reader: "org.costs.view"} {
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, user)
		exec(`WITH r AS (INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
				VALUES (gen_random_uuid(), 'org', $1, $3, now(), now()) RETURNING id),
			rr AS (INSERT INTO role_rights (id, role_id, "right") SELECT gen_random_uuid(), id, $4 FROM r),
			e AS (INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
				VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id)
			INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), e.id, r.id, '2026-01-01', now(), now() FROM e, r`, orgID, user, user, right)
	}
	return pool
}

func load(t *testing.T, pool *pgxpool.Pool, user string) *access.Subject {
	t.Helper()
	s, err := access.Load(context.Background(), pool, uuid(t, user), uuid(t, orgID), now)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

func month(t *testing.T, s string) time.Time {
	t.Helper()
	m, err := ParseMonth(s)
	if err != nil {
		t.Fatalf("ParseMonth(%q): %v", s, err)
	}
	return m
}

func text(t *Tax) string {
	if t == nil {
		return "none"
	}
	return t.Rate.StringFixed(2) + " of " + t.Base
}

func TestParse(t *testing.T) {
	for _, bad := range []string{"2026-13", "2026-1", "2026-12-01", ""} {
		if _, err := ParseMonth(bad); !errors.Is(err, ErrMonth) {
			t.Errorf("ParseMonth(%q): %v, want %v", bad, err, ErrMonth)
		}
	}
	for _, good := range []string{"0", "0.5", "5", "7.25", "100", "100.00"} {
		if _, err := parseRate(good); err != nil {
			t.Errorf("parseRate(%q): %v", good, err)
		}
	}
	for _, bad := range []string{"", "-1", "100.01", "5.555", "5%", "5,5", "1e2"} {
		if _, err := parseRate(bad); !errors.Is(err, ErrRate) {
			t.Errorf("parseRate(%q): %v, want %v", bad, err, ErrRate)
		}
	}
}

// A tax is in force from its month until the next one's, 0 stops it, a second change for a month replaces the first,
// and deleting one lets the one before it go on.
func TestTheTaxInForce(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	saved := map[string]Tax{}
	put := func(m, base, rate string) {
		t.Helper()
		x, err := SaveTax(ctx, pool, s, month(t, m), base, rate, now)
		if err != nil {
			t.Fatalf("SaveTax %s: %v", m, err)
		}
		if old, ok := saved[m]; ok && old.ID != x.ID {
			t.Errorf("the tax replaced in %s changed its id", m)
		}
		saved[m] = x
	}
	in := func(m, want string) {
		t.Helper()
		x, err := TaxIn(ctx, pool, uuid(t, orgID), month(t, m))
		if err != nil || text(x) != want {
			t.Errorf("in %s: %s %v, want %s", m, text(x), err, want)
		}
	}
	in("2026-12", "none")
	put("2025-03", OfProfit, "20")
	put("2026-01", OfRevenue, "5.5")
	put("2027-02", OfRevenue, "0")
	in("2025-02", "none")
	in("2025-03", "20.00 of profit")
	in("2025-12", "20.00 of profit")
	in("2026-12", "5.50 of revenue")
	in("2027-02", "none")

	put("2026-01", OfRevenue, "6")
	in("2025-12", "20.00 of profit")
	in("2026-01", "6.00 of revenue")

	got, err := Get(ctx, pool, load(t, pool, viewer), now)
	if err != nil || len(got.Taxes) != 3 || got.Taxes[0].Month.Format("2006-01") != "2027-02" ||
		text(got.Tax) != "6.00 of revenue" || got.CardFee != nil || got.CardFees == nil {
		t.Errorf("settings = %+v %v", got, err)
	}

	if err := DeleteTax(ctx, pool, s, month(t, "2026-01")); err != nil {
		t.Fatalf("DeleteTax: %v", err)
	}
	in("2026-12", "20.00 of profit")
	if err := DeleteTax(ctx, pool, s, month(t, "2026-01")); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("DeleteTax of a month with none: %v, want %v", err, access.ErrNotFound)
	}
}

// The card fee works the same way, in a table of its own.
func TestTheCardFeeInForce(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	for _, c := range []struct{ month, rate string }{{"2026-11", "2"}, {"2026-11", "1.5"}, {"2027-01", "0"}} {
		if _, err := SaveCardFee(ctx, pool, s, month(t, c.month), c.rate, now); err != nil {
			t.Fatalf("SaveCardFee %s: %v", c.month, err)
		}
	}
	in := func(m, want string) {
		t.Helper()
		if d, err := CardFeeIn(ctx, pool, uuid(t, orgID), month(t, m)); err != nil || d.StringFixed(2) != want {
			t.Errorf("in %s: %s %v, want %s", m, d, err, want)
		}
	}
	in("2026-10", "0.00")
	in("2026-11", "1.50")
	in("2026-12", "1.50")
	in("2027-01", "0.00")
	got, err := Get(ctx, pool, s, now)
	if err != nil || len(got.CardFees) != 2 || got.CardFee == nil || got.CardFee.Rate.StringFixed(2) != "1.50" ||
		len(got.Taxes) != 0 {
		t.Errorf("settings = %+v %v", got, err)
	}
	if err := DeleteCardFee(ctx, pool, s, month(t, "2027-01")); err != nil {
		t.Fatalf("DeleteCardFee: %v", err)
	}
	in("2027-01", "1.50")
}

func TestTheRightsAndRefusals(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	december := month(t, "2026-12")
	if _, err := Get(ctx, pool, load(t, pool, reader), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("Get without org.settings.view: %v, want %v", err, access.ErrNotFound)
	}
	for _, user := range []string{viewer, reader} {
		s := load(t, pool, user)
		_, tax := SaveTax(ctx, pool, s, december, OfRevenue, "5", now)
		_, fee := SaveCardFee(ctx, pool, s, december, "1", now)
		for _, err := range []error{tax, fee, DeleteTax(ctx, pool, s, december), DeleteCardFee(ctx, pool, s, december)} {
			if !errors.Is(err, access.ErrNotFound) {
				t.Errorf("a change by %s: %v, want %v", user, err, access.ErrNotFound)
			}
		}
	}
	s := load(t, pool, editor)
	if _, err := SaveTax(ctx, pool, s, december, "turnover", "5", now); !errors.Is(err, ErrBase) {
		t.Errorf("an unknown base: %v, want %v", err, ErrBase)
	}
	if _, err := SaveTax(ctx, pool, s, december, OfProfit, "101", now); !errors.Is(err, ErrRate) {
		t.Errorf("a rate above 100: %v, want %v", err, ErrRate)
	}
	if _, err := SaveCardFee(ctx, pool, s, december, "-1", now); !errors.Is(err, ErrRate) {
		t.Errorf("a negative fee: %v, want %v", err, ErrRate)
	}
}

// Every change is in the audit log, with what it was and what it became.
func TestTheChangesAreRecorded(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	december := month(t, "2026-12")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := SaveTax(ctx, pool, s, december, OfRevenue, "5", now)
	must(err)
	_, err = SaveTax(ctx, pool, s, december, OfProfit, "20", now.Add(time.Minute))
	must(err)
	must(DeleteTax(ctx, pool, s, december))
	_, err = SaveCardFee(ctx, pool, s, december, "1.5", now)
	must(err)
	must(DeleteCardFee(ctx, pool, s, december))
	for _, c := range []struct {
		what, action, table, where string
	}{
		{"a first tax", ActionSaveTax, "org_taxes", `NOT payload ? 'before' AND
			payload->'after'->k->>'rate' = '5.00' AND payload->'after'->k->>'base' = 'revenue' AND
			payload->'after'->k->>'starts_on' = '2026-12-01'`},
		{"a tax replaced", ActionSaveTax, "org_taxes", `payload->'before'->k->>'rate' = '5.00' AND
			payload->'after'->k->>'rate' = '20.00' AND payload->'after'->k->>'base' = 'profit'`},
		{"a tax deleted", ActionDeleteTax, "org_taxes", `NOT payload ? 'after' AND
			payload->'before'->k->>'rate' = '20.00'`},
		{"a card fee", ActionSaveCardFee, "org_card_fees", `NOT payload ? 'before' AND
			payload->'after'->k->>'rate' = '1.50' AND NOT (payload->'after'->k) ? 'base'`},
		{"a card fee deleted", ActionDeleteCardFee, "org_card_fees", `NOT payload ? 'after' AND
			payload->'before'->k->>'rate' = '1.50'`},
	} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM (SELECT payload, target_type || '/' || target_id::text AS k
			FROM audit_records WHERE org_id = $1 AND action = $2 AND target_type = $3) r WHERE `+c.where,
			orgID, c.action, c.table).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s: %d records %v, want 1", c.what, n, err)
		}
	}
}
