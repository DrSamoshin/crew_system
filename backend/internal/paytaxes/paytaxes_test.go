package paytaxes

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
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
	payer  = "00000000-0000-0000-0000-0000000000d3" // org.payroll.edit, no settings right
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
	for user, rights := range map[string][]string{
		editor: {"org.settings.edit"},
		viewer: {"org.settings.view"},
		payer:  {"org.payroll.edit"},
	} {
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, user)
		var roleID, empID string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, $2, now(), now()) RETURNING id::text`, orgID, user).Scan(&roleID); err != nil {
			t.Fatal(err)
		}
		for _, r := range rights {
			exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, roleID, r)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name, created_at,
			updated_at) VALUES (gen_random_uuid(), $1, $2, 'E', now(), now()) RETURNING id::text`,
			orgID, user).Scan(&empID); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, '2026-01-01', now(), now())`, empID, roleID)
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

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// The list of pay-taxes.md#the-list-of-rates.
var example = []Rate{
	{Name: "Income tax", Kind: Withheld, Percent: "13"},
	{Name: "Social fund", Kind: Withheld, Percent: "1"},
	{Name: "Social fund", Kind: OnTop, Percent: "34"},
	{Name: "Accident insurance", Kind: OnTop, Percent: "0.6"},
}

func TestParseMonth(t *testing.T) {
	if m, err := ParseMonth("2026-12"); err != nil || !m.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("ParseMonth(2026-12) = %v, %v", m, err)
	}
	for _, bad := range []string{"2026-13", "2026-1", "2026-12-01", "", "december"} {
		if _, err := ParseMonth(bad); !errors.Is(err, ErrMonth) {
			t.Errorf("ParseMonth(%q): %v, want %v", bad, err, ErrMonth)
		}
	}
}

func TestSaveAndGet(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)

	got, err := Get(ctx, pool, load(t, pool, viewer), now)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Current != nil || len(got.All) != 0 {
		t.Errorf("an organisation with no list: %+v", got)
	}

	saved, err := Save(ctx, pool, s, month(t, "2026-01"), example, now)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	wantRates := []Rate{
		{Name: "Income tax", Kind: Withheld, Percent: "13.00"},
		{Name: "Social fund", Kind: Withheld, Percent: "1.00"},
		{Name: "Social fund", Kind: OnTop, Percent: "34.00"},
		{Name: "Accident insurance", Kind: OnTop, Percent: "0.60"},
	}
	if !saved.ID.Valid || saved.Month.Format("2006-01") != "2026-01" || !equalRates(saved.Rates, wantRates) {
		t.Errorf("saved = %+v", saved)
	}
	// A future month is accepted, and is not yet in force.
	if _, err := Save(ctx, pool, s, month(t, "2027-03"), []Rate{{Name: "Income tax", Kind: Withheld,
		Percent: "15"}}, now); err != nil {
		t.Fatalf("Save a future month: %v", err)
	}

	got, err = Get(ctx, pool, load(t, pool, viewer), now)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(got.All) != 2 || got.All[0].Month.Format("2006-01") != "2027-03" ||
		got.All[1].Month.Format("2006-01") != "2026-01" {
		t.Fatalf("lists = %+v, want 2027-03 then 2026-01", got.All)
	}
	if got.Current == nil || got.Current.ID != saved.ID || !equalRates(got.Current.Rates, wantRates) {
		t.Errorf("in force = %+v, want the list from 2026-01 in the order entered", got.Current)
	}
	// In force from the first day of its month: on 2027-03-01 the later list is.
	got, err = Get(ctx, pool, s, time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Current == nil || got.Current.Month.Format("2006-01") != "2027-03" {
		t.Errorf("in force on 2027-03-01 = %+v, want the list from 2027-03", got.Current)
	}
}

func equalRates(a, b []Rate) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestTheRights(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	if _, err := Get(ctx, pool, load(t, pool, editor), now); err != nil {
		t.Errorf("Get with org.settings.edit: %v", err)
	}
	// The list is a setting: payroll rights do not reach it.
	if _, err := Get(ctx, pool, load(t, pool, payer), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("Get without org.settings.view: %v, want %v", err, access.ErrNotFound)
	}
	for _, user := range []string{viewer, payer} {
		if _, err := Save(ctx, pool, load(t, pool, user), month(t, "2026-01"), example, now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("Save by %s: %v, want %v", user, err, access.ErrNotFound)
		}
	}
	if _, err := Save(ctx, pool, load(t, pool, editor), month(t, "2026-01"), example, now); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := Delete(ctx, pool, load(t, pool, viewer), month(t, "2026-01")); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("Delete by the viewer: %v, want %v", err, access.ErrNotFound)
	}
}

func TestRefusals(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	long := ""
	for range 101 {
		long += "x"
	}
	for _, c := range []struct {
		what  string
		rates []Rate
		want  error
	}{
		{"an empty list", nil, ErrEmpty},
		{"an empty name", []Rate{{Name: "  ", Kind: Withheld, Percent: "13"}}, ErrName},
		{"a name over 100 characters", []Rate{{Name: long, Kind: Withheld, Percent: "13"}}, ErrName},
		{"an unknown kind", []Rate{{Name: "Tax", Kind: "employer", Percent: "13"}}, ErrKind},
		{"a percent of 0", []Rate{{Name: "Tax", Kind: OnTop, Percent: "0"}}, ErrPercent},
		{"a percent of 0.00", []Rate{{Name: "Tax", Kind: OnTop, Percent: "0.00"}}, ErrPercent},
		{"a negative percent", []Rate{{Name: "Tax", Kind: OnTop, Percent: "-1"}}, ErrPercent},
		{"a percent above 100", []Rate{{Name: "Tax", Kind: OnTop, Percent: "100.01"}}, ErrPercent},
		{"a percent with three decimals", []Rate{{Name: "Tax", Kind: OnTop, Percent: "0.555"}}, ErrPercent},
		{"a percent that is not a number", []Rate{{Name: "Tax", Kind: OnTop, Percent: "13%"}}, ErrPercent},
		{"withheld rates adding up to 100", []Rate{{Name: "A", Kind: Withheld, Percent: "60"},
			{Name: "B", Kind: Withheld, Percent: "40"}}, ErrWithheldTotal},
		{"a name twice on one side, in another case", []Rate{{Name: "Social fund", Kind: OnTop, Percent: "34"},
			{Name: "SOCIAL FUND ", Kind: OnTop, Percent: "1"}}, ErrNameTwice},
	} {
		if _, err := Save(ctx, pool, s, month(t, "2026-01"), c.rates, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.what, err, c.want)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM pay_tax_lists`); n != 0 {
		t.Errorf("%d lists written by refused saves", n)
	}
	// A rate of 100 on top, and withheld rates just under 100, are accepted.
	if _, err := Save(ctx, pool, s, month(t, "2026-01"), []Rate{{Name: "A", Kind: Withheld, Percent: "99.99"},
		{Name: "B", Kind: OnTop, Percent: "100"}}, now); err != nil {
		t.Errorf("the limits: %v", err)
	}
}

// A first save is recorded with the list and each tax after, nothing before, and the list as target.
func TestAFirstSaveIsRecorded(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	saved, err := Save(ctx, pool, load(t, pool, editor), month(t, "2026-11"), example, now)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	var target pgtype.UUID
	var body []byte
	if err := pool.QueryRow(ctx, `SELECT target_id, payload FROM audit_records WHERE action = 'savePayTaxList'
		AND org_id = $1 AND target_type = 'pay_tax_lists'`, orgID).Scan(&target, &body); err != nil {
		t.Fatalf("audit: %v", err)
	}
	var p struct {
		Before map[string]map[string]any `json:"before"`
		After  map[string]map[string]any `json:"after"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("payload %s: %v", body, err)
	}
	if target != saved.ID || p.Before != nil || len(p.After) != 5 {
		t.Fatalf("target %v, payload %s: want the list as target, nothing before, the list and 4 taxes after",
			target, body)
	}
	rates := 0
	for k, row := range p.After {
		switch {
		case strings.HasPrefix(k, "pay_tax_lists/"):
			if row["starts_on"] != "2026-11-01" || row["created_by"] != editor {
				t.Errorf("the list after: %v", row)
			}
		case strings.HasPrefix(k, "pay_tax_rates/"):
			rates++
		default:
			t.Errorf("an unexpected row %s", k)
		}
	}
	if rates != 4 {
		t.Errorf("%d taxes after, want 4", rates)
	}
}

func TestASecondListForTheMonthReplacesTheFirst(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	first, err := Save(ctx, pool, s, month(t, "2026-11"), example, now)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	second, err := Save(ctx, pool, s, month(t, "2026-11"), []Rate{{Name: "Flat tax", Kind: OnTop, Percent: "20"}}, now)
	if err != nil {
		t.Fatalf("Save again: %v", err)
	}
	if second.ID != first.ID {
		t.Errorf("the replaced list changed its id")
	}
	got, err := Get(ctx, pool, s, now)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(got.All) != 1 || !equalRates(got.All[0].Rates, []Rate{{Name: "Flat tax", Kind: OnTop, Percent: "20.00"}}) {
		t.Errorf("lists = %+v, want only the second", got.All)
	}
	if n := count(t, pool, `SELECT count(*) FROM pay_tax_rates`); n != 1 {
		t.Errorf("%d taxes stored, want 1", n)
	}

	// Recorded: the taxes replaced before, the new one after.
	var body []byte
	if err := pool.QueryRow(ctx, `SELECT payload FROM audit_records WHERE action = 'savePayTaxList'
		AND org_id = $1 ORDER BY occurred_at DESC, id LIMIT 1`, orgID).Scan(&body); err != nil {
		t.Fatalf("audit: %v", err)
	}
	var p struct {
		Before map[string]map[string]any `json:"before"`
		After  map[string]map[string]any `json:"after"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("payload %s: %v", body, err)
	}
	if len(p.Before) != 4 || len(p.After) != 1 {
		t.Errorf("payload %s: want the 4 taxes replaced before and the 1 new after", body)
	}
	for _, row := range p.After {
		if row["name"] != "Flat tax" || row["kind"] != OnTop || row["percent"] != "20.00" {
			t.Errorf("after %v", row)
		}
	}
}

func TestDeleteLetsTheListBeforeGoOn(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	earlier, err := Save(ctx, pool, s, month(t, "2026-01"), example, now)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := Save(ctx, pool, s, month(t, "2026-12"), []Rate{{Name: "Flat tax", Kind: OnTop, Percent: "20"}}, now); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := Delete(ctx, pool, s, month(t, "2026-12")); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	got, err := Get(ctx, pool, s, now)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(got.All) != 1 || got.Current == nil || got.Current.ID != earlier.ID {
		t.Errorf("after Delete: %+v, want the list from 2026-01 in force", got)
	}
	if err := Delete(ctx, pool, s, month(t, "2026-12")); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("Delete a month with no list: %v, want %v", err, access.ErrNotFound)
	}
	// Recorded: the list and its tax before, nothing after.
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'deletePayTaxList'
		AND org_id = $1 AND NOT payload ? 'after'
		AND (SELECT count(*) FROM jsonb_object_keys(payload->'before')) = 2`, orgID); n != 1 {
		t.Errorf("%d delete records with the list and its tax before and nothing after, want 1", n)
	}
}
