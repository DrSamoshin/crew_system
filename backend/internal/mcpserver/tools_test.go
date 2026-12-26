package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// fakeReader answers from the subject it is given, so the tests see which organisation was read.
func fakeReader() Reader {
	orgOf := func(s *access.Subject) string {
		b := s.OrgID.Bytes
		return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
	}
	return Reader{
		Points: func(_ context.Context, s *access.Subject) ([]any, error) {
			out := make([]any, 0, 250)
			for i := range 250 {
				out = append(out, map[string]any{"n": i, "org": orgOf(s)})
			}
			return out, nil
		},
		Employees: func(_ context.Context, s *access.Subject, _ bool) ([]any, error) {
			_, payroll := s.Can(access.OrgPayrollView, access.OrgResource{ID: s.OrgID})
			_, platform := s.Can(access.PlatformOrgsView, access.PlatformResource{})
			return []any{map[string]any{"payroll": payroll == nil, "platform": platform == nil}}, nil
		},
		Employee: func(_ context.Context, _ *access.Subject, _ pgtype.UUID) (any, error) {
			return nil, access.ErrNotFound
		},
		MyCalendar: func(_ context.Context, s *access.Subject, month string) (any, error) {
			if month != "2026-12" {
				return nil, Invalid("The month must be YYYY-MM.")
			}
			return map[string]any{"org": orgOf(s), "user": s.UserID.Valid}, nil
		},
	}
}

func serveReader(t *testing.T, pool *pgxpool.Pool) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(Handler(Config{Pool: pool, Tokens: signer(t), Audience: audience,
		ResourceMetadata: "https://app.crewservices.org/.well-known/oauth-protected-resource",
		Now:              func() time.Time { return now }, Version: "test", Reader: fakeReader()}))
	t.Cleanup(srv.Close)
	return srv
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (*mcp.CallToolResult, Answer, string) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var a Answer
	if res.StructuredContent != nil {
		b, _ := json.Marshal(res.StructuredContent)
		_ = json.Unmarshal(b, &a)
	}
	text := ""
	if len(res.Content) > 0 {
		if tc, ok := res.Content[0].(*mcp.TextContent); ok {
			text = tc.Text
		}
	}
	return res, a, text
}

func TestOnlyTheToolsOfReleasedFeaturesAreOffered(t *testing.T) {
	pool := fixture(t)
	cs, err := session(t, serveReader(t, pool), connectionToken(t, ann, live))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s is not read-only", tool.Name)
		}
	}
	if got := strings.Join(names, ","); !strings.Contains(got, "list_points") || !strings.Contains(got, "get_employee") ||
		!strings.Contains(got, "get_my_calendar") || strings.Contains(got, "list_roles") || strings.Contains(got, "get_schedule") {
		t.Errorf("tools = %s, want those the reader offers and no other", got)
	}
}

func TestTheOrganisationIsChosenAmongTheOpenOnes(t *testing.T) {
	pool := fixture(t)
	cs, err := session(t, serveReader(t, pool), connectionToken(t, ann, live))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	// Alpha and Beta are open: one of them must be named.
	if res, _, text := call(t, cs, "get_my_calendar", map[string]any{"month": "2026-12"}); !res.IsError ||
		!strings.Contains(text, "Alpha, Beta") || strings.Contains(text, "Gamma") {
		t.Errorf("no organisation named: %v %q", res.IsError, text)
	}
	if _, a, _ := call(t, cs, "get_my_calendar", map[string]any{"month": "2026-12", "organisation": "beta"}); a.Organisation != "Beta" ||
		a.Result.(map[string]any)["org"] != beta {
		t.Errorf("by name: %+v", a)
	}
	if _, a, _ := call(t, cs, "get_my_calendar", map[string]any{"month": "2026-12", "organisation": alpha}); a.Organisation != "Alpha" {
		t.Errorf("by id: %+v", a)
	}
	// Gamma, where Ann holds claude but the connection does not read it, is not there.
	for _, org := range []string{"Gamma", gamma} {
		if res, _, text := call(t, cs, "get_my_calendar", map[string]any{"month": "2026-12", "organisation": org}); !res.IsError ||
			strings.Contains(text, "Gamma") {
			t.Errorf("%s: %v %q, want a refusal that does not name it", org, res.IsError, text)
		}
	}
	if res, _, text := call(t, cs, "get_my_calendar", map[string]any{"month": "December", "organisation": "Alpha"}); !res.IsError ||
		text != "The month must be YYYY-MM." {
		t.Errorf("a wrong month: %v %q", res.IsError, text)
	}
	if res, _, text := call(t, cs, "get_employee", map[string]any{"organisation": "Alpha", "employee": "x"}); !res.IsError ||
		!strings.Contains(text, "list_employees") {
		t.Errorf("not an id: %q", text)
	}
	if res, _, text := call(t, cs, "get_employee", map[string]any{"organisation": "Alpha",
		"employee": "00000000-0000-0000-0000-000000000099"}); !res.IsError || !strings.Contains(text, "right to see it") {
		t.Errorf("not found: %q", text)
	}
}

func TestALongListComesInPages(t *testing.T) {
	pool := fixture(t)
	cs, err := session(t, serveReader(t, pool), connectionToken(t, ann, live))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	for page, want := range map[int]int{0: 100, 1: 100, 3: 50} {
		args := map[string]any{"organisation": "Alpha"}
		if page > 0 {
			args["page"] = page
		}
		_, a, _ := call(t, cs, "list_points", args)
		if rows, _ := a.Result.([]any); len(rows) != want || a.Pages != 3 {
			t.Errorf("page %d: %d rows of %d pages, want %d of 3", page, len(rows), a.Pages, want)
		}
	}
	if res, _, text := call(t, cs, "list_points", map[string]any{"organisation": "Alpha", "page": 4}); !res.IsError ||
		!strings.Contains(text, "no page 4: pages run from 1 to 3") {
		t.Errorf("page 4: %q", text)
	}
}

func TestAPlatformRolesRightsNeverReachClaude(t *testing.T) {
	pool := fixture(t)
	// Ann is also the platform's Administrator, who holds every right at every level.
	if _, err := pool.Exec(context.Background(), `INSERT INTO platform_assignments (id, user_id, role_id, created_at)
		SELECT gen_random_uuid(), $1, id, now() FROM roles WHERE level = 'platform' AND name = 'Administrator'`,
		ann); err != nil {
		t.Fatalf("administrator: %v", err)
	}
	cs, err := session(t, serveReader(t, pool), connectionToken(t, ann, live))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	_, a, text := call(t, cs, "list_employees", map[string]any{"organisation": "Alpha"})
	rows, _ := a.Result.([]any)
	if len(rows) != 1 {
		t.Fatalf("list_employees: %+v %q", a, text)
	}
	if got := rows[0].(map[string]any); got["payroll"] != false || got["platform"] != false {
		t.Errorf("rights = %v, want only those of Ann's roles in Alpha", got)
	}
}

// datedReader echoes what the dated tools were asked, so the tests see the day, week and timezone.
func datedReader() Reader {
	return Reader{
		Week: func(_ context.Context, _ *access.Subject, point pgtype.UUID, monday time.Time, tz string) (any, error) {
			return map[string]any{"monday": monday.Format(time.DateOnly), "timezone": tz, "point": point.Valid}, nil
		},
		Calendar: func(_ context.Context, _ *access.Subject, _ pgtype.UUID, month string) (any, error) {
			return map[string]any{"month": month}, nil
		},
		Balance: func(_ context.Context, _ *access.Subject, _ pgtype.UUID, on time.Time) (any, error) {
			return map[string]any{"on": on.Format(time.DateOnly)}, nil
		},
	}
}

func TestDatedToolsTakeDaysAndTheirTimezone(t *testing.T) {
	pool := fixture(t)
	srv := httptest.NewServer(Handler(Config{Pool: pool, Tokens: signer(t), Audience: audience,
		ResourceMetadata: "https://app.crewservices.org/.well-known/oauth-protected-resource",
		Now:              func() time.Time { return now }, Version: "test", Reader: datedReader()}))
	t.Cleanup(srv.Close)
	cs, err := session(t, srv, connectionToken(t, ann, live))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	emp := "00000000-0000-0000-0000-000000000099"
	result := func(name string, args map[string]any) map[string]any {
		t.Helper()
		args["organisation"] = "Alpha"
		res, a, text := call(t, cs, name, args)
		if res.IsError {
			t.Fatalf("%s: %q", name, text)
		}
		return a.Result.(map[string]any)
	}
	// Any day names its week, Monday to Sunday; all points on UTC's clock when no timezone is named.
	if got := result("get_schedule", map[string]any{"week": "2026-12-27"}); got["monday"] != "2026-12-21" ||
		got["timezone"] != "UTC" || got["point"] != false {
		t.Errorf("all points: %v", got)
	}
	if got := result("get_schedule", map[string]any{"week": "2026-12-21", "timezone": "Europe/Vilnius",
		"point": "00000000-0000-0000-0000-000000000098"}); got["monday"] != "2026-12-21" ||
		got["timezone"] != "Europe/Vilnius" || got["point"] != true {
		t.Errorf("one point: %v", got)
	}
	if got := result("get_calendar", map[string]any{"employee": emp, "month": " 2026-12 "}); got["month"] != "2026-12" {
		t.Errorf("calendar: %v", got)
	}
	if got := result("get_vacation_balance", map[string]any{"employee": emp}); got["on"] != now.Format(time.DateOnly) {
		t.Errorf("balance today: %v", got)
	}
	if got := result("get_vacation_balance", map[string]any{"employee": emp, "on": "2026-06-30"}); got["on"] != "2026-06-30" {
		t.Errorf("balance on a day: %v", got)
	}
	for name, args := range map[string]map[string]any{
		"get_schedule":         {"week": "21.12.2026"},
		"get_vacation_balance": {"employee": emp, "on": "June"},
	} {
		args["organisation"] = "Alpha"
		if res, _, text := call(t, cs, name, args); !res.IsError || !strings.Contains(text, "YYYY-MM-DD") {
			t.Errorf("%s with a wrong date: %v %q", name, res.IsError, text)
		}
	}
	if res, _, text := call(t, cs, "get_schedule", map[string]any{"organisation": "Alpha", "week": "2026-12-21",
		"point": "A1"}); !res.IsError || !strings.Contains(text, "list_points") {
		t.Errorf("a point that is not an id: %q", text)
	}
}
