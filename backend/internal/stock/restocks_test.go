package stock

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
)

// Asking to restock (#1023). See docs/operations/supply/restocking.md#a-restock-request.

func TestAskingToRestock(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.stock.edit")
	point, flour, croissant := uuid(t, mira), productID(t, pool, "flour"), productID(t, pool, "Croissant")
	line := func(product pgtype.UUID, quantity, unit string) RequestLineDraft {
		return RequestLineDraft{ProductID: product, Quantity: quantity, Unit: unit}
	}
	moves := countRows(t, pool, `SELECT count(*) FROM stock_movements`)

	got, err := AskToRestock(ctx, pool, s, point, RestockDraft{Lines: []RequestLineDraft{line(flour, "32", "kg")},
		Comment: "For the weekend"}, now)
	if err != nil || len(got) != 1 || got[0].Quantity != "32000.0000" || got[0].Status != RestockWaiting {
		t.Fatalf("asked = %+v %v", got, err)
	}
	first := got[0].RestockID
	// Until a line is decided new lines join the open request, and a product in it has its quantity changed.
	got, err = AskToRestock(ctx, pool, s, point, RestockDraft{Lines: []RequestLineDraft{line(croissant, "30", "pcs"),
		line(flour, "20", "kg")}}, now)
	if err != nil || len(got) != 2 || got[0].RestockID != first || got[1].RestockID != first ||
		got[1].Quantity != "20000.0000" {
		t.Fatalf("joined = %+v %v", got, err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM restocks`); n != 1 {
		t.Errorf("requests = %d, want 1", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM restock_lines WHERE status = 'waiting'`); n != 2 {
		t.Errorf("waiting lines = %d, want 2: one of each product", n)
	}
	// It moves and reserves nothing.
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements`); n != moves {
		t.Errorf("movements = %d, want %d", n, moves)
	}

	// Once a line is decided a new request begins; a product still waiting in the earlier one is changed there.
	if _, err := pool.Exec(ctx, `UPDATE restock_lines SET status = 'ordered', decided_quantity = quantity
		WHERE product_id = $1`, croissant); err != nil {
		t.Fatal(err)
	}
	got, err = AskToRestock(ctx, pool, s, point, RestockDraft{Lines: []RequestLineDraft{line(flour, "25", "kg"),
		line(croissant, "10", "pcs")}, Comment: "Again"}, now)
	if err != nil || len(got) != 2 {
		t.Fatalf("after a decision = %+v %v", got, err)
	}
	if got[0].RestockID != first || got[0].Quantity != "25000.0000" {
		t.Errorf("flour = %+v, want changed in the earlier request", got[0])
	}
	if got[1].RestockID == first {
		t.Errorf("croissant = %+v, want in a new request", got[1])
	}
	if n := countRows(t, pool, `SELECT count(*) FROM restocks WHERE comment = 'Again'`); n != 1 {
		t.Errorf("the new request's comment: %d", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'askToRestock'`); n != 3 {
		t.Errorf("audit records = %d, want 3", n)
	}
}

func TestAskingToRestockIsChecked(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.stock.edit")
	point, flour := uuid(t, mira), productID(t, pool, "flour")
	long := make([]byte, 501)
	for i := range long {
		long[i] = 'a'
	}
	for _, c := range []struct {
		name string
		d    RestockDraft
		want error
	}{
		{"no line", RestockDraft{}, ErrRequestNoLines},
		{"a quantity of zero", RestockDraft{Lines: []RequestLineDraft{{ProductID: flour, Quantity: "0", Unit: "kg"}}},
			ErrRequestQuantity},
		{"the same product twice", RestockDraft{Lines: []RequestLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"},
			{ProductID: flour, Quantity: "2", Unit: "kg"}}}, ErrRequestProductTwice},
		{"not an ingredient", RestockDraft{Lines: []RequestLineDraft{{ProductID: productID(t, pool, "Cappuccino"),
			Quantity: "1", Unit: "pcs"}}}, ErrRequestProduct},
		{"a hidden ingredient", RestockDraft{Lines: []RequestLineDraft{{ProductID: productID(t, pool, "Old cup"),
			Quantity: "1", Unit: "pcs"}}}, ErrRequestProduct},
		{"a long comment", RestockDraft{Lines: []RequestLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}},
			Comment: string(long)}, ErrRequestComment},
	} {
		if _, err := AskToRestock(ctx, pool, s, point, c.d, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	// Without stock.edit at the point it is refused.
	one := RestockDraft{Lines: []RequestLineDraft{{ProductID: flour, Quantity: "1", Unit: "kg"}}}
	if _, err := AskToRestock(ctx, pool, subject(t, pool, buyer), point, one, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with stock.view only: %v", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM restocks`); n != 0 {
		t.Errorf("requests = %d, want none", n)
	}
}

// The comment belongs to the open request; a request whose lines are all withdrawn is no longer open.
func TestTheOpenRestockRequest(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.stock.edit")
	point, croissant := uuid(t, mira), productID(t, pool, "Croissant")
	ask := func(product pgtype.UUID, comment string) RestockLine {
		t.Helper()
		got, err := AskToRestock(ctx, pool, s, point, RestockDraft{Lines: []RequestLineDraft{{ProductID: product,
			Quantity: "1", Unit: "pcs"}}, Comment: comment}, now)
		if err != nil || len(got) != 1 {
			t.Fatalf("ask: %+v %v", got, err)
		}
		return got[0]
	}
	commentOf := func(id pgtype.UUID) string {
		t.Helper()
		var c string
		if err := pool.QueryRow(ctx, `SELECT coalesce(comment, '') FROM restocks WHERE id = $1`, id).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	first := ask(croissant, "Morning")
	if got := ask(croissant, ""); got.RestockID != first.RestockID || commentOf(first.RestockID) != "Morning" {
		t.Errorf("no comment given keeps it: %q", commentOf(first.RestockID))
	}
	if ask(croissant, "Evening"); commentOf(first.RestockID) != "Evening" {
		t.Errorf("a comment given replaces it: %q", commentOf(first.RestockID))
	}
	if _, err := pool.Exec(ctx, `UPDATE restock_lines SET status = 'withdrawn'`); err != nil {
		t.Fatal(err)
	}
	// With its lines all withdrawn the request is no longer open: a new one begins.
	if got := ask(croissant, "New"); got.RestockID == first.RestockID || commentOf(got.RestockID) != "New" {
		t.Errorf("after withdrawing = %+v, comment %q", got, commentOf(got.RestockID))
	}
}

// Two asks for the same product at once leave one waiting line: they run one after the other under the lock.
func TestAskingToRestockAtOnce(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.stock.edit")
	point, croissant := uuid(t, mira), productID(t, pool, "Croissant")
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = AskToRestock(ctx, pool, s, point, RestockDraft{Lines: []RequestLineDraft{{ProductID: croissant,
				Quantity: "5", Unit: "pcs"}}}, now)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("ask %d: %v", i, err)
		}
	}
	if n := countRows(t, pool, `SELECT count(*) FROM restock_lines WHERE status = 'waiting'`); n != 1 {
		t.Errorf("waiting lines = %d, want 1", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM restocks`); n != 1 {
		t.Errorf("requests = %d, want 1", n)
	}
}

// The lines a point asked for, open ones apart from closed ones, and withdrawing a waiting one (#1024).
// See docs/web/stock.md#requests.
func TestThePointsRestockLines(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	const user = "00000000-0000-0000-0000-0000000000fa"
	s := withRights(t, pool, user, "Ona", "point.stock.edit")
	reader := subject(t, pool, buyer)
	point, flour, croissant := uuid(t, mira), productID(t, pool, "flour"), productID(t, pool, "Croissant")
	got, err := AskToRestock(ctx, pool, s, point, RestockDraft{Lines: []RequestLineDraft{
		{ProductID: flour, Quantity: "32", Unit: "kg"}, {ProductID: croissant, Quantity: "30", Unit: "pcs"}},
		Comment: "For the weekend"}, now)
	if err != nil {
		t.Fatal(err)
	}
	flourLine, croissantLine := got[0], got[1]
	// The croissants are requested from Soho.
	const request = "00000000-0000-0000-0000-00000000fd01"
	if _, err := pool.Exec(ctx, `INSERT INTO requests (id, point_id, customer, customer_point_id, needed_on, status,
		created_by, created_at, updated_at) VALUES ($1, $2, 'point', $3, '2026-12-28', 'new', $4, now(), now())`,
		request, soho, mira, user); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE restock_lines SET status = 'requested', decided_quantity = 30, request_id = $1,
		decided_at = now() WHERE id = $2`, request, croissantLine.ID); err != nil {
		t.Fatal(err)
	}

	open, err := RestockLines(ctx, pool, reader, point, false, now)
	if err != nil || len(open) != 2 {
		t.Fatalf("open = %+v %v", open, err)
	}
	byID := map[pgtype.UUID]AskedRestockLine{}
	for _, l := range open {
		byID[l.ID] = l
	}
	f := byID[flourLine.ID]
	if f.Status != RestockWaiting || f.Quantity != "32000.0000" || f.DecidedQuantity != "" || f.ProductName != "flour" ||
		f.AskedByName != "Ona" || f.Comment != "For the weekend" || f.Request != nil || f.Came != "0.0000" {
		t.Errorf("flour = %+v", f)
	}
	c := byID[croissantLine.ID]
	if c.Status != RestockRequested || c.DecidedQuantity != "30.0000" || c.Request == nil || c.Request.PointName != "Soho" ||
		c.Request.Status != "new" || c.Request.OrderStatus != "" || c.DecidedAt == nil {
		t.Errorf("croissant = %+v %+v", c, c.Request)
	}
	// Accepted, its order says how far it has got.
	if _, err := pool.Exec(ctx, `UPDATE requests SET status = 'accepted' WHERE id = $1`, request); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO orders (id, point_id, number, occurred_on, type, customer, status,
		customer_point_id, needed_on, request_id, created_by, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 1, '2026-12-27', 'shipment', 'point', 'assembled', $2, '2026-12-28', $3, $4, now(),
		now())`, soho, mira, request, user); err != nil {
		t.Fatal(err)
	}
	open, err = RestockLines(ctx, pool, reader, point, false, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range open {
		if l.ID == croissantLine.ID && (l.Request == nil || l.Request.Status != "accepted" ||
			l.Request.OrderStatus != "assembled" || l.Request.ShipmentStatus != "") {
			t.Errorf("croissant with its order = %+v %+v", l, l.Request)
		}
	}

	// Only a waiting line is withdrawn, with stock.edit.
	if _, err := WithdrawRestockLine(ctx, pool, reader, point, flourLine.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with stock.view only: %v", err)
	}
	if _, err := WithdrawRestockLine(ctx, pool, s, point, croissantLine.ID, now); !errors.Is(err, ErrRestockNotWaiting) {
		t.Errorf("a requested line: %v", err)
	}
	if _, err := WithdrawRestockLine(ctx, pool, s, uuid(t, soho), flourLine.ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("at another point: %v", err)
	}
	w, err := WithdrawRestockLine(ctx, pool, s, point, flourLine.ID, now)
	if err != nil || w.Status != RestockWithdrawn {
		t.Fatalf("withdrawn = %+v %v", w, err)
	}
	if _, err := WithdrawRestockLine(ctx, pool, s, point, flourLine.ID, now); !errors.Is(err, ErrRestockNotWaiting) {
		t.Errorf("withdrawn twice: %v", err)
	}
	// Received, declined and withdrawn lines are read apart.
	open, err = RestockLines(ctx, pool, reader, point, false, now)
	if err != nil || len(open) != 1 || open[0].ID != croissantLine.ID {
		t.Errorf("open after withdrawing = %+v %v", open, err)
	}
	// A declined line, with its reason, is read apart too.
	if _, err := pool.Exec(ctx, `UPDATE restock_lines SET status = 'declined', reason = 'Out of season', request_id = NULL,
		decided_quantity = NULL WHERE id = $1`, croissantLine.ID); err != nil {
		t.Fatal(err)
	}
	if open, err = RestockLines(ctx, pool, reader, point, false, now); err != nil || len(open) != 0 {
		t.Errorf("open after declining = %+v %v", open, err)
	}
	closed, err := RestockLines(ctx, pool, reader, point, true, now)
	if err != nil || len(closed) != 2 {
		t.Fatalf("closed = %+v %v", closed, err)
	}
	for _, l := range closed {
		switch l.ID {
		case flourLine.ID:
			if l.Status != RestockWithdrawn {
				t.Errorf("flour = %+v", l)
			}
		case croissantLine.ID:
			if l.Status != RestockDeclined || l.Reason != "Out of season" {
				t.Errorf("croissant = %+v", l)
			}
		}
	}
	if _, err := RestockLines(ctx, pool, subject(t, pool, nobody), point, false, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("without stock.view: %v", err)
	}
}
