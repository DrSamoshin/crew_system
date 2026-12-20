package staff

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
	"github.com/DrSamoshin/crew_system/backend/internal/roles"
)

// ActionGiveEmployeeRole is the operationId of giving a role, recorded as its action.
const ActionGiveEmployeeRole = "giveEmployeeRole"

// Errors of giving a role. The server answers the first group 400, the second 403, the third 409.
var (
	// ErrPoints is returned when a point role has no point, an org role has some, or a point is
	// not the organisation's.
	ErrPoints = errors.New("staff: a point role is held at one or more points of the organisation, an org role at none")
	// ErrPay is returned for a malformed amount.
	ErrPay = errors.New("staff: a pay is an amount of up to 8 digits and 2 decimals")
	// ErrPayBoth is returned for a salary and an hourly rate given together while the pay_one_way
	// feature is on, and for more than one of a salary, an hourly rate and a rate per shift while
	// the shifts_every_pay feature is on: an employee's role is paid one way.
	ErrPayBoth = errors.New("staff: a role is paid one way, a salary, an hourly rate or a rate per shift, at most one")
	// ErrSchedule is returned when a salary has no schedule day, a schedule comes without a
	// salary, or a day is malformed or repeated.
	ErrSchedule = errors.New("staff: a salary needs at least one schedule day, one per weekday, and a schedule needs a salary")

	// ErrOwnEmployee is returned when the giver gives their own employee a role.
	ErrOwnEmployee = errors.New("staff: nobody gives a role to their own employee")
	// ErrNotHeld is returned when the giver does not hold every right of the role in the scope.
	ErrNotHeld = errors.New("staff: a role is given only by someone holding staff.edit and every right of the role in the scope")
	// ErrPayRight is returned when pay differs from the role's defaults without payroll.edit.
	ErrPayRight = errors.New("staff: pay different from the role's defaults needs payroll.edit")

	// ErrArchived is returned for an archived role: it is no longer given.
	ErrArchived = errors.New("staff: an archived role is not given")
	// ErrOverlap is returned when the employee already holds the role in an overlapping period.
	ErrOverlap = errors.New("staff: the employee already holds the role in an overlapping period")
)

// Pay is an employee's pay under a role; an empty amount is none. ShiftRate, the rate per shift,
// is taken only with the shifts_every_pay feature.
type Pay struct {
	Salary     string
	HourlyRate string
	ShiftRate  string
}

// ScheduleDay is a weekday of a salary's schedule: 1 Monday to 7 Sunday, times HH:MM.
type ScheduleDay struct {
	Weekday  int
	StartsAt string
	EndsAt   string
}

// Assignment is a role to give: from a day, at points for a point role, with pay — nil for the
// role's defaults — and, for a salary, a schedule.
type Assignment struct {
	RoleID   pgtype.UUID
	StartsOn time.Time
	Points   []pgtype.UUID
	Pay      *Pay
	Schedule []ScheduleDay
	// OneWay refuses pay given with a salary and an hourly rate together: the pay_one_way feature,
	// given only while its flag is on. See docs/operations/access/memberships.md#employee_roles.
	OneWay bool
	// EveryPay is the shifts_every_pay feature, given only while its flag is on: pay takes a rate
	// per shift, one form of pay at most, and a salary has no schedule — Schedule is not used.
	// See docs/operations/access/memberships.md#employee_roles.
	EveryPay bool
}

var clock = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// normalPay checks each amount and writes it as the database keeps it.
func normalPay(p Pay) (Pay, error) {
	for _, a := range []*string{&p.Salary, &p.HourlyRate, &p.ShiftRate} {
		if *a == "" {
			continue
		}
		v, ok := roles.Amount(*a)
		if !ok {
			return Pay{}, ErrPay
		}
		*a = v
	}
	return p, nil
}

// oneWay refuses pay given with both a salary and an hourly rate when the pay_one_way feature is
// on, and with more than one of a salary, an hourly rate and a rate per shift when the
// shifts_every_pay feature is. See docs/operations/staff/pay.md#pay-belongs-to-roles.
func oneWay(on, everyPay bool, p *Pay) error {
	if p == nil {
		return nil
	}
	if on && p.Salary != "" && p.HourlyRate != "" {
		return ErrPayBoth
	}
	n := 0
	for _, a := range []string{p.Salary, p.HourlyRate, p.ShiftRate} {
		if a != "" {
			n++
		}
	}
	if everyPay && n > 1 {
		return ErrPayBoth
	}
	return nil
}

// readyEveryPay readies a request for the shifts_every_pay feature: without it a rate per shift is not
// taken; with it a schedule is not used.
func readyEveryPay(on bool, p *Pay, schedule *[]ScheduleDay) {
	if on {
		*schedule = nil
	} else if p != nil {
		p.ShiftRate = ""
	}
}

// payRequest is pay as the audit record's request names it; the rate per shift only with the
// shifts_every_pay feature.
func payRequest(p Pay, everyPay bool) map[string]any {
	out := map[string]any{"salary": p.Salary, "hourly_rate": p.HourlyRate}
	if everyPay {
		out["shift_rate"] = p.ShiftRate
	}
	return out
}

func checkSchedule(days []ScheduleDay, salaried bool) error {
	if salaried != (len(days) > 0) {
		return ErrSchedule
	}
	seen := map[int]bool{}
	for _, d := range days {
		if d.Weekday < 1 || d.Weekday > 7 || seen[d.Weekday] || !clock.MatchString(d.StartsAt) ||
			!clock.MatchString(d.EndsAt) {
			return ErrSchedule
		}
		seen[d.Weekday] = true
	}
	return nil
}

// targets are the resources a role is given on: the organisation for an org role, every listed
// point for a point role.
func targets(s *access.Subject, level string, points []pgtype.UUID) []access.Resource {
	if level == levelOrg {
		return []access.Resource{access.OrgResource{ID: s.OrgID}}
	}
	out := make([]access.Resource, 0, len(points))
	for _, p := range points {
		out = append(out, access.PointResource{ID: p, OrgID: s.OrgID})
	}
	return out
}

// checker checks rights and remembers whether any came only from a platform role, for the
// audit record.
type checker struct {
	s           *access.Subject
	viaPlatform bool
}

// holds says whether the subject holds the right on every target.
func (c *checker) holds(right access.Right, on []access.Resource) bool {
	via := false
	for _, t := range on {
		g, err := c.s.Can(right, t)
		if err != nil {
			return false
		}
		via = via || g.ViaPlatformRole
	}
	c.viaPlatform = c.viaPlatform || via
	return true
}

// staffEdit checks staff.edit in the scope: org.staff.edit for an org role, and for a point role
// point.staff.edit at every listed point or org.staff.edit, which reaches every point.
func (c *checker) staffEdit(level string, on []access.Resource) bool {
	if c.holds(access.OrgStaffEdit, []access.Resource{access.OrgResource{ID: c.s.OrgID}}) {
		return true
	}
	return level != levelOrg && c.holds(access.PointStaffEdit, on)
}

// payrollEdit checks payroll.edit in the scope: org.payroll.edit for an org role,
// point.payroll.edit at every listed point for a point role.
func (c *checker) payrollEdit(level string, on []access.Resource) bool {
	right := access.PointPayrollEdit
	if level == levelOrg {
		right = access.OrgPayrollEdit
	}
	return c.holds(right, on)
}

func overlap(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23P01"
}

// GiveRole gives an employee a role from a day, which may lie in the past. The giver holds
// staff.edit and every right of the role in the scope, on an employee the scope reaches who is
// not their own; pay starts as the role's defaults, and different pay needs payroll.edit. A point
// role is held at one or more points of the organisation, an org role at none; a salary has a
// schedule of at least one day, and a schedule exists only for a salary. The same role twice in
// overlapping periods is refused. It is recorded.
// See docs/operations/access/memberships.md#employee_roles.
func GiveRole(ctx context.Context, conn audit.Beginner, s *access.Subject, employeeID pgtype.UUID, a Assignment,
	now time.Time) (Role, error) {
	// Somebody without staff.edit anywhere learns nothing about the employee.
	// Its grant says, as for creating an employee, whether only a platform role gives staff.edit.
	sc, grant, err := scopeOf(s, access.OrgStaffEdit, access.PointStaffEdit)
	if err != nil {
		return Role{}, err
	}
	if s.EmployeeID.Valid && s.EmployeeID == employeeID {
		return Role{}, ErrOwnEmployee
	}
	slices.SortFunc(a.Points, func(x, y pgtype.UUID) int { return slices.Compare(x.Bytes[:], y.Bytes[:]) })
	a.Points = slices.Compact(a.Points)
	readyEveryPay(a.EveryPay, a.Pay, &a.Schedule)
	if a.Pay != nil {
		p, err := normalPay(*a.Pay)
		if err != nil {
			return Role{}, err
		}
		a.Pay = &p
	}
	if err := oneWay(a.OneWay, a.EveryPay, a.Pay); err != nil {
		return Role{}, err
	}

	request := map[string]any{"employee_id": employeeID, "role_id": a.RoleID,
		"starts_on": a.StartsOn.Format(time.DateOnly), "points": a.Points}
	if a.Pay != nil {
		request["pay"] = payRequest(*a.Pay, a.EveryPay)
	}
	if len(a.Schedule) > 0 {
		request["schedule"] = a.Schedule
	}
	var given Role
	op := audit.Operation{Action: ActionGiveEmployeeRole, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(grant),
		Request: request}
	if len(a.Points) == 1 {
		// A point role at one point acts at that point.
		op.PointID = a.Points[0]
	}
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := q.LockEmployee(ctx, db.LockEmployeeParams{OrgID: s.OrgID, ID: employeeID}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return access.ErrNotFound
			}
			return fmt.Errorf("staff: find the employee: %w", err)
		}
		_, ever, err := load(ctx, q, s.OrgID, employeeID, now)
		if err != nil {
			return err
		}
		if !sc.reaches(ever[employeeID]) {
			return access.ErrNotFound
		}
		role, err := q.OrgRoleForUpdate(ctx, db.OrgRoleForUpdateParams{ID: a.RoleID, OrgID: s.OrgID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("staff: find the role: %w", err)
		}
		if role.Level != levelOrg && role.Level != "point" {
			return access.ErrNotFound
		}
		if role.Archived {
			return ErrArchived
		}
		if (role.Level == levelOrg) != (len(a.Points) == 0) {
			return ErrPoints
		}
		if len(a.Points) > 0 {
			found, err := q.PointsOfOrganisation(ctx, db.PointsOfOrganisationParams{OrgID: s.OrgID, Ids: a.Points})
			if err != nil {
				return fmt.Errorf("staff: find the points: %w", err)
			}
			if len(found) != len(a.Points) {
				return ErrPoints
			}
		}

		on := targets(s, role.Level, a.Points)
		c := &checker{s: s}
		if err := c.assigner(ctx, q, role.ID, role.Level, on); err != nil {
			return err
		}

		defaults := Pay{Salary: role.DefaultSalary, HourlyRate: role.DefaultHourlyRate,
			ShiftRate: role.DefaultShiftRate}
		pay := defaults
		if a.Pay != nil {
			pay = *a.Pay
			if pay != defaults && !c.payrollEdit(role.Level, on) {
				return ErrPayRight
			}
		}
		// With shifts_every_pay a salary has no schedule: its days are its shifts.
		if !a.EveryPay {
			if err := checkSchedule(a.Schedule, pay.Salary != ""); err != nil {
				return err
			}
		}

		if c.viaPlatform {
			change.ViaPlatformRole()
		}
		id, err := insertRow(ctx, q, change, row{employeeID: employeeID, roleID: role.ID, pay: pay,
			startsOn: a.StartsOn, points: a.Points, schedule: a.Schedule, createdBy: s.UserID}, now)
		if err != nil {
			return err
		}
		change.Target("employee_roles", id)
		given = Role{ID: id, RoleID: role.ID, Name: role.Name, Level: role.Level, StartsOn: a.StartsOn,
			Points: a.Points}
		if given.Points == nil {
			given.Points = []pgtype.UUID{}
		}
		return nil
	})
	if err != nil {
		return Role{}, err
	}
	return given, nil
}

// assigner checks the one writing an assignment: staff.edit and every right of the role on the
// targets. See docs/operations/access/memberships.md#writing-an-assignment-checks-the-assigner.
func (c *checker) assigner(ctx context.Context, q *db.Queries, roleID pgtype.UUID, level string,
	on []access.Resource) error {
	if !c.staffEdit(level, on) {
		return ErrNotHeld
	}
	rights, err := q.RightsOfRoles(ctx, []pgtype.UUID{roleID})
	if err != nil {
		return fmt.Errorf("staff: read the role's rights: %w", err)
	}
	for _, r := range rights {
		if !c.holds(access.Right(r.Right), on) {
			return ErrNotHeld
		}
	}
	return nil
}

// row is an employee_roles row to write with its points and schedule; endsOn nil while it runs on.
type row struct {
	employeeID, roleID pgtype.UUID
	pay                Pay
	startsOn           time.Time
	endsOn             *time.Time
	points             []pgtype.UUID
	schedule           []ScheduleDay
	createdBy          pgtype.UUID
}

// insertRow writes a row, its points and its schedule, and names each in the change.
func insertRow(ctx context.Context, q *db.Queries, change *audit.Change, r row, now time.Time) (pgtype.UUID, error) {
	at := pgtype.Timestamptz{Time: now, Valid: true}
	params := db.InsertEmployeeRoleParams{EmployeeID: r.employeeID, RoleID: r.roleID,
		Salary:     pgtype.Text{String: r.pay.Salary, Valid: r.pay.Salary != ""},
		HourlyRate: pgtype.Text{String: r.pay.HourlyRate, Valid: r.pay.HourlyRate != ""},
		ShiftRate:  pgtype.Text{String: r.pay.ShiftRate, Valid: r.pay.ShiftRate != ""},
		StartsOn:   pgtype.Date{Time: r.startsOn, Valid: true}, CreatedBy: r.createdBy, Now: at}
	fields := audit.Fields{"employee_id": r.employeeID, "role_id": r.roleID,
		"starts_on": r.startsOn.Format(time.DateOnly), "created_by": r.createdBy}
	if r.endsOn != nil {
		params.EndsOn = pgtype.Date{Time: *r.endsOn, Valid: true}
		fields["ends_on"] = r.endsOn.Format(time.DateOnly)
	}
	if r.pay.Salary != "" {
		fields["salary"] = r.pay.Salary
	}
	if r.pay.HourlyRate != "" {
		fields["hourly_rate"] = r.pay.HourlyRate
	}
	if r.pay.ShiftRate != "" {
		fields["shift_rate"] = r.pay.ShiftRate
	}
	id, err := q.InsertEmployeeRole(ctx, params)
	if overlap(err) {
		return pgtype.UUID{}, ErrOverlap
	}
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("staff: write the role: %w", err)
	}
	change.Created("employee_roles", id, fields)
	for _, p := range r.points {
		pid, err := q.InsertEmployeeRolePoint(ctx, db.InsertEmployeeRolePointParams{EmployeeRoleID: id,
			PointID: p, Now: at})
		if err != nil {
			return pgtype.UUID{}, fmt.Errorf("staff: write the role's point: %w", err)
		}
		change.Created("employee_role_points", pid, audit.Fields{"employee_role_id": id, "point_id": p})
	}
	for _, d := range r.schedule {
		weekday := int16(d.Weekday) //nolint:gosec // checked to be 1 to 7
		sid, err := q.InsertEmployeeRoleSchedule(ctx, db.InsertEmployeeRoleScheduleParams{EmployeeRoleID: id,
			Weekday: weekday, StartsAt: d.StartsAt, EndsAt: d.EndsAt, Now: at})
		if err != nil {
			return pgtype.UUID{}, fmt.Errorf("staff: write the schedule: %w", err)
		}
		change.Created("employee_role_schedules", sid, audit.Fields{"employee_role_id": id,
			"weekday": d.Weekday, "starts_at": d.StartsAt, "ends_at": d.EndsAt})
	}
	return id, nil
}
