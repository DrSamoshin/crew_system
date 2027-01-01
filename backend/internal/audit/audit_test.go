package audit

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
)

func uuid(s string) pgtype.UUID {
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		panic(err)
	}
	return id
}

var (
	userID     = uuid("00000000-0000-0000-0000-0000000000a1")
	orgID      = uuid("00000000-0000-0000-0000-0000000000a2")
	employeeID = uuid("00000000-0000-0000-0000-0000000000a3")
	pointID    = uuid("00000000-0000-0000-0000-0000000000a4")
	deviceID   = uuid("00000000-0000-0000-0000-0000000000a5")
	newUserID  = uuid("00000000-0000-0000-0000-0000000000b1")
)

func TestActorJSONHoldsOnlyItsKind(t *testing.T) {
	for _, c := range []struct {
		actor Actor
		want  string
	}{
		{Actor{Kind: ActorUser, EmployeeID: employeeID},
			`{"kind":"user","employee_id":"00000000-0000-0000-0000-0000000000a3","via_platform_role":false}`},
		{Actor{Kind: ActorUser, ViaPlatformRole: true},
			`{"kind":"user","employee_id":null,"via_platform_role":true}`},
		{Actor{Kind: ActorDevice, DeviceID: deviceID},
			`{"kind":"device","device_id":"00000000-0000-0000-0000-0000000000a5"}`},
		{Actor{Kind: ActorSystem}, `{"kind":"system"}`},
	} {
		got, err := json.Marshal(c.actor)
		if err != nil {
			t.Fatalf("Marshal(%+v): %v", c.actor, err)
		}
		if string(got) != c.want {
			t.Errorf("Marshal(%+v) = %s, want %s", c.actor, got, c.want)
		}
	}
	if _, err := json.Marshal(Actor{}); err == nil {
		t.Error("an actor with no kind was marshalled")
	}
}

func TestChangeKeysRowsByTableAndID(t *testing.T) {
	var c Change
	c.Created("users", newUserID, Fields{"display_name": "Ann"})
	if err := c.Updated("organisations", orgID,
		Fields{"name": "Old", "description": "same"},
		Fields{"name": "New", "description": "same"}); err != nil {
		t.Fatalf("Updated: %v", err)
	}
	c.Deleted("sessions", userID, Fields{"revoked_at": nil})

	wantAfter := map[string]Fields{
		"users/00000000-0000-0000-0000-0000000000b1":         {"display_name": "Ann"},
		"organisations/00000000-0000-0000-0000-0000000000a2": {"name": "New"},
	}
	wantBefore := map[string]Fields{
		"organisations/00000000-0000-0000-0000-0000000000a2": {"name": "Old"},
		"sessions/00000000-0000-0000-0000-0000000000a1":      {"revoked_at": nil},
	}
	if !reflect.DeepEqual(c.after, wantAfter) {
		t.Errorf("after = %v, want %v", c.after, wantAfter)
	}
	if !reflect.DeepEqual(c.before, wantBefore) {
		t.Errorf("before = %v, want %v", c.before, wantBefore)
	}
}

func TestUpdatedComparesFieldsOfBothSides(t *testing.T) {
	var c Change
	if err := c.Updated("organisations", orgID,
		Fields{"description": "gone"}, Fields{"name": "New"}); err != nil {
		t.Fatalf("Updated: %v", err)
	}
	k := "organisations/00000000-0000-0000-0000-0000000000a2"
	wantBefore := Fields{"description": "gone", "name": nil}
	wantAfter := Fields{"description": nil, "name": "New"}
	if !reflect.DeepEqual(c.before[k], wantBefore) || !reflect.DeepEqual(c.after[k], wantAfter) {
		t.Errorf("before = %v, after = %v, want %v and %v", c.before[k], c.after[k], wantBefore, wantAfter)
	}
}

// A row created and then changed in one operation stays a created one, as it stands at the end.
func TestUpdatedARowJustCreated(t *testing.T) {
	var c Change
	id := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	created := Fields{"status": "open", "number": 1}
	c.Created("orders", id, created)
	if err := c.Updated("orders", id, Fields{"status": "open"}, Fields{"status": "completed"}); err != nil {
		t.Fatal(err)
	}
	if len(c.before) != 0 || len(c.after) != 1 {
		t.Fatalf("before = %v, after = %v", c.before, c.after)
	}
	for _, f := range c.after {
		if f["status"] != "completed" || f["number"] != 1 {
			t.Errorf("after = %v", f)
		}
	}
	if created["status"] != "open" {
		t.Errorf("the fields given were changed: %v", created)
	}
}

func TestWriteRefusesARowWithoutAnID(t *testing.T) {
	pool := fixture(t)
	err := Write(context.Background(), pool, operation, func(_ context.Context, _ pgx.Tx, c *Change) error {
		c.Created("users", pgtype.UUID{}, Fields{"display_name": "Ann"})
		return nil
	})
	if err == nil {
		t.Fatal("Write accepted a row named without an id")
	}
	if n := count(t, pool, "SELECT count(*) FROM audit_records"); n != 0 {
		t.Errorf("records = %d, want 0", n)
	}
}

func TestUpdatedWithNothingChangedRecordsNoRow(t *testing.T) {
	var c Change
	if err := c.Updated("organisations", orgID, Fields{"name": "Same"}, Fields{"name": "Same"}); err != nil {
		t.Fatalf("Updated: %v", err)
	}
	if c.before != nil || c.after != nil {
		t.Errorf("before = %v, after = %v, want neither", c.before, c.after)
	}
}

func TestWriteRefusesAnOperationWithNoAction(t *testing.T) {
	err := Write(context.Background(), nil, Operation{},
		func(context.Context, pgx.Tx, *Change) error { return nil })
	if !errors.Is(err, ErrNoAction) {
		t.Errorf("Write() error = %v, want %v", err, ErrNoAction)
	}
}

// fixture inserts the acting user and the organisation acted in.
func fixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.New(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, created_at, updated_at)
		VALUES ($1, 'Admin', now(), now())`, userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO organisations (id, name, created_at, updated_at)
		VALUES ($1, 'Old', now(), now())`, orgID); err != nil {
		t.Fatalf("insert organisation: %v", err)
	}
	return pool
}

type stored struct {
	OrgID      pgtype.UUID
	UserID     pgtype.UUID
	Action     string
	TargetType pgtype.Text
	TargetID   pgtype.UUID
	Payload    map[string]any
}

func records(t *testing.T, pool *pgxpool.Pool) []stored {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT org_id, user_id, action, target_type,
		target_id, payload FROM audit_records ORDER BY occurred_at`)
	if err != nil {
		t.Fatalf("records: %v", err)
	}
	defer rows.Close()
	var out []stored
	for rows.Next() {
		var r stored
		var p []byte
		if err := rows.Scan(&r.OrgID, &r.UserID, &r.Action, &r.TargetType, &r.TargetID, &p); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if err := json.Unmarshal(p, &r.Payload); err != nil {
			t.Fatalf("payload: %v", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("records: %v", err)
	}
	return out
}

func count(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

var operation = Operation{
	Action:    "renameOrganisation",
	OrgID:     orgID,
	UserID:    userID,
	Actor:     Actor{Kind: ActorUser, EmployeeID: employeeID},
	PointID:   pointID,
	RequestID: "req-1",
	Request:   map[string]any{"name": "New"},
}

// renameAndCreate changes two rows: one updated, one created.
func renameAndCreate(ctx context.Context, tx pgx.Tx, c *Change) error {
	if _, err := tx.Exec(ctx, "UPDATE organisations SET name = 'New', updated_at = now() WHERE id = $1",
		orgID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO users (id, display_name, created_at, updated_at)
		VALUES ($1, 'Ann', now(), now())`, newUserID); err != nil {
		return err
	}
	c.Target("organisations", orgID)
	if err := c.Updated("organisations", orgID,
		Fields{"name": "Old", "is_active": true}, Fields{"name": "New", "is_active": true}); err != nil {
		return err
	}
	c.Created("users", newUserID, Fields{"display_name": "Ann"})
	return nil
}

func TestWriteRecordsOneRecordInTheSameTransaction(t *testing.T) {
	pool := fixture(t)
	if err := Write(context.Background(), pool, operation, renameAndCreate); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got := records(t, pool)
	if len(got) != 1 {
		t.Fatalf("records = %d, want exactly 1 for one operation changing two rows", len(got))
	}
	r := got[0]
	if r.Action != "renameOrganisation" || r.OrgID != orgID || r.UserID != userID {
		t.Errorf("action %q, org %v, user %v", r.Action, r.OrgID, r.UserID)
	}
	if r.TargetType.String != "organisations" || r.TargetID != orgID {
		t.Errorf("target = %v/%v, want organisations/%v", r.TargetType, r.TargetID, orgID)
	}

	wantPayload := map[string]any{
		"actor": map[string]any{
			"kind": "user", "employee_id": "00000000-0000-0000-0000-0000000000a3",
			"via_platform_role": false,
		},
		"point_id":   "00000000-0000-0000-0000-0000000000a4",
		"request_id": "req-1",
		"request":    map[string]any{"name": "New"},
		"before": map[string]any{
			"organisations/00000000-0000-0000-0000-0000000000a2": map[string]any{"name": "Old"},
		},
		"after": map[string]any{
			"organisations/00000000-0000-0000-0000-0000000000a2": map[string]any{"name": "New"},
			"users/00000000-0000-0000-0000-0000000000b1":         map[string]any{"display_name": "Ann"},
		},
	}
	if !reflect.DeepEqual(r.Payload, wantPayload) {
		t.Errorf("payload =\n%v\nwant\n%v", r.Payload, wantPayload)
	}
	if n := count(t, pool, "SELECT count(*) FROM organisations WHERE name = 'New'"); n != 1 {
		t.Error("the change was not committed")
	}
}

func TestWriteRolledBackLeavesNoRecord(t *testing.T) {
	pool := fixture(t)
	failure := errors.New("refused")
	err := Write(context.Background(), pool, operation, func(ctx context.Context, tx pgx.Tx, c *Change) error {
		if err := renameAndCreate(ctx, tx, c); err != nil {
			return err
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("Write() error = %v, want %v", err, failure)
	}
	if n := count(t, pool, "SELECT count(*) FROM audit_records"); n != 0 {
		t.Errorf("records = %d after a rolled-back change, want 0", n)
	}
	if n := count(t, pool, "SELECT count(*) FROM organisations WHERE name = 'New'"); n != 0 {
		t.Error("the change survived its rollback")
	}
}

func TestWriteWithoutItsRecordLeavesNoChange(t *testing.T) {
	pool := fixture(t)
	op := operation
	op.OrgID = uuid("00000000-0000-0000-0000-0000000000ff") // no such organisation
	if err := Write(context.Background(), pool, op, renameAndCreate); err == nil {
		t.Fatal("Write succeeded although its record could not be written")
	}
	if n := count(t, pool, "SELECT count(*) FROM organisations WHERE name = 'New'"); n != 0 {
		t.Error("the change was committed without its record")
	}
	if n := count(t, pool, "SELECT count(*) FROM users WHERE id = $1", newUserID); n != 0 {
		t.Error("a created row was committed without its record")
	}
}

func TestPlatformAndSystemOperationsHaveNoOrganisation(t *testing.T) {
	pool := fixture(t)
	op := Operation{Action: "adminGrant", Actor: Actor{Kind: ActorSystem}}
	err := Write(context.Background(), pool, op, func(_ context.Context, _ pgx.Tx, c *Change) error {
		c.Target("users", userID)
		return nil
	})
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	got := records(t, pool)
	if len(got) != 1 {
		t.Fatalf("records = %d, want 1", len(got))
	}
	r := got[0]
	if r.OrgID.Valid || r.UserID.Valid {
		t.Errorf("org %v, user %v, want both null", r.OrgID, r.UserID)
	}
	if r.Payload["point_id"] != nil || r.Payload["request"] != nil {
		t.Errorf("point_id %v, request %v, want null", r.Payload["point_id"], r.Payload["request"])
	}
	if _, ok := r.Payload["before"]; ok {
		t.Error("before present although no row changed")
	}
}

func TestActedBySetsTheRecordsUser(t *testing.T) {
	pool := fixture(t)
	op := Operation{Action: "signInCallback", Actor: Actor{Kind: ActorUser}}
	err := Write(context.Background(), pool, op, func(_ context.Context, _ pgx.Tx, c *Change) error {
		c.ActedBy(userID)
		c.Target("users", userID)
		return nil
	})
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	got := records(t, pool)
	if len(got) != 1 || got[0].UserID != userID {
		t.Fatalf("records = %+v, want one by %v", got, userID)
	}
}

func TestActedInSetsTheRecordsOrganisation(t *testing.T) {
	pool := fixture(t)
	op := Operation{Action: "acceptRegistrationInvitation", UserID: userID, Actor: Actor{Kind: ActorUser}}
	err := Write(context.Background(), pool, op, func(_ context.Context, _ pgx.Tx, c *Change) error {
		c.ActedIn(orgID)
		c.Target("organisations", orgID)
		return nil
	})
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if got := records(t, pool); len(got) != 1 || got[0].OrgID != orgID {
		t.Fatalf("records = %+v, want one in %v", got, orgID)
	}
}

func TestEachRecordsTheOperationInEveryOrganisation(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	otherOrg := uuid("00000000-0000-0000-0000-0000000000c2")
	otherEmployee := uuid("00000000-0000-0000-0000-0000000000c3")
	if _, err := pool.Exec(ctx, `INSERT INTO organisations (id, name, created_at, updated_at)
		VALUES ($1, 'Other', now(), now())`, otherOrg); err != nil {
		t.Fatal(err)
	}
	op := Operation{Action: "allowClaude", UserID: userID, Actor: Actor{Kind: ActorUser}, RequestID: "req-2"}
	err := Write(ctx, pool, op, func(_ context.Context, _ pgx.Tx, c *Change) error {
		c.Target("users", newUserID)
		c.Each([]In{{OrgID: orgID, EmployeeID: employeeID}, {OrgID: otherOrg, EmployeeID: otherEmployee}})
		ended := c.Then(Operation{Action: "claudeDisconnected", UserID: userID, Actor: Actor{Kind: ActorUser}})
		ended.Target("users", userID)
		ended.Each([]In{{OrgID: otherOrg, EmployeeID: otherEmployee}})
		return nil
	})
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	got := records(t, pool)
	if len(got) != 3 {
		t.Fatalf("records = %d, want 2 for the operation and 1 for the one that follows", len(got))
	}
	// One transaction, one occurred_at: the records are told apart by action, not by order.
	byOrg := map[pgtype.UUID]string{}
	var ended []stored
	for _, r := range got {
		if r.Action == "claudeDisconnected" {
			ended = append(ended, r)
			continue
		}
		if r.Action != "allowClaude" || r.UserID != userID {
			t.Errorf("record %+v", r)
		}
		byOrg[r.OrgID] = r.Payload["actor"].(map[string]any)["employee_id"].(string)
	}
	if len(byOrg) != 2 || byOrg[orgID] != "00000000-0000-0000-0000-0000000000a3" ||
		byOrg[otherOrg] != "00000000-0000-0000-0000-0000000000c3" {
		t.Errorf("organisations and employees = %v", byOrg)
	}
	if len(ended) != 1 || ended[0].OrgID != otherOrg {
		t.Errorf("follow-up = %+v", ended)
	}
}

func TestEachInNoOrganisationIsRefused(t *testing.T) {
	pool := fixture(t)
	err := Write(context.Background(), pool, operation, func(_ context.Context, _ pgx.Tx, c *Change) error {
		c.Each(nil)
		return nil
	})
	if err == nil {
		t.Fatal("Write accepted an operation recorded in no organisation")
	}
	if n := count(t, pool, "SELECT count(*) FROM audit_records"); n != 0 {
		t.Errorf("records = %d, want 0", n)
	}
}
