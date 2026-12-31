package mcpserver

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// fakeMoney answers from what it is asked, so the tests see the month, filters and pages.
func fakeMoney() Money {
	return Money{
		Currency: "EUR",
		Payroll: func(_ context.Context, _ *access.Subject, month string) (Listing, error) {
			if month != "2026-11" {
				return Listing{}, Invalid("The month must be YYYY-MM.")
			}
			rows := make([]any, 0, 130)
			for i := range 130 {
				rows = append(rows, map[string]any{"n": i})
			}
			return Listing{Rows: rows, Around: func(page []any) any {
				return map[string]any{"month": month, "employees": page, "totals": "12345.60"}
			}}, nil
		},
		MyPayroll: func(_ context.Context, s *access.Subject, month string) (any, error) {
			return map[string]any{"month": month, "user": s.UserID.Valid}, nil
		},
		Costs: func(_ context.Context, _ *access.Subject, month, point, category string) (Listing, error) {
			return Listing{Rows: []any{map[string]any{"point": point, "category": category}},
				Around: func(page []any) any { return map[string]any{"costs": page, "total": "10.00"} }}, nil
		},
		Equipment: func(_ context.Context, _ *access.Subject, outOfUse bool) (Listing, error) {
			rows := make([]any, 0, 101)
			for range 101 {
				rows = append(rows, map[string]any{"out_of_use": outOfUse})
			}
			return Listing{Rows: rows}, nil
		},
		EmployeePayroll: func(_ context.Context, _ *access.Subject, employeeID pgtype.UUID, month string) (any, error) {
			return map[string]any{"month": month, "employee": employeeID.Valid}, nil
		},
		EquipmentCard: func(_ context.Context, _ *access.Subject, id pgtype.UUID) (any, error) {
			if id.Bytes[15] != 0x98 {
				return nil, access.ErrNotFound
			}
			return map[string]any{"written_off": "120.00"}, nil
		},
		MonthReport: func(_ context.Context, _ *access.Subject, month string) (any, bool, error) {
			return map[string]any{"month": month}, month == "2026-10", nil
		},
	}
}

func TestMoneyToolsAnswerWithTheirCurrencyAndInPages(t *testing.T) {
	pool := fixture(t)
	srv := httptest.NewServer(Handler(Config{Pool: pool, Tokens: signer(t), Audience: audience,
		ResourceMetadata: "https://app.crewservices.org/.well-known/oauth-protected-resource",
		Now:              func() time.Time { return now }, Version: "test", Reader: Reader{Money: fakeMoney()}}))
	t.Cleanup(srv.Close)
	cs, err := session(t, srv, connectionToken(t, ann, live))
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
	for _, want := range []string{"get_payroll", "get_employee_payroll", "get_my_payroll", "list_costs",
		"list_equipment", "get_equipment", "get_month_report"} {
		if !strings.Contains(strings.Join(names, ","), want) {
			t.Errorf("tools = %v, want %s", names, want)
		}
	}

	// The employees of a payroll come in pages, the rest of it around each page, every amount in EUR.
	for page, want := range map[int]int{0: 100, 2: 30} {
		args := map[string]any{"organisation": "Alpha", "month": "2026-11"}
		if page > 0 {
			args["page"] = page
		}
		res, a, text := call(t, cs, "get_payroll", args)
		if res.IsError {
			t.Fatalf("get_payroll: %q", text)
		}
		result := a.Result.(map[string]any)
		if rows, _ := result["employees"].([]any); len(rows) != want || a.Pages != 2 || result["totals"] != "12345.60" ||
			a.Currency != "EUR" {
			t.Errorf("page %d: %d employees of %d pages, %+v", page, len(rows), a.Pages, a)
		}
	}
	if res, _, text := call(t, cs, "get_payroll", map[string]any{"organisation": "Alpha", "month": "November"}); !res.IsError ||
		text != "The month must be YYYY-MM." {
		t.Errorf("a wrong month: %q", text)
	}
	if _, a, _ := call(t, cs, "get_my_payroll", map[string]any{"organisation": "Alpha", "month": " 2026-11 "}); a.Currency != "EUR" ||
		a.Result.(map[string]any)["month"] != "2026-11" {
		t.Errorf("my payroll: %+v", a)
	}
	_, a, _ := call(t, cs, "list_costs", map[string]any{"organisation": "Alpha", "month": "2026-11", "point": "shared"})
	result, _ := a.Result.(map[string]any)
	if rows, _ := result["costs"].([]any); len(rows) != 1 || result["total"] != "10.00" || a.Currency != "EUR" ||
		rows[0].(map[string]any)["point"] != "shared" {
		t.Errorf("costs: %+v", a)
	}
	if _, a, _ := call(t, cs, "get_employee_payroll", map[string]any{"organisation": "Alpha", "month": "2026-11",
		"employee": "00000000-0000-0000-0000-000000000099"}); a.Currency != "EUR" ||
		a.Result.(map[string]any)["employee"] != true {
		t.Errorf("employee payroll: %+v", a)
	}
	if _, a, _ := call(t, cs, "list_equipment", map[string]any{"organisation": "Alpha", "out_of_use": true,
		"page": 2}); a.Pages != 2 || len(a.Result.([]any)) != 1 || a.Result.([]any)[0].(map[string]any)["out_of_use"] != true {
		t.Errorf("equipment: %+v", a)
	}
	if _, a, _ := call(t, cs, "get_equipment", map[string]any{"organisation": "Alpha",
		"equipment": "00000000-0000-0000-0000-000000000098"}); a.Currency != "EUR" ||
		a.Result.(map[string]any)["written_off"] != "120.00" {
		t.Errorf("equipment card: %+v", a)
	}
	if res, _, text := call(t, cs, "get_equipment", map[string]any{"organisation": "Alpha", "equipment": "drill"}); !res.IsError ||
		!strings.Contains(text, "list_equipment") {
		t.Errorf("not an id: %q", text)
	}
	if res, _, text := call(t, cs, "get_equipment", map[string]any{"organisation": "Alpha",
		"equipment": "00000000-0000-0000-0000-000000000099"}); !res.IsError || !strings.Contains(text, "right to see it") {
		t.Errorf("not found: %q", text)
	}

	// Without labour, the month report says so; with it, it carries no note.
	if _, a, _ := call(t, cs, "get_month_report", map[string]any{"organisation": "Alpha", "month": "2026-11"}); !strings.Contains(a.Note, "Labour is not included") ||
		a.Currency != "EUR" {
		t.Errorf("without labour: %+v", a)
	}
	if _, a, _ := call(t, cs, "get_month_report", map[string]any{"organisation": "Alpha", "month": "2026-10"}); a.Note != "" {
		t.Errorf("with labour: %+v", a)
	}
}

// get_month_report names the ingredients and what the points earned only with the ingredients_report feature (#823).
func TestTheMonthReportToolNamesIngredientsWithItsFeature(t *testing.T) {
	pool := fixture(t)
	for _, on := range []bool{false, true} {
		money := fakeMoney()
		money.Ingredients = on
		srv := httptest.NewServer(Handler(Config{Pool: pool, Tokens: signer(t), Audience: audience,
			ResourceMetadata: "https://app.crewservices.org/.well-known/oauth-protected-resource",
			Now:              func() time.Time { return now }, Version: "test", Reader: Reader{Money: money}}))
		cs, err := session(t, srv, connectionToken(t, ann, live))
		if err != nil {
			t.Fatal(err)
		}
		tools, err := cs.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, tool := range tools.Tools {
			if tool.Name != "get_month_report" {
				continue
			}
			found = true
			names := strings.Contains(tool.Description, "ingredients") &&
				strings.Contains(tool.Description, "profit on shipments")
			if names != on {
				t.Errorf("with the feature %v the description is %q", on, tool.Description)
			}
		}
		if !found {
			t.Error("no get_month_report")
		}
		_ = cs.Close()
		srv.Close()
	}
}

// get_month_report names the sales to guests, what was sold without a recipe and the goods from own points only with
// the sales feature (#1150, #1151).
func TestTheMonthReportToolNamesSalesWithItsFeature(t *testing.T) {
	pool := fixture(t)
	for _, on := range []bool{false, true} {
		money := fakeMoney()
		money.Ingredients, money.Sales = true, on
		srv := httptest.NewServer(Handler(Config{Pool: pool, Tokens: signer(t), Audience: audience,
			ResourceMetadata: "https://app.crewservices.org/.well-known/oauth-protected-resource",
			Now:              func() time.Time { return now }, Version: "test", Reader: Reader{Money: money}}))
		cs, err := session(t, srv, connectionToken(t, ann, live))
		if err != nil {
			t.Fatal(err)
		}
		tools, err := cs.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range tools.Tools {
			if tool.Name != "get_month_report" {
				continue
			}
			names := strings.Contains(tool.Description, "sales to guests") &&
				strings.Contains(tool.Description, "without a recipe") &&
				strings.Contains(tool.Description, "goods from own points")
			if names != on {
				t.Errorf("with the feature %v the description is %q", on, tool.Description)
			}
		}
		_ = cs.Close()
		srv.Close()
	}
}

// get_month_report tells of the profit of a month only with the month_economics feature (#1313), and its note without
// payroll.view says that there is no profit either.
func TestTheMonthReportToolIsTheProfitWithItsFeature(t *testing.T) {
	pool := fixture(t)
	for _, on := range []bool{false, true} {
		money := fakeMoney()
		money.Ingredients, money.Sales, money.Profit = true, true, on
		srv := httptest.NewServer(Handler(Config{Pool: pool, Tokens: signer(t), Audience: audience,
			ResourceMetadata: "https://app.crewservices.org/.well-known/oauth-protected-resource",
			Now:              func() time.Time { return now }, Version: "test", Reader: Reader{Money: money}}))
		cs, err := session(t, srv, connectionToken(t, ann, live))
		if err != nil {
			t.Fatal(err)
		}
		tools, err := cs.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range tools.Tools {
			if tool.Name == "get_month_report" && strings.Contains(tool.Description, "net profit") != on {
				t.Errorf("with the feature %v the description is %q", on, tool.Description)
			}
		}
		_, a, _ := call(t, cs, "get_month_report", map[string]any{"organisation": "Alpha", "month": "2026-11"})
		if strings.Contains(a.Note, "no profit") != on || !strings.Contains(a.Note, "Labour is not included") {
			t.Errorf("with the feature %v the note is %q", on, a.Note)
		}
		_ = cs.Close()
		srv.Close()
	}
}
