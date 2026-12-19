package absences

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/shifts"
)

// Preview is what an absence would meet before it is saved: the scheduled assignments of the
// employee in its way, which Create would refuse it over, and a paid vacation's suggestion,
// calculated as Create would; Calculated is nil for the other kinds and without org.payroll.view.
type Preview struct {
	InTheWay   []db.AssignmentsInTheWayRow
	Calculated *decimal.Decimal
}

// GetPreview reads what an absence of the draft's kind and dates would meet, writing nothing. It
// needs org.absences.edit, the right that adds one; the suggestion is given only with
// org.payroll.view. An employee of another organisation is not found.
// See docs/web/calendar.md#adding-an-absence.
func GetPreview(ctx context.Context, conn db.DBTX, s *access.Subject, employeeID pgtype.UUID,
	d Draft) (Preview, error) {
	if _, err := s.Can(access.OrgAbsencesEdit, access.OrgResource{ID: s.OrgID}); err != nil {
		return Preview{}, err
	}
	if err := d.check(); err != nil {
		return Preview{}, err
	}
	q := db.New(conn)
	if err := employee(ctx, q, s, employeeID); err != nil {
		return Preview{}, err
	}
	rows, err := inTheWay(ctx, q, s, employeeID, d)
	if err != nil {
		return Preview{}, err
	}
	out := Preview{InTheWay: rows}
	// Without payroll.view no amount is shown. See docs/operations/staff/absence.md#three-kinds.
	if _, denied := s.Can(access.OrgPayrollView, access.OrgResource{ID: s.OrgID}); d.Kind != PaidVacation ||
		denied != nil {
		return out, nil
	}
	if out.Calculated, err = suggest(ctx, conn, s, employeeID, d, ""); err != nil {
		return Preview{}, err
	}
	return out, nil
}

// Outcome is what saving the absence with clearing would do to an assignment in its way, and
// whether the subject may clear it. See docs/web/calendar.md#adding-an-absence.
type Outcome struct {
	// Clears is missed for an assignment already started and deleted for one not yet started, which
	// the API calls removed.
	Clears shifts.Cleared
	// MayClear says whether the subject holds point.shifts.edit at the assignment's point.
	MayClear bool
}

// Outcomes says, for each assignment in an absence's way, what clearing would do to it at now and
// whether the subject may clear it. See docs/operations/staff/absence.md#an-absence-blocks-shifts.
func Outcomes(s *access.Subject, rows []db.AssignmentsInTheWayRow, now time.Time) []Outcome {
	out := make([]Outcome, 0, len(rows))
	for _, r := range rows {
		_, denied := s.Can(access.PointShiftsEdit, access.PointResource{ID: r.PointID, OrgID: s.OrgID})
		out = append(out, Outcome{Clears: shifts.ClearFor(r.PlannedFrom.Time, now), MayClear: denied == nil})
	}
	return out
}
