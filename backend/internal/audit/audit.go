// Package audit writes the audit log: one record for every write operation, in the same
// transaction as the change, so there is no change without its record and a change rolled back
// takes its record with it. Reads are not recorded: they do not go through Write.
//
// The mechanism has no flag of its own: it is called by the write operations of the features,
// each behind its own flag, and records whatever runs.
//
// See docs/operations/access/audit.md.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// ActorKind is who acted: a user, a device or the system.
type ActorKind string

// The kinds of actor.
const (
	ActorUser   ActorKind = "user"
	ActorDevice ActorKind = "device"
	ActorSystem ActorKind = "system"
)

// Actor is who performed the operation. For a user, the employee they acted as (null when they
// acted with no employee, as an administrator does) and whether the right came from a platform
// role; for a device, its id.
type Actor struct {
	Kind            ActorKind
	EmployeeID      pgtype.UUID
	ViaPlatformRole bool
	DeviceID        pgtype.UUID
}

// MarshalJSON writes only the fields of the actor's kind.
func (a Actor) MarshalJSON() ([]byte, error) {
	switch a.Kind {
	case ActorUser:
		return json.Marshal(struct {
			Kind            ActorKind   `json:"kind"`
			EmployeeID      pgtype.UUID `json:"employee_id"`
			ViaPlatformRole bool        `json:"via_platform_role"`
		}{a.Kind, a.EmployeeID, a.ViaPlatformRole})
	case ActorDevice:
		return json.Marshal(struct {
			Kind     ActorKind   `json:"kind"`
			DeviceID pgtype.UUID `json:"device_id"`
		}{a.Kind, a.DeviceID})
	case ActorSystem:
		return json.Marshal(struct {
			Kind ActorKind `json:"kind"`
		}{a.Kind})
	}
	return nil, fmt.Errorf("audit: unknown actor kind %q", a.Kind)
}

// Operation is one write operation: what the log is searched by, and what was asked for.
type Operation struct {
	// Action is the operationId of the operation in api/openapi.yaml, or the name of a system
	// command.
	Action string
	// OrgID is the organisation acted in; null for platform actions.
	OrgID pgtype.UUID
	// UserID is the user who acted; null when no user did.
	UserID pgtype.UUID
	Actor  Actor
	// PointID is the point acted at, when there is one.
	PointID pgtype.UUID
	// RequestID ties the record to the request's logs.
	RequestID string
	// Request is the body of the request: what was asked for. Nil when there is none.
	// It never holds a credential — a provider's token or code, a refresh token, a connection
	// code: no table stores a token (docs/operations/access/sessions.md), and the log is kept
	// for good.
	Request any
}

// Fields are the columns of one row, by name.
type Fields map[string]any

// Change collects what an operation changed. The operation names its target and every row it
// creates, updates or deletes; after holds what the server decided, not only what was sent.
type Change struct {
	err         error
	actedBy     pgtype.UUID
	actedIn     pgtype.UUID
	actedAs     pgtype.UUID
	viaPlatform bool
	targetType  string
	targetID    pgtype.UUID
	before      map[string]Fields
	after       map[string]Fields
	each        []In
	then        []followUp
}

// In is one organisation an operation is recorded in, with the employee the user is there.
type In struct {
	OrgID      pgtype.UUID
	EmployeeID pgtype.UUID
}

// followUp is a further operation recorded in the same transaction, with its own change.
type followUp struct {
	op     Operation
	change *Change
}

// Each records the operation once for each organisation given instead of once: in each record the
// organisation is that one, and the actor's employee is the user's there. It is the one exception
// to one request, one record: connecting and disconnecting Claude, since a connection reads several
// organisations and is found by each. See docs/operations/access/audit.md#what-is-recorded.
func (c *Change) Each(in []In) {
	if c.err == nil && len(in) == 0 {
		c.err = errors.New("audit: recorded in no organisation")
	}
	c.each = in
}

// Then records a further operation in the same transaction, after this one, described by the
// Change it returns: connecting Claude again ends the earlier connection, recorded as
// disconnected. Its records are written, or rolled back, with this one's.
func (c *Change) Then(op Operation) *Change {
	next := &Change{}
	if c.err == nil && op.Action == "" {
		c.err = ErrNoAction
	}
	c.then = append(c.then, followUp{op: op, change: next})
	return next
}

// ActedBy sets the user who acted when the operation itself establishes who that is, as signing
// in does; it overrides Operation.UserID.
func (c *Change) ActedBy(userID pgtype.UUID) {
	c.actedBy = userID
}

// ActedIn sets the organisation acted in when the operation itself creates it, as registering
// an organisation does; it overrides Operation.OrgID.
func (c *Change) ActedIn(orgID pgtype.UUID) {
	c.actedIn = orgID
}

// ActedAs sets the employee the user acted as when the operation itself creates them, as
// registering an organisation does with its founder; it overrides Operation.Actor.EmployeeID.
func (c *Change) ActedAs(employeeID pgtype.UUID) {
	c.actedAs = employeeID
}

// ViaPlatformRole marks that a right the operation needed came only from a platform role, when
// that is known only inside it, as with the rights of a role being given; it adds to
// Operation.Actor.ViaPlatformRole and never clears it.
func (c *Change) ViaPlatformRole() {
	c.viaPlatform = true
}

// Target names the row the operation is about.
func (c *Change) Target(table string, id pgtype.UUID) {
	c.check(table, id)
	c.targetType = table
	c.targetID = id
}

// Created records a new row: it has only after.
func (c *Change) Created(table string, id pgtype.UUID, after Fields) {
	c.check(table, id)
	c.put(&c.after, key(table, id), after)
}

// Updated records a changed row. Only the fields whose values differ are kept, in before and
// after both; a row with no field changed is not recorded. A field given on one side only counts
// as null on the other. A row created in the same operation stays a created one: its after takes what
// changed, as it stands at the end.
func (c *Change) Updated(table string, id pgtype.UUID, before, after Fields) error {
	c.check(table, id)
	names := map[string]bool{}
	for name := range before {
		names[name] = true
	}
	for name := range after {
		names[name] = true
	}
	b, a := Fields{}, Fields{}
	for name := range names {
		oldValue, newValue := before[name], after[name]
		same, err := equal(oldValue, newValue)
		if err != nil {
			return fmt.Errorf("audit: compare %s.%s: %w", table, name, err)
		}
		if !same {
			b[name] = oldValue
			a[name] = newValue
		}
	}
	if len(a) == 0 {
		return nil
	}
	k := key(table, id)
	if created, ok := c.after[k]; ok {
		if _, had := c.before[k]; !had {
			merged := make(Fields, len(created)+len(a))
			for name, v := range created {
				merged[name] = v
			}
			for name, v := range a {
				merged[name] = v
			}
			c.put(&c.after, k, merged)
			return nil
		}
	}
	c.put(&c.before, k, b)
	c.put(&c.after, k, a)
	return nil
}

// Deleted records a removed row: it has only before.
func (c *Change) Deleted(table string, id pgtype.UUID, before Fields) {
	c.check(table, id)
	c.put(&c.before, key(table, id), before)
}

// check keeps the first row named without a table or an id; Write then refuses the operation.
func (c *Change) check(table string, id pgtype.UUID) {
	if c.err == nil && (table == "" || !id.Valid) {
		c.err = fmt.Errorf("audit: a row of %q named without an id", table)
	}
}

func (c *Change) put(m *map[string]Fields, k string, f Fields) {
	if *m == nil {
		*m = map[string]Fields{}
	}
	if f == nil {
		f = Fields{}
	}
	(*m)[k] = f
}

// key is <table>/<id>, the key of a row in before and after.
func key(table string, id pgtype.UUID) string {
	return table + "/" + uuidString(id)
}

func uuidString(id pgtype.UUID) string {
	b := id.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// equal compares two values as they would be written to the log.
func equal(a, b any) (bool, error) {
	ja, err := json.Marshal(a)
	if err != nil {
		return false, err
	}
	jb, err := json.Marshal(b)
	if err != nil {
		return false, err
	}
	return string(ja) == string(jb), nil
}

// payload is everything about the operation that is not a column.
type payload struct {
	Actor     Actor             `json:"actor"`
	PointID   pgtype.UUID       `json:"point_id"`
	RequestID string            `json:"request_id"`
	Request   any               `json:"request"`
	Before    map[string]Fields `json:"before,omitempty"`
	After     map[string]Fields `json:"after,omitempty"`
}

// Beginner starts a transaction; *pgxpool.Pool is one.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// ErrNoAction is returned by Write when the operation names no action.
var ErrNoAction = errors.New("audit: the operation has no action")

// Write runs one write operation in one transaction together with its record. fn makes the
// change in tx and describes it in the Change it is given. If fn fails, or the record cannot be
// written, everything is rolled back: a change is never left without its record, and a record
// never outlives its change. One call writes exactly one record, however many rows changed.
func Write(ctx context.Context, conn Beginner, op Operation,
	fn func(ctx context.Context, tx pgx.Tx, change *Change) error) (err error) {
	if op.Action == "" {
		return ErrNoAction
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("audit: begin: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	var change Change
	if err = fn(ctx, tx, &change); err != nil {
		return err
	}
	if err = writeRecords(ctx, tx, op, &change); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("audit: commit: %w", err)
	}
	return nil
}

// writeRecords writes the operation's records — one, or one for each organisation of Each — then those
// of the operations that follow it.
func writeRecords(ctx context.Context, tx pgx.Tx, op Operation, change *Change) error {
	if change.err != nil {
		return change.err
	}
	if len(change.each) == 0 {
		if err := record(ctx, tx, op, change); err != nil {
			return err
		}
	}
	for _, in := range change.each {
		one := op
		one.OrgID = in.OrgID
		one.Actor.EmployeeID = in.EmployeeID
		if err := record(ctx, tx, one, change); err != nil {
			return err
		}
	}
	for _, f := range change.then {
		if err := writeRecords(ctx, tx, f.op, f.change); err != nil {
			return err
		}
	}
	return nil
}

func record(ctx context.Context, tx pgx.Tx, op Operation, change *Change) error {
	if change.viaPlatform {
		op.Actor.ViaPlatformRole = true
	}
	if change.actedAs.Valid {
		op.Actor.EmployeeID = change.actedAs
	}
	body, err := json.Marshal(payload{
		Actor:     op.Actor,
		PointID:   op.PointID,
		RequestID: op.RequestID,
		Request:   op.Request,
		Before:    change.before,
		After:     change.after,
	})
	if err != nil {
		return fmt.Errorf("audit: payload: %w", err)
	}
	userID := op.UserID
	if change.actedBy.Valid {
		userID = change.actedBy
	}
	orgID := op.OrgID
	if change.actedIn.Valid {
		orgID = change.actedIn
	}
	err = db.New(tx).InsertAuditRecord(ctx, db.InsertAuditRecordParams{
		OrgID:      orgID,
		UserID:     userID,
		Action:     op.Action,
		TargetType: pgtype.Text{String: change.targetType, Valid: change.targetType != ""},
		TargetID:   change.targetID,
		Payload:    body,
	})
	if err != nil {
		return fmt.Errorf("audit: write record: %w", err)
	}
	return nil
}
