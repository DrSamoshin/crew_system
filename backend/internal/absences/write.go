package absences

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/inway"
	"github.com/DrSamoshin/crew_system/backend/internal/payroll"
	"github.com/DrSamoshin/crew_system/backend/internal/roles"
	"github.com/DrSamoshin/crew_system/backend/internal/shifts"
)

// The actions of the audit log.
const (
	ActionCreate = "createAbsence"
	ActionChange = "changeAbsence"
	ActionDelete = "deleteAbsence"
)

// The kinds of absence. See docs/operations/staff/absence.md#three-kinds.
const (
	PaidVacation   = "paid_vacation"
	UnpaidVacation = "unpaid_vacation"
	SickLeave      = "sick_leave"
)

// Errors of recording an absence. The server answers the first group 400, the second 409.
var (
	// ErrKind is returned for a kind that is not one of the three.
	ErrKind = errors.New("absences: the kind is paid_vacation, unpaid_vacation or sick_leave")
	// ErrDates is returned when a day is missing or the last day is before the first.
	ErrDates = errors.New("absences: the first and the last day are given, the last not before the first")

	// ErrNoRole is returned when the employee holds no valid role in the organisation on some day.
	ErrNoRole = errors.New("absences: the employee holds a valid role in the organisation on every day of an absence")
	// ErrOverlap is returned when the absence meets another absence of the employee.
	ErrOverlap = errors.New("absences: absences of one employee do not overlap")
	// ErrScheduled is returned when scheduled assignments of the employee lie on the absence's
	// days; they are named.
	ErrScheduled = errors.New("absences: scheduled assignments of the employee lie on these days; remove them, or mark them missed once their day has come")
)

// Draft is what an absence is written with: a kind and its days, the first and the last inclusive.
// Clear asks to clear the scheduled assignments in its way in the same action; the server sets it
// only while the absence_clears_shifts feature is on.
type Draft struct {
	Kind     string
	StartsOn time.Time
	EndsOn   time.Time
	Clear    bool
	// EveryPay is the shifts_every_pay feature, given only while its flag is on: the earnings a
	// paid vacation's suggestion averages are those of payroll with it.
	EveryPay bool
}

// Absence is an absence as written. Amount is nil for a sick leave waiting for one; Calculated is
// a paid vacation's suggestion, nil for the other kinds.
type Absence struct {
	ID         pgtype.UUID
	EmployeeID pgtype.UUID
	Draft
	Amount     *decimal.Decimal
	Calculated *decimal.Decimal
}

func (d *Draft) check() error {
	if d.Kind != PaidVacation && d.Kind != UnpaidVacation && d.Kind != SickLeave {
		return ErrKind
	}
	if d.StartsOn.IsZero() || d.EndsOn.IsZero() {
		return ErrDates
	}
	d.StartsOn, d.EndsOn = day(d.StartsOn), day(d.EndsOn)
	if d.EndsOn.Before(d.StartsOn) {
		return ErrDates
	}
	return nil
}

func numeric(d *decimal.Decimal) pgtype.Numeric {
	var n pgtype.Numeric
	if d != nil {
		_ = n.Scan(d.StringFixed(2))
	}
	return n
}

func amountOf(s string) (*decimal.Decimal, error) {
	if s == "" {
		return nil, nil
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return nil, fmt.Errorf("absences: %q is not an amount: %w", s, err)
	}
	return &d, nil
}

func text(d *decimal.Decimal) any {
	if d == nil {
		return nil
	}
	return d.StringFixed(2)
}

func fields(a Absence) audit.Fields {
	return audit.Fields{"employee_id": a.EmployeeID, "kind": a.Kind, "starts_on": a.StartsOn.Format(time.DateOnly),
		"ends_on": a.EndsOn.Format(time.DateOnly), "calculated_amount": text(a.Calculated), "amount": text(a.Amount)}
}

func overlap(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23P01"
}

// covered says whether the employee holds a valid role in the organisation on every day of the
// draft. See docs/operations/staff/absences.md#rules.
func covered(ctx context.Context, q *db.Queries, employeeID pgtype.UUID, d Draft) (bool, error) {
	periods, err := periodsOf(ctx, q, employeeID)
	if err != nil {
		return false, err
	}
	return coveredBy(periods, d.StartsOn, d.EndsOn), nil
}

// periodsOf reads the periods of every role the employee was given, ordered by their start.
func periodsOf(ctx context.Context, q *db.Queries, employeeID pgtype.UUID) ([]period, error) {
	rows, err := q.EmployeeRolePeriods(ctx, employeeID)
	if err != nil {
		return nil, fmt.Errorf("absences: read the roles: %w", err)
	}
	periods := make([]period, 0, len(rows))
	for _, r := range rows {
		p := period{from: r.StartsOn.Time}
		if r.EndsOn.Valid {
			p.to = r.EndsOn.Time
		}
		periods = append(periods, p)
	}
	return periods, nil
}

// coveredBy says whether the periods, ordered by their start, cover every day from first to last.
func coveredBy(periods []period, first, last time.Time) bool {
	next := day(first)
	for _, p := range periods {
		if day(p.from).After(next) {
			continue
		}
		if p.to.IsZero() {
			return true
		}
		if end := day(p.to).AddDate(0, 0, 1); end.After(next) {
			next = end
		}
		if next.After(day(last)) {
			return true
		}
	}
	return false
}

// scheduled refuses an absence over scheduled assignments of the employee, naming them; missed ones
// do not block it. Asked to clear them, with point.shifts.edit at the point of every one, it clears
// them instead, in the absence's transaction and audit record: one whose planned start has passed
// becomes missed, one not yet started is deleted. Without the right at any of their points the
// absence is refused as before. See docs/operations/staff/absence.md#an-absence-blocks-shifts.
func scheduled(ctx context.Context, tx pgx.Tx, change *audit.Change, s *access.Subject, employeeID pgtype.UUID,
	d Draft, now time.Time) error {
	rows, err := inTheWay(ctx, db.New(tx), s, employeeID, d)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	if !d.Clear || !mayClear(s, rows) {
		return inway.Refuse(ErrScheduled, rows)
	}
	for _, r := range rows {
		if _, err := shifts.Clear(ctx, tx, change, r.PointID, r.ID, now); err != nil {
			return err
		}
	}
	return nil
}

// mayClear says whether the subject holds point.shifts.edit at the point of every assignment.
func mayClear(s *access.Subject, rows []db.AssignmentsInTheWayRow) bool {
	for _, r := range rows {
		if _, err := s.Can(access.PointShiftsEdit, access.PointResource{ID: r.PointID, OrgID: s.OrgID}); err != nil {
			return false
		}
	}
	return true
}

// inTheWay reads the scheduled assignments of the employee on the draft's days, which an absence is
// refused over.
func inTheWay(ctx context.Context, q *db.Queries, s *access.Subject, employeeID pgtype.UUID,
	d Draft) ([]db.AssignmentsInTheWayRow, error) {
	rows, err := q.AssignmentsInTheWay(ctx, db.AssignmentsInTheWayParams{OrgID: s.OrgID, EmployeeID: employeeID,
		Status: pgtype.Text{String: "scheduled", Valid: true}, First: pgtype.Date{Time: d.StartsOn, Valid: true},
		Last: pgtype.Date{Time: d.EndsOn, Valid: true}})
	if err != nil {
		return nil, fmt.Errorf("absences: read the assignments on its days: %w", err)
	}
	return rows, nil
}

// Uncovered returns the employee's absences ending after the day that some day of no longer lies
// within a valid role, as the roles now stand: ending a role or dismissing is refused while there
// are any. See docs/operations/access/memberships.md#employee_roles.
func Uncovered(ctx context.Context, q *db.Queries, employeeID pgtype.UUID, after time.Time) ([]db.AbsencesEndingAfterRow,
	error) {
	rows, err := q.AbsencesEndingAfter(ctx, db.AbsencesEndingAfterParams{EmployeeID: employeeID,
		Day: pgtype.Date{Time: after, Valid: true}})
	if err != nil {
		return nil, fmt.Errorf("absences: read the absences after the day: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	periods, err := periodsOf(ctx, q, employeeID)
	if err != nil {
		return nil, err
	}
	var out []db.AbsencesEndingAfterRow
	for _, r := range rows {
		if !coveredBy(periods, r.StartsOn.Time, r.EndsOn.Time) {
			out = append(out, r)
		}
	}
	return out, nil
}

// employee finds the employee in the organisation of the subject.
func employee(ctx context.Context, q *db.Queries, s *access.Subject, employeeID pgtype.UUID) error {
	found, err := q.EmployeeInOrg(ctx, db.EmployeeInOrgParams{OrgID: s.OrgID, ID: employeeID})
	if err != nil {
		return fmt.Errorf("absences: find the employee: %w", err)
	}
	if !found {
		return access.ErrNotFound
	}
	return nil
}

// suggest is a paid vacation's suggestion; except is the vacation's own id when it changes.
func suggest(ctx context.Context, conn db.DBTX, s *access.Subject, employeeID pgtype.UUID, d Draft,
	except string) (*decimal.Decimal, error) {
	sg, err := payroll.SuggestVacation(ctx, conn, s.OrgID, employeeID, d.StartsOn, d.EndsOn, except, d.EveryPay)
	if err != nil {
		return nil, err
	}
	return &sg.Amount, nil
}

// Create records an absence of the employee. It needs org.absences.edit. A paid vacation is saved
// with the system's suggestion as both its calculated amount and its amount, an unpaid one with
// zero, a sick leave with no amount yet. Refused unless the employee holds a valid role in the
// organisation on every day, when it overlaps another of their absences, and over their scheduled
// assignments, which are named, unless asked to clear them (scheduled); missed ones do not block it.
// It is recorded.
// See docs/operations/staff/absence.md#three-kinds.
func Create(ctx context.Context, conn audit.Beginner, s *access.Subject, employeeID pgtype.UUID, d Draft,
	now time.Time) (Absence, error) {
	g, err := s.Can(access.OrgAbsencesEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Absence{}, err
	}
	if err := d.check(); err != nil {
		return Absence{}, err
	}
	op := audit.Operation{Action: ActionCreate, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"employee_id": employeeID, "kind": d.Kind,
			"starts_on": d.StartsOn.Format(time.DateOnly), "ends_on": d.EndsOn.Format(time.DateOnly)}}
	if d.Clear {
		op.Request.(map[string]any)["clear_assignments"] = true
	}
	out := Absence{EmployeeID: employeeID, Draft: d}
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if err := employee(ctx, q, s, employeeID); err != nil {
			return err
		}
		ok, err := covered(ctx, q, employeeID, d)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNoRole
		}
		if err := scheduled(ctx, tx, change, s, employeeID, d, now); err != nil {
			return err
		}
		switch d.Kind {
		case PaidVacation:
			if out.Calculated, err = suggest(ctx, tx, s, employeeID, d, ""); err != nil {
				return err
			}
			out.Amount = out.Calculated
		case UnpaidVacation:
			zero := decimal.Zero
			out.Amount = &zero
		}
		out.ID, err = q.InsertAbsence(ctx, db.InsertAbsenceParams{EmployeeID: employeeID, Kind: d.Kind,
			StartsOn: pgtype.Date{Time: d.StartsOn, Valid: true}, EndsOn: pgtype.Date{Time: d.EndsOn, Valid: true},
			CalculatedAmount: numeric(out.Calculated), Amount: numeric(out.Amount), CreatedBy: s.UserID,
			Now: pgtype.Timestamptz{Time: now, Valid: true}})
		if overlap(err) {
			return ErrOverlap
		}
		if err != nil {
			return fmt.Errorf("absences: record: %w", err)
		}
		change.Target("absences", out.ID)
		after := fields(out)
		after["created_by"] = s.UserID
		change.Created("absences", out.ID, after)
		return nil
	})
	if err != nil {
		return Absence{}, err
	}
	return out, nil
}

// load finds an absence of the employee in the organisation, locked for the change.
func load(ctx context.Context, q *db.Queries, s *access.Subject, employeeID, id pgtype.UUID) (Absence, error) {
	r, err := q.AbsenceForUpdate(ctx, db.AbsenceForUpdateParams{ID: id, EmployeeID: employeeID, OrgID: s.OrgID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Absence{}, access.ErrNotFound
	}
	if err != nil {
		return Absence{}, fmt.Errorf("absences: find the absence: %w", err)
	}
	a := Absence{ID: r.ID, EmployeeID: employeeID, Draft: Draft{Kind: r.Kind, StartsOn: r.StartsOn.Time,
		EndsOn: r.EndsOn.Time}}
	if a.Calculated, err = amountOf(r.CalculatedAmount); err != nil {
		return Absence{}, err
	}
	if a.Amount, err = amountOf(r.Amount); err != nil {
		return Absence{}, err
	}
	return a, nil
}

// amounts are an absence's amounts after its kind or dates change. A paid vacation whose kind or
// dates change has its suggestion recalculated, and an amount never changed by hand follows it; an
// unpaid vacation is zero; a sick leave keeps its amount, or waits for one when it was another kind.
// See docs/operations/staff/absence.md#the-amount-of-paid-vacation.
func amounts(ctx context.Context, tx pgx.Tx, s *access.Subject, old Absence, d Draft) (calculated,
	amount *decimal.Decimal, err error) {
	switch d.Kind {
	case UnpaidVacation:
		zero := decimal.Zero
		return nil, &zero, nil
	case SickLeave:
		if old.Kind == SickLeave {
			return nil, old.Amount, nil
		}
		return nil, nil, nil
	}
	if old.Kind == PaidVacation && old.StartsOn.Equal(d.StartsOn) && old.EndsOn.Equal(d.EndsOn) {
		return old.Calculated, old.Amount, nil
	}
	calculated, err = suggest(ctx, tx, s, old.EmployeeID, d, payroll.IDOf(old.ID))
	if err != nil {
		return nil, nil, err
	}
	if old.Kind != PaidVacation || old.Calculated == nil || old.Amount == nil {
		return calculated, calculated, nil
	}
	follow := payroll.FollowSuggestion(*old.Calculated, *old.Amount, *calculated)
	return calculated, &follow, nil
}

// Change gives an absence of the employee the kind and dates of the draft. It needs
// org.absences.edit, under the same rules as Create; the amounts follow by amounts. It is recorded.
func Change(ctx context.Context, conn audit.Beginner, s *access.Subject, employeeID, id pgtype.UUID, d Draft,
	now time.Time) (Absence, error) {
	g, err := s.Can(access.OrgAbsencesEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Absence{}, err
	}
	if err := d.check(); err != nil {
		return Absence{}, err
	}
	op := audit.Operation{Action: ActionChange, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"employee_id": employeeID, "absence_id": id, "kind": d.Kind,
			"starts_on": d.StartsOn.Format(time.DateOnly), "ends_on": d.EndsOn.Format(time.DateOnly)}}
	if d.Clear {
		op.Request.(map[string]any)["clear_assignments"] = true
	}
	var out Absence
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		old, err := load(ctx, q, s, employeeID, id)
		if err != nil {
			return err
		}
		ok, err := covered(ctx, q, employeeID, d)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNoRole
		}
		if err := scheduled(ctx, tx, change, s, employeeID, d, now); err != nil {
			return err
		}
		out = Absence{ID: id, EmployeeID: employeeID, Draft: d}
		if out.Calculated, out.Amount, err = amounts(ctx, tx, s, old, d); err != nil {
			return err
		}
		err = q.UpdateAbsence(ctx, db.UpdateAbsenceParams{ID: id, Kind: d.Kind,
			StartsOn: pgtype.Date{Time: d.StartsOn, Valid: true}, EndsOn: pgtype.Date{Time: d.EndsOn, Valid: true},
			CalculatedAmount: numeric(out.Calculated), Amount: numeric(out.Amount),
			Now: pgtype.Timestamptz{Time: now, Valid: true}})
		if overlap(err) {
			return ErrOverlap
		}
		if err != nil {
			return fmt.Errorf("absences: change: %w", err)
		}
		change.Target("absences", id)
		return change.Updated("absences", id, fields(old), fields(out))
	})
	if err != nil {
		return Absence{}, err
	}
	return out, nil
}

// Delete removes an absence of the employee. It needs org.absences.edit; the audit log keeps what
// it was.
func Delete(ctx context.Context, conn audit.Beginner, s *access.Subject, employeeID, id pgtype.UUID) error {
	g, err := s.Can(access.OrgAbsencesEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionDelete, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"employee_id": employeeID, "absence_id": id}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		old, err := load(ctx, q, s, employeeID, id)
		if err != nil {
			return err
		}
		if err := q.DeleteAbsence(ctx, id); err != nil {
			return fmt.Errorf("absences: delete: %w", err)
		}
		change.Target("absences", id)
		change.Deleted("absences", id, fields(old))
		return nil
	})
}

// ActionAmount is the operationId of setting an absence's amount, recorded as its action.
const ActionAmount = "setAbsenceAmount"

// Errors of setting an amount: the server answers ErrAmount 400 and ErrUnpaidAmount 409.
var (
	// ErrAmount is returned for a malformed amount.
	ErrAmount = errors.New("absences: an amount has up to 8 digits and 2 decimals")
	// ErrUnpaidAmount is returned for an unpaid vacation, whose amount is always zero.
	ErrUnpaidAmount = errors.New("absences: an unpaid vacation's amount is always zero")
)

// SetAmount sets what is paid for an absence: a sick leave's amount, entered by hand, or a paid
// vacation's final amount, which may differ from the suggestion, kept beside it. It needs
// org.payroll.edit: org.absences.edit writes only the kind and the dates. An unpaid vacation is
// always zero. An amount entered equal to the suggestion reads as never changed by hand, and follows
// the suggestion when the dates change. It is recorded.
// See docs/operations/staff/absence.md#the-amount-of-paid-vacation.
func SetAmount(ctx context.Context, conn audit.Beginner, s *access.Subject, employeeID, id pgtype.UUID,
	amount string, now time.Time) (Absence, error) {
	g, err := s.Can(access.OrgPayrollEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Absence{}, err
	}
	// The format of every amount: the roles' pay and the API's Money.
	well, ok := roles.Amount(amount)
	if !ok {
		return Absence{}, ErrAmount
	}
	value, err := decimal.NewFromString(well)
	if err != nil {
		return Absence{}, ErrAmount
	}
	op := audit.Operation{Action: ActionAmount, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"employee_id": employeeID, "absence_id": id, "amount": amount}}
	var out Absence
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		old, err := load(ctx, q, s, employeeID, id)
		if err != nil {
			return err
		}
		if old.Kind == UnpaidVacation {
			return ErrUnpaidAmount
		}
		out = old
		out.Amount = &value
		err = q.UpdateAbsence(ctx, db.UpdateAbsenceParams{ID: id, Kind: old.Kind,
			StartsOn: pgtype.Date{Time: old.StartsOn, Valid: true}, EndsOn: pgtype.Date{Time: old.EndsOn, Valid: true},
			CalculatedAmount: numeric(old.Calculated), Amount: numeric(out.Amount),
			Now: pgtype.Timestamptz{Time: now, Valid: true}})
		if err != nil {
			return fmt.Errorf("absences: set the amount: %w", err)
		}
		change.Target("absences", id)
		return change.Updated("absences", id, fields(old), fields(out))
	})
	if err != nil {
		return Absence{}, err
	}
	return out, nil
}
