package staff

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/absences"
	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/inway"
)

// The operationIds of changing and ending roles, recorded as their actions.
const (
	ActionChangeEmployeeRole = "changeEmployeeRole"
	ActionEndEmployeeRole    = "endEmployeeRole"
	ActionDismissEmployee    = "dismissEmployee"
)

// Errors of changing and ending roles, besides those of giving one.
var (
	// ErrChangeDate is returned when a change does not fall inside the row's period, after its
	// first day: a change is a new row from a day the row covers.
	ErrChangeDate = errors.New("staff: a change starts after the role's first day and within its period")
	// ErrEndDate is returned for an end before the role starts.
	ErrEndDate = errors.New("staff: a role ends on or after its first day")
	// ErrNothingChanged is returned for a change that gives no points, pay or schedule.
	ErrNothingChanged = errors.New("staff: a change gives new points, pay or a schedule")
	// ErrScheduled is returned when ending a role or dismissing would leave assignments of the
	// role after the end date; they are named.
	ErrScheduled = errors.New("staff: assignments of the role lie after the end date; remove or move them first")
	// ErrChangeScheduled is returned when a change from a date would leave a later assignment
	// without an hourly rate, its point or clear of the salary hours; they are named.
	ErrChangeScheduled = errors.New("staff: after the change later assignments need an hourly rate, their point and no salary hours at their time; remove or move them first")
	// ErrAbsences is returned when ending a role or dismissing would leave absences of the employee
	// on days with no valid role; they are named.
	ErrAbsences = errors.New("staff: absences lie after the last valid role; remove or move them first")
	// ErrLastOwner is returned when no employee with a linked user would hold Owner any longer.
	ErrLastOwner = errors.New("staff: an organisation always keeps an employee holding Owner with a user linked")
)

// Change is a change of a role from a day: each of points, pay and schedule nil to keep the
// row's.
type Change struct {
	From     time.Time
	Points   []pgtype.UUID
	Pay      *Pay
	Schedule []ScheduleDay
	// PointsGiven and ScheduleGiven say whether Points and Schedule were sent, as either may be
	// empty on purpose.
	PointsGiven, ScheduleGiven bool
	// OneWay refuses pay given with a salary and an hourly rate together: the pay_one_way feature,
	// given only while its flag is on.
	OneWay bool
	// EveryPay is the shifts_every_pay feature, given only while its flag is on: pay takes a rate
	// per shift, one form of pay at most; a salary has no schedule, so Schedule is not used; and
	// later assignments are checked only for their point.
	EveryPay bool
}

func dayBefore(t time.Time) time.Time { return t.AddDate(0, 0, -1) }

// scheduledAfter refuses ending a row on a day while assignments of its role lie after the day
// within the row's period, naming them; a later row of the role keeps those after it. Nil role
// means every role, for a dismissal. See docs/operations/staff/shifts.md#a-change-never-invalidates-what-is-scheduled.
func scheduledAfter(ctx context.Context, q *db.Queries, orgID, employeeID, roleID pgtype.UUID, on time.Time,
	until pgtype.Date) error {
	rows, err := q.AssignmentsInTheWay(ctx, db.AssignmentsInTheWayParams{OrgID: orgID, EmployeeID: employeeID,
		RoleID: roleID, First: pgtype.Date{Time: on.AddDate(0, 0, 1), Valid: true}, Last: until})
	if err != nil {
		return fmt.Errorf("staff: read the assignments after the end: %w", err)
	}
	return inway.Refuse(ErrScheduled, rows)
}

// absencesKept refuses an end on a day that leaves absences of the employee after it on days no
// valid role covers any longer, naming them. Read after the rows are written, in the same
// transaction. See docs/operations/access/memberships.md#employee_roles.
func absencesKept(ctx context.Context, q *db.Queries, employeeID pgtype.UUID, on time.Time) error {
	rows, err := absences.Uncovered(ctx, q, employeeID, on)
	if err != nil {
		return err
	}
	return inway.RefuseAbsences(ErrAbsences, rows)
}

// salaryMeets says whether a schedule's hours on the day, or the day before's past midnight,
// placed in loc, meet [start, end).
func salaryMeets(schedule []ScheduleDay, day, start, end time.Time, loc *time.Location) bool {
	for _, d := range []time.Time{day.AddDate(0, 0, -1), day} {
		weekday := (int(d.Weekday())+6)%7 + 1
		for _, s := range schedule {
			if s.Weekday != weekday {
				continue
			}
			// Schedules are checked to be HH:MM when written.
			from, _ := time.Parse("15:04", s.StartsAt)
			to, _ := time.Parse("15:04", s.EndsAt)
			a := time.Date(d.Year(), d.Month(), d.Day(), from.Hour(), from.Minute(), 0, 0, loc)
			b := time.Date(d.Year(), d.Month(), d.Day(), to.Hour(), to.Minute(), 0, 0, loc)
			if !b.After(a) {
				b = b.AddDate(0, 0, 1)
			}
			if a.Before(end) && start.Before(b) {
				return true
			}
		}
	}
	return false
}

// changeKeepsAssignments refuses a change from a day unless every later assignment stays valid
// under the new row, within the row's period: those of the role keep an hourly rate and their point
// (an org role reaches every point), and the new salary hours meet none of the employee's
// assignments, whatever their role — a manager on a salary may work a barista shift at other hours.
// See docs/operations/staff/shifts.md#a-change-never-invalidates-what-is-scheduled.
func changeKeepsAssignments(ctx context.Context, q *db.Queries, orgID, employeeID pgtype.UUID, old held,
	from time.Time, points []pgtype.UUID, pay Pay, schedule []ScheduleDay) error {
	rows, err := q.AssignmentsInTheWay(ctx, db.AssignmentsInTheWayParams{OrgID: orgID, EmployeeID: employeeID,
		First: pgtype.Date{Time: from, Valid: true}, Last: old.EndsOn})
	if err != nil {
		return fmt.Errorf("staff: read the assignments after the change: %w", err)
	}
	var inTheWay []db.AssignmentsInTheWayRow
	for _, r := range rows {
		ok := r.RoleID != old.RoleID ||
			(pay.HourlyRate != "" && (old.Level == levelOrg || slices.Contains(points, r.PointID)))
		if ok && len(schedule) > 0 {
			loc, err := time.LoadLocation(r.Timezone)
			if err != nil {
				return fmt.Errorf("staff: the point's timezone: %w", err)
			}
			ok = !salaryMeets(schedule, r.Date.Time, r.PlannedFrom.Time, r.PlannedTo.Time, loc)
		}
		if !ok {
			inTheWay = append(inTheWay, r)
		}
	}
	return inway.Refuse(ErrChangeScheduled, inTheWay)
}

// changeKeepsPoints refuses a change from a day, with the shifts_every_pay feature, unless the new
// row holds the point of each later assignment of the role within the row's period; an org role
// reaches every point. Its pay may change form freely: a shift is worked under any role, paid or
// not. See docs/operations/staff/shifts.md#a-change-never-invalidates-what-is-scheduled.
func changeKeepsPoints(ctx context.Context, q *db.Queries, orgID, employeeID pgtype.UUID, old held,
	from time.Time, points []pgtype.UUID) error {
	rows, err := q.AssignmentsInTheWay(ctx, db.AssignmentsInTheWayParams{OrgID: orgID, EmployeeID: employeeID,
		RoleID: old.RoleID, First: pgtype.Date{Time: from, Valid: true}, Last: old.EndsOn})
	if err != nil {
		return fmt.Errorf("staff: read the assignments after the change: %w", err)
	}
	var inTheWay []db.AssignmentsInTheWayRow
	for _, r := range rows {
		if old.Level != levelOrg && !slices.Contains(points, r.PointID) {
			inTheWay = append(inTheWay, r)
		}
	}
	return inway.Refuse(ErrChangeScheduled, inTheWay)
}

// held is one employee_roles row as read for a change, with its points and schedule.
type held struct {
	db.EmployeeRolesForUpdateRow
	points   []pgtype.UUID
	schedule []ScheduleDay
}

// writer is what changing, ending and dismissing share: the subject's scope, the check that the
// employee is reached and not their own, and the organisation lock that keeps an owner.
type writer struct {
	s     *access.Subject
	sc    scope
	grant access.Grant
}

func newWriter(s *access.Subject, employeeID pgtype.UUID) (*writer, error) {
	sc, grant, err := scopeOf(s, access.OrgStaffEdit, access.PointStaffEdit)
	if err != nil {
		return nil, err
	}
	if s.EmployeeID.Valid && s.EmployeeID == employeeID {
		return nil, ErrOwnEmployee
	}
	return &writer{s: s, sc: sc, grant: grant}, nil
}

// rows locks the organisation and reads the employee's rows — one of them when id is valid —
// after checking the scope reaches the employee.
func (w *writer) rows(ctx context.Context, q *db.Queries, employeeID, id pgtype.UUID,
	now time.Time) ([]held, error) {
	if _, err := q.LockOrganisationStaff(ctx, w.s.OrgID); err != nil {
		return nil, fmt.Errorf("staff: lock the organisation: %w", err)
	}
	if _, err := q.LockEmployee(ctx, db.LockEmployeeParams{OrgID: w.s.OrgID, ID: employeeID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, access.ErrNotFound
		}
		return nil, fmt.Errorf("staff: find the employee: %w", err)
	}
	_, ever, err := load(ctx, q, w.s.OrgID, employeeID, now)
	if err != nil {
		return nil, err
	}
	if !w.sc.reaches(ever[employeeID]) {
		return nil, access.ErrNotFound
	}
	list, err := q.EmployeeRolesForUpdate(ctx, db.EmployeeRolesForUpdateParams{OrgID: w.s.OrgID,
		EmployeeID: employeeID, EmployeeRoleID: id})
	if err != nil {
		return nil, fmt.Errorf("staff: read the roles: %w", err)
	}
	if id.Valid && len(list) == 0 {
		return nil, access.ErrNotFound
	}
	out := make([]held, 0, len(list))
	for _, r := range list {
		h := held{EmployeeRolesForUpdateRow: r}
		if h.points, err = q.EmployeeRolePointIDs(ctx, r.ID); err != nil {
			return nil, fmt.Errorf("staff: read the role's points: %w", err)
		}
		days, err := q.EmployeeRoleScheduleDays(ctx, r.ID)
		if err != nil {
			return nil, fmt.Errorf("staff: read the schedule: %w", err)
		}
		for _, d := range days {
			h.schedule = append(h.schedule, ScheduleDay{Weekday: int(d.Weekday), StartsAt: d.StartsAt, EndsAt: d.EndsAt})
		}
		out = append(out, h)
	}
	return out, nil
}

// keepsOwner checks, after a write that ended an Owner row, that an employee with a linked user
// still holds Owner from today on with no end, so there is no day without one. Writes that touch
// no Owner row are not held to it. See docs/operations/access/rights-and-roles.md#the-organisation.
func (w *writer) keepsOwner(ctx context.Context, q *db.Queries, endedOwner bool, now time.Time) error {
	if !endedOwner {
		return nil
	}
	n, err := q.OwnersWithUser(ctx, db.OwnersWithUserParams{OrgID: w.s.OrgID,
		Day: pgtype.Date{Time: day(now), Valid: true}})
	if err != nil {
		return fmt.Errorf("staff: count the owners: %w", err)
	}
	if n == 0 {
		return ErrLastOwner
	}
	return nil
}

func (w *writer) operation(action string, request map[string]any) audit.Operation {
	return audit.Operation{Action: action, OrgID: w.s.OrgID, UserID: w.s.UserID, Actor: w.s.Actor(w.grant),
		Request: request}
}

func toRole(h held, id pgtype.UUID, startsOn time.Time, endsOn pgtype.Date, points []pgtype.UUID) Role {
	r := Role{ID: id, RoleID: h.RoleID, Name: h.Name, Level: h.Level, StartsOn: startsOn, Points: points}
	if r.Points == nil {
		r.Points = []pgtype.UUID{}
	}
	if endsOn.Valid {
		e := endsOn.Time
		r.EndsOn = &e
	}
	return r
}

// endRow sets a row's end and names the change.
func endRow(ctx context.Context, q *db.Queries, change *audit.Change, h held, on time.Time, now time.Time) error {
	before := audit.Fields{"ends_on": nil}
	if h.EndsOn.Valid {
		before["ends_on"] = h.EndsOn.Time.Format(time.DateOnly)
	}
	err := q.SetEmployeeRoleEnd(ctx, db.SetEmployeeRoleEndParams{ID: h.ID,
		EndsOn: pgtype.Date{Time: on, Valid: true}, Now: pgtype.Timestamptz{Time: now, Valid: true}})
	if overlap(err) {
		return ErrOverlap
	}
	if err != nil {
		return fmt.Errorf("staff: end the role: %w", err)
	}
	return change.Updated("employee_roles", h.ID, before, audit.Fields{"ends_on": on.Format(time.DateOnly)})
}

// deleteRow removes a row that starts after the dismissal day, with its points and schedule,
// and names each in the change. See docs/operations/access/memberships.md#employee_roles.
func deleteRow(ctx context.Context, q *db.Queries, change *audit.Change, h held, employeeID pgtype.UUID) error {
	points, err := q.DeleteEmployeeRolePoints(ctx, h.ID)
	if err != nil {
		return fmt.Errorf("staff: delete the role's points: %w", err)
	}
	for _, p := range points {
		change.Deleted("employee_role_points", p.ID, audit.Fields{"employee_role_id": h.ID, "point_id": p.PointID})
	}
	days, err := q.DeleteEmployeeRoleSchedules(ctx, h.ID)
	if err != nil {
		return fmt.Errorf("staff: delete the schedule: %w", err)
	}
	for _, d := range days {
		change.Deleted("employee_role_schedules", d.ID, audit.Fields{"employee_role_id": h.ID,
			"weekday": d.Weekday, "starts_at": d.StartsAt, "ends_at": d.EndsAt})
	}
	if err := q.DeleteEmployeeRole(ctx, h.ID); err != nil {
		return fmt.Errorf("staff: delete the role: %w", err)
	}
	before := audit.Fields{"employee_id": employeeID, "role_id": h.RoleID,
		"starts_on": h.StartsOn.Time.Format(time.DateOnly), "ends_on": nil}
	if h.EndsOn.Valid {
		before["ends_on"] = h.EndsOn.Time.Format(time.DateOnly)
	}
	if h.Salary != "" {
		before["salary"] = h.Salary
	}
	if h.HourlyRate != "" {
		before["hourly_rate"] = h.HourlyRate
	}
	if h.ShiftRate != "" {
		before["shift_rate"] = h.ShiftRate
	}
	change.Deleted("employee_roles", h.ID, before)
	return nil
}

// ChangeRole changes a role from a day: the row ends the day before and a new row opens with
// the pay, points and schedule given, the rest kept, until the old row's end. Both rows are one
// operation and one record. The writer holds staff.edit and every right of the role on the old
// and the new points; any change of pay needs payroll.edit there.
// See docs/operations/access/memberships.md#employee_roles.
func ChangeRole(ctx context.Context, conn audit.Beginner, s *access.Subject, employeeID, employeeRoleID pgtype.UUID,
	c Change, now time.Time) (Role, error) {
	w, err := newWriter(s, employeeID)
	if err != nil {
		return Role{}, err
	}
	readyEveryPay(c.EveryPay, c.Pay, &c.Schedule)
	if c.EveryPay {
		c.ScheduleGiven = false
	}
	if !c.PointsGiven && c.Pay == nil && !c.ScheduleGiven {
		return Role{}, ErrNothingChanged
	}
	slices.SortFunc(c.Points, func(x, y pgtype.UUID) int { return slices.Compare(x.Bytes[:], y.Bytes[:]) })
	c.Points = slices.Compact(c.Points)
	if c.Pay != nil {
		p, err := normalPay(*c.Pay)
		if err != nil {
			return Role{}, err
		}
		c.Pay = &p
	}
	if err := oneWay(c.OneWay, c.EveryPay, c.Pay); err != nil {
		return Role{}, err
	}
	request := map[string]any{"employee_id": employeeID, "employee_role_id": employeeRoleID,
		"from": c.From.Format(time.DateOnly)}
	if c.PointsGiven {
		request["points"] = c.Points
	}
	if c.Pay != nil {
		request["pay"] = payRequest(*c.Pay, c.EveryPay)
	}
	if c.ScheduleGiven {
		request["schedule"] = c.Schedule
	}
	var changed Role
	err = audit.Write(ctx, conn, w.operation(ActionChangeEmployeeRole, request),
		func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
			q := db.New(tx)
			list, err := w.rows(ctx, q, employeeID, employeeRoleID, now)
			if err != nil {
				return err
			}
			old := list[0]
			if !c.From.After(old.StartsOn.Time) || (old.EndsOn.Valid && c.From.After(old.EndsOn.Time)) {
				return ErrChangeDate
			}
			oldPay := Pay{Salary: old.Salary, HourlyRate: old.HourlyRate, ShiftRate: old.ShiftRate}
			points, pay, schedule := old.points, oldPay, old.schedule
			if c.PointsGiven {
				points = c.Points
			}
			if c.Pay != nil {
				pay = *c.Pay
			}
			if c.ScheduleGiven {
				schedule = c.Schedule
			} else if pay.Salary == "" || c.EveryPay {
				// With shifts_every_pay a salary has no schedule: the new row carries none.
				schedule = nil
			}
			if (old.Level == levelOrg) != (len(points) == 0) {
				return ErrPoints
			}
			if len(points) > 0 {
				found, err := q.PointsOfOrganisation(ctx, db.PointsOfOrganisationParams{OrgID: s.OrgID, Ids: points})
				if err != nil {
					return fmt.Errorf("staff: find the points: %w", err)
				}
				if len(found) != len(points) {
					return ErrPoints
				}
			}
			if !c.EveryPay {
				if err := checkSchedule(schedule, pay.Salary != ""); err != nil {
					return err
				}
			}
			// The scope is both where the role was and where it will be.
			where := slices.Concat(old.points, points)
			slices.SortFunc(where, func(x, y pgtype.UUID) int { return slices.Compare(x.Bytes[:], y.Bytes[:]) })
			on := targets(s, old.Level, slices.Compact(where))
			chk := &checker{s: s}
			if err := chk.assigner(ctx, q, old.RoleID, old.Level, on); err != nil {
				return err
			}
			if pay != oldPay && !chk.payrollEdit(old.Level, on) {
				return ErrPayRight
			}
			if chk.viaPlatform {
				change.ViaPlatformRole()
			}
			if c.EveryPay {
				if err := changeKeepsPoints(ctx, q, s.OrgID, employeeID, old, c.From, points); err != nil {
					return err
				}
			} else if err := changeKeepsAssignments(ctx, q, s.OrgID, employeeID, old, c.From, points, pay,
				schedule); err != nil {
				return err
			}

			if err := endRow(ctx, q, change, old, dayBefore(c.From), now); err != nil {
				return err
			}
			var endsOn *time.Time
			if old.EndsOn.Valid {
				e := old.EndsOn.Time
				endsOn = &e
			}
			id, err := insertRow(ctx, q, change, row{employeeID: employeeID, roleID: old.RoleID, pay: pay,
				startsOn: c.From, endsOn: endsOn, points: points, schedule: schedule, createdBy: s.UserID}, now)
			if err != nil {
				return err
			}
			change.Target("employee_roles", id)
			changed = toRole(old, id, c.From, old.EndsOn, points)
			return nil
		})
	if err != nil {
		return Role{}, err
	}
	return changed, nil
}

// EndRole ends a role on a day: the last day it is valid, not before its first; an end set
// before is moved, earlier or later. The writer holds staff.edit and every right of the role in its scope;
// an organisation keeps an employee holding Owner with a user linked.
// See docs/web/staff.md#an-employees-card.
func EndRole(ctx context.Context, conn audit.Beginner, s *access.Subject, employeeID, employeeRoleID pgtype.UUID,
	endsOn time.Time, now time.Time) (Role, error) {
	w, err := newWriter(s, employeeID)
	if err != nil {
		return Role{}, err
	}
	request := map[string]any{"employee_id": employeeID, "employee_role_id": employeeRoleID,
		"ends_on": endsOn.Format(time.DateOnly)}
	var ended Role
	err = audit.Write(ctx, conn, w.operation(ActionEndEmployeeRole, request),
		func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
			q := db.New(tx)
			list, err := w.rows(ctx, q, employeeID, employeeRoleID, now)
			if err != nil {
				return err
			}
			h := list[0]
			if endsOn.Before(h.StartsOn.Time) {
				return ErrEndDate
			}
			chk := &checker{s: s}
			if err := chk.assigner(ctx, q, h.RoleID, h.Level, targets(s, h.Level, h.points)); err != nil {
				return err
			}
			if chk.viaPlatform {
				change.ViaPlatformRole()
			}
			// Moving the end later frees what it covered; moving it earlier must not strand assignments.
			if err := scheduledAfter(ctx, q, s.OrgID, employeeID, h.RoleID, endsOn, h.EndsOn); err != nil {
				return err
			}
			change.Target("employee_roles", h.ID)
			if err := endRow(ctx, q, change, h, endsOn, now); err != nil {
				return err
			}
			if err := absencesKept(ctx, q, employeeID, endsOn); err != nil {
				return err
			}
			if err := w.keepsOwner(ctx, q, h.IsOwner, now); err != nil {
				return err
			}
			ended = toRole(h, h.ID, h.StartsOn.Time, pgtype.Date{Time: endsOn, Valid: true}, h.points)
			return nil
		})
	if err != nil {
		return Role{}, err
	}
	return ended, nil
}

// Dismiss ends every role of the employee still valid after the day on that day; once it passes
// the employee is a former one, and their history stays. A row starting after the day is
// deleted with its points and schedule in the same operation and record, so the dismissal
// always ends the employee's roles. The writer holds staff.edit and
// every right of each role in its scope; an organisation keeps an employee holding Owner with a
// user linked.
// See docs/web/staff.md#an-employees-card.
func Dismiss(ctx context.Context, conn audit.Beginner, s *access.Subject, employeeID pgtype.UUID, on time.Time,
	now time.Time) error {
	w, err := newWriter(s, employeeID)
	if err != nil {
		return err
	}
	request := map[string]any{"employee_id": employeeID, "ends_on": on.Format(time.DateOnly)}
	return audit.Write(ctx, conn, w.operation(ActionDismissEmployee, request),
		func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
			q := db.New(tx)
			list, err := w.rows(ctx, q, employeeID, pgtype.UUID{}, now)
			if err != nil {
				return err
			}
			change.Target("employees", employeeID)
			chk := &checker{s: s}
			endedOwner := false
			for _, h := range list {
				if h.EndsOn.Valid && !h.EndsOn.Time.After(on) {
					continue
				}
				if err := chk.assigner(ctx, q, h.RoleID, h.Level, targets(s, h.Level, h.points)); err != nil {
					return err
				}
				if h.StartsOn.Time.After(on) {
					if err := deleteRow(ctx, q, change, h, employeeID); err != nil {
						return err
					}
				} else if err := endRow(ctx, q, change, h, on, now); err != nil {
					return err
				}
				endedOwner = endedOwner || h.IsOwner
			}
			if chk.viaPlatform {
				change.ViaPlatformRole()
			}
			// Every role ends: no assignment of the employee may lie after the day. Checked once
			// every role's rights are, so a writer without them learns nothing; the transaction
			// rolls the writes back.
			if err := scheduledAfter(ctx, q, s.OrgID, employeeID, pgtype.UUID{}, on, pgtype.Date{}); err != nil {
				return err
			}
			if err := absencesKept(ctx, q, employeeID, on); err != nil {
				return err
			}
			return w.keepsOwner(ctx, q, endedOwner, now)
		})
}
