package stock

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Requests between points (#806, #924), answered by the asked point in Sales (#1369). See
// docs/operations/transfers/requests.md.

// acceptAsAsked accepts a request with an order of exactly what was asked, and answers the request as it then is.
func acceptAsAsked(ctx context.Context, t *testing.T, pool *pgxpool.Pool, s *access.Subject, pointID,
	requestID pgtype.UUID, at time.Time) Request {
	t.Helper()
	q := db.New(pool)
	r, err := readRequest(ctx, q, requestID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AcceptRequest(ctx, pool, s, pointID, requestID, draftAsAsked(r), at); err != nil {
		t.Fatalf("accepting: %v", err)
	}
	if r, err = readRequest(ctx, q, requestID); err != nil || r.Status != RequestAccepted || !r.OrderID.Valid {
		t.Fatalf("accepted = %+v %v", r, err)
	}
	return r
}

// draftAsAsked is the order of a request with what was asked and nothing changed.
func draftAsAsked(r Request) RequestOrderDraft {
	d := RequestOrderDraft{Seen: r.UpdatedAt, NeededOn: r.NeededOn, Comment: r.Comment}
	for _, l := range r.Lines {
		d.Lines = append(d.Lines, ShipLineDraft{ProductID: l.ProductID, Quantity: l.Quantity, Unit: l.BaseUnit})
	}
	return d
}

func TestAPointAsksAnotherForGoods(t *testing.T) {
	pool := fixture(t)
	ctx := WithSales(context.Background())
	// Soho ships, and the croissant has a recipe, so an order makes what is not in stock.
	toStock(t, pool)
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_shipment = true WHERE id = $1`, soho); err != nil {
		t.Fatal(err)
	}
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Tomas", "point.stock.edit")
	reader := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.stock.view")
	seller := withRights(t, pool, "00000000-0000-0000-0000-0000000000fc", "Ieva", "point.sales.edit")
	watcher := withRights(t, pool, "00000000-0000-0000-0000-0000000000fd", "Lina", "point.sales.view")
	asking, asked := uuid(t, mira), uuid(t, soho)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	tomorrow := day("2026-12-28")

	r, err := CreateRequest(ctx, pool, s, asking, asked, RequestDraft{NeededOn: tomorrow, Comment: "For the morning",
		Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "30", Unit: "pcs"},
			{ProductID: flour, Quantity: "2.5", Unit: "kg"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != RequestNew || r.AskedByName != "Tomas" || r.FromRestock || r.PointID != asked || r.PointName != "Soho" ||
		r.CustomerPointID != asking || r.CustomerPointName != "Mira" ||
		r.NeededOn.Format(time.DateOnly) != "2026-12-28" || r.Comment != "For the morning" || r.OrderID.Valid {
		t.Errorf("the request = %+v", r)
	}
	// Lines by name, in the base unit.
	if len(r.Lines) != 2 || r.Lines[0].Name != "Croissant" || r.Lines[0].Quantity != "30.0000" ||
		r.Lines[1].Name != "flour" || r.Lines[1].Quantity != "2500.0000" || r.Lines[1].BaseUnit != "g" {
		t.Errorf("the lines = %+v", r.Lines)
	}

	// The asking point lists it in Stock, the asked one in Sales, each with its own right.
	from, err := Requests(ctx, pool, reader, asking, false, now)
	if err != nil || len(from) != 1 || from[0].ID != r.ID {
		t.Errorf("Mira's requests = %+v %v", from, err)
	}
	if got, err := Requests(ctx, pool, reader, asked, true, now); err != nil || len(got) != 0 {
		t.Errorf("what others ask of Soho stands in its Stock: %+v %v", got, err)
	}
	to, err := SaleRequests(ctx, pool, watcher, asked, false, now)
	if err != nil || len(to) != 1 || to[0].ID != r.ID || to[0].CustomerPointName != "Mira" {
		t.Errorf("what is asked of Soho = %+v %v", to, err)
	}
	if got, err := SaleRequests(ctx, pool, watcher, asking, false, now); err != nil || len(got) != 0 {
		t.Errorf("what Mira asks stands in its Sales: %+v %v", got, err)
	}
	if _, err := Requests(ctx, pool, watcher, asking, false, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("listed in Stock with sales.view: %v", err)
	}
	if _, err := SaleRequests(ctx, pool, s, asked, false, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("listed in Sales with stock.edit: %v", err)
	}

	// What a request refuses.
	long := strings.Repeat("я", 501)
	for name, c := range map[string]struct {
		asked string
		d     RequestDraft
		want  error
	}{
		"no line":       {soho, RequestDraft{NeededOn: tomorrow}, ErrRequestNoLines},
		"zero":          {soho, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "0", Unit: "pcs"}}}, ErrRequestQuantity},
		"five decimals": {soho, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "1.00001", Unit: "pcs"}}}, ErrRequestQuantity},
		"another unit":  {soho, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "1", Unit: "kg"}}}, ErrSupplyUnit},
		"not stored":    {soho, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: productID(t, pool, "Cappuccino"), Quantity: "1", Unit: "pcs"}}}, ErrRequestProduct},
		"hidden":        {soho, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: productID(t, pool, "Old cup"), Quantity: "1", Unit: "pcs"}}}, ErrRequestProduct},
		"twice": {soho, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"},
			{ProductID: croissant, Quantity: "2", Unit: "pcs"}}}, ErrRequestProductTwice},
		"long comment": {soho, RequestDraft{NeededOn: tomorrow, Comment: long, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, ErrRequestComment},
		"itself":       {mira, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, ErrRequestPoint},
		"closed":       {oldTown, RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, ErrRequestPoint},
		"unknown":      {"00000000-0000-0000-0000-00000000ffff", RequestDraft{NeededOn: tomorrow, Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}}, ErrRequestPoint},
	} {
		if _, err := CreateRequest(ctx, pool, s, asking, uuid(t, c.asked), c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	one := []RequestLineDraft{{ProductID: croissant, Quantity: "1", Unit: "pcs"}}
	if _, err := CreateRequest(ctx, pool, reader, asking, asked, RequestDraft{NeededOn: tomorrow, Lines: one}, now); err == nil {
		t.Error("asked with stock.view")
	}
	// Only a point with the order type Shipment is asked.
	if _, err := CreateRequest(ctx, pool, s, asked, asking, RequestDraft{NeededOn: tomorrow, Lines: one}, now); !errors.Is(err,
		ErrOrderNotShipment) {
		t.Errorf("asked of a point that does not ship: %v", err)
	}

	// The asking point changes it while new; the asked point does not.
	changed, err := ChangeRequest(ctx, pool, s, asking, r.ID, RequestDraft{NeededOn: day("2026-12-29"),
		Comment: "By eight", Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "25", Unit: "pcs"}}}, now)
	if err != nil || len(changed.Lines) != 1 || changed.Lines[0].Quantity != "25.0000" || changed.Comment != "By eight" ||
		changed.NeededOn.Format(time.DateOnly) != "2026-12-29" {
		t.Fatalf("changed = %+v %v", changed, err)
	}
	if _, err := ChangeRequest(ctx, pool, s, asked, r.ID, RequestDraft{NeededOn: tomorrow, Lines: one}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("changed by the asked point: %v", err)
	}
	if _, err := CancelRequest(ctx, pool, s, asked, r.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("cancelled by the asked point: %v", err)
	}
	for name, who := range map[string]*access.Subject{"stock.edit": s, "sales.view": watcher} {
		if _, err := AcceptRequest(ctx, pool, who, asked, r.ID, draftAsAsked(changed), now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("accepted with %s: %v", name, err)
		}
		if _, err := DeclineRequest(ctx, pool, who, asked, r.ID, "", now); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("declined with %s: %v", name, err)
		}
	}
	for name, try := range map[string]func() error{
		"asked": func() error {
			_, err := CreateRequest(ctx, pool, seller, asking, asked, RequestDraft{NeededOn: tomorrow, Lines: one}, now)
			return err
		},
		"changed": func() error {
			_, err := ChangeRequest(ctx, pool, seller, asking, r.ID, RequestDraft{NeededOn: tomorrow, Lines: one}, now)
			return err
		},
		"cancelled": func() error { _, err := CancelRequest(ctx, pool, seller, asking, r.ID, now); return err },
	} {
		if err := try(); !errors.Is(err, access.ErrNotFound) {
			t.Errorf("%s with sales.edit: %v", name, err)
		}
	}
	if _, err := AcceptRequest(ctx, pool, seller, asking, r.ID, draftAsAsked(changed), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("accepted by the asking point: %v", err)
	}

	// Changed since it was seen, nothing is written.
	stale := changed
	if changed, err = ChangeRequest(ctx, pool, s, asking, r.ID, RequestDraft{NeededOn: day("2026-12-29"),
		Comment: "By seven", Lines: []RequestLineDraft{{ProductID: croissant, Quantity: "25", Unit: "pcs"}}},
		now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := AcceptRequest(ctx, pool, seller, asked, r.ID, draftAsAsked(stale), now); !errors.Is(err, ErrRequestChanged) {
		t.Errorf("accepted as it was before the change: %v", err)
	}
	// Nor with an order that cannot be written.
	empty := draftAsAsked(changed)
	empty.Lines = nil
	if _, err := AcceptRequest(ctx, pool, seller, asked, r.ID, empty, now); !errors.Is(err, ErrOrderNoLines) {
		t.Errorf("accepted with no line: %v", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM orders`); n != 0 {
		t.Errorf("%d orders written by refused requests", n)
	}
	if got, err := SaleRequests(ctx, pool, watcher, asked, false, now); err != nil || len(got) != 1 || got[0].Status != RequestNew {
		t.Errorf("after a refusal = %+v %v", got, err)
	}

	// Accepted with its order, which holds less than was asked and something besides, for another day; what was asked
	// stays as it was asked.
	d := RequestOrderDraft{Seen: changed.UpdatedAt, NeededOn: day("2026-12-30"), Comment: "In two boxes",
		Lines: []ShipLineDraft{{ProductID: croissant, Quantity: "20", Unit: "pcs"},
			{ProductID: flour, Quantity: "1", Unit: "kg"}}}
	order, err := AcceptRequest(ctx, pool, seller, asked, r.ID, d, now)
	if err != nil || order.Status != OrderOpen || order.Number != 1 || order.Type != OrderTypeShipment ||
		order.CustomerPointName != "Mira" || order.RequestID != r.ID || order.Comment != "In two boxes" ||
		order.NeededOn.Format(time.DateOnly) != "2026-12-30" || len(order.Lines) != 2 ||
		order.Lines[0].Planned != "20.0000" || order.Lines[0].Asked != "25.0000" || order.Lines[1].Asked != "" {
		t.Fatalf("the request's order = %+v %v", order, err)
	}
	for name, list := range map[string]func() ([]Request, error){
		"the asking point": func() ([]Request, error) { return Requests(ctx, pool, reader, asking, false, now) },
		"the asked point":  func() ([]Request, error) { return SaleRequests(ctx, pool, watcher, asked, true, now) },
	} {
		got, err := list()
		if err != nil || len(got) != 1 || got[0].Status != RequestAccepted || got[0].OrderID != order.ID ||
			got[0].OrderStatus != OrderOpen || got[0].Comment != "By seven" || len(got[0].Lines) != 1 ||
			got[0].Lines[0].Quantity != "25.0000" || len(got[0].OrderLines) != 2 ||
			got[0].OrderLines[0].Quantity != "20.0000" || got[0].OrderLines[1].Quantity != "1000.0000" {
			t.Errorf("accepted at %s = %+v %v", name, got, err)
		}
	}
	if got, err := SaleRequests(ctx, pool, watcher, asked, false, now); err != nil || len(got) != 0 {
		t.Errorf("still waiting once accepted = %+v %v", got, err)
	}
	if _, err := ChangeRequest(ctx, pool, s, asking, r.ID, RequestDraft{NeededOn: tomorrow, Lines: one}, now); !errors.Is(err, ErrRequestNotNew) {
		t.Errorf("changed once accepted: %v", err)
	}
	if _, err := CancelRequest(ctx, pool, s, asking, r.ID, now); !errors.Is(err, ErrRequestNotNew) {
		t.Errorf("cancelled once accepted: %v", err)
	}
	if _, err := AcceptRequest(ctx, pool, seller, asked, r.ID, d, now); !errors.Is(err, ErrRequestNotNew) {
		t.Errorf("accepted twice: %v", err)
	}
	if _, err := DeclineRequest(ctx, pool, seller, asked, r.ID, "", now); !errors.Is(err, ErrRequestNotDeclinable) {
		t.Errorf("declined with a live order: %v", err)
	}

	// Once its order is cancelled it stands among the new again, and is accepted or declined once more.
	if _, err := CancelOrder(ctx, pool, seller, asked, order.ID, true, now); err != nil {
		t.Fatal(err)
	}
	waiting, err := SaleRequests(ctx, pool, watcher, asked, false, now)
	if err != nil || len(waiting) != 1 || waiting[0].Status != RequestAccepted || waiting[0].OrderStatus != OrderCancelled ||
		len(waiting[0].OrderLines) != 0 {
		t.Fatalf("once its order is cancelled = %+v %v", waiting, err)
	}
	if got, err := SaleRequests(ctx, pool, watcher, asked, true, now); err != nil || len(got) != 0 {
		t.Errorf("among the accepted once its order is cancelled = %+v %v", got, err)
	}
	again, err := AcceptRequest(ctx, pool, seller, asked, r.ID, draftAsAsked(waiting[0]), now)
	if err != nil || again.ID == order.ID || again.Status != OrderOpen || again.Lines[0].Planned != "25.0000" {
		t.Fatalf("a new order = %+v %v", again, err)
	}
	if _, err := CancelOrder(ctx, pool, seller, asked, again.ID, true, now); err != nil {
		t.Fatal(err)
	}
	if _, err := DeclineRequest(ctx, pool, seller, asked, r.ID, strings.Repeat("я", 301), now); !errors.Is(err, ErrRequestDeclineReason) {
		t.Errorf("a long reason: %v", err)
	}
	declined, err := DeclineRequest(ctx, pool, seller, asked, r.ID, "No flour", now)
	if err != nil || declined.Status != RequestDeclined || declined.DeclineReason != "No flour" {
		t.Fatalf("declined = %+v %v", declined, err)
	}
	if _, err := DeclineRequest(ctx, pool, seller, asked, r.ID, "", now); !errors.Is(err, ErrRequestNotDeclinable) {
		t.Errorf("declined twice: %v", err)
	}

	// A new one is cancelled by the asking point, or declined without a reason.
	ask := func(on string) Request {
		t.Helper()
		got, err := CreateRequest(ctx, pool, s, asking, asked, RequestDraft{NeededOn: day(on), Lines: one}, now)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	second := ask("2026-12-28")
	if got, err := CancelRequest(ctx, pool, s, asking, second.ID, now); err != nil || got.Status != RequestCancelled {
		t.Errorf("cancelled = %+v %v", got, err)
	}
	if got, err := ReadSaleRequest(ctx, pool, watcher, asked, second.ID, now); err != nil || got.Status != RequestCancelled {
		t.Errorf("read by the asked point once cancelled = %+v %v", got, err)
	}
	if _, err := ReadSaleRequest(ctx, pool, watcher, asking, second.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("read in Sales of the asking point: %v", err)
	}
	if _, err := ReadSaleRequest(ctx, pool, s, asked, second.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("read in Sales with stock.edit: %v", err)
	}
	if _, err := CancelRequest(ctx, pool, s, asking, second.ID, now); !errors.Is(err, ErrRequestNotNew) {
		t.Errorf("cancelled twice: %v", err)
	}
	if _, err := AcceptRequest(ctx, pool, seller, asked, second.ID, draftAsAsked(second), now); !errors.Is(err, ErrRequestNotNew) {
		t.Errorf("accepted once cancelled: %v", err)
	}
	third := ask("2026-12-30")
	if got, err := DeclineRequest(ctx, pool, seller, asked, third.ID, "", now); err != nil || got.Status != RequestDeclined ||
		got.DeclineReason != "" {
		t.Errorf("declined without a reason = %+v %v", got, err)
	}
	fourth, fifth := ask("2026-12-31"), ask("2026-12-28")

	// What the asking point sees: open ones by the day they are needed, then with closed the others, the latest day first.
	ids := func(list []Request, err error) []pgtype.UUID {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		out := []pgtype.UUID{}
		for _, q := range list {
			out = append(out, q.ID)
		}
		return out
	}
	if got := ids(Requests(ctx, pool, reader, asking, false, now)); !slices.Equal(got, []pgtype.UUID{fifth.ID, fourth.ID}) {
		t.Errorf("the open ones = %v", got)
	}
	if got := ids(Requests(ctx, pool, reader, asking, true, now)); !slices.Equal(got, []pgtype.UUID{fifth.ID, fourth.ID,
		third.ID, r.ID, second.ID}) {
		t.Errorf("all = %v", got)
	}
	// And the asked one: the new, the nearest day first; the declined, and never what the asking point cancelled.
	if got := ids(SaleRequests(ctx, pool, watcher, asked, false, now)); !slices.Equal(got, []pgtype.UUID{fifth.ID, fourth.ID}) {
		t.Errorf("the new ones = %v", got)
	}
	if got := ids(SaleRequests(ctx, pool, watcher, asked, true, now)); !slices.Equal(got, []pgtype.UUID{third.ID, r.ID}) {
		t.Errorf("the answered ones = %v", got)
	}

	// With every order type off the point stays in Sales while a request waits for its answer.
	inSales := func() bool {
		t.Helper()
		points, err := SalePoints(ctx, pool, watcher)
		if err != nil && !errors.Is(err, access.ErrNotFound) {
			t.Fatal(err)
		}
		return slices.ContainsFunc(points, func(p SalePoint) bool { return p.ID == asked })
	}
	if _, err := pool.Exec(ctx, `UPDATE points SET orders_on_site = false, orders_takeaway = false, orders_shipment = false
		WHERE id = $1`, soho); err != nil {
		t.Fatal(err)
	}
	if !inSales() {
		t.Error("the point is gone from Sales while requests wait there")
	}
	for _, q := range []Request{fourth, fifth} {
		if _, err := DeclineRequest(ctx, pool, seller, asked, q.ID, "", now); err != nil {
			t.Fatal(err)
		}
	}
	if inSales() {
		t.Error("the point stays in Sales with nothing left there")
	}

	// Every write is recorded, and no refused one: 5 asked, 2 changed, 1 cancelled, 2 accepted, 4 declined.
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action IN ('createRequest', 'changeRequest',
		'cancelRequest', 'acceptRequest', 'declineRequest')`); n != 14 {
		t.Errorf("%d audit records, want 14", n)
	}
}
