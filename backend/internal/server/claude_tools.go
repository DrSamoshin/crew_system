package server

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/absences"
	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/calendar"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/mcpserver"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
	"github.com/DrSamoshin/crew_system/backend/internal/points"
	"github.com/DrSamoshin/crew_system/backend/internal/staff"
)

func anys[T any](list []T, err error) ([]any, error) {
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(list))
	for _, x := range list {
		out = append(out, x)
	}
	return out, nil
}

// monthOf parses a month for a tool: YYYY-MM, or a sentence that says so.
func monthOf(month string) (int, time.Month, error) {
	year, m, err := payroll.ParseMonth(month)
	if err != nil {
		return 0, 0, mcpserver.Invalid("The month must be YYYY-MM.")
	}
	return year, m, nil
}

// claudeReader is what Claude's reading tools answer: the code of the endpoints their screens read,
// each offered only while its feature is on, as the endpoint is.
// See docs/operations/access/claude.md#what-claude-can-ask.
func (s *Server) claudeReader() mcpserver.Reader {
	var r mcpserver.Reader
	if s.points {
		r.Points = func(ctx context.Context, sub *access.Subject) ([]any, error) {
			return anys(s.readPoints(ctx, sub))
		}
	}
	if s.staff {
		r.Employees = func(ctx context.Context, sub *access.Subject, former bool) ([]any, error) {
			return anys(s.readEmployees(ctx, sub, staff.Filter{Former: former}))
		}
		r.Employee = func(ctx context.Context, sub *access.Subject, employeeID pgtype.UUID) (any, error) {
			card, err := s.readEmployeeCard(ctx, sub, employeeID)
			if err != nil {
				return nil, err
			}
			// An invitation's link is a key to the account: it does not leave for a service outside.
			if card.Invitation != nil {
				card.Invitation.Code, card.Invitation.Link = "", ""
			}
			return card, nil
		}
	}
	if s.roles {
		r.Roles = func(ctx context.Context, sub *access.Subject) ([]any, error) {
			return anys(s.readRoles(ctx, sub))
		}
	}
	if s.shifts {
		r.Week = func(ctx context.Context, sub *access.Subject, pointID pgtype.UUID, monday time.Time,
			timezone string) (any, error) {
			if pointID.Valid {
				return s.readPointWeek(ctx, sub, pointID, monday)
			}
			if !s.scheduleAllPoints {
				return nil, mcpserver.Invalid("Name a point: the week of all points is not available yet.")
			}
			week, err := s.readOrgWeek(ctx, sub, monday, timezone)
			if errors.Is(err, points.ErrTimezone) {
				return nil, mcpserver.Invalid("The timezone must be an IANA name, such as Europe/Vilnius.")
			}
			return week, err
		}
	}
	if s.calendar {
		r.Calendar = func(ctx context.Context, sub *access.Subject, employeeID pgtype.UUID, month string) (any, error) {
			year, m, err := monthOf(month)
			if err != nil {
				return nil, err
			}
			c, err := calendar.Get(ctx, s.orgs.Pool, sub, employeeID, year, m)
			if err != nil {
				return nil, err
			}
			return calendarOut(c), nil
		}
		r.MyCalendar = func(ctx context.Context, sub *access.Subject, month string) (any, error) {
			year, m, err := monthOf(month)
			if err != nil {
				return nil, err
			}
			c, err := calendar.Mine(ctx, s.orgs.Pool, sub, year, m)
			if err != nil {
				return nil, err
			}
			return calendarOut(c), nil
		}
	}
	if s.absences {
		r.Balance = func(ctx context.Context, sub *access.Subject, employeeID pgtype.UUID, on time.Time) (any, error) {
			b, err := absences.GetBalance(ctx, s.orgs.Pool, sub, employeeID, on, 0)
			if err != nil {
				return nil, err
			}
			return api.VacationBalance{On: openapi_types.Date{Time: b.On}, Accrued: b.Accrued, Used: int(b.Used),
				Balance: b.Balance}, nil
		}
	}
	return r
}
