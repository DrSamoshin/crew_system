package stock

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/catalogue"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// How open orders share what is free (#1365). See docs/operations/stock/balances.md#on-hand-reserved-available
// and docs/operations/selling/order.md#an-open-order.
func TestOpenOrdersShareWhatIsFree(t *testing.T) {
	id := func(n byte) pgtype.UUID { return pgtype.UUID{Bytes: [16]byte{15: n}, Valid: true} }
	flour, dough, croissant, syrup := id(1), id(2), id(3), id(4)
	recipes := map[pgtype.UUID][]catalogue.MakingLine{
		dough:     {{Input: flour, PerUnit: dec("0.8")}},
		croissant: {{Input: dough, PerUnit: dec("50")}},
	}
	recipeOf := func(p pgtype.UUID) ([]catalogue.MakingLine, bool) { r, ok := recipes[p]; return r, ok }
	line := func(order byte, kind, customer string, product pgtype.UUID, quantity string) db.OpenOrderLinesAtRow {
		return db.OpenOrderLinesAtRow{OrderID: id(order), Type: kind, Customer: customer, ProductID: product,
			Quantity: quantity, IsStored: true}
	}
	forPoint := func(order byte, product pgtype.UUID, quantity string) db.OpenOrderLinesAtRow {
		return line(order, OrderTypeShipment, CustomerPoint, product, quantity)
	}
	type ready struct {
		order    byte
		product  pgtype.UUID
		quantity string
	}
	cappuccino := line(10, OrderTypeOnSite, CustomerGuest, croissant, "2")
	cappuccino.IsStored = false
	for name, c := range map[string]struct {
		rows     []db.OpenOrderLinesAtRow
		onHand   map[pgtype.UUID]string
		reserved map[pgtype.UUID]string
		ready    []ready
	}{
		"ready goods, then the ingredients of the rest": {
			rows:     []db.OpenOrderLinesAtRow{forPoint(10, croissant, "30")},
			onHand:   map[pgtype.UUID]string{croissant: "10"},
			reserved: map[pgtype.UUID]string{croissant: "10", dough: "1000"},
			ready:    []ready{{10, croissant, "10"}},
		},
		"two orders are never promised one cake": {
			rows:     []db.OpenOrderLinesAtRow{forPoint(10, croissant, "8"), forPoint(11, croissant, "8")},
			onHand:   map[pgtype.UUID]string{croissant: "10"},
			reserved: map[pgtype.UUID]string{croissant: "10", dough: "300"},
			ready:    []ready{{10, croissant, "8"}, {11, croissant, "2"}},
		},
		"a product without a recipe is missing and reserves what there is": {
			rows:     []db.OpenOrderLinesAtRow{forPoint(10, syrup, "10")},
			onHand:   map[pgtype.UUID]string{syrup: "6"},
			reserved: map[pgtype.UUID]string{syrup: "6"},
			ready:    []ready{{10, syrup, "6"}},
		},
		"a guest's order reserves the product itself, all of it": {
			rows: []db.OpenOrderLinesAtRow{line(10, OrderTypeTakeaway, CustomerGuest, croissant, "3"),
				forPoint(11, croissant, "1")},
			onHand:   map[pgtype.UUID]string{croissant: "1"},
			reserved: map[pgtype.UUID]string{croissant: "3", dough: "50"},
			ready:    []ready{{11, croissant, "0"}},
		},
		"a guest's product that is not kept reserves its ingredients": {
			rows:     []db.OpenOrderLinesAtRow{cappuccino},
			reserved: map[pgtype.UUID]string{dough: "100"},
		},
		"an order to stock makes all of it, an earlier line for a later one": {
			rows: []db.OpenOrderLinesAtRow{line(10, OrderTypeToStock, CustomerPoint, dough, "1000"),
				line(10, OrderTypeToStock, CustomerPoint, croissant, "30")},
			onHand:   map[pgtype.UUID]string{croissant: "10", dough: "200"},
			reserved: map[pgtype.UUID]string{flour: "800", dough: "500"},
		},
		"ingredients an earlier order needs are not ready goods of a later one": {
			rows:     []db.OpenOrderLinesAtRow{forPoint(10, croissant, "2"), forPoint(11, dough, "150")},
			onHand:   map[pgtype.UUID]string{dough: "120"},
			reserved: map[pgtype.UUID]string{dough: "120", flour: "104"},
			ready:    []ready{{10, croissant, "0"}, {11, dough, "20"}},
		},
		"ready goods of an order go before the ingredients of its rest": {
			rows:     []db.OpenOrderLinesAtRow{forPoint(10, croissant, "2"), forPoint(10, dough, "100")},
			onHand:   map[pgtype.UUID]string{dough: "100"},
			reserved: map[pgtype.UUID]string{dough: "200"},
			ready:    []ready{{10, croissant, "0"}, {10, dough, "100"}},
		},
		"nothing is ready below zero": {
			rows:     []db.OpenOrderLinesAtRow{forPoint(10, syrup, "1")},
			onHand:   map[pgtype.UUID]string{syrup: "-3"},
			reserved: map[pgtype.UUID]string{},
			ready:    []ready{{10, syrup, "0"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			free := map[pgtype.UUID]decimal.Decimal{}
			for p, q := range c.onHand {
				free[p] = dec(q)
			}
			list, shares, err := shareOut(c.rows, recipeOf, free)
			if err != nil {
				t.Fatal(err)
			}
			got := map[pgtype.UUID]decimal.Decimal{}
			for _, r := range list {
				got[r.product] = got[r.product].Add(r.quantity)
			}
			for _, p := range []pgtype.UUID{flour, dough, croissant, syrup} {
				want := decimal.Zero
				if q, ok := c.reserved[p]; ok {
					want = dec(q)
				}
				if !got[p].Equal(want) {
					t.Errorf("product %d: reserved %s, want %s", p.Bytes[15], got[p], want)
				}
			}
			if len(shares) != len(c.ready) {
				t.Errorf("ready goods of %d lines, want %d", len(shares), len(c.ready))
			}
			for _, r := range c.ready {
				if s := shares[shareKey{id(r.order), r.product}]; !s.Equal(dec(r.quantity)) {
					t.Errorf("order %d, product %d: %s ready, want %s", r.order, r.product.Bytes[15], s, r.quantity)
				}
			}
		})
	}
}
