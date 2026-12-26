package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// Reader answers what the screens show, for the subject of one organisation: the same code as the
// API's endpoints, so rights and figures are always those of the web. A nil function is a tool not
// offered, because its feature is off. See docs/operations/access/claude.md#what-claude-can-ask.
type Reader struct {
	Points     func(ctx context.Context, s *access.Subject) ([]any, error)
	Employees  func(ctx context.Context, s *access.Subject, former bool) ([]any, error)
	Employee   func(ctx context.Context, s *access.Subject, employeeID pgtype.UUID) (any, error)
	Roles      func(ctx context.Context, s *access.Subject) ([]any, error)
	Week       func(ctx context.Context, s *access.Subject, pointID pgtype.UUID, monday time.Time, timezone string) (any, error)
	Calendar   func(ctx context.Context, s *access.Subject, employeeID pgtype.UUID, month string) (any, error)
	MyCalendar func(ctx context.Context, s *access.Subject, month string) (any, error)
	Balance    func(ctx context.Context, s *access.Subject, employeeID pgtype.UUID, on time.Time) (any, error)

	// The reading tools of money; see money.go.
	Money
}

// Invalid is a question asked wrongly, with the sentence that says how to ask it.
type Invalid string

func (e Invalid) Error() string { return string(e) }

// pageSize is the longest list one answer holds: a longer one comes in pages.
const pageSize = 100

// Answer is what a reading tool answers: the organisation it read, what its screen shows and, for a
// list, which page of how many.
type Answer struct {
	Organisation string `json:"organisation"`
	Result       any    `json:"result"`
	Page         int    `json:"page,omitempty"`
	Pages        int    `json:"pages,omitempty"`
	// Currency is the ISO 4217 code of every amount of a money tool's answer.
	Currency string `json:"currency,omitempty"`
	// Note says what the answer leaves out and why, such as the month report without labour.
	Note string `json:"note,omitempty"`
}

// Every reading tool takes the organisation, needed when more than one is open.

// ListIn is what a list takes: the organisation and the page.
type ListIn struct {
	Organisation string `json:"organisation,omitempty" jsonschema:"The organisation, by id or name; needed when more than one is open to this connection"`
	Page         int    `json:"page,omitempty" jsonschema:"The page of a list longer than 100 rows, from 1"`
}

// EmployeesIn is what list_employees takes.
type EmployeesIn struct {
	Organisation string `json:"organisation,omitempty" jsonschema:"The organisation, by id or name; needed when more than one is open to this connection"`
	Page         int    `json:"page,omitempty" jsonschema:"The page of a list longer than 100 rows, from 1"`
	Former       bool   `json:"former,omitempty" jsonschema:"Former employees instead of current ones"`
}

// EmployeeIn is what get_employee takes.
type EmployeeIn struct {
	Organisation string `json:"organisation,omitempty" jsonschema:"The organisation, by id or name; needed when more than one is open to this connection"`
	Employee     string `json:"employee" jsonschema:"The employee's id, from list_employees"`
}

// ScheduleIn is what get_schedule takes.
type ScheduleIn struct {
	Organisation string `json:"organisation,omitempty" jsonschema:"The organisation, by id or name; needed when more than one is open to this connection"`
	Week         string `json:"week" jsonschema:"Any day of the week, YYYY-MM-DD; the week runs Monday to Sunday"`
	Point        string `json:"point,omitempty" jsonschema:"A point's id, from list_points; all points when absent"`
	Timezone     string `json:"timezone,omitempty" jsonschema:"For all points, the IANA timezone on whose clock events are chosen; UTC when absent"`
}

// CalendarIn is what get_calendar takes.
type CalendarIn struct {
	Organisation string `json:"organisation,omitempty" jsonschema:"The organisation, by id or name; needed when more than one is open to this connection"`
	Employee     string `json:"employee" jsonschema:"The employee's id, from list_employees"`
	Month        string `json:"month" jsonschema:"The month, YYYY-MM"`
}

// MyCalendarIn is what get_my_calendar takes.
type MyCalendarIn struct {
	Organisation string `json:"organisation,omitempty" jsonschema:"The organisation, by id or name; needed when more than one is open to this connection"`
	Month        string `json:"month" jsonschema:"The month, YYYY-MM"`
}

// BalanceIn is what get_vacation_balance takes.
type BalanceIn struct {
	Organisation string `json:"organisation,omitempty" jsonschema:"The organisation, by id or name; needed when more than one is open to this connection"`
	Employee     string `json:"employee" jsonschema:"The employee's id, from list_employees"`
	On           string `json:"on,omitempty" jsonschema:"The day of the balance, YYYY-MM-DD; today when absent"`
}

// subjectOf finds the organisation asked for among those open to the connection and loads the
// user's rights there, now, those of their roles in it alone. One that is not open is not there, not even by name.
func subjectOf(ctx context.Context, cfg Config, id Identity, asked string) (*access.Subject, string, error) {
	now := cfg.Now()
	open, err := Open(ctx, cfg.Pool, id, now)
	if err != nil {
		return nil, "", err
	}
	if len(open) == 0 {
		return nil, "", Invalid("No organisation is open to Claude: you do not hold the Claude right in any " +
			"organisation this connection reads.")
	}
	var chosen *Organisation
	asked = strings.TrimSpace(asked)
	switch {
	case asked == "" && len(open) == 1:
		chosen = &open[0]
	case asked == "":
		names := make([]string, 0, len(open))
		for _, o := range open {
			names = append(names, o.Name)
		}
		return nil, "", Invalid("Several organisations are open to Claude: " + strings.Join(names, ", ") +
			". Say which one.")
	default:
		for i, o := range open {
			if o.ID != asked && !strings.EqualFold(o.Name, asked) {
				continue
			}
			if chosen != nil {
				return nil, "", Invalid("Several open organisations are called " + o.Name + ". Name one by its id, " +
					"from list_organisations.")
			}
			chosen = &open[i]
		}
	}
	if chosen == nil {
		return nil, "", Invalid("No organisation by that name or id is open to Claude. list_organisations " +
			"names those that are.")
	}
	orgID, _ := parseUUID(chosen.ID)
	s, err := access.Load(ctx, cfg.Pool, id.UserID, orgID, now)
	if err != nil {
		return nil, "", err
	}
	// Only the user's roles in the organisation count: a platform role's rights never reach Claude.
	// See docs/operations/access/claude.md#who-may-connect.
	return s.OrgOnly(), chosen.Name, nil
}

// answerOf turns a reading's outcome into the tool's answer: a refusal is a sentence.
func answerOf(ctx context.Context, org string, result any, err error) (*mcp.CallToolResult, Answer, error) {
	var invalid Invalid
	switch {
	case err == nil:
		return nil, Answer{Organisation: org, Result: result}, nil
	case errors.As(err, &invalid):
		return Refuse(string(invalid)), Answer{}, nil
	case errors.Is(err, access.ErrNotFound) && org == "":
		return Refuse("Not found, or you do not have the right to see it."), Answer{}, nil
	case errors.Is(err, access.ErrNotFound):
		return Refuse("Not found in " + org + ", or you do not have the right to see it there."), Answer{}, nil
	}
	return failed(ctx, err), Answer{}, nil
}

// paged is one page of a list.
func paged(ctx context.Context, org string, list []any, page int, err error) (*mcp.CallToolResult, Answer, error) {
	if err != nil {
		return answerOf(ctx, org, nil, err)
	}
	pages := (len(list) + pageSize - 1) / pageSize
	if pages == 0 {
		pages = 1
	}
	if page == 0 {
		page = 1
	}
	if page < 1 || page > pages {
		return Refuse(fmt.Sprintf("There is no page %d: pages run from 1 to %d.", page, pages)), Answer{}, nil
	}
	from := (page - 1) * pageSize
	to := min(from+pageSize, len(list))
	return nil, Answer{Organisation: org, Result: list[from:to], Page: page, Pages: pages}, nil
}

func dayOf(s, what string) (time.Time, error) {
	d, err := time.Parse(time.DateOnly, strings.TrimSpace(s))
	if err != nil {
		return time.Time{}, Invalid("The " + what + " must be a date, YYYY-MM-DD.")
	}
	return d, nil
}

func employeeOf(s string) (pgtype.UUID, error) {
	id, ok := parseUUID(strings.TrimSpace(s))
	if !ok {
		return pgtype.UUID{}, Invalid("The employee must be an id from list_employees.")
	}
	return id, nil
}

// tool registers a reading tool, read-only, that loads the organisation's subject first.
func tool[T any](s *mcp.Server, cfg Config, id Identity, name, title, description string, org func(T) string,
	read func(ctx context.Context, subject *access.Subject, orgName string, in T) (*mcp.CallToolResult, Answer, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: description, Annotations: readOnly(title)},
		func(ctx context.Context, _ *mcp.CallToolRequest, in T) (*mcp.CallToolResult, Answer, error) {
			subject, orgName, err := subjectOf(ctx, cfg, id, org(in))
			if err != nil {
				return answerOf(ctx, "", nil, err)
			}
			return read(ctx, subject, orgName, in)
		})
}

// addReadingTools adds the tools of the organisation and its people that the reader offers.
func addReadingTools(s *mcp.Server, cfg Config, id Identity) {
	r := cfg.Reader
	if r.Points != nil {
		tool(s, cfg, id, "list_points", "Points",
			"The organisation's points: address, hours, timezone and working period, as the Points screen shows.",
			func(in ListIn) string { return in.Organisation },
			func(ctx context.Context, sub *access.Subject, org string, in ListIn) (*mcp.CallToolResult, Answer, error) {
				list, err := r.Points(ctx, sub)
				return paged(ctx, org, list, in.Page, err)
			})
	}
	if r.Employees != nil {
		tool(s, cfg, id, "list_employees", "Employees",
			"Employees and their roles, as the Employees screen shows; pay only with the payroll right.",
			func(in EmployeesIn) string { return in.Organisation },
			func(ctx context.Context, sub *access.Subject, org string, in EmployeesIn) (*mcp.CallToolResult, Answer, error) {
				list, err := r.Employees(ctx, sub, in.Former)
				return paged(ctx, org, list, in.Page, err)
			})
	}
	if r.Employee != nil {
		tool(s, cfg, id, "get_employee", "Employee",
			"One employee's card: their roles, from when and where; pay only with the payroll right. "+
				"Whether an account is linked or an invitation is pending, without their email or the invitation.",
			func(in EmployeeIn) string { return in.Organisation },
			func(ctx context.Context, sub *access.Subject, org string, in EmployeeIn) (*mcp.CallToolResult, Answer, error) {
				emp, err := employeeOf(in.Employee)
				if err != nil {
					return answerOf(ctx, org, nil, err)
				}
				out, err := r.Employee(ctx, sub, emp)
				return answerOf(ctx, org, out, err)
			})
	}
	if r.Roles != nil {
		tool(s, cfg, id, "list_roles", "Roles",
			"The organisation's roles, their rights and default pay, as the Roles screen shows.",
			func(in ListIn) string { return in.Organisation },
			func(ctx context.Context, sub *access.Subject, org string, in ListIn) (*mcp.CallToolResult, Answer, error) {
				list, err := r.Roles(ctx, sub)
				return paged(ctx, org, list, in.Page, err)
			})
	}
	if r.Week != nil {
		tool(s, cfg, id, "get_schedule", "Schedule",
			"A week of the schedule, Monday to Sunday: of all points, or of one. Times carry their point's timezone.",
			func(in ScheduleIn) string { return in.Organisation },
			func(ctx context.Context, sub *access.Subject, org string, in ScheduleIn) (*mcp.CallToolResult, Answer, error) {
				day, err := dayOf(in.Week, "week")
				if err != nil {
					return answerOf(ctx, org, nil, err)
				}
				monday := day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
				var point pgtype.UUID
				if strings.TrimSpace(in.Point) != "" {
					var ok bool
					if point, ok = parseUUID(strings.TrimSpace(in.Point)); !ok {
						return answerOf(ctx, org, nil, Invalid("The point must be an id from list_points."))
					}
				}
				tz := in.Timezone
				if strings.TrimSpace(tz) == "" {
					tz = "UTC"
				}
				out, err := r.Week(ctx, sub, point, monday, tz)
				return answerOf(ctx, org, out, err)
			})
	}
	if r.Calendar != nil {
		tool(s, cfg, id, "get_calendar", "Calendar",
			"An employee's month: shifts, absences and events, as their calendar shows.",
			func(in CalendarIn) string { return in.Organisation },
			func(ctx context.Context, sub *access.Subject, org string, in CalendarIn) (*mcp.CallToolResult, Answer, error) {
				emp, err := employeeOf(in.Employee)
				if err != nil {
					return answerOf(ctx, org, nil, err)
				}
				out, err := r.Calendar(ctx, sub, emp, strings.TrimSpace(in.Month))
				return answerOf(ctx, org, out, err)
			})
	}
	if r.MyCalendar != nil {
		tool(s, cfg, id, "get_my_calendar", "My calendar",
			"The user's own month: shifts, absences and events. Needs no other right.",
			func(in MyCalendarIn) string { return in.Organisation },
			func(ctx context.Context, sub *access.Subject, org string, in MyCalendarIn) (*mcp.CallToolResult, Answer, error) {
				out, err := r.MyCalendar(ctx, sub, strings.TrimSpace(in.Month))
				return answerOf(ctx, org, out, err)
			})
	}
	if r.Balance != nil {
		tool(s, cfg, id, "get_vacation_balance", "Vacation balance",
			"An employee's vacation balance on a day: accrued, used and left.",
			func(in BalanceIn) string { return in.Organisation },
			func(ctx context.Context, sub *access.Subject, org string, in BalanceIn) (*mcp.CallToolResult, Answer, error) {
				emp, err := employeeOf(in.Employee)
				if err != nil {
					return answerOf(ctx, org, nil, err)
				}
				on := cfg.Now()
				if strings.TrimSpace(in.On) != "" {
					if on, err = dayOf(in.On, "day"); err != nil {
						return answerOf(ctx, org, nil, err)
					}
				}
				out, err := r.Balance(ctx, sub, emp, on)
				return answerOf(ctx, org, out, err)
			})
	}
}
