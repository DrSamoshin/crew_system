package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

const (
	payrollOrgID = "00000000-0000-0000-0000-0000000001d7"
	payrollA     = "00000000-0000-0000-0000-0000000001a1"
	payrollB     = "00000000-0000-0000-0000-0000000001b1"
	payrollVera  = "00000000-0000-0000-0000-0000000001e1"
	payrollIvan  = "00000000-0000-0000-0000-0000000001e2"
	payrollMia   = "00000000-0000-0000-0000-0000000001e3"
	payrollUser  = "00000000-0000-0000-0000-0000000001c1"
	payrollOle   = "00000000-0000-0000-0000-0000000001c2"
	payrollBo    = "00000000-0000-0000-0000-0000000001e4"
	payrollZoe   = "00000000-0000-0000-0000-0000000001e5"
)

func TestPayrollAnswers404WhileOff(t *testing.T) {
	pool := dbtest.New(t)
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	org := "/v1/orgs/" + payrollOrgID
	for _, target := range []string{org + "/payroll?month=2026-02", org + "/me/payroll?month=2026-02",
		org + "/payroll/export?month=2026-02",
		org + "/staff/" + payrollVera + "/payroll?month=2026-02"} {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", target, rec.Code)
		}
	}
}

// February 2026, 28 days with A and B open every day. Vera, a barista at 10 an hour at A and B,
// works 6 h at A and 2 h at B, and is on sick leave of 40 from 9 to 12 February; in January, her
// averaging period, she earned 30 at A and 10 at B, so the leave goes 30 to A and 10 to B. Ivan,
// an accountant of 1000 in an organisation role, is on sick leave waiting for an amount on 16 and
// 17 February: 1000 × 26/28 = 928.57 by calendar days, a shared cost, 464.29 to A and 464.28 to B
// (the odd cent to the point created first). Vera's paid
// vacation of 50, calculated at 45, goes 37.50 to A and 12.50 to B. Bo, a barista at B only, has
// nothing in the month; Mia manages A with point.payroll.view; Ole is Ivan's user, with no right.
func TestPayrollOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const (
		barista    = "00000000-0000-0000-0000-0000000001f1"
		accountant = "00000000-0000-0000-0000-0000000001f2"
		manager    = "00000000-0000-0000-0000-0000000001f3"
		veraRow    = "00000000-0000-0000-0000-0000000001f4"
		ivanRow    = "00000000-0000-0000-0000-0000000001f5"
		miaRow     = "00000000-0000-0000-0000-0000000001f6"
		boRow      = "00000000-0000-0000-0000-0000000001f7"
		zoeRow     = "00000000-0000-0000-0000-0000000001f8"
		bakery     = "00000000-0000-0000-0000-000000000601"
		flour      = "00000000-0000-0000-0000-000000000602"
		bread      = "00000000-0000-0000-0000-000000000603"
	)
	every := `'{"monday":{"open":"08:00","close":"20:00"},"tuesday":{"open":"08:00","close":"20:00"},` +
		`"wednesday":{"open":"08:00","close":"20:00"},"thursday":{"open":"08:00","close":"20:00"},` +
		`"friday":{"open":"08:00","close":"20:00"},"saturday":{"open":"08:00","close":"20:00"},` +
		`"sunday":{"open":"08:00","close":"20:00"}}'::jsonb`
	shift := func(id, point, day, from, to string) []string {
		return []string{
			`INSERT INTO shifts (id, point_id, date, starts_at, ends_at, created_at, updated_at) VALUES ('` + id +
				`', '` + point + `', '` + day + `', '` + day + ` ` + from + `Z', '` + day + ` ` + to + `Z', now(), now())`,
			`INSERT INTO shift_assignments (id, shift_id, employee_id, role_id, planned_from, planned_to, status,
				created_by, created_at, updated_at) VALUES (gen_random_uuid(), '` + id + `', '` + payrollVera + `', '` +
				barista + `', '` + day + ` ` + from + `Z', '` + day + ` ` + to + `Z', 'scheduled', '` + adminUserID +
				`', now(), now())`,
		}
	}
	queries := []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now()),
			('` + payrollUser + `', 'Mia', now(), now()), ('` + payrollOle + `', 'Ole', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + payrollOrgID + `', 'Coffee', now(), now())`,
		`INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at) VALUES
			('` + payrollA + `', '` + payrollOrgID + `', 'A', 'UTC', '2025-01-01', now() - interval '1 day', now()),
			('` + payrollB + `', '` + payrollOrgID + `', 'B', 'UTC', '2025-01-01', now(), now())`,
		`INSERT INTO point_hours (id, point_id, hours, starts_on, created_at, updated_at) VALUES
			(gen_random_uuid(), '` + payrollA + `', ` + every + `, '2025-01-01', now(), now()),
			(gen_random_uuid(), '` + payrollB + `', ` + every + `, '2025-01-01', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at) VALUES
			('` + barista + `', 'point', '` + payrollOrgID + `', 'Barista', now(), now()),
			('` + accountant + `', 'org', '` + payrollOrgID + `', 'Accountant', now(), now()),
			('` + manager + `', 'point', '` + payrollOrgID + `', 'Point manager', now(), now())`,
		`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), '` + manager + `', 'point.payroll.view')`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at) VALUES
			('` + payrollVera + `', '` + payrollOrgID + `', NULL, 'Vera', now(), now()),
			('` + payrollIvan + `', '` + payrollOrgID + `', '` + payrollOle + `', 'Ivan', now(), now()),
			('` + payrollMia + `', '` + payrollOrgID + `', '` + payrollUser + `', 'Mia', now(), now()),
			('` + payrollBo + `', '` + payrollOrgID + `', NULL, 'Bo', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, salary, hourly_rate, starts_on, created_at, updated_at) VALUES
			('` + veraRow + `', '` + payrollVera + `', '` + barista + `', NULL, 10, '2026-01-01', now(), now()),
			('` + ivanRow + `', '` + payrollIvan + `', '` + accountant + `', 1000, NULL, '2025-01-01', now(), now()),
			('` + miaRow + `', '` + payrollMia + `', '` + manager + `', NULL, NULL, '2025-01-01', now(), now()),
			('` + boRow + `', '` + payrollBo + `', '` + barista + `', NULL, 10, '2026-01-01', now(), now())`,
		`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at) VALUES
			(gen_random_uuid(), '` + veraRow + `', '` + payrollA + `', now()),
			(gen_random_uuid(), '` + veraRow + `', '` + payrollB + `', now()),
			(gen_random_uuid(), '` + miaRow + `', '` + payrollA + `', now()),
			(gen_random_uuid(), '` + boRow + `', '` + payrollB + `', now())`,
		`INSERT INTO absences (id, employee_id, kind, starts_on, ends_on, amount, created_by, created_at, updated_at) VALUES
			(gen_random_uuid(), '` + payrollVera + `', 'sick_leave', '2026-02-09', '2026-02-12', 40, '` + adminUserID + `', now(), now()),
			(gen_random_uuid(), '` + payrollIvan + `', 'sick_leave', '2026-02-16', '2026-02-17', NULL, '` + adminUserID + `', now(), now())`,
		`INSERT INTO absences (id, employee_id, kind, starts_on, ends_on, calculated_amount, amount, created_by,
			created_at, updated_at) VALUES (gen_random_uuid(), '` + payrollVera + `', 'paid_vacation', '2026-02-20',
			'2026-02-21', 45, 50, '` + adminUserID + `', now(), now())`,
	}
	queries = append(queries, shift("00000000-0000-0000-0000-000000000501", payrollA, "2026-01-05", "08:00", "11:00")...)
	queries = append(queries, shift("00000000-0000-0000-0000-000000000502", payrollB, "2026-01-06", "08:00", "09:00")...)
	queries = append(queries, shift("00000000-0000-0000-0000-000000000503", payrollA, "2026-02-03", "08:00", "14:00")...)
	queries = append(queries, shift("00000000-0000-0000-0000-000000000504", payrollB, "2026-02-04", "08:00", "10:00")...)
	for _, q := range queries {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	admin, _ := signer.Issue(adminUserID, time.Now())
	mia, _ := signer.Issue(payrollUser, time.Now())
	ole, _ := signer.Issue(payrollOle, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC) }}).WithPayroll(), web)
	get := func(bearer, target string, into any) int {
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+payrollOrgID+target, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code == http.StatusOK && into != nil {
			if err := json.NewDecoder(rec.Body).Decode(into); err != nil {
				t.Fatalf("GET %s: %v", target, err)
			}
		}
		return rec.Code
	}

	if code := get(admin, "/payroll?month=2026-2", nil); code != http.StatusBadRequest {
		t.Errorf("a month not YYYY-MM: %d, want 400", code)
	}

	// The organisation's view.
	var org api.OrgPayroll
	if code := get(admin, "/payroll?month=2026-02", &org); code != http.StatusOK {
		t.Fatalf("organisation's view: %d", code)
	}
	if org.Totals == nil || org.Totals.Payroll != "1098.57" || org.Totals.Labour != "170.00" ||
		org.Totals.Shared != "928.57" {
		t.Errorf("totals = %+v, want payroll 1098.57, labour 170, shared 928.57", org.Totals)
	}
	if len(org.Points) != 2 {
		t.Fatalf("points = %+v", org.Points)
	}
	a, b := org.Points[0], org.Points[1]
	if a.Name != "A" || a.Shifts != "60.00" || a.Absences != "67.50" || a.Labour != "127.50" ||
		a.WorkingDays == nil || *a.WorkingDays != 28 || a.Share == nil || *a.Share != "464.29" ||
		a.AfterDistribution == nil || *a.AfterDistribution != "591.79" {
		t.Errorf("point A = %+v", a)
	}
	if b.Name != "B" || b.Labour != "42.50" || b.AfterDistribution == nil || *b.AfterDistribution != "506.78" {
		t.Errorf("point B = %+v", b)
	}
	if len(org.Employees) != 4 || org.Employees[1].Name != "Ivan" || org.Employees[1].Salaries != "928.57" ||
		org.Employees[3].Name != "Vera" || org.Employees[3].Total != "170.00" {
		t.Errorf("employees = %+v", org.Employees)
	}
	if org.Warnings == nil || len(*org.Warnings) != 2 || (*org.Warnings)[0].Kind != api.SickLeaveWaiting ||
		(*org.Warnings)[0].Name != "Ivan" || (*org.Warnings)[1].Kind != api.VacationDiffers ||
		(*org.Warnings)[1].Name != "Vera" || *(*org.Warnings)[1].CalculatedAmount != "45.00" {
		t.Errorf("warnings = %+v, want Ivan's sick leave waiting and Vera's vacation differing", org.Warnings)
	}

	// A point's view: A only, the part charged to it, no shared costs.
	var point api.OrgPayroll
	if code := get(mia, "/payroll?month=2026-02", &point); code != http.StatusOK {
		t.Fatalf("point's view: %d", code)
	}
	if point.Totals != nil || point.Warnings != nil || len(point.Points) != 1 || point.Points[0].Labour != "127.50" ||
		point.Points[0].Share != nil {
		t.Errorf("point's view = %+v", point)
	}
	if len(point.Employees) != 1 || point.Employees[0].Name != "Vera" || point.Employees[0].Shifts != "60.00" ||
		point.Employees[0].Absences != "67.50" || point.Employees[0].Total != "127.50" {
		t.Errorf("point's employees = %+v", point.Employees)
	}

	// Vera's whole calculation.
	var vera api.EmployeePayroll
	if code := get(admin, "/staff/"+payrollVera+"/payroll?month=2026-02", &vera); code != http.StatusOK {
		t.Fatalf("Vera's calculation: %d", code)
	}
	if vera.Total != "170.00" || len(vera.Shifts) != 2 || vera.Shifts[0].Hours != "6.00" ||
		len(vera.Shifts[0].Parts) != 1 || vera.Shifts[0].Parts[0].Rate != "10.00" ||
		vera.Shifts[0].Parts[0].RoleName != "Barista" {
		t.Errorf("Vera's shifts = %+v, total %s", vera.Shifts, vera.Total)
	}
	if len(vera.Absences) != 2 || len(vera.Absences[0].Charges) != 2 || vera.Absences[0].Charges[0].Amount != "30.00" ||
		*vera.Absences[0].Charges[0].PointName != "A" || vera.Absences[0].Charges[1].Amount != "10.00" {
		t.Errorf("Vera's absences = %+v", vera.Absences)
	}

	// Ivan's salary is a shared cost, and his sick leave waits for an amount.
	var ivan api.EmployeePayroll
	if code := get(admin, "/staff/"+payrollIvan+"/payroll?month=2026-02", &ivan); code != http.StatusOK {
		t.Fatalf("Ivan's calculation: %d", code)
	}
	if len(ivan.Salaries) != 1 || ivan.Salaries[0].Days != 26 || ivan.Salaries[0].Of != 28 ||
		ivan.Salaries[0].Salary == nil || *ivan.Salaries[0].Salary != "1000.00" || len(ivan.Salaries[0].Charges) != 1 ||
		ivan.Salaries[0].Charges[0].PointId != nil || len(ivan.Absences) != 1 || ivan.Absences[0].Waiting == nil ||
		!*ivan.Absences[0].Waiting {
		t.Errorf("Ivan = %+v", ivan)
	}

	// With no pay charged to the reader's points nothing is found: Bo works only at B.
	if code := get(mia, "/staff/"+payrollBo+"/payroll?month=2026-02", nil); code != http.StatusNotFound {
		t.Errorf("Mia on Bo: %d, want 404", code)
	}
	if code := get(ole, "/payroll?month=2026-02", nil); code != http.StatusNotFound {
		t.Errorf("the month's payroll with no right: %d, want 404", code)
	}
	if code := get(ole, "/staff/"+payrollVera+"/payroll?month=2026-02", nil); code != http.StatusNotFound {
		t.Errorf("another employee's calculation with no right: %d, want 404", code)
	}
	var own api.EmployeePayroll
	if code := get(ole, "/me/payroll?month=2026-02", &own); code != http.StatusOK || own.Total != "928.57" {
		t.Errorf("Ivan's own pay: %d %+v", code, own)
	}

	if code := get(admin, "/payroll/export?month=2026-2", nil); code != http.StatusBadRequest {
		t.Errorf("export of a month not YYYY-MM: %d, want 400", code)
	}

	// The table by employee as CSV, with org.payroll.view only.
	r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+payrollOrgID+"/payroll/export?month=2026-02", nil)
	r.Header.Set("Authorization", "Bearer "+admin)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	want := "Name,Salaries,Shifts,Absences,Total\n" +
		"Bo,0.00,0.00,0.00,0.00\n" +
		"Ivan,928.57,0.00,0.00,928.57\n" +
		"Mia,0.00,0.00,0.00,0.00\n" +
		"Vera,0.00,80.00,90.00,170.00\n"
	if rec.Code != http.StatusOK || rec.Body.String() != want ||
		rec.Header().Get("Content-Type") != "text/csv; charset=utf-8" ||
		rec.Header().Get("Content-Disposition") != `attachment; filename="payroll-2026-02.csv"` {
		t.Errorf("export: %d %q %v", rec.Code, rec.Body.String(), rec.Header())
	}
	for _, bearer := range []string{mia, ole} {
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+payrollOrgID+"/payroll/export?month=2026-02", nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("export without org.payroll.view: %d, want 404", rec.Code)
		}
	}

	// My pay needs no right; the administrator has no employee here.
	var mine api.EmployeePayroll
	if code := get(mia, "/me/payroll?month=2026-02", &mine); code != http.StatusOK || mine.Name != "Mia" ||
		mine.Total != "0.00" {
		t.Errorf("Mia's own pay: %d %+v", code, mine)
	}
	if code := get(admin, "/me/payroll?month=2026-02", nil); code != http.StatusNotFound {
		t.Errorf("my pay without an employee: %d, want 404", code)
	}

	// A point-level reader gets only their points' part.
	// Mia at A: Vera's shifts at A, A's shares of her sick leave and vacation, A's total.
	var veraA api.EmployeePayroll
	if code := get(mia, "/staff/"+payrollVera+"/payroll?month=2026-02", &veraA); code != http.StatusOK {
		t.Fatalf("Vera's part at A: %d", code)
	}
	if veraA.Total != "127.50" || veraA.ChargedElsewhere == nil || !*veraA.ChargedElsewhere ||
		len(veraA.Shifts) != 1 || veraA.Shifts[0].PointName != "A" || veraA.Shifts[0].Amount != "60.00" {
		t.Errorf("Vera's part at A = %+v", veraA)
	}
	if len(veraA.Absences) != 2 || veraA.Absences[0].Amount != "30.00" || veraA.Absences[1].Amount != "37.50" {
		t.Fatalf("Vera's absences at A = %+v", veraA.Absences)
	}
	for _, l := range veraA.Absences {
		if l.Divided == nil || !*l.Divided || l.AbsenceAmount != nil || l.CalculatedAmount != nil ||
			len(l.Charges) != 1 || *l.Charges[0].PointName != "A" {
			t.Errorf("a divided absence at A gives away more than A's share: %+v", l)
		}
	}
	// An organisation role's wholly shared salary is not found at point level, nor is Bo, at B only.
	for _, e := range []string{payrollIvan, payrollBo} {
		if code := get(mia, "/staff/"+e+"/payroll?month=2026-02", nil); code != http.StatusNotFound {
			t.Errorf("Mia on %s: %d, want 404", e, code)
		}
	}
	// org.payroll.view and My pay still get the whole calculation.
	var veraAll api.EmployeePayroll
	if code := get(admin, "/staff/"+payrollVera+"/payroll?month=2026-02", &veraAll); code != http.StatusOK ||
		veraAll.Total != "170.00" || veraAll.ChargedElsewhere != nil || len(veraAll.Shifts) != 2 {
		t.Errorf("Vera's whole calculation: %d %+v", code, veraAll)
	}
	var ivanOwn api.EmployeePayroll
	if code := get(ole, "/me/payroll?month=2026-02", &ivanOwn); code != http.StatusOK ||
		ivanOwn.Total != "928.57" || ivanOwn.ChargedElsewhere != nil || len(ivanOwn.Salaries) != 1 ||
		ivanOwn.Salaries[0].Salary == nil {
		t.Errorf("Ivan's own pay: %d %+v", code, ivanOwn)
	}
	if ivanOwn.Taxes != nil || veraAll.Taxes != nil {
		t.Error("taxes while pay_taxes is off")
	}

	// Taxes on pay: a list of one tax paid on top, 10%, from February 2026. While pay_taxes is off
	// nothing changes; once it is on the calculations carry the taxes of February, none in January.
	if _, err := pool.Exec(ctx, `WITH l AS (INSERT INTO pay_tax_lists (id, org_id, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), '`+payrollOrgID+`', '2026-02-01', now(), now()) RETURNING id)
		INSERT INTO pay_tax_rates (id, list_id, name, kind, percent, position)
		SELECT gen_random_uuid(), id, 'Social fund', 'on_top', 10, 1 FROM l`); err != nil {
		t.Fatalf("the list: %v", err)
	}
	var off api.EmployeePayroll
	if code := get(ole, "/me/payroll?month=2026-02", &off); code != http.StatusOK || off.Taxes != nil {
		t.Errorf("Ivan's own pay with a list and pay_taxes off: %d %+v", code, off.Taxes)
	}
	var orgOff api.OrgPayroll
	if code := get(admin, "/payroll?month=2026-02", &orgOff); code != http.StatusOK || orgOff.Totals == nil ||
		orgOff.Totals.Taxes != nil || orgOff.Totals.Shared != "928.57" || orgOff.Employees[0].Taxes != nil {
		t.Errorf("the month's payroll with a list and pay_taxes off: %d %+v", code, orgOff.Totals)
	}
	exportCSV := func(month string) string {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+payrollOrgID+"/payroll/export?month="+month, nil)
		r.Header.Set("Authorization", "Bearer "+admin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusOK {
			t.Fatalf("export %s: %d", month, rec.Code)
		}
		return rec.Body.String()
	}
	if got := exportCSV("2026-02"); got != want {
		t.Errorf("export with a list and pay_taxes off: %q", got)
	}
	h = Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC) }}).WithPayroll().
		WithPayTaxes(), web)
	var taxed api.EmployeePayroll
	if code := get(ole, "/me/payroll?month=2026-02", &taxed); code != http.StatusOK || taxed.Taxes == nil ||
		taxed.Total != "928.57" || taxed.Taxes.TakeHome != "928.57" || len(taxed.Taxes.Taxes) != 1 ||
		taxed.Taxes.Taxes[0].Amount != "92.86" || taxed.Taxes.Taxes[0].Rate.Name != "Social fund" ||
		taxed.Taxes.Taxes[0].Rate.Kind != api.OnTop || taxed.Taxes.Taxes[0].Rate.Percent != "10.00" ||
		taxed.Taxes.TotalWithTaxes != "1021.43" {
		t.Errorf("Ivan's own pay with taxes: %d %+v", code, taxed.Taxes)
	}
	var january api.EmployeePayroll
	if code := get(ole, "/me/payroll?month=2026-01", &january); code != http.StatusOK || january.Taxes != nil {
		t.Errorf("a month before the list: %d %+v, want no taxes", code, january.Taxes)
	}
	// Vera's 170.00 is A 127.50 and B 42.50, so her 17.00 of tax is A 12.75 and B 4.25: Mia at A
	// reads A's part of the tax and the rate.
	var veraTaxed api.EmployeePayroll
	if code := get(admin, "/staff/"+payrollVera+"/payroll?month=2026-02", &veraTaxed); code != http.StatusOK ||
		veraTaxed.Taxes == nil || veraTaxed.Taxes.Taxes[0].Amount != "17.00" || veraTaxed.Taxes.TotalWithTaxes != "187.00" {
		t.Errorf("Vera's whole calculation with taxes: %d %+v", code, veraTaxed.Taxes)
	}
	var veraATaxed api.EmployeePayroll
	if code := get(mia, "/staff/"+payrollVera+"/payroll?month=2026-02", &veraATaxed); code != http.StatusOK ||
		veraATaxed.Taxes == nil || veraATaxed.Taxes.TakeHome != "127.50" || veraATaxed.Taxes.Taxes[0].Amount != "12.75" ||
		veraATaxed.Taxes.Taxes[0].Rate.Percent != "10.00" || veraATaxed.Taxes.TotalWithTaxes != "140.25" {
		t.Errorf("Vera's part at A with taxes: %d %+v", code, veraATaxed.Taxes)
	}

	// The month's payroll with taxes. Vera's 17.00 is A 12.75 and B 4.25; Ivan's 92.86 is shared, so
	// the shared costs are 928.57 + 92.86 = 1021.43, distributed by working days, 28 at each point.
	var orgTaxed api.OrgPayroll
	if code := get(admin, "/payroll?month=2026-02", &orgTaxed); code != http.StatusOK || orgTaxed.Totals == nil {
		t.Fatalf("the month's payroll with taxes: %d", code)
	}
	tt := orgTaxed.Totals
	if tt.Payroll != "1098.57" || tt.Taxes == nil || *tt.Taxes != "109.86" || tt.TotalWithTaxes == nil ||
		*tt.TotalWithTaxes != "1208.43" || tt.Shared != "1021.43" || tt.Labour != "187.00" {
		t.Errorf("totals with taxes = %+v", tt)
	}
	for _, p := range orgTaxed.Points {
		want := map[string][3]string{"A": {"12.75", "140.25", "650.97"}, "B": {"4.25", "46.75", "557.46"}}[p.Name]
		if p.Taxes == nil || *p.Taxes != want[0] || p.Labour != want[1] || p.AfterDistribution == nil ||
			*p.AfterDistribution != want[2] {
			t.Errorf("point %s with taxes = %+v, want taxes %s, labour %s, after %s", p.Name, p, want[0], want[1],
				want[2])
		}
	}
	for _, e := range orgTaxed.Employees {
		want := map[string][2]string{"Vera": {"17.00", "187.00"}, "Ivan": {"92.86", "1021.43"},
			"Bo": {"0.00", "0.00"}, "Mia": {"0.00", "0.00"}}[e.Name]
		if e.Taxes == nil || len(*e.Taxes) != 1 || (*e.Taxes)[0].Name != "Social fund" ||
			(*e.Taxes)[0].Amount != want[0] || e.TotalWithTaxes == nil || *e.TotalWithTaxes != want[1] {
			t.Errorf("%s with taxes = %+v %v, want %v", e.Name, e.Taxes, e.TotalWithTaxes, want)
		}
	}
	// Mia's view of A: A's labour with its taxes, Vera's part of each of hers.
	var pointTaxed api.OrgPayroll
	if code := get(mia, "/payroll?month=2026-02", &pointTaxed); code != http.StatusOK || len(pointTaxed.Points) != 1 ||
		pointTaxed.Points[0].Taxes == nil || *pointTaxed.Points[0].Taxes != "12.75" ||
		pointTaxed.Points[0].Labour != "140.25" || len(pointTaxed.Employees) != 1 ||
		pointTaxed.Employees[0].TotalWithTaxes == nil || *pointTaxed.Employees[0].TotalWithTaxes != "140.25" ||
		pointTaxed.Employees[0].Taxes == nil || len(*pointTaxed.Employees[0].Taxes) != 1 ||
		(*pointTaxed.Employees[0].Taxes)[0].Amount != "12.75" {
		t.Errorf("A's view with taxes: %d %+v", code, pointTaxed)
	}
	// No list in January: as before.
	var orgJanuary api.OrgPayroll
	if code := get(admin, "/payroll?month=2026-01", &orgJanuary); code != http.StatusOK || orgJanuary.Totals == nil ||
		orgJanuary.Totals.Taxes != nil || orgJanuary.Employees[0].Taxes != nil || orgJanuary.Points[0].Taxes != nil {
		t.Errorf("January's payroll, with no list: %d %+v", code, orgJanuary)
	}

	// The CSV with taxes: withheld, before_taxes, on_top and total_with_taxes after its columns.
	if got := exportCSV("2026-02"); got != "Name,Salaries,Shifts,Absences,Total,withheld,before_taxes,on_top,total_with_taxes\n"+
		"Bo,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00\n"+
		"Ivan,928.57,0.00,0.00,928.57,0.00,928.57,92.86,1021.43\n"+
		"Mia,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00\n"+
		"Vera,0.00,80.00,90.00,170.00,0.00,170.00,17.00,187.00\n" {
		t.Errorf("export with taxes: %q", got)
	}
	// January has no list: it exports as before.
	if got := exportCSV("2026-01"); !strings.HasPrefix(got, "Name,Salaries,Shifts,Absences,Total\n") {
		t.Errorf("export of a month with no list: %q", got)
	}

	// From March a list with taxes withheld and a name on both sides: Income tax 10% and Social fund
	// 1% withheld, Social fund 10% on top. Ivan's 1000.00 gives 1000 × 10 / 89 = 112.36, 11.24 and
	// 112.36: withheld 123.60, before taxes 1123.60, Social fund one tax of 123.60, total 1235.96.
	if _, err := pool.Exec(ctx, `WITH l AS (INSERT INTO pay_tax_lists (id, org_id, starts_on, created_at, updated_at)
		VALUES (gen_random_uuid(), '`+payrollOrgID+`', '2026-03-01', now(), now()) RETURNING id)
		INSERT INTO pay_tax_rates (id, list_id, name, kind, percent, position)
		SELECT gen_random_uuid(), id, x.name, x.kind, x.percent, x.position FROM l,
			(VALUES ('Income tax', 'withheld', 10, 1), ('Social fund', 'withheld', 1, 2),
				('Social fund', 'on_top', 10, 3)) AS x (name, kind, percent, position)`); err != nil {
		t.Fatalf("the March list: %v", err)
	}
	var march api.OrgPayroll
	if code := get(admin, "/payroll?month=2026-03", &march); code != http.StatusOK {
		t.Fatalf("March: %d", code)
	}
	for _, e := range march.Employees {
		if e.Name != "Ivan" {
			continue
		}
		if e.Total != "1000.00" || e.Taxes == nil || len(*e.Taxes) != 2 || (*e.Taxes)[0].Name != "Income tax" ||
			(*e.Taxes)[0].Amount != "112.36" || (*e.Taxes)[1].Name != "Social fund" ||
			(*e.Taxes)[1].Amount != "123.60" || e.TotalWithTaxes == nil || *e.TotalWithTaxes != "1235.96" {
			t.Errorf("Ivan in March = %+v %+v %v", e, e.Taxes, e.TotalWithTaxes)
		}
	}
	if got := exportCSV("2026-03"); !strings.Contains(got, "\nIvan,1000.00,0.00,0.00,1000.00,123.60,1123.60,112.36,1235.96\n") {
		t.Errorf("export of March: %q", got)
	}

	// By opening hours (the month_economics feature, #1312). B is open 6 hours a day in place of 12, so
	// February is 336 hours at A and 168 at B. Zoe, a manager of both on 900 with no shift, goes 600 to A
	// and 300 to B; Ivan's shared 928.57 goes 619.05 and 309.52. What anybody is paid does not change.
	for _, q := range []string{
		`UPDATE point_hours SET hours = replace(hours::text, '20:00', '14:00')::jsonb WHERE point_id = '` + payrollB + `'`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at) VALUES
			('` + payrollZoe + `', '` + payrollOrgID + `', NULL, 'Zoe', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, salary, hourly_rate, starts_on, created_at, updated_at)
			VALUES ('` + zoeRow + `', '` + payrollZoe + `', '` + manager + `', 900, NULL, '2026-01-01', now(), now())`,
		`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at) VALUES
			(gen_random_uuid(), '` + zoeRow + `', '` + payrollA + `', now()),
			(gen_random_uuid(), '` + zoeRow + `', '` + payrollB + `', now())`,
		// A card with a recipe, to read the hour of A behind its production price.
		`INSERT INTO product_categories (id, org_id, name, created_at, updated_at)
			VALUES ('` + bakery + `', '` + payrollOrgID + `', 'Bakery', now(), now())`,
		`INSERT INTO products (id, org_id, category_id, name, base_unit, is_stored, recipe_yield, recipe_minutes,
			created_at, updated_at) VALUES
			('` + flour + `', '` + payrollOrgID + `', '` + bakery + `', 'Flour', 'g', true, NULL, NULL, now(), now()),
			('` + bread + `', '` + payrollOrgID + `', '` + bakery + `', 'Bread', 'pcs', true, 1, 60, now(), now())`,
		`INSERT INTO recipe_lines (id, product_id, input_product_id, quantity, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + bread + `', '` + flour + `', 500, now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	for _, on := range []bool{false, true} {
		srv := New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
			Now: func() time.Time { return time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC) }}).WithPayroll().WithCosts().
			WithMonthReport().WithCatalogue()
		hourOfA := "173.63"
		// The hours, the share, the figure after distribution and Zoe's part of each point.
		want := map[string][4]string{"A": {"", "464.29", "1041.79", "450.00"}, "B": {"", "464.28", "956.78", "450.00"}}
		if on {
			srv.WithMonthEconomics()
			hourOfA = "224.43"
			want = map[string][4]string{"A": {"336.00", "619.05", "1346.55", "600.00"},
				"B": {"168.00", "309.52", "652.02", "300.00"}}
		}
		h = Handler(srv, web)
		var byHours api.OrgPayroll
		if code := get(admin, "/payroll?month=2026-02", &byHours); code != http.StatusOK || byHours.Totals == nil ||
			byHours.Totals.Payroll != "1998.57" || byHours.Totals.Shared != "928.57" || len(byHours.Points) != 2 {
			t.Fatalf("month_economics %v: %d %+v", on, code, byHours)
		}
		for _, p := range byHours.Points {
			x := want[p.Name]
			if (p.OpeningHours != nil) != on || (p.WorkingDays != nil) == on || (on && *p.OpeningHours != x[0]) ||
				p.Share == nil || *p.Share != x[1] || p.AfterDistribution == nil || *p.AfterDistribution != x[2] {
				t.Errorf("month_economics %v: point %+v, want %v", on, p, x)
			}
		}
		var zoe api.EmployeePayroll
		if code := get(admin, "/staff/"+payrollZoe+"/payroll?month=2026-02", &zoe); code != http.StatusOK ||
			zoe.Total != "900.00" || len(zoe.Salaries) != 1 || len(zoe.Salaries[0].Charges) != 2 {
			t.Fatalf("month_economics %v: Zoe's calculation: %d %+v", on, code, zoe)
		}
		for _, c := range zoe.Salaries[0].Charges {
			x := want[*c.PointName]
			if c.Amount != x[3] || (c.OpeningHours != nil) != on || (on && *c.OpeningHours != x[0]) {
				t.Errorf("month_economics %v: Zoe's charge %+v, want %v", on, c, x)
			}
		}
		// The month report shows the same shares, and the hour of A takes them: what A cost after
		// distribution over the 6 hours worked there.
		var rep api.MonthReport
		if code := get(admin, "/month-report?month=2026-02", &rep); code != http.StatusOK || len(rep.Points) != 2 {
			t.Fatalf("month_economics %v: the month report: %d %+v", on, code, rep)
		}
		for _, p := range rep.Points {
			if p.Share == nil || *p.Share != want[p.PointName][1] {
				t.Errorf("month_economics %v: the month report's %+v, want a share of %s", on, p, want[p.PointName][1])
			}
		}
		var card api.ProductCard
		if code := get(admin, "/products/"+bread, &card); code != http.StatusOK || len(card.Points) != 2 {
			t.Fatalf("month_economics %v: the card: %d %+v", on, code, card)
		}
		for _, p := range card.Points {
			if p.PointName == "A" && (p.Hour == nil || *p.Hour != hourOfA) {
				t.Errorf("month_economics %v: the hour of A = %v, want %s", on, p.Hour, hourOfA)
			}
		}
	}
}

// February and March 2026. Point A opens on 1 March, open every day; point B closed on 1 February;
// point C is open but has no hours on any weekday. Ivan, an accountant of 1000 in an organisation
// role, is a shared cost in both months; Bo, a cook of 500 at C with no shifts, is C's
// labour. In February no point has a working day, so Ivan's salary stays on the organisation,
// undistributed, and C carries none of it; in March A works 31 days and carries all of it. Mia
// manages A with point.payroll.view.
func TestPayrollUndistributedSharedCosts(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const (
		accountant = "00000000-0000-0000-0000-0000000002f2"
		manager    = "00000000-0000-0000-0000-0000000002f3"
		cook       = "00000000-0000-0000-0000-0000000002f1"
		ivanRow    = "00000000-0000-0000-0000-0000000002f5"
		miaRow     = "00000000-0000-0000-0000-0000000002f6"
		boRow      = "00000000-0000-0000-0000-0000000002f7"
		pointC     = "00000000-0000-0000-0000-0000000002c1"
	)
	every := `'{"monday":{"open":"08:00","close":"20:00"},"tuesday":{"open":"08:00","close":"20:00"},` +
		`"wednesday":{"open":"08:00","close":"20:00"},"thursday":{"open":"08:00","close":"20:00"},` +
		`"friday":{"open":"08:00","close":"20:00"},"saturday":{"open":"08:00","close":"20:00"},` +
		`"sunday":{"open":"08:00","close":"20:00"}}'::jsonb`
	queries := []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now()),
			('` + payrollUser + `', 'Mia', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + payrollOrgID + `', 'Coffee', now(), now())`,
		`INSERT INTO points (id, org_id, name, timezone, opens_on, closes_on, created_at, updated_at) VALUES
			('` + payrollA + `', '` + payrollOrgID + `', 'A', 'UTC', '2026-03-01', NULL, now() - interval '1 day', now()),
			('` + payrollB + `', '` + payrollOrgID + `', 'B', 'UTC', '2025-01-01', '2026-02-01', now(), now()),
			('` + pointC + `', '` + payrollOrgID + `', 'C', 'UTC', '2025-01-01', NULL, now() + interval '1 day', now())`,
		`INSERT INTO point_hours (id, point_id, hours, starts_on, created_at, updated_at) VALUES
			(gen_random_uuid(), '` + payrollA + `', ` + every + `, '2026-03-01', now(), now()),
			(gen_random_uuid(), '` + payrollB + `', ` + every + `, '2025-01-01', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at) VALUES
			('` + accountant + `', 'org', '` + payrollOrgID + `', 'Accountant', now(), now()),
			('` + cook + `', 'point', '` + payrollOrgID + `', 'Cook', now(), now()),
			('` + manager + `', 'point', '` + payrollOrgID + `', 'Point manager', now(), now())`,
		`INSERT INTO role_rights (id, role_id, "right") VALUES (gen_random_uuid(), '` + manager + `', 'point.payroll.view')`,
		`INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at) VALUES
			('` + payrollIvan + `', '` + payrollOrgID + `', NULL, 'Ivan', now(), now()),
			('` + payrollMia + `', '` + payrollOrgID + `', '` + payrollUser + `', 'Mia', now(), now()),
			('` + payrollBo + `', '` + payrollOrgID + `', NULL, 'Bo', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, salary, hourly_rate, starts_on, created_at, updated_at) VALUES
			('` + ivanRow + `', '` + payrollIvan + `', '` + accountant + `', 1000, NULL, '2025-01-01', now(), now()),
			('` + miaRow + `', '` + payrollMia + `', '` + manager + `', NULL, NULL, '2025-01-01', now(), now()),
			('` + boRow + `', '` + payrollBo + `', '` + cook + `', 500, NULL, '2025-01-01', now(), now())`,
		`INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at) VALUES
			(gen_random_uuid(), '` + miaRow + `', '` + payrollA + `', now()),
			(gen_random_uuid(), '` + boRow + `', '` + pointC + `', now())`,
	}
	for _, q := range queries {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	admin, _ := signer.Issue(adminUserID, time.Now())
	mia, _ := signer.Issue(payrollUser, time.Now())
	orgs := &Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return time.Date(2026, 4, 10, 12, 0, 0, 0, time.UTC) }}
	on := Handler(New(pinger{}, "abc").WithOrgs(orgs).WithPayroll().WithPayrollParts(), web)
	off := Handler(New(pinger{}, "abc").WithOrgs(orgs).WithPayroll(), web)
	get := func(h http.Handler, bearer, month string) api.OrgPayroll {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+payrollOrgID+"/payroll?month="+month, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET payroll %s: %d", month, rec.Code)
		}
		var out api.OrgPayroll
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
			t.Fatalf("GET payroll %s: %v", month, err)
		}
		return out
	}

	// February: no point has a working day; the shared costs stay on the organisation.
	feb := get(on, admin, "2026-02")
	if feb.Totals == nil || feb.Totals.Payroll != "1500.00" || feb.Totals.Shared != "1000.00" ||
		feb.Totals.Labour != "500.00" || feb.Totals.Undistributed == nil || *feb.Totals.Undistributed != "1000.00" {
		t.Errorf("February totals = %+v, want payroll 1500, labour 500, shared and undistributed 1000", feb.Totals)
	}
	if len(feb.Points) != 1 || feb.Points[0].Name != "C" || feb.Points[0].Labour != "500.00" ||
		feb.Points[0].WorkingDays == nil || *feb.Points[0].WorkingDays != 0 {
		t.Errorf("February points = %+v, want C alone with labour 500 and no working day", feb.Points)
	}
	sum, _ := decimal.NewFromString(*feb.Totals.Undistributed)
	for _, p := range feb.Points {
		if p.Share == nil || *p.Share != "0.00" {
			t.Errorf("February point %s carries a share: %+v", p.Name, p)
		}
		after, _ := decimal.NewFromString(*p.AfterDistribution)
		sum = sum.Add(after)
	}
	if sum.StringFixed(2) != feb.Totals.Payroll {
		t.Errorf("February: points after distribution plus undistributed = %s, want %s", sum.StringFixed(2),
			feb.Totals.Payroll)
	}

	// March: A works every day and carries all of it; nothing stays undistributed.
	mar := get(on, admin, "2026-03")
	if mar.Totals == nil || mar.Totals.Undistributed == nil || *mar.Totals.Undistributed != "0.00" {
		t.Errorf("March totals = %+v, want undistributed 0.00", mar.Totals)
	}
	if len(mar.Points) != 2 || mar.Points[0].Name != "A" || mar.Points[0].WorkingDays == nil ||
		*mar.Points[0].WorkingDays != 31 || *mar.Points[0].Share != "1000.00" ||
		*mar.Points[0].AfterDistribution != "1000.00" || mar.Points[1].Name != "C" ||
		*mar.Points[1].Share != "0.00" || *mar.Points[1].AfterDistribution != "500.00" {
		t.Errorf("March points = %+v, want A with 31 days and a share of 1000, C with none", mar.Points)
	}

	// A point's view shows nothing of it.
	if point := get(on, mia, "2026-02"); point.Totals != nil {
		t.Errorf("point's view totals = %+v, want none", point.Totals)
	}

	// With the flag off the response is as before.
	if before := get(off, admin, "2026-02"); before.Totals == nil || before.Totals.Undistributed != nil ||
		before.Totals.Shared != "1000.00" {
		t.Errorf("flag off totals = %+v, want no undistributed", before.Totals)
	}
}
