package stock

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Receiving what was ordered (#1030). See docs/operations/supply/restocking.md#receiving-what-was-ordered.

func TestReceivingWhatWasOrdered(t *testing.T) {
	pool := fixture(t)
	off := context.Background()
	on := WithRestocking(off)
	s := withRights(t, pool, "00000000-0000-0000-0000-0000000000fa", "Ona", "point.stock.edit", "point.purchasing.edit")
	m := uuid(t, mira)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	lines, err := AskToRestock(off, pool, s, m, RestockDraft{Lines: []RequestLineDraft{
		{ProductID: flour, Quantity: "10", Unit: "kg"}, {ProductID: croissant, Quantity: "10", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	fl, cr := lines[0].ID, lines[1].ID
	statusOf := func(id pgtype.UUID) string {
		t.Helper()
		var st string
		if err := pool.QueryRow(off, `SELECT status FROM restock_lines WHERE id = $1`, id).Scan(&st); err != nil {
			t.Fatal(err)
		}
		return st
	}
	supply := func(ctx context.Context, product, line pgtype.UUID, quantity, unit string, rest bool) (Supply, error) {
		return EnterSupply(ctx, pool, s, m, SupplyDraft{ProductID: product, Quantity: quantity, Unit: unit, Price: "1",
			RestockLineID: line, RestComing: rest}, now)
	}

	// Only an ordered line of the point and product is received.
	if _, err := supply(on, flour, fl, "4", "kg", true); !errors.Is(err, ErrSupplyRestockLine) {
		t.Errorf("a waiting line: %v", err)
	}
	if _, err := OrderRestockLines(off, pool, s, []OrderedDraft{{LineID: fl}, {LineID: cr}}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := supply(on, croissant, fl, "4", "pcs", true); !errors.Is(err, ErrSupplyRestockLine) {
		t.Errorf("another product's line: %v", err)
	}

	// Less came and the rest is coming: it stays ordered for the rest.
	if _, err := supply(on, flour, fl, "4", "kg", true); err != nil {
		t.Fatal(err)
	}
	if st := statusOf(fl); st != RestockOrdered {
		t.Errorf("after 4 of 10 kg = %s", st)
	}
	// The point's lines say what came by it.
	open, err := RestockLines(off, pool, s, m, false, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range open {
		if l.ID == fl && l.Came != "4000.0000" {
			t.Errorf("came by the flour = %s, want 4000.0000", l.Came)
		}
	}
	_, coming, err := comingAt(off, db.New(pool), m)
	if err != nil || coming[flour].StringFixed(4) != "6000.0000" {
		t.Errorf("flour coming = %v %v", coming[flour], err)
	}
	// What came covers it: received; cancelling that supply makes it ordered again.
	rest, err := supply(on, flour, fl, "6", "kg", false)
	if err != nil {
		t.Fatal(err)
	}
	if st := statusOf(fl); st != RestockReceived {
		t.Errorf("after 10 of 10 kg = %s", st)
	}
	if _, err := CancelSupply(on, pool, s, m, rest.ID, now); err != nil {
		t.Fatal(err)
	}
	if st := statusOf(fl); st != RestockOrdered {
		t.Errorf("after cancelling = %s", st)
	}
	// Less came and the rest is not coming: it is closed.
	if _, err := supply(on, flour, fl, "3", "kg", false); err != nil {
		t.Fatal(err)
	}
	if st := statusOf(fl); st != RestockReceived {
		t.Errorf("after 7 of 10 kg, no more coming = %s", st)
	}
	// More came: entered as it is, and the line is closed.
	more, err := supply(on, croissant, cr, "12", "pcs", false)
	if err != nil || more.Quantity != "12.0000" || statusOf(cr) != RestockReceived {
		t.Errorf("more came = %+v %v, %s", more, err, statusOf(cr))
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE type = 'supply' AND restock_line_id IS NOT NULL`); n != 4 {
		t.Errorf("supplies with a line = %d, want 4", n)
	}
	// A supply without a line is entered as before; without the feature a line given is not read.
	if _, err := supply(on, flour, pgtype.UUID{}, "1", "kg", false); err != nil {
		t.Errorf("without a line: %v", err)
	}
	if _, err := supply(off, flour, fl, "1", "kg", false); err != nil {
		t.Errorf("with the feature off: %v", err)
	}
	if st := statusOf(fl); st != RestockReceived {
		t.Errorf("the line after a supply with the feature off = %s", st)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM stock_movements WHERE type = 'supply' AND restock_line_id IS NOT NULL`); n != 4 {
		t.Errorf("supplies with a line after those = %d, want 4", n)
	}
}
