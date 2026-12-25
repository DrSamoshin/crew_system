// Package points holds an organisation's points: where selling happens, each with a timezone, an
// opening date and weekly opening hours that have a history.
//
// See docs/operations/points/points.md and docs/web/organisation.md#points.
package points

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// ActionCreatePoint is the operationId of creating a point, recorded as its action.
const ActionCreatePoint = "createPoint"

const maxName = 100

var (
	// ErrName is returned for an empty or too long name.
	ErrName = errors.New("points: a point needs a name of 1 to 100 characters")
	// ErrTimezone is returned for a timezone that is not an IANA one.
	ErrTimezone = errors.New("points: the timezone is not an IANA one, e.g. Europe/Vilnius")
	// ErrHours is returned for hours with an unknown weekday or a time that is not HH:MM.
	ErrHours = errors.New("points: the hours are per weekday, each open from and to as HH:MM")
	// ErrNameTaken is returned when another point of the organisation has the name.
	ErrNameTaken = errors.New("points: another point of the organisation has the name")
)

// Weekdays are the keys of the weekly hours.
var Weekdays = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}

// Day is a weekday's hours: open from and to, as HH:MM.
type Day struct {
	Open  string `json:"open"`
	Close string `json:"close"`
}

// Hours are the weekly opening hours by weekday; a weekday left out is closed.
type Hours map[string]Day

// Status is where a point stands on its own today.
type Status string

// The statuses of a point.
const (
	StatusOpens   Status = "opens"
	StatusWorking Status = "working"
	StatusClosed  Status = "closed"
)

// Point is one point as the points screen lists it. ClosesOn is nil while it works; Hours are the
// ones in force on its today, or on its opening day while it has not opened. Full is false for an
// employee who sees it without org.points.view: they are shown its name, address and hours only.
type Point struct {
	Full     bool
	ID       pgtype.UUID
	Name     string
	Address  string
	Timezone string
	OpensOn  time.Time
	ClosesOn *time.Time
	Status   Status
	Hours    Hours
}

// Draft is what a point is created from.
type Draft struct {
	Name     string
	Address  string
	Timezone string
	OpensOn  time.Time
	Hours    Hours
}

var hhmm = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// date is the calendar day of t in loc, as the database's dates are read: midnight UTC.
func date(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// row is a point as both listing queries read it.
type row struct {
	ID       pgtype.UUID
	Name     string
	Timezone string
	Address  pgtype.Text
	OpensOn  pgtype.Date
	ClosesOn pgtype.Date
}

// List lists the points the subject may see, by name. With org.points.view it is every point of
// the organisation, closed ones included. Without it, an employee sees the points where they hold
// a point role valid today (the UTC day, the day roles are checked on), with no right at all.
// See docs/operations/access/rights-and-roles.md#features-of-the-first-release.
func List(ctx context.Context, conn db.DBTX, s *access.Subject, now time.Time) ([]Point, error) {
	q := db.New(conn)
	var rows []row
	_, err := s.Can(access.OrgPointsView, access.OrgResource{ID: s.OrgID})
	full := err == nil
	switch {
	case full:
		all, err := q.ListPoints(ctx, s.OrgID)
		if err != nil {
			return nil, fmt.Errorf("points: list: %w", err)
		}
		for _, p := range all {
			rows = append(rows, row(p))
		}
	case !errors.Is(err, access.ErrNotFound):
		return nil, err
	case s.EmployeeID.Valid:
		held, err := q.EmployeePoints(ctx, db.EmployeePointsParams{OrgID: s.OrgID, EmployeeID: s.EmployeeID,
			Day: pgtype.Date{Time: date(now, time.UTC), Valid: true}})
		if err != nil {
			return nil, fmt.Errorf("points: list the employee's: %w", err)
		}
		for _, p := range held {
			rows = append(rows, row(p))
		}
	}
	out := make([]Point, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]pgtype.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	hours, err := q.PointHoursOf(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("points: read the hours: %w", err)
	}
	byPoint := map[pgtype.UUID][]db.PointHoursOfRow{}
	for _, h := range hours {
		byPoint[h.PointID] = append(byPoint[h.PointID], h)
	}
	for _, r := range rows {
		p, err := point(r, byPoint[r.ID], now)
		if err != nil {
			return nil, err
		}
		p.Full = full
		out = append(out, p)
	}
	return out, nil
}

// WithShifts lists the points where the subject holds shifts, by name: through a role at the
// point, an organisation role, or a platform role, with no points.view needed. Each with its name,
// timezone and the hours in force on its own today; nothing else of the point. Closed points are
// included, as their past weeks stay in the schedule.
// See docs/web/schedule.md#a-points-schedule.
func WithShifts(ctx context.Context, conn db.DBTX, s *access.Subject, now time.Time) ([]Point, error) {
	q := db.New(conn)
	all, err := q.ListPoints(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("points: list: %w", err)
	}
	var rows []row
	for _, p := range all {
		if _, err := s.Can(access.PointShiftsView, access.PointResource{ID: p.ID, OrgID: s.OrgID}); err == nil {
			rows = append(rows, row(p))
		} else if !errors.Is(err, access.ErrNotFound) {
			return nil, err
		}
	}
	out := make([]Point, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]pgtype.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	hours, err := q.PointHoursOf(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("points: read the hours: %w", err)
	}
	byPoint := map[pgtype.UUID][]db.PointHoursOfRow{}
	for _, h := range hours {
		byPoint[h.PointID] = append(byPoint[h.PointID], h)
	}
	for _, r := range rows {
		p, err := point(r, byPoint[r.ID], now)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// OnShiftToday counts, for each of the points, the employees with an assignment on its shift of
// today, its own today being the date of now in its timezone. Only for points the caller already
// may list, as WithShifts gives them. See docs/web/schedule.md.
func OnShiftToday(ctx context.Context, conn db.DBTX, list []Point, now time.Time) (map[pgtype.UUID]int, error) {
	out := make(map[pgtype.UUID]int, len(list))
	if len(list) == 0 {
		return out, nil
	}
	ids := make([]pgtype.UUID, 0, len(list))
	for _, p := range list {
		ids = append(ids, p.ID)
	}
	rows, err := db.New(conn).PeopleOnShift(ctx, db.PeopleOnShiftParams{Ids: ids,
		Now: pgtype.Timestamptz{Time: now, Valid: true}})
	if err != nil {
		return nil, fmt.Errorf("points: count the people on shift: %w", err)
	}
	for _, r := range rows {
		out[r.ID] = int(r.People)
	}
	return out, nil
}

// point builds a point from its row and its hours rows, the latest first.
func point(r row, hours []db.PointHoursOfRow, now time.Time) (Point, error) {
	loc, err := time.LoadLocation(r.Timezone)
	if err != nil {
		return Point{}, fmt.Errorf("points: the timezone of %v: %w", r.ID, err)
	}
	p := Point{ID: r.ID, Name: r.Name, Address: r.Address.String, Timezone: r.Timezone,
		OpensOn: r.OpensOn.Time, Hours: Hours{}}
	if r.ClosesOn.Valid {
		closes := r.ClosesOn.Time
		p.ClosesOn = &closes
	}
	// A day belongs to a point: its today is the one of its own timezone.
	today := date(now, loc)
	switch {
	case today.Before(p.OpensOn):
		p.Status = StatusOpens
	case p.ClosesOn != nil && !today.Before(*p.ClosesOn):
		p.Status = StatusClosed
	default:
		p.Status = StatusWorking
	}
	on := today
	if on.Before(p.OpensOn) {
		on = p.OpensOn
	}
	if h, ok := InForce(hours, on); ok {
		if err := json.Unmarshal(h.Hours, &p.Hours); err != nil {
			return Point{}, fmt.Errorf("points: the hours of %v: %w", r.ID, err)
		}
	}
	return p, nil
}

// Location is the IANA timezone named, e.g. Europe/Vilnius; ErrTimezone for any other name.
func Location(name string) (*time.Location, error) {
	// LoadLocation takes "" and "Local" too; neither names a place.
	if name == "" || name == "Local" {
		return nil, ErrTimezone
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, ErrTimezone
	}
	return loc, nil
}

// InForce picks the hours in force on a day from one point's rows, the latest first: the row with
// the latest starts_on not after it. See docs/operations/points/points.md#point_hours.
func InForce(rows []db.PointHoursOfRow, day time.Time) (db.PointHoursOfRow, bool) {
	for _, h := range rows {
		if !h.StartsOn.Time.After(day) {
			return h, true
		}
	}
	return db.PointHoursOfRow{}, false
}

// check trims and validates a draft.
func check(d *Draft) error {
	d.Name = strings.TrimSpace(d.Name)
	if d.Name == "" || utf8.RuneCountInString(d.Name) > maxName {
		return ErrName
	}
	d.Address = strings.TrimSpace(d.Address)
	d.Timezone = strings.TrimSpace(d.Timezone)
	if _, err := Location(d.Timezone); err != nil {
		return err
	}
	if d.Hours == nil {
		d.Hours = Hours{}
	}
	return checkHours(d.Hours)
}

// checkHours refuses an unknown weekday or a time that is not HH:MM. A day open from and to the
// same time is refused; a close earlier than the open runs past midnight.
func checkHours(hours Hours) error {
	for weekday, h := range hours {
		if !slices.Contains(Weekdays, weekday) || !hhmm.MatchString(h.Open) || !hhmm.MatchString(h.Close) ||
			h.Open == h.Close {
			return ErrHours
		}
	}
	return nil
}

// Create creates a point with its first hours, in force from its opening date, which may lie in
// the future. It needs org.points.edit and is recorded.
// See docs/operations/points/points.md#point_hours.
func Create(ctx context.Context, conn audit.Beginner, s *access.Subject, d Draft, now time.Time) (Point, error) {
	g, err := s.Can(access.OrgPointsEdit, access.OrgResource{ID: s.OrgID})
	if err != nil {
		return Point{}, err
	}
	if err := check(&d); err != nil {
		return Point{}, err
	}
	hours, err := json.Marshal(d.Hours)
	if err != nil {
		return Point{}, fmt.Errorf("points: the hours: %w", err)
	}
	opens := pgtype.Date{Time: date(d.OpensOn, time.UTC), Valid: true}
	address := pgtype.Text{String: d.Address, Valid: d.Address != ""}
	op := audit.Operation{Action: ActionCreatePoint, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		Request: map[string]any{"name": d.Name, "address": address, "timezone": d.Timezone,
			"opens_on": opens, "hours": d.Hours}}
	var created Point
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		// Locked first, so two points cannot take one name at once.
		if _, err := q.LockOrganisation(ctx, s.OrgID); errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		} else if err != nil {
			return fmt.Errorf("points: find the organisation: %w", err)
		}
		taken, err := q.PointNameTaken(ctx, db.PointNameTakenParams{OrgID: s.OrgID, Name: d.Name})
		if err != nil {
			return fmt.Errorf("points: check the name: %w", err)
		}
		if taken {
			return ErrNameTaken
		}
		ts := pgtype.Timestamptz{Time: now, Valid: true}
		id, err := q.InsertPoint(ctx, db.InsertPointParams{OrgID: s.OrgID, Name: d.Name, Timezone: d.Timezone,
			Address: address, OpensOn: opens, Now: ts})
		if err != nil {
			return fmt.Errorf("points: create: %w", err)
		}
		change.Target("points", id)
		change.Created("points", id, audit.Fields{"org_id": s.OrgID, "name": d.Name, "timezone": d.Timezone,
			"address": address, "opens_on": opens})
		// A new point gets one hours row, from its opening date.
		hoursID, err := q.InsertPointHours(ctx, db.InsertPointHoursParams{PointID: id, Hours: hours,
			StartsOn: opens, CreatedBy: s.UserID, Now: ts})
		if err != nil {
			return fmt.Errorf("points: add the hours: %w", err)
		}
		change.Created("point_hours", hoursID, audit.Fields{"point_id": id, "hours": d.Hours,
			"starts_on": opens, "created_by": s.UserID})
		created, err = point(row{ID: id, Name: d.Name, Timezone: d.Timezone, Address: address, OpensOn: opens},
			[]db.PointHoursOfRow{{PointID: id, Hours: hours, StartsOn: opens}}, now)
		created.Full = true
		return err
	})
	if err != nil {
		return Point{}, err
	}
	return created, nil
}
