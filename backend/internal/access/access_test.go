package access

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

func TestCatalogueIsTheFirstFeature(t *testing.T) {
	var got []string
	for _, r := range Catalogue() {
		got = append(got, string(r))
	}
	sort.Strings(got)
	want := []string{
		"org.absences.edit", "org.absences.view", "org.catalog.edit", "org.catalog.view", "org.claude.view",
		"org.costs.edit", "org.costs.view",
		"org.events.edit", "org.events.view",
		"org.payroll.edit", "org.payroll.view", "org.points.edit", "org.points.view",
		"org.roles.edit", "org.roles.view", "org.settings.edit", "org.settings.view",
		"org.staff.edit", "org.staff.view",
		"platform.admins.edit", "platform.admins.view", "platform.audit.view",
		"platform.orgs.edit", "platform.orgs.view",
		"point.claude.view", "point.costs.edit", "point.costs.view",
		"point.inventory.edit", "point.inventory.view",
		"point.payroll.edit", "point.payroll.view", "point.prices.edit", "point.prices.view",
		"point.purchasing.edit", "point.purchasing.view",
		"point.sales.edit", "point.sales.view",
		"point.shifts.edit", "point.shifts.view",
		"point.staff.edit", "point.staff.view", "point.stock.edit", "point.stock.view",
	}
	if !slices.Equal(got, want) {
		t.Errorf("catalogue =\n%v\nwant\n%v", got, want)
	}
	for _, r := range []Right{"platform.audit.edit", "org.claude.edit", "point.claude.edit"} {
		if _, ok := LevelOf(r); ok {
			t.Errorf("%s is in the catalogue: audit and claude have view only", r)
		}
	}
	if l, _ := LevelOf(PointShiftsEdit); l != Point {
		t.Errorf("level of %s = %v, want Point", PointShiftsEdit, l)
	}
}

func TestCostsRightsAtTheirLevels(t *testing.T) {
	for r, want := range map[Right]Level{OrgCostsView: Org, OrgCostsEdit: Org, PointCostsView: Point,
		PointCostsEdit: Point} {
		if l, ok := LevelOf(r); !ok || l != want {
			t.Errorf("level of %s = %v %v, want %v", r, l, ok, want)
		}
		if FeatureOf(r) != FeatureCosts {
			t.Errorf("feature of %s = %q, want %q", r, FeatureOf(r), FeatureCosts)
		}
		if !slices.Contains(OwnerRights(), r) {
			t.Errorf("Owner does not hold %s", r)
		}
	}
	if s := (rightSet{PointCostsEdit: true}); !s.has(PointCostsView) {
		t.Error("point.costs.edit does not grant point.costs.view")
	}
	if s := (rightSet{OrgCostsView: true}); s.has(OrgCostsEdit) {
		t.Error("org.costs.view grants org.costs.edit")
	}
	if FeatureOf("costs") != "" {
		t.Error("a string that is not a right has a feature")
	}
}

func TestClaudeRightsAtTheirLevels(t *testing.T) {
	for r, want := range map[Right]Level{OrgClaudeView: Org, PointClaudeView: Point} {
		if l, ok := LevelOf(r); !ok || l != want {
			t.Errorf("level of %s = %v %v, want %v", r, l, ok, want)
		}
		if FeatureOf(r) != FeatureClaude {
			t.Errorf("feature of %s = %q, want %q", r, FeatureOf(r), FeatureClaude)
		}
		if !slices.Contains(OwnerRights(), r) {
			t.Errorf("Owner does not hold %s", r)
		}
	}
	got := map[Level][]Right{}
	for _, f := range Features() {
		if f.Name == FeatureClaude {
			got[f.Level] = append(got[f.Level], f.Rights...)
		}
	}
	if len(got) != 2 || !slices.Equal(got[Org], []Right{OrgClaudeView}) ||
		!slices.Equal(got[Point], []Right{PointClaudeView}) {
		t.Errorf("claude features = %v, want view only at the organisation and at a point", got)
	}
}

func TestCatalogAndPricesRightsAtTheirLevels(t *testing.T) {
	for r, want := range map[Right]struct {
		level   Level
		feature string
	}{
		OrgCatalogView:  {Org, FeatureCatalog},
		OrgCatalogEdit:  {Org, FeatureCatalog},
		PointPricesView: {Point, FeaturePrices},
		PointPricesEdit: {Point, FeaturePrices},
	} {
		if l, ok := LevelOf(r); !ok || l != want.level {
			t.Errorf("level of %s = %v %v, want %v", r, l, ok, want.level)
		}
		if FeatureOf(r) != want.feature {
			t.Errorf("feature of %s = %q, want %q", r, FeatureOf(r), want.feature)
		}
		if !slices.Contains(OwnerRights(), r) {
			t.Errorf("Owner does not hold %s", r)
		}
	}
	got := map[string][]Feature{}
	for _, f := range Features() {
		if f.Name == FeatureCatalog || f.Name == FeaturePrices {
			got[f.Name] = append(got[f.Name], f)
		}
	}
	if len(got[FeatureCatalog]) != 1 || got[FeatureCatalog][0].Level != Org ||
		!slices.Equal(got[FeatureCatalog][0].Rights, []Right{OrgCatalogView, OrgCatalogEdit}) {
		t.Errorf("catalog features = %v, want view and edit at the organisation only", got[FeatureCatalog])
	}
	if len(got[FeaturePrices]) != 1 || got[FeaturePrices][0].Level != Point ||
		!slices.Equal(got[FeaturePrices][0].Rights, []Right{PointPricesView, PointPricesEdit}) {
		t.Errorf("prices features = %v, want view and edit at a point only", got[FeaturePrices])
	}
	if s := (rightSet{PointPricesEdit: true}); !s.has(PointPricesView) {
		t.Error("point.prices.edit does not grant point.prices.view")
	}
	if s := (rightSet{OrgCatalogView: true}); s.has(OrgCatalogEdit) {
		t.Error("org.catalog.view grants org.catalog.edit")
	}
}

func TestStockAndInventoryRightsAtAPoint(t *testing.T) {
	for r, feature := range map[Right]string{PointStockView: FeatureStock, PointStockEdit: FeatureStock,
		PointInventoryView: FeatureInventory, PointInventoryEdit: FeatureInventory} {
		if l, ok := LevelOf(r); !ok || l != Point {
			t.Errorf("level of %s = %v %v, want Point", r, l, ok)
		}
		if FeatureOf(r) != feature {
			t.Errorf("feature of %s = %q, want %q", r, FeatureOf(r), feature)
		}
		if !slices.Contains(OwnerRights(), r) {
			t.Errorf("Owner does not hold %s", r)
		}
	}
	for _, f := range Features() {
		if (f.Name == FeatureStock || f.Name == FeatureInventory) && f.Level != Point {
			t.Errorf("%s offered at %v, want at a point only", f.Name, f.Level)
		}
	}
	if s := (rightSet{PointInventoryEdit: true}); !s.has(PointInventoryView) || s.has(PointStockView) {
		t.Error("point.inventory.edit grants view and nothing of stock")
	}
}

// The purchasing rights act at a point, Owner holds them, and edit includes view (#1015). See
// docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
func TestPurchasingRightsAtAPoint(t *testing.T) {
	for _, r := range []Right{PointPurchasingView, PointPurchasingEdit} {
		if l, ok := LevelOf(r); !ok || l != Point {
			t.Errorf("level of %s = %v %v, want Point", r, l, ok)
		}
		if FeatureOf(r) != FeaturePurchasing {
			t.Errorf("feature of %s = %q, want %q", r, FeatureOf(r), FeaturePurchasing)
		}
		if !slices.Contains(OwnerRights(), r) {
			t.Errorf("Owner does not hold %s", r)
		}
	}
	var got []Feature
	for _, f := range Features() {
		if f.Name == FeaturePurchasing {
			got = append(got, f)
		}
	}
	if len(got) != 1 || got[0].Level != Point ||
		!slices.Equal(got[0].Rights, []Right{PointPurchasingView, PointPurchasingEdit}) {
		t.Errorf("purchasing features = %v, want view and edit at a point only", got)
	}
	if s := (rightSet{PointPurchasingEdit: true}); !s.has(PointPurchasingView) || s.has(PointStockView) {
		t.Error("point.purchasing.edit grants view and nothing of stock")
	}
	if s := (rightSet{PointStockEdit: true}); s.has(PointPurchasingView) {
		t.Error("point.stock.edit grants point.purchasing.view")
	}
}

// The sales rights act at a point, Owner holds them, edit includes view, and they grant nothing of stock
// or prices: selling is apart from stock and sees no balances and no costs (#1116). See
// docs/operations/access/rights-and-roles.md#stock-and-the-catalogue.
func TestSalesRightsAtAPoint(t *testing.T) {
	for _, r := range []Right{PointSalesView, PointSalesEdit} {
		if l, ok := LevelOf(r); !ok || l != Point {
			t.Errorf("level of %s = %v %v, want Point", r, l, ok)
		}
		if FeatureOf(r) != FeatureSales {
			t.Errorf("feature of %s = %q, want %q", r, FeatureOf(r), FeatureSales)
		}
		if !slices.Contains(OwnerRights(), r) {
			t.Errorf("Owner does not hold %s", r)
		}
	}
	var got []Feature
	for _, f := range Features() {
		if f.Name == FeatureSales {
			got = append(got, f)
		}
	}
	if len(got) != 1 || got[0].Level != Point ||
		!slices.Equal(got[0].Rights, []Right{PointSalesView, PointSalesEdit}) {
		t.Errorf("sales features = %v, want view and edit at a point only", got)
	}
	s := rightSet{PointSalesEdit: true}
	if !s.has(PointSalesView) {
		t.Error("point.sales.edit does not grant point.sales.view")
	}
	for _, r := range []Right{PointStockView, PointStockEdit, PointPricesView, PointCostsView, PointInventoryView} {
		if s.has(r) {
			t.Errorf("point.sales.edit grants %s", r)
		}
	}
	if s := (rightSet{PointStockEdit: true}); s.has(PointSalesView) {
		t.Error("point.stock.edit grants point.sales.view")
	}
}

// A point.prices right in an organisation role reaches every point of the organisation, as other
// point.* rights do.
func TestPricesInAnOrgRoleReachEveryPoint(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	const buyer = "00000000-0000-0000-0000-0000000000c5"
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, []any{buyer}},
		{`WITH r AS (INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, 'Buyer', now(), now()) RETURNING id),
			rr AS (INSERT INTO role_rights (id, role_id, "right") SELECT gen_random_uuid(), id, $2 FROM r),
			e AS (INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $3, 'E', now(), now()) RETURNING id)
			INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), e.id, r.id, '2026-01-01', now(), now() FROM e, r`,
			[]any{orgA, string(PointPricesEdit), buyer}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	s := load(t, pool, buyer, orgA)
	later := PointResource{ID: id(t, "00000000-0000-0000-0000-00000000aa99"), OrgID: id(t, orgA)}
	for _, p := range []PointResource{{ID: id(t, pointA1), OrgID: id(t, orgA)},
		{ID: id(t, pointA2), OrgID: id(t, orgA)}, later} {
		check(t, s, PointPricesEdit, p, true, false)
		check(t, s, PointPricesView, p, true, false)
	}
	check(t, s, PointPricesView, PointResource{ID: id(t, pointB1), OrgID: id(t, orgB)}, false, false)
	check(t, s, OrgCatalogView, OrgResource{ID: id(t, orgA)}, false, false)
}

// A point.purchasing right in an organisation role reaches every point of the organisation, a point
// created later included, and no point of another organisation (#1015). See
// docs/operations/supply/restocking.md#rights.
func TestPurchasingInAnOrgRoleReachesEveryPoint(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	const buyer = "00000000-0000-0000-0000-0000000000c6"
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, []any{buyer}},
		{`WITH r AS (INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), 'org', $1, 'Head buyer', now(), now()) RETURNING id),
			rr AS (INSERT INTO role_rights (id, role_id, "right") SELECT gen_random_uuid(), id, $2 FROM r),
			e AS (INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $3, 'E', now(), now()) RETURNING id)
			INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
			SELECT gen_random_uuid(), e.id, r.id, '2026-01-01', now(), now() FROM e, r`,
			[]any{orgA, string(PointPurchasingEdit), buyer}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	s := load(t, pool, buyer, orgA)
	later := PointResource{ID: id(t, "00000000-0000-0000-0000-00000000aa98"), OrgID: id(t, orgA)}
	for _, p := range []PointResource{{ID: id(t, pointA1), OrgID: id(t, orgA)},
		{ID: id(t, pointA2), OrgID: id(t, orgA)}, later} {
		check(t, s, PointPurchasingEdit, p, true, false)
		check(t, s, PointPurchasingView, p, true, false)
	}
	check(t, s, PointPurchasingView, PointResource{ID: id(t, pointB1), OrgID: id(t, orgB)}, false, false)
	check(t, s, PointStockView, PointResource{ID: id(t, pointA1), OrgID: id(t, orgA)}, false, false)
}

func TestEditIncludesView(t *testing.T) {
	s := rightSet{OrgStaffEdit: true}
	if !s.has(OrgStaffView) || !s.has(OrgStaffEdit) {
		t.Error("edit does not grant view")
	}
	if (rightSet{OrgStaffView: true}).has(OrgStaffEdit) {
		t.Error("view grants edit")
	}
	if s.has(OrgPayrollView) {
		t.Error("a right of another feature was granted")
	}
}

func id(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return u
}

var (
	today = time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)

	orgA    = "00000000-0000-0000-0000-00000000aa01"
	orgB    = "00000000-0000-0000-0000-00000000bb01"
	pointA1 = "00000000-0000-0000-0000-00000000aa11"
	pointA2 = "00000000-0000-0000-0000-00000000aa12"
	pointB1 = "00000000-0000-0000-0000-00000000bb11"
	barista = "00000000-0000-0000-0000-0000000000c1" // a user with a point role at A1
	manager = "00000000-0000-0000-0000-0000000000c2" // a user with an org role in A
	admin   = "00000000-0000-0000-0000-0000000000c3" // a platform Administrator
	former  = "00000000-0000-0000-0000-0000000000c4" // a role that ended yesterday
)

// fixture: organisation A with a point role Barista (point.shifts.edit at A1) and an org role
// Manager (org.staff.view, point.shifts.view); organisation B; points A1, A2 and B1; a platform
// Administrator.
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
	for _, o := range []string{orgA, orgB} {
		exec(`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ($1, 'Org', now(), now())`, o)
	}
	for _, p := range []struct{ id, org, name string }{
		{pointA1, orgA, "A1"}, {pointA2, orgA, "A2"}, {pointB1, orgB, "B1"},
	} {
		exec(`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
			VALUES ($1, $2, $3, 'Europe/Vilnius', '2026-01-01', now(), now())`, p.id, p.org, p.name)
	}
	for _, u := range []string{barista, manager, admin, former} {
		exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'U', now(), now())`, u)
	}
	exec(`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
		SELECT gen_random_uuid(), $1, id, now() FROM roles WHERE level = 'platform' AND name = 'Administrator'`, admin)
	role := func(level, name string, rights ...Right) string {
		var roleID string
		if err := pool.QueryRow(ctx, `INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, $2, $3, now(), now()) RETURNING id::text`,
			level, orgA, name).Scan(&roleID); err != nil {
			t.Fatalf("role: %v", err)
		}
		for _, r := range rights {
			exec(`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), $1, $2)`, roleID, string(r))
		}
		return roleID
	}
	baristaRole := role("point", "Barista", PointShiftsEdit)
	managerRole := role("org", "Manager", OrgStaffView, PointShiftsView)
	give := func(user, roleID, starts string, ends any, points ...string) {
		var empID, erID string
		if err := pool.QueryRow(ctx, `INSERT INTO employees (id, org_id, user_id, display_name,
			created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 'E', now(), now())
			RETURNING id::text`, orgA, user).Scan(&empID); err != nil {
			t.Fatalf("employee: %v", err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO employee_roles (id, employee_id, role_id, starts_on,
			ends_on, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, $3, $4, now(), now())
			RETURNING id::text`, empID, roleID, starts, ends).Scan(&erID); err != nil {
			t.Fatalf("employee role: %v", err)
		}
		for _, p := range points {
			exec(`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
				VALUES (gen_random_uuid(), $1, $2, now())`, erID, p)
		}
	}
	give(barista, baristaRole, "2026-01-01", nil, pointA1)
	give(manager, managerRole, "2026-01-01", nil)
	give(former, managerRole, "2026-01-01", "2026-12-12")
	return pool
}

func load(t *testing.T, pool *pgxpool.Pool, user, org string) *Subject {
	t.Helper()
	var orgID pgtype.UUID
	if org != "" {
		orgID = id(t, org)
	}
	s, err := Load(context.Background(), pool, id(t, user), orgID, today)
	if err != nil {
		t.Fatalf("Load(%s, %s): %v", user, org, err)
	}
	return s
}

func check(t *testing.T, s *Subject, r Right, target Resource, wantOK, wantVia bool) {
	t.Helper()
	g, err := s.Can(r, target)
	if wantOK && (err != nil || g.ViaPlatformRole != wantVia) {
		t.Errorf("Can(%s, %+v) = %+v, %v; want allowed, via platform %v", r, target, g, err, wantVia)
	}
	if !wantOK && !errors.Is(err, ErrNotFound) {
		t.Errorf("Can(%s, %+v) error = %v, want %v", r, target, err, ErrNotFound)
	}
}

func TestPointRoleReachesOnlyItsPoints(t *testing.T) {
	pool := fixture(t)
	s := load(t, pool, barista, orgA)
	a1 := PointResource{ID: id(t, pointA1), OrgID: id(t, orgA)}
	a2 := PointResource{ID: id(t, pointA2), OrgID: id(t, orgA)}
	check(t, s, PointShiftsEdit, a1, true, false)
	check(t, s, PointShiftsView, a1, true, false) // edit includes view
	check(t, s, PointShiftsEdit, a2, false, false)
	check(t, s, OrgStaffView, OrgResource{ID: id(t, orgA)}, false, false)
	if !s.EmployeeID.Valid {
		t.Error("the employee was not loaded")
	}
}

func TestOrgRoleReachesEveryPoint(t *testing.T) {
	pool := fixture(t)
	s := load(t, pool, manager, orgA)
	check(t, s, OrgStaffView, OrgResource{ID: id(t, orgA)}, true, false)
	check(t, s, OrgStaffEdit, OrgResource{ID: id(t, orgA)}, false, false)
	// A point created later is reached too.
	later := PointResource{ID: id(t, "00000000-0000-0000-0000-00000000aa99"), OrgID: id(t, orgA)}
	check(t, s, PointShiftsView, later, true, false)
	check(t, s, PointShiftsEdit, later, false, false)
}

func TestPointOfAnotherOrganisationIsNotFound(t *testing.T) {
	pool := fixture(t)
	s := load(t, pool, manager, orgA)
	foreign := PointResource{ID: id(t, pointB1), OrgID: id(t, orgB)}
	check(t, s, PointShiftsView, foreign, false, false)
	check(t, s, OrgStaffView, OrgResource{ID: id(t, orgB)}, false, false)
	// The same user in organisation B, where they are nobody, holds nothing.
	inB := load(t, pool, manager, orgB)
	check(t, inB, OrgStaffView, OrgResource{ID: id(t, orgB)}, false, false)
}

func TestRoleGrantsOnlyWhileValid(t *testing.T) {
	pool := fixture(t)
	s := load(t, pool, former, orgA)
	check(t, s, OrgStaffView, OrgResource{ID: id(t, orgA)}, false, false)
}

func TestPlatformRoleReachesEverythingAndIsMarked(t *testing.T) {
	pool := fixture(t)
	s := load(t, pool, admin, orgB)
	check(t, s, OrgStaffEdit, OrgResource{ID: id(t, orgB)}, true, true)
	check(t, s, PointShiftsEdit, PointResource{ID: id(t, pointB1), OrgID: id(t, orgB)}, true, true)
	platform := load(t, pool, admin, "")
	check(t, platform, PlatformOrgsEdit, PlatformResource{}, true, true)
	g, err := s.Can(OrgStaffEdit, OrgResource{ID: id(t, orgB)})
	if err != nil {
		t.Fatalf("Can: %v", err)
	}
	recorded, err := json.Marshal(s.Actor(g))
	if err != nil {
		t.Fatalf("actor: %v", err)
	}
	if want := `{"kind":"user","employee_id":null,"via_platform_role":true}`; string(recorded) != want {
		t.Errorf("recorded actor = %s, want %s", recorded, want)
	}
	g, _ = load(t, pool, manager, orgA).Can(OrgStaffView, OrgResource{ID: id(t, orgA)})
	if g.ViaPlatformRole {
		t.Error("an employee's own right was marked as coming from a platform role")
	}
	check(t, load(t, pool, manager, ""), PlatformOrgsView, PlatformResource{}, false, false)
}

func TestDeactivatedOrganisationDisappearsForItsEmployees(t *testing.T) {
	pool := fixture(t)
	if _, err := pool.Exec(context.Background(),
		"UPDATE organisations SET is_active = false WHERE id = $1", orgA); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	for _, user := range []string{manager, barista} {
		if _, err := Load(context.Background(), pool, id(t, user), id(t, orgA), today); !errors.Is(err, ErrNotFound) {
			t.Errorf("an employee of a deactivated organisation: error %v, want %v", err, ErrNotFound)
		}
	}
	// A platform role still enters it, as the platform and marked so.
	s := load(t, pool, admin, orgA)
	check(t, s, OrgStaffView, OrgResource{ID: id(t, orgA)}, true, true)
	if s.EmployeeID.Valid {
		t.Error("a platform role entered a deactivated organisation as an employee")
	}
}

func TestUnknownOrganisationIsNotFound(t *testing.T) {
	pool := fixture(t)
	_, err := Load(context.Background(), pool, id(t, admin),
		id(t, "00000000-0000-0000-0000-00000000ffff"), today)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, want %v", err, ErrNotFound)
	}
}

func TestUnknownRightIsAnError(t *testing.T) {
	s := &Subject{}
	if _, err := s.Can("org.coffee.edit", PlatformResource{}); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, want a programming error", err)
	}
}

func TestFeaturesGroupTheCatalogue(t *testing.T) {
	features := Features()
	seen := map[Right]bool{}
	for i, f := range features {
		if i > 0 {
			prev := features[i-1]
			if prev.Level > f.Level || (prev.Level == f.Level && prev.Name >= f.Name) {
				t.Errorf("%v %s after %v %s: want levels in order, features by name", f.Level, f.Name, prev.Level, prev.Name)
			}
		}
		for j, r := range f.Rights {
			level, _ := LevelOf(r)
			if seen[r] || level != f.Level {
				t.Errorf("%s in %v %s", r, f.Level, f.Name)
			}
			seen[r] = true
			suffix := ".view"
			if j == 1 {
				suffix = ".edit"
			}
			if !strings.HasSuffix(string(r), "."+f.Name+suffix) {
				t.Errorf("%v %s rights = %v, want view then edit", f.Level, f.Name, f.Rights)
			}
		}
	}
	if len(seen) != len(Catalogue()) {
		t.Errorf("features hold %d rights, the catalogue %d", len(seen), len(Catalogue()))
	}
	staff := Feature{}
	for _, f := range features {
		if f.Level == Org && f.Name == "staff" {
			staff = f
		}
	}
	if !slices.Equal(staff.Rights, []Right{OrgStaffView, OrgStaffEdit}) {
		t.Errorf("org staff = %v", staff.Rights)
	}
}

func TestOrgOnlyLeavesPlatformRolesOut(t *testing.T) {
	org := pgtype.UUID{Bytes: [16]byte{0xaa, 1}, Valid: true}
	s := &Subject{OrgID: org, platform: rightSet{PlatformOrgsEdit: true, OrgPayrollView: true},
		org: rightSet{OrgStaffView: true}, points: map[pgtype.UUID]rightSet{}}
	only := s.OrgOnly()
	check(t, only, OrgStaffView, OrgResource{ID: org}, true, false)
	check(t, only, OrgPayrollView, OrgResource{ID: org}, false, false)
	check(t, only, PlatformOrgsEdit, PlatformResource{}, false, false)
	// The subject it was taken from keeps its platform roles.
	check(t, s, OrgPayrollView, OrgResource{ID: org}, true, true)
}
