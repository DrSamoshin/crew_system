package database

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The tables of #74: roles, role_rights, platform_assignments, with Base and Administrator seeded.

const (
	rolesOrgID  = "00000000-0000-0000-0000-000000000102"
	rolesUserID = "00000000-0000-0000-0000-000000000101"
)

func rolesPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := migratedPool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, accessInsertOrg, rolesOrgID); err != nil {
		t.Fatalf("insert organisation: %v", err)
	}
	if _, err := pool.Exec(ctx, accessInsertUser, rolesUserID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return pool
}

// insertRole inserts a role and returns its error.
func insertRole(pool *pgxpool.Pool, level string, orgID any, name string, salary, rate any, isOwner bool) error {
	_, err := pool.Exec(context.Background(), `
		INSERT INTO roles (id, level, org_id, name, default_salary, default_hourly_rate, is_owner,
			created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, now(), now())`,
		level, orgID, name, salary, rate, isOwner)
	return err
}

func TestRolesTablesAsDocumented(t *testing.T) {
	pool := migratedPool(t)
	want := map[string][]string{
		"roles": {
			"archived_at timestamp with time zone NULL",
			"created_at timestamp with time zone NOT NULL",
			"default_hourly_rate numeric(10,2) NULL",
			"default_salary numeric(10,2) NULL",
			"default_shift_rate numeric(10,2) NULL",
			"id uuid NOT NULL",
			"is_owner boolean NOT NULL",
			"level character varying(16) NOT NULL",
			"name character varying(100) NOT NULL",
			"org_id uuid NULL",
			"updated_at timestamp with time zone NOT NULL",
		},
		"role_rights": {
			"id uuid NOT NULL",
			"right character varying(64) NOT NULL",
			"role_id uuid NOT NULL",
		},
		"platform_assignments": {
			"created_at timestamp with time zone NOT NULL",
			"id uuid NOT NULL",
			"role_id uuid NOT NULL",
			"user_id uuid NOT NULL",
		},
	}
	for table, cols := range want {
		if got := columns(t, pool, table); !slices.Equal(got, cols) {
			t.Errorf("%s columns =\n%v\nwant\n%v", table, got, cols)
		}
	}
	var rightsTables int
	err := pool.QueryRow(context.Background(), `SELECT count(*) FROM information_schema.tables
		WHERE table_schema = 'public' AND table_name = 'rights'`).Scan(&rightsTables)
	if err != nil {
		t.Fatalf("tables: %v", err)
	}
	if rightsTables != 0 {
		t.Error("a rights table exists; a right is a constant in the code")
	}
}

func TestRolesPayOnlyOnOrgAndPointRoles(t *testing.T) {
	pool := rolesPool(t)
	for _, c := range []struct {
		level  string
		org    any
		salary any
		rate   any
		ok     bool
	}{
		{"org", rolesOrgID, "1000.00", "9.50", false},
		{"org", rolesOrgID, "1000.00", nil, true},
		{"point", rolesOrgID, nil, "9.50", true},
		{"point", rolesOrgID, nil, nil, true},
		{"device", rolesOrgID, nil, nil, true},
		{"device", rolesOrgID, "1000.00", nil, false},
		{"device", rolesOrgID, nil, "9.50", false},
		{"platform", nil, "1000.00", nil, false},
		{"platform", nil, nil, "9.50", false},
	} {
		name := c.level + " role " + label(c.salary) + label(c.rate)
		err := insertRole(pool, c.level, c.org, name, c.salary, c.rate, false)
		if (err == nil) != c.ok {
			t.Errorf("%s with salary %v and rate %v: error %v, want accepted %v",
				c.level, c.salary, c.rate, err, c.ok)
		}
	}
}

// label names a role case uniquely.
func label(v any) string {
	if v == nil {
		return "-"
	}
	return v.(string)
}

func TestRolesOrgIDNullExactlyOnPlatform(t *testing.T) {
	pool := rolesPool(t)
	if err := insertRole(pool, "platform", rolesOrgID, "Support", nil, nil, false); err == nil {
		t.Error("a platform role with an organisation was accepted")
	}
	if err := insertRole(pool, "org", nil, "Manager", nil, nil, false); err == nil {
		t.Error("an org role without an organisation was accepted")
	}
	if err := insertRole(pool, "kitchen", rolesOrgID, "Cook", nil, nil, false); err == nil {
		t.Error("an unknown level was accepted")
	}
}

func TestRolesNameUniquePerLevelAndOrganisation(t *testing.T) {
	pool := rolesPool(t)
	if err := insertRole(pool, "point", rolesOrgID, "Barista", nil, nil, false); err != nil {
		t.Fatalf("first Barista: %v", err)
	}
	if err := insertRole(pool, "point", rolesOrgID, "barista", nil, nil, false); err == nil {
		t.Error("the same name in another case at the same level was accepted")
	}
	if err := insertRole(pool, "org", rolesOrgID, "Barista", nil, nil, false); err != nil {
		t.Errorf("the same name at another level: %v", err)
	}
	if err := insertRole(pool, "platform", nil, "administrator", nil, nil, false); err == nil {
		t.Error("a second platform role named Administrator was accepted")
	}
}

func TestRolesOneOwnerPerOrganisation(t *testing.T) {
	pool := rolesPool(t)
	if err := insertRole(pool, "org", rolesOrgID, "Owner", nil, nil, true); err != nil {
		t.Fatalf("Owner: %v", err)
	}
	if err := insertRole(pool, "org", rolesOrgID, "Second owner", nil, nil, true); err == nil {
		t.Error("a second Owner role in one organisation was accepted")
	}
	if err := insertRole(pool, "org", rolesOrgID, "Manager", nil, nil, false); err != nil {
		t.Errorf("a role that is not Owner: %v", err)
	}
}

func TestRoleRightsCascadeWithTheRole(t *testing.T) {
	pool := rolesPool(t)
	ctx := context.Background()
	if err := insertRole(pool, "point", rolesOrgID, "Barista", nil, nil, false); err != nil {
		t.Fatalf("role: %v", err)
	}
	const insertRight = `INSERT INTO role_rights (id, role_id, "right")
		SELECT gen_random_uuid(), id, $1 FROM roles WHERE name = 'Barista'`
	if _, err := pool.Exec(ctx, insertRight, "point.shifts.view"); err != nil {
		t.Fatalf("right: %v", err)
	}
	if _, err := pool.Exec(ctx, insertRight, "point.shifts.view"); err == nil {
		t.Error("the same right twice in one role was accepted")
	}
	var roleID string
	if err := pool.QueryRow(ctx,
		"DELETE FROM roles WHERE name = 'Barista' RETURNING id::text").Scan(&roleID); err != nil {
		t.Fatalf("delete role: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx,
		"SELECT count(*) FROM role_rights WHERE role_id = $1", roleID).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Errorf("%d rights left after the role was deleted", n)
	}
}

func TestPlatformAssignmentsOncePerUserAndRole(t *testing.T) {
	pool := rolesPool(t)
	const assign = `INSERT INTO platform_assignments (id, user_id, role_id, created_at)
		SELECT gen_random_uuid(), $1, id, now() FROM roles WHERE level = 'platform' AND name = $2`
	ctx := context.Background()
	if _, err := pool.Exec(ctx, assign, rolesUserID, "Base"); err != nil {
		t.Fatalf("Base: %v", err)
	}
	if _, err := pool.Exec(ctx, assign, rolesUserID, "Administrator"); err != nil {
		t.Fatalf("Administrator: %v", err)
	}
	if _, err := pool.Exec(ctx, assign, rolesUserID, "Base"); err == nil {
		t.Error("Base given twice to one user was accepted")
	}
}

func TestPlatformRolesSeeded(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()
	rights := func(name string) []string {
		t.Helper()
		rows, err := pool.Query(ctx, `
			SELECT rr."right" FROM roles r JOIN role_rights rr ON rr.role_id = r.id
			WHERE r.level = 'platform' AND r.org_id IS NULL AND r.name = $1
			ORDER BY 1`, name)
		if err != nil {
			t.Fatalf("rights of %s: %v", name, err)
		}
		defer rows.Close()
		var got []string
		for rows.Next() {
			var r string
			if err := rows.Scan(&r); err != nil {
				t.Fatalf("scan: %v", err)
			}
			got = append(got, r)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("rights of %s: %v", name, err)
		}
		return got
	}

	var names []string
	rows, err := pool.Query(ctx, `SELECT name FROM roles WHERE level = 'platform' ORDER BY name`)
	if err != nil {
		t.Fatalf("platform roles: %v", err)
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatalf("scan: %v", err)
		}
		names = append(names, n)
	}
	rows.Close()
	if want := []string{"Administrator", "Base"}; !slices.Equal(names, want) {
		t.Errorf("platform roles = %v, want %v", names, want)
	}

	// Administrator holds every right of the catalogue: view and edit per feature, audit with view
	// only. The costs rights are given by 00013_costs.sql, the claude rights (view only) by
	// 00015_claude.sql, the catalog and prices rights by 00018_catalog_rights.sql, the stock and
	// inventory rights by 00019_stock_rights.sql, the purchasing rights by 00031_purchasing_rights.sql, the sales rights by
	// 00036_sales_rights.sql.
	catalogue := []string{
		"org.absences.edit", "org.absences.view",
		"org.catalog.edit", "org.catalog.view",
		"org.claude.view",
		"org.costs.edit", "org.costs.view",
		"org.events.edit", "org.events.view",
		"org.payroll.edit", "org.payroll.view",
		"org.points.edit", "org.points.view",
		"org.roles.edit", "org.roles.view",
		"org.settings.edit", "org.settings.view",
		"org.staff.edit", "org.staff.view",
		"platform.admins.edit", "platform.admins.view",
		"platform.audit.view",
		"platform.orgs.edit", "platform.orgs.view",
		"point.claude.view",
		"point.costs.edit", "point.costs.view",
		"point.inventory.edit", "point.inventory.view",
		"point.payroll.edit", "point.payroll.view",
		"point.prices.edit", "point.prices.view",
		"point.purchasing.edit", "point.purchasing.view",
		"point.sales.edit", "point.sales.view",
		"point.shifts.edit", "point.shifts.view",
		"point.staff.edit", "point.staff.view",
		"point.stock.edit", "point.stock.view",
	}
	if got := rights("Administrator"); !slices.Equal(got, catalogue) {
		t.Errorf("Administrator rights =\n%v\nwant\n%v", got, catalogue)
	}
	if got := rights("Base"); len(got) != 0 {
		t.Errorf("Base rights = %v, want none", got)
	}
}
