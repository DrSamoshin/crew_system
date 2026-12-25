package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

const (
	shiftsOrgID   = "00000000-0000-0000-0000-0000000000d7"
	shiftsPointID = "00000000-0000-0000-0000-0000000000d8"
)

func TestShiftsAnswer404WhileOff(t *testing.T) {
	pool := dbtest.New(t)
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer}), web)
	point := "/v1/orgs/" + shiftsOrgID + "/points/" + shiftsPointID
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodPost, point+"/shifts/2026-12-14/assignments",
			strings.NewReader(`{"employee_id":"00000000-0000-0000-0000-000000000001"}`)),
		httptest.NewRequest(http.MethodDelete, point+"/assignments/00000000-0000-0000-0000-000000000002", nil),
		httptest.NewRequest(http.MethodPut, point+"/assignments/00000000-0000-0000-0000-000000000002/record",
			strings.NewReader(`{"missed":true}`)),
		httptest.NewRequest(http.MethodPut, point+"/assignments/00000000-0000-0000-0000-000000000002/times",
			strings.NewReader(`{"from":"10:00","to":"12:00"}`)),
		httptest.NewRequest(http.MethodGet, point+"/schedule?week=2026-12-14", nil),
		httptest.NewRequest(http.MethodGet, "/v1/orgs/"+shiftsOrgID+"/schedule/points", nil),
		httptest.NewRequest(http.MethodGet, "/v1/orgs/"+shiftsOrgID+"/schedule?week=2026-12-14&timezone=UTC", nil),
	} {
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.Method, r.URL, rec.Code)
		}
	}
}

func TestShiftsOverHTTP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const (
		employee = "00000000-0000-0000-0000-0000000000e7"
		role     = "00000000-0000-0000-0000-0000000000c8"
	)
	for _, q := range []string{
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('` + adminUserID + `', 'Admin', now(), now())`,
		`INSERT INTO platform_assignments (id, user_id, role_id, created_at)
			SELECT gen_random_uuid(), '` + adminUserID + `', id, now() FROM roles
			WHERE level = 'platform' AND name = 'Administrator'`,
		`INSERT INTO organisations (id, name, created_at, updated_at) VALUES ('` + shiftsOrgID + `', 'Coffee', now(), now())`,
		`INSERT INTO points (id, org_id, name, timezone, opens_on, closes_on, created_at, updated_at)
			VALUES ('` + shiftsPointID + `', '` + shiftsOrgID + `', 'P1', 'Europe/Vilnius', '2026-01-01', '2027-01-01', now(), now())`,
		`INSERT INTO point_hours (id, point_id, hours, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + shiftsPointID + `', '{"monday":{"open":"08:00","close":"20:00"}}'::jsonb,
			'2026-01-01', now(), now())`,
		`INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
			VALUES ('` + role + `', 'org', '` + shiftsOrgID + `', 'Cleaner', now(), now())`,
		`INSERT INTO employees (id, org_id, display_name, created_at, updated_at)
			VALUES ('` + employee + `', '` + shiftsOrgID + `', 'Vera', now(), now())`,
		`INSERT INTO employee_roles (id, employee_id, role_id, hourly_rate, starts_on, created_at, updated_at)
			VALUES (gen_random_uuid(), '` + employee + `', '` + role + `', 10, '2026-01-01', now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	bearer, _ := signer.Issue(adminUserID, time.Now())
	h := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC) }}).WithShifts(), web)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/v1/orgs/"+shiftsOrgID+"/points/"+shiftsPointID+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	rec := do(http.MethodPost, "/shifts/2026-12-14/assignments", `{"employee_id":"`+employee+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("assign: %d %s", rec.Code, rec.Body)
	}
	var a api.ShiftAssignment
	if err := json.NewDecoder(rec.Body).Decode(&a); err != nil || a.RoleId.String() != role ||
		!a.PlannedFrom.Equal(time.Date(2026, 12, 14, 6, 0, 0, 0, time.UTC)) {
		t.Errorf("assignment = %+v, %v", a, err)
	}
	// Changing the times answers 404 while schedule_details is off.
	if rec := do(http.MethodPut, "/assignments/"+a.Id.String()+"/times", `{"from":"09:00","to":"17:00"}`); rec.Code != http.StatusNotFound {
		t.Errorf("times while schedule_details is off: %d, want 404", rec.Code)
	}
	// With it on, the assignment moves; refusals answer the codes of assigning.
	details := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC) }}).WithShifts().WithCalendar().WithScheduleDetails(), web)
	timesOf := func(id, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPut, "/v1/orgs/"+shiftsOrgID+"/points/"+shiftsPointID+"/assignments/"+
			id+"/times", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		details.ServeHTTP(rec, r)
		return rec
	}
	times := func(body string) *httptest.ResponseRecorder { return timesOf(a.Id.String(), body) }
	rec = times(`{"from":"09:00","to":"17:00"}`)
	var moved api.ShiftAssignment
	if rec.Code != http.StatusOK || json.NewDecoder(rec.Body).Decode(&moved) != nil || moved.Id != a.Id ||
		!moved.PlannedFrom.Equal(time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)) ||
		!moved.PlannedTo.Equal(time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)) {
		t.Errorf("times: %d %+v", rec.Code, moved)
	}
	if rec := do(http.MethodPost, "/shifts/2026-12-14/assignments", `{"employee_id":"`+employee+`","from":"18:00","to":"20:00"}`); rec.Code != http.StatusCreated {
		t.Fatalf("an evening assignment: %d %s", rec.Code, rec.Body)
	}
	if rec := times(`{"from":"16:00","to":"19:00"}`); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), `"shift_overlap"`) {
		t.Errorf("over another assignment: %d %s, want 409 shift_overlap", rec.Code, rec.Body)
	}
	// Today, Sunday 13 December at 14:00 in Vilnius: a shift this evening moves only to a start still
	// to come.
	rec = do(http.MethodPost, "/shifts/2026-12-13/assignments", `{"employee_id":"`+employee+`","from":"18:00","to":"20:00"}`)
	var evening api.ShiftAssignment
	if rec.Code != http.StatusCreated || json.NewDecoder(rec.Body).Decode(&evening) != nil {
		t.Fatalf("this evening: %d %s", rec.Code, rec.Body)
	}
	if rec := timesOf(evening.Id.String(), `{"from":"10:00","to":"20:00"}`); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), `"shift_start_past"`) {
		t.Errorf("to a start already past: %d %s, want 409 shift_start_past", rec.Code, rec.Body)
	}
	if rec := times(`{"from":"9:00","to":"17:00"}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), `"shift_time"`) {
		t.Errorf("a malformed time: %d %s, want 400 shift_time", rec.Code, rec.Body)
	}

	if rec := do(http.MethodPost, "/shifts/2026-12-14/assignments", `{"employee_id":"`+employee+`","from":"10:00"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("a start without an end: %d, want 400", rec.Code)
	}
	if rec := do(http.MethodPost, "/shifts/2026-12-14/assignments", `{"employee_id":"`+employee+`","from":"10:00","to":"12:00"}`); rec.Code != http.StatusConflict {
		t.Errorf("twice at once: %d, want 409", rec.Code)
	}
	if rec := do(http.MethodPost, "/shifts/2027-01-04/assignments", `{"employee_id":"`+employee+`"}`); rec.Code != http.StatusConflict {
		t.Errorf("after closing: %d, want 409", rec.Code)
	}
	if rec := do(http.MethodPost, "/shifts/2026-12-15/assignments", `{"employee_id":"`+employee+`"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("a weekday with no hours and no time: %d, want 400", rec.Code)
	}
	if rec := do(http.MethodDelete, "/assignments/"+a.Id.String(), ""); rec.Code != http.StatusNoContent {
		t.Errorf("cancel: %d %s", rec.Code, rec.Body)
	}
	if rec := do(http.MethodDelete, "/assignments/"+a.Id.String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("cancel twice: %d, want 404", rec.Code)
	}

	// The week names its point and its timezone.
	rec = do(http.MethodGet, "/schedule?week=2026-12-14", "")
	var w api.PointWeek
	if rec.Code != http.StatusOK || json.NewDecoder(rec.Body).Decode(&w) != nil || w.Name != "P1" ||
		w.Timezone != "Europe/Vilnius" || w.Events != nil {
		t.Errorf("week: %d %+v; no events while schedule_details is off", rec.Code, w)
	}
	// With schedule_details the week carries the events, none here.
	r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+shiftsOrgID+"/points/"+shiftsPointID+"/schedule?week=2026-12-14", nil)
	r.Header.Set("Authorization", "Bearer "+bearer)
	rec = httptest.NewRecorder()
	details.ServeHTTP(rec, r)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"events":[]`) {
		t.Errorf("week with the details: %d %s", rec.Code, rec.Body)
	}
	// The days each role is held come only with schedule_one_role.
	if strings.Contains(rec.Body.String(), `"dates"`) {
		t.Errorf("week while schedule_one_role is off: %s", rec.Body)
	}
	oneRole := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC) }}).WithShifts().WithScheduleOneRole(), web)
	r = httptest.NewRequest(http.MethodGet, "/v1/orgs/"+shiftsOrgID+"/points/"+shiftsPointID+"/schedule?week=2026-12-14", nil)
	r.Header.Set("Authorization", "Bearer "+bearer)
	rec = httptest.NewRecorder()
	oneRole.ServeHTTP(rec, r)
	var held api.PointWeek
	if rec.Code != http.StatusOK || json.NewDecoder(rec.Body).Decode(&held) != nil || len(held.Employees) != 1 ||
		len(held.Employees[0].Roles) != 1 || held.Employees[0].Roles[0].Dates == nil ||
		len(*held.Employees[0].Roles[0].Dates) != 7 || (*held.Employees[0].Roles[0].Dates)[0].String() != "2026-12-14" {
		t.Errorf("week with schedule_one_role: %d %+v", rec.Code, held)
	}
	// The points where the user holds shifts, with name and timezone, nothing else.
	r = httptest.NewRequest(http.MethodGet, "/v1/orgs/"+shiftsOrgID+"/schedule/points", nil)
	r.Header.Set("Authorization", "Bearer "+bearer)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	var list []api.SchedulePoint
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"hours"`) ||
		json.NewDecoder(rec.Body).Decode(&list) != nil || len(list) != 1 ||
		list[0].Name != "P1" || list[0].Timezone != "Europe/Vilnius" {
		t.Errorf("schedule points: %d %+v", rec.Code, list)
	}
	// A point not yet open is offered too.
	if _, err := pool.Exec(ctx, `INSERT INTO points (id, org_id, name, timezone, opens_on, created_at, updated_at)
		VALUES ('00000000-0000-0000-0000-0000000000d9', $1, 'P2', 'Europe/Vilnius', '2027-02-01', now(), now())`,
		shiftsOrgID); err != nil {
		t.Fatal(err)
	}
	r = httptest.NewRequest(http.MethodGet, "/v1/orgs/"+shiftsOrgID+"/schedule/points", nil)
	r.Header.Set("Authorization", "Bearer "+bearer)
	rec = httptest.NewRecorder()
	details.ServeHTTP(rec, r)
	list = nil
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"hours"`) ||
		strings.Contains(rec.Body.String(), `"on_shift_today"`) ||
		strings.Contains(rec.Body.String(), `"opens_on"`) || json.NewDecoder(rec.Body).Decode(&list) != nil ||
		len(list) != 2 || list[1].Name != "P2" {
		t.Errorf("schedule points with the details: %d %+v", rec.Code, list)
	}

	// The week of all points answers 404 while schedule_all_points is off.
	orgWeek := func(handler http.Handler, query string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/v1/orgs/"+shiftsOrgID+"/schedule"+query, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		return rec
	}
	if rec := orgWeek(details, "?week=2026-12-14&timezone=Europe/Vilnius"); rec.Code != http.StatusNotFound {
		t.Errorf("the week of all points while off: %d, want 404", rec.Code)
	}
	allPoints := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC) }}).WithShifts().WithCalendar().
		WithScheduleAllPoints(), web)
	rec = orgWeek(allPoints, "?week=2026-12-14&timezone=Europe/Vilnius")
	var all api.OrgWeek
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"cost"`) ||
		strings.Contains(rec.Body.String(), `"dates"`) ||
		strings.Contains(rec.Body.String(), `"total"`) || json.NewDecoder(rec.Body).Decode(&all) != nil ||
		len(all.Points) != 2 || all.Points[0].Name != "P1" || len(all.Points[0].Days) != 7 ||
		all.Points[0].Days[0].Hours == nil || len(all.Employees) != 1 || all.Employees[0].Name != "Vera" ||
		len(all.Assignments) == 0 || all.Assignments[0].PointId.String() != shiftsPointID || all.Events == nil {
		t.Errorf("the week of all points: %d %+v", rec.Code, all)
	}
	for _, tz := range []string{"Mars/Olympus", ""} {
		if rec := orgWeek(allPoints, "?week=2026-12-14&timezone="+tz); rec.Code != http.StatusBadRequest ||
			!strings.Contains(rec.Body.String(), `"timezone"`) {
			t.Errorf("timezone %q: %d %s, want 400 timezone", tz, rec.Code, rec.Body)
		}
	}
	// With schedule_one_role each row's roles at each point carry the days they are held.
	allOneRole := Handler(New(pinger{}, "abc").WithOrgs(&Orgs{Pool: pool, Tokens: signer,
		Now: func() time.Time { return time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC) }}).WithShifts().
		WithScheduleAllPoints().WithScheduleOneRole(), web)
	rec = orgWeek(allOneRole, "?week=2026-12-14&timezone=Europe/Vilnius")
	var allHeld api.OrgWeek
	if rec.Code != http.StatusOK || json.NewDecoder(rec.Body).Decode(&allHeld) != nil || len(allHeld.Employees) != 1 ||
		len(allHeld.Employees[0].Points) == 0 || allHeld.Employees[0].Points[0].Roles[0].Dates == nil ||
		len(*allHeld.Employees[0].Points[0].Roles[0].Dates) != 7 {
		t.Errorf("the week of all points with schedule_one_role: %d %+v", rec.Code, allHeld)
	}
	if rec := orgWeek(allPoints, "?week=2026-12-15&timezone=Europe/Vilnius"); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), `"week_monday"`) {
		t.Errorf("a Tuesday: %d %s, want 400 week_monday", rec.Code, rec.Body)
	}
}
