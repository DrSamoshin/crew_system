package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// Money answers the reading tools of money, for the subject of one organisation: the same code as
// the API's endpoints. A nil function is a tool not offered, because its feature is off. Months are
// YYYY-MM. See docs/operations/access/claude.md#what-claude-can-ask.
type Money struct {
	// Currency is the deployment's currency, given with every amount; empty while it is not released.
	Currency string

	Payroll         func(ctx context.Context, s *access.Subject, month string) (Listing, error)
	EmployeePayroll func(ctx context.Context, s *access.Subject, employeeID pgtype.UUID, month string) (any, error)
	MyPayroll       func(ctx context.Context, s *access.Subject, month string) (any, error)
	Costs           func(ctx context.Context, s *access.Subject, month, point, category string) (Listing, error)
	Equipment       func(ctx context.Context, s *access.Subject, outOfUse bool) (Listing, error)
	EquipmentCard   func(ctx context.Context, s *access.Subject, equipmentID pgtype.UUID) (any, error)
	// MonthReport answers the profit of the month, as the Profit screen shows it, and whether it carries labour, which needs payroll.view.
	MonthReport func(ctx context.Context, s *access.Subject, month string) (report any, withLabour bool, err error)
	// VAT says the vat feature is on: the report of a month has the line VAT when the organisation pays it (#1321).
	VAT bool
}

// Listing is a list that may come in pages, and what is answered around one page of it.
type Listing struct {
	Rows []any
	// Around builds the answer around one page of the rows, such as the month's total; nil answers
	// the rows alone.
	Around func(rows []any) any
}

// withoutLabour is the note of the profit of a month read without payroll.view.
const withoutLabour = "Labour is not included: it needs the payroll view right, which you do not hold here. " +
	"So there is no profit either, nor common costs."

// aboutMonthReport is what get_month_report answers.
const aboutMonthReport = "The profit of a month, the same lines for the organisation and for each point, and costs by " +
	"category. Full price less discounts and refunds is revenue, what guests paid; internal income is the goods a " +
	"point sent to other points at internal prices, and is never revenue; then the expenses: ingredients, goods from " +
	"own points, consumables, labour with taxes, costs, the card fee — a percentage of what guests paid by card — and " +
	"the write-off of equipment, all positive; the profit before common costs, the common costs, the tax and the net " +
	"profit. A tax on the revenue is each point's own; one on the profit is the organisation's, divided between the " +
	"points by opening hours; tax says which it is, and is absent in a month without one. The organisation is " +
	"counted by itself, with goods from own points at what they really cost, all pay in its labour and only its other costs in common costs; the points " +
	"carry their share of what is common by opening hours, and need not add up to the organisation. A reader of " +
	"points only gets those points, down to the profit before common costs. Without the payroll right it comes " +
	"without labour and without profit, and says so."

// aboutVAT is what the report says of VAT, with the vat feature.
const aboutVAT = " In a month when the organisation pays VAT with_vat is true, every sum is with it, and vat is an " +
	"expense of its own between the common costs and the tax: vat_of_sales less vat_from_suppliers, below zero when it adds to the " +
	"profit; a tax on the revenue is then taken of the revenue without VAT, and one on the profit after vat."

// MonthIn is what a tool of one month takes.
type MonthIn struct {
	Organisation string `json:"organisation,omitempty" jsonschema:"The organisation, by id or name; needed when more than one is open to this connection"`
	Month        string `json:"month" jsonschema:"The month, YYYY-MM"`
}

// PayrollIn is what get_payroll takes.
type PayrollIn struct {
	Organisation string `json:"organisation,omitempty" jsonschema:"The organisation, by id or name; needed when more than one is open to this connection"`
	Month        string `json:"month" jsonschema:"The month, YYYY-MM"`
	Page         int    `json:"page,omitempty" jsonschema:"The page of employees when there are more than 100, from 1"`
}

// EmployeePayrollIn is what get_employee_payroll takes.
type EmployeePayrollIn struct {
	Organisation string `json:"organisation,omitempty" jsonschema:"The organisation, by id or name; needed when more than one is open to this connection"`
	Employee     string `json:"employee" jsonschema:"The employee's id, from list_employees or get_payroll"`
	Month        string `json:"month" jsonschema:"The month, YYYY-MM"`
}

// CostsIn is what list_costs takes.
type CostsIn struct {
	Organisation string `json:"organisation,omitempty" jsonschema:"The organisation, by id or name; needed when more than one is open to this connection"`
	Month        string `json:"month" jsonschema:"The month, YYYY-MM"`
	Point        string `json:"point,omitempty" jsonschema:"Only one point's costs, by id from list_points, or shared for the shared costs"`
	Category     string `json:"category,omitempty" jsonschema:"Only one category's costs, by the category id a cost of list_costs carries"`
	Page         int    `json:"page,omitempty" jsonschema:"The page of a list longer than 100 rows, from 1"`
}

// EquipmentIn is what list_equipment takes.
type EquipmentIn struct {
	Organisation string `json:"organisation,omitempty" jsonschema:"The organisation, by id or name; needed when more than one is open to this connection"`
	OutOfUse     bool   `json:"out_of_use,omitempty" jsonschema:"Equipment out of use instead of that in use"`
	Page         int    `json:"page,omitempty" jsonschema:"The page of a list longer than 100 rows, from 1"`
}

// EquipmentCardIn is what get_equipment takes.
type EquipmentCardIn struct {
	Organisation string `json:"organisation,omitempty" jsonschema:"The organisation, by id or name; needed when more than one is open to this connection"`
	Equipment    string `json:"equipment" jsonschema:"The item's id, from list_equipment"`
}

// listing is one page of a listing, with what is answered around it.
func listing(ctx context.Context, org string, l Listing, page int, err error) (*mcp.CallToolResult, Answer, error) {
	res, a, err := paged(ctx, org, l.Rows, page, err)
	if res != nil || err != nil || l.Around == nil {
		return res, a, err
	}
	rows, _ := a.Result.([]any)
	a.Result = l.Around(rows)
	return nil, a, nil
}

// priced gives a money tool's answer its currency.
func priced(currency string) func(*mcp.CallToolResult, Answer, error) (*mcp.CallToolResult, Answer, error) {
	return func(res *mcp.CallToolResult, a Answer, err error) (*mcp.CallToolResult, Answer, error) {
		if res == nil && err == nil {
			a.Currency = currency
		}
		return res, a, err
	}
}

func idOf(s, what, from string) (pgtype.UUID, error) {
	id, ok := parseUUID(strings.TrimSpace(s))
	if !ok {
		return pgtype.UUID{}, Invalid(fmt.Sprintf("The %s must be an id from %s.", what, from))
	}
	return id, nil
}

// addMoneyTools adds the tools of money that the reader offers.
func addMoneyTools(s *mcp.Server, cfg Config, id Identity) {
	m := cfg.Reader.Money
	out := priced(m.Currency)
	if m.Payroll != nil {
		tool(s, cfg, id, "get_payroll", "Payroll",
			"A month's payroll by point and by employee, as the Payroll screen shows; employees in pages of 100.",
			func(in PayrollIn) string { return in.Organisation },
			func(ctx context.Context, sub *access.Subject, org string, in PayrollIn) (*mcp.CallToolResult, Answer, error) {
				l, err := m.Payroll(ctx, sub, strings.TrimSpace(in.Month))
				return out(listing(ctx, org, l, in.Page, err))
			})
	}
	if m.EmployeePayroll != nil {
		tool(s, cfg, id, "get_employee_payroll", "Employee's payroll",
			"An employee's calculation for a month: salaries, shifts and absences, and where each is charged.",
			func(in EmployeePayrollIn) string { return in.Organisation },
			func(ctx context.Context, sub *access.Subject, org string, in EmployeePayrollIn) (*mcp.CallToolResult, Answer, error) {
				emp, err := employeeOf(in.Employee)
				if err != nil {
					return answerOf(ctx, org, nil, err)
				}
				r, err := m.EmployeePayroll(ctx, sub, emp, strings.TrimSpace(in.Month))
				return out(answerOf(ctx, org, r, err))
			})
	}
	if m.MyPayroll != nil {
		tool(s, cfg, id, "get_my_payroll", "My pay",
			"The user's own calculation for a month. Needs no other right.",
			func(in MonthIn) string { return in.Organisation },
			func(ctx context.Context, sub *access.Subject, org string, in MonthIn) (*mcp.CallToolResult, Answer, error) {
				r, err := m.MyPayroll(ctx, sub, strings.TrimSpace(in.Month))
				return out(answerOf(ctx, org, r, err))
			})
	}
	if m.Costs != nil {
		tool(s, cfg, id, "list_costs", "Costs",
			"The costs that reach a month, each with its point or shared, its category and its part in the month, "+
				"and the month's total, as the Costs screen shows.",
			func(in CostsIn) string { return in.Organisation },
			func(ctx context.Context, sub *access.Subject, org string, in CostsIn) (*mcp.CallToolResult, Answer, error) {
				l, err := m.Costs(ctx, sub, strings.TrimSpace(in.Month), strings.TrimSpace(in.Point),
					strings.TrimSpace(in.Category))
				return out(listing(ctx, org, l, in.Page, err))
			})
	}
	if m.Equipment != nil {
		tool(s, cfg, id, "list_equipment", "Equipment",
			"The equipment: where each item stands, its price, monthly write-off and what is left, as the "+
				"Equipment screen shows.",
			func(in EquipmentIn) string { return in.Organisation },
			func(ctx context.Context, sub *access.Subject, org string, in EquipmentIn) (*mcp.CallToolResult, Answer, error) {
				l, err := m.Equipment(ctx, sub, in.OutOfUse)
				return out(listing(ctx, org, l, in.Page, err))
			})
	}
	if m.EquipmentCard != nil {
		tool(s, cfg, id, "get_equipment", "Equipment item",
			"One item's card: its write-off so far, the costs that name it and the places it has stood.",
			func(in EquipmentCardIn) string { return in.Organisation },
			func(ctx context.Context, sub *access.Subject, org string, in EquipmentCardIn) (*mcp.CallToolResult, Answer, error) {
				item, err := idOf(in.Equipment, "equipment", "list_equipment")
				if err != nil {
					return answerOf(ctx, org, nil, err)
				}
				r, err := m.EquipmentCard(ctx, sub, item)
				return out(answerOf(ctx, org, r, err))
			})
	}
	if m.MonthReport != nil {
		about := aboutMonthReport
		if m.VAT {
			about += aboutVAT
		}
		tool(s, cfg, id, "get_month_report", "Month report",
			about,
			func(in MonthIn) string { return in.Organisation },
			func(ctx context.Context, sub *access.Subject, org string, in MonthIn) (*mcp.CallToolResult, Answer, error) {
				r, withLabour, err := m.MonthReport(ctx, sub, strings.TrimSpace(in.Month))
				res, a, err := out(answerOf(ctx, org, r, err))
				if res == nil && err == nil && !withLabour {
					a.Note = withoutLabour
				}
				return res, a, err
			})
	}
}
