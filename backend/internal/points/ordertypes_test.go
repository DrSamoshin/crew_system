package points

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// A point's order types (#795). See docs/operations/points/capabilities.md.

func TestOrderTypesAreSetWhenAPointIsCreatedAndRead(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	p, err := Create(ctx, pool, load(t, pool, editor), Draft{Name: "Kitchen", Timezone: "Europe/Vilnius",
		OpensOn: day("2027-02-01"), Hours: weekdays, Types: &OrderTypes{ToStock: true}}, now)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if p.Types == nil || *p.Types != (OrderTypes{ToStock: true}) {
		t.Errorf("created types = %+v", p.Types)
	}
	var payload string
	if err := pool.QueryRow(ctx, `SELECT payload::text FROM audit_records WHERE action = $1`,
		ActionCreatePoint).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"orders_to_stock": true`, `"orders_on_site": false`, `"name": "Kitchen"`} {
		if !strings.Contains(payload, want) {
			t.Errorf("the audit record lacks %s: %s", want, payload)
		}
	}

	// Read with org.points.view every point answers them; a point made before them has all off.
	list, err := List(ctx, pool, load(t, pool, viewer), now)
	if err != nil {
		t.Fatal(err)
	}
	if err := WithOrderTypes(ctx, pool, list, false); err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		want := OrderTypes{}
		if p.Name == "Kitchen" {
			want = OrderTypes{ToStock: true}
		}
		if p.Types == nil || *p.Types != want {
			t.Errorf("%s types = %+v, want %+v", p.Name, p.Types, want)
		}
	}
	// Without org.points.view they are not answered.
	seen, err := List(ctx, pool, load(t, pool, barista), now)
	if err != nil {
		t.Fatal(err)
	}
	if err := WithOrderTypes(ctx, pool, seen, false); err != nil {
		t.Fatal(err)
	}
	for _, p := range seen {
		if p.Types != nil {
			t.Errorf("a barista reads the types of %s", p.Name)
		}
	}
}

func TestOrderTypesChangeOnTheCardAndAnOpenOrderKeepsItsType(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	change := func(types *OrderTypes) (Point, error) {
		return Update(ctx, pool, s, uuid(t, mira), Change{Name: "Mira", Address: "Mira 1",
			Timezone: "Europe/Vilnius", OpensOn: day("2026-01-01"), Types: types}, now)
	}
	p, err := change(&OrderTypes{OnSite: true, Takeaway: true, ToStock: true})
	if err != nil || p.Types == nil || !p.Types.ToStock || !p.Types.OnSite {
		t.Fatalf("set = %+v %v", p.Types, err)
	}
	// Without types the card leaves them as they are.
	if _, err := change(nil); err != nil {
		t.Fatal(err)
	}
	var onSite, toStock bool
	if err := pool.QueryRow(ctx, `SELECT orders_on_site, orders_to_stock FROM points WHERE id = $1`,
		mira).Scan(&onSite, &toStock); err != nil || !onSite || !toStock {
		t.Errorf("after a change without types: %v %v %v", onSite, toStock, err)
	}
	// An open order to stock keeps the type on, and is named.
	if _, err := pool.Exec(ctx, `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
		created_at, updated_at) VALUES (gen_random_uuid(), $1, 3, '2026-12-14', 'to_stock', 'point', 'open', now(),
		now())`, mira); err != nil {
		t.Fatal(err)
	}
	_, err = change(&OrderTypes{OnSite: true, Takeaway: true})
	var open *OpenOrderError
	if !errors.As(err, &open) || !errors.Is(err, ErrOrderOpen) || open.Type != OrderToStock || open.Number != 3 ||
		open.OccurredOn.Format("2006-01-02") != "2026-12-14" {
		t.Fatalf("turning to stock off with an open order: %v", err)
	}
	// Other types still change.
	if p, err := change(&OrderTypes{ToStock: true}); err != nil || p.Types.OnSite || !p.Types.ToStock {
		t.Errorf("turning on site off = %+v %v", p.Types, err)
	}
	// Completed, the order is in the way no longer.
	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 'completed'`); err != nil {
		t.Fatal(err)
	}
	if p, err := change(&OrderTypes{}); err != nil || p.Types.ToStock {
		t.Errorf("turning to stock off after the order = %+v %v", p.Types, err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE action = $1
		AND payload::text LIKE '%"orders_%'`, ActionUpdatePoint).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("audit records with the types = %d, want 3", n)
	}
	// Changing them needs org.points.edit.
	if _, err := Update(ctx, pool, load(t, pool, viewer), uuid(t, mira), Change{Name: "Mira", Address: "Mira 1",
		Timezone: "Europe/Vilnius", OpensOn: day("2026-01-01"), Types: &OrderTypes{}}, now); err == nil {
		t.Error("a viewer changed the types")
	}
}

// The order type Shipment (#937): with the shipments feature it is set when a point is created and on its
// card, answered, recorded, and kept on while an order to ship is open, named; a change that does not give
// it leaves it as it is. Without the feature it is neither read nor written.
func TestOrderTypeShipment(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := load(t, pool, editor)
	yes, no := true, false
	p, err := Create(ctx, pool, s, Draft{Name: "Kitchen", Timezone: "Europe/Vilnius", OpensOn: day("2027-02-01"),
		Hours: weekdays, Types: &OrderTypes{ToStock: true, Shipment: &yes}}, now)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if p.Types == nil || !p.Types.Equal(OrderTypes{ToStock: true, Shipment: &yes}) {
		t.Errorf("created types = %+v", p.Types)
	}
	var payload string
	if err := pool.QueryRow(ctx, `SELECT payload::text FROM audit_records WHERE action = $1`,
		ActionCreatePoint).Scan(&payload); err != nil || !strings.Contains(payload, `"orders_shipment": true`) {
		t.Errorf("the audit record of the new point: %s %v", payload, err)
	}
	list, err := List(ctx, pool, load(t, pool, viewer), now)
	if err != nil {
		t.Fatal(err)
	}
	if err := WithOrderTypes(ctx, pool, list, true); err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		if p.Types == nil || p.Types.Shipment == nil || *p.Types.Shipment != (p.Name == "Kitchen") {
			t.Errorf("%s types = %+v", p.Name, p.Types)
		}
	}
	// Without the feature it is not read.
	if err := WithOrderTypes(ctx, pool, list, false); err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		if p.Types == nil || p.Types.Shipment != nil {
			t.Errorf("%s answers shipment without the feature: %+v", p.Name, p.Types)
		}
	}

	shipment := func() bool {
		t.Helper()
		var on bool
		if err := pool.QueryRow(ctx, `SELECT orders_shipment FROM points WHERE id = $1`, mira).Scan(&on); err != nil {
			t.Fatal(err)
		}
		return on
	}
	change := func(types *OrderTypes, shipments bool) (Point, error) {
		return Update(ctx, pool, s, uuid(t, mira), Change{Name: "Mira", Address: "Mira 1",
			Timezone: "Europe/Vilnius", OpensOn: day("2026-01-01"), Types: types, Shipments: shipments}, now)
	}
	if p, err := change(&OrderTypes{OnSite: true, Shipment: &yes}, true); err != nil || p.Types.Shipment == nil ||
		!*p.Types.Shipment || !shipment() {
		t.Fatalf("turning shipment on = %+v %v", p.Types, err)
	}
	// Not given, it stays on, and is answered.
	if p, err := change(&OrderTypes{OnSite: true, ToStock: true}, true); err != nil || p.Types.Shipment == nil ||
		!*p.Types.Shipment || !shipment() {
		t.Errorf("a change without shipment = %+v %v", p.Types, err)
	}
	// Without the feature it is neither written nor answered.
	if p, err := change(&OrderTypes{OnSite: true, Shipment: &no}, false); err != nil || p.Types.Shipment != nil ||
		!shipment() {
		t.Errorf("a change without the feature = %+v %v", p.Types, err)
	}
	// An open order to ship keeps it on, and is named.
	if _, err := pool.Exec(ctx, `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
		customer_point_id, needed_on, created_at, updated_at) VALUES (gen_random_uuid(), $1, 4, '2026-12-15',
		'shipment', 'point', 'open', $2, '2026-12-16', now(), now())`, mira, harbour); err != nil {
		t.Fatal(err)
	}
	_, err = change(&OrderTypes{OnSite: true, Shipment: &no}, true)
	var open *OpenOrderError
	if !errors.As(err, &open) || open.Type != OrderShipment || open.Number != 4 ||
		open.OccurredOn.Format("2006-01-02") != "2026-12-15" || !shipment() {
		t.Fatalf("turning shipment off with an open order: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 'cancelled'`); err != nil {
		t.Fatal(err)
	}
	if p, err := change(&OrderTypes{OnSite: true, Shipment: &no}, true); err != nil || p.Types.Shipment == nil ||
		*p.Types.Shipment || shipment() {
		t.Errorf("turning shipment off after the order = %+v %v", p.Types, err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_records WHERE action = $1
		AND payload::text LIKE '%"orders_shipment"%'`, ActionUpdatePoint).Scan(&n); err != nil {
		t.Fatal(err)
	}
	// Only what changed is recorded: on, then off.
	if n != 2 {
		t.Errorf("audit records with shipment = %d, want 2", n)
	}
}
