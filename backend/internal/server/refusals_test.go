package server

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/absences"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/inway"
	"github.com/DrSamoshin/crew_system/backend/internal/platform"
	"github.com/DrSamoshin/crew_system/backend/internal/shifts"
)

// notRefusals are the sentinel errors of the services that the API never answers as a refusal:
// the reason travels inside a typed error, or the error belongs to a command, not the API.
var notRefusals = map[string]bool{
	"platform.ErrInvitationUnusable":  true, // inside platform.UnusableError: refuseInvitation
	"platform.ErrNoUser":              true, // the admin grant command
	"platform.ErrAdministratorExists": true, // the admin grant command
}

// sentinels lists the Err variables the service packages declare, as "package.ErrName".
func sentinels(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, pkg := range []string{"roles", "staff", "absences", "shifts", "points", "events", "payroll",
		"settings", "platform"} {
		files, err := filepath.Glob(filepath.Join("..", pkg, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, decl := range f.Decls {
				g, ok := decl.(*ast.GenDecl)
				if !ok || g.Tok != token.VAR {
					continue
				}
				for _, spec := range g.Specs {
					for _, name := range spec.(*ast.ValueSpec).Names {
						if strings.HasPrefix(name.Name, "Err") {
							out = append(out, pkg+"."+name.Name)
						}
					}
				}
			}
		}
	}
	return out
}

func TestEveryReasonHasACode(t *testing.T) {
	src, err := os.ReadFile("refusals.go")
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, m := range regexp.MustCompile(`\{(\w+\.Err\w+),`).FindAllStringSubmatch(string(src), -1) {
		listed[m[1]] = true
	}
	found := sentinels(t)
	if len(found) < len(refusals) {
		t.Fatalf("found %d sentinel errors, fewer than the %d refusals: the scan is broken", len(found), len(refusals))
	}
	for _, name := range found {
		if !listed[name] && !notRefusals[name] {
			t.Errorf("%s has no code: add it to refusals", name)
		}
	}
	for _, f := range refusals {
		if !f.code.Valid() {
			t.Errorf("%v: code %q is not in the contract's enum", f.err, f.code)
		}
		if f.status < 400 || f.status > 499 {
			t.Errorf("%v: status %d is not a refusal", f.err, f.status)
		}
	}
}

// answered answers err through failed, with or without codes.
func answered(t *testing.T, codes bool, err error) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { failed(w, r, err) })
	if codes {
		h = apierror.Codes(h)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/x", nil))
	var body map[string]any
	if jerr := json.Unmarshal(rec.Body.Bytes(), &body); jerr != nil {
		t.Fatalf("%v: body %q: %v", err, rec.Body.String(), jerr)
	}
	return rec, body
}

func TestWithLanguagesARefusalAnswersItsCode(t *testing.T) {
	for _, f := range refusals {
		rec, body := answered(t, true, f.err)
		if rec.Code != f.status || body["code"] != string(f.code) {
			t.Errorf("%v: %d %v, want %d %s", f.err, rec.Code, body, f.status, f.code)
		}
		if _, ok := body["error"]; ok {
			t.Errorf("%v: the answer carries text: %v", f.err, body)
		}
		if f.code != api.ErrorCodeAuditLimit && body["params"] != nil {
			t.Errorf("%v: params %v the code does not need", f.err, body["params"])
		}
	}
	if _, body := answered(t, true, platform.ErrAuditLimit); body["params"] == nil ||
		body["params"].(map[string]any)["max"] != float64(platform.MaxAuditLimit) {
		t.Errorf("audit_limit: %v, want the max as a parameter", body)
	}
}

func TestWithoutLanguagesARefusalAnswersItsTextAsBefore(t *testing.T) {
	for _, f := range refusals {
		rec, body := answered(t, false, f.err)
		want := f.text
		if want == "" {
			want = f.err.Error()
		}
		if rec.Code != f.status || len(body) != 1 || body["error"] != want {
			t.Errorf("%v: %d %v, want %d with %q", f.err, rec.Code, body, f.status, want)
		}
	}
}

func TestARefusalNamesWhatIsInTheWay(t *testing.T) {
	at := func(h int) pgtype.Timestamptz {
		return pgtype.Timestamptz{Time: time.Date(2026, 12, 14, h, 0, 0, 0, time.UTC), Valid: true}
	}
	err := inway.Refuse(absences.ErrScheduled, []db.AssignmentsInTheWayRow{{
		PointName: "P1", Timezone: "UTC",
		Date:        pgtype.Date{Time: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), Valid: true},
		PlannedFrom: at(8), PlannedTo: at(12)}})
	rec, body := answered(t, true, err)
	params, _ := body["params"].(map[string]any)
	list, _ := params["shifts"].([]any)
	if rec.Code != http.StatusConflict || body["code"] != "shifts_in_the_way" || len(list) != 1 {
		t.Fatalf("%d %v, want 409 shifts_in_the_way with the shift", rec.Code, body)
	}
	if shift := list[0].(map[string]any); shift["point"] != "P1" || shift["date"] != "2026-12-14" ||
		shift["from"] != "08:00" || shift["to"] != "12:00" {
		t.Errorf("shift %v", shift)
	}

	day := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	_, body = answered(t, true, inway.Absence(shifts.ErrAbsence, day, day.AddDate(0, 0, 2)))
	params, _ = body["params"].(map[string]any)
	absences, _ := params["absences"].([]any)
	if body["code"] != "employee_absent" || len(absences) != 1 ||
		absences[0].(map[string]any)["first"] != "2026-12-14" || absences[0].(map[string]any)["last"] != "2026-12-16" {
		t.Errorf("%v, want employee_absent with the absence's days", body)
	}
}

func TestEveryInvitationRefusalHasACode(t *testing.T) {
	statuses := []string{string(api.InvitationRefusalStatusUsed), string(api.InvitationRefusalStatusExpired),
		string(api.InvitationRefusalStatusRevoked), string(api.InvitationRefusalStatusDeactivated),
		string(api.InvitationRefusalStatusLinked), string(api.InvitationRefusalStatusOtherEmployee),
		string(api.InvitationStatusStatusUsed), string(api.InvitationStatusStatusExpired),
		string(api.InvitationStatusStatusRevoked)}
	for _, status := range statuses {
		code, ok := invitationRefusals[status]
		if !ok || !code.Valid() {
			t.Errorf("%s: no code in the enum", status)
			continue
		}
		rec := httptest.NewRecorder()
		apierror.Codes(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			refuseInvitation(w, r, status, api.InvitationRefusal{Status: api.InvitationRefusalStatus(status)})
		})).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/x", nil))
		if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusConflict ||
			got != `{"code":"`+string(code)+`"}` {
			t.Errorf("%s: %d %s", status, rec.Code, got)
		}
	}
}

func TestTheRefusalsAHandlerFindsItselfAnswerTheirCodes(t *testing.T) {
	for _, tc := range []struct {
		code api.ErrorCode
		text string
	}{
		{api.ErrorCodeOpeningDateMissing, "a point needs its opening date"},
		{api.ErrorCodeHoursStartMissing, "the hours need the day they start on"},
		{api.ErrorCodeClosingDateMissing, "a point is closed from a day"},
	} {
		for _, codes := range []bool{true, false} {
			var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				refuseText(w, r, http.StatusBadRequest, tc.code, tc.text)
			})
			want := `{"error":"` + tc.text + `"}`
			if codes {
				h, want = apierror.Codes(h), `{"code":"`+string(tc.code)+`"}`
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/x", nil))
			if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusBadRequest || got != want {
				t.Errorf("%s, codes %v: %d %s, want 400 %s", tc.code, codes, rec.Code, got, want)
			}
		}
	}
}
