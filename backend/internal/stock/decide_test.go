package stock

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Ordered, Decline and Take back (#1027). See docs/operations/supply/restocking.md#deciding.

func TestDecidingRestockLines(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	const user = "00000000-0000-0000-0000-0000000000fa"
	asker := withRights(t, pool, user, "Ona", "point.stock.edit")
	buyerOf := withRights(t, pool, "00000000-0000-0000-0000-0000000000fb", "Mia", "point.purchasing.edit")
	viewer := withRights(t, pool, "00000000-0000-0000-0000-0000000000fc", "Ted", "point.purchasing.view")
	m := uuid(t, mira)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	lines, err := AskToRestock(ctx, pool, asker, m, RestockDraft{Lines: []RequestLineDraft{
		{ProductID: flour, Quantity: "32", Unit: "kg"}, {ProductID: croissant, Quantity: "30", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	fl, cr := lines[0].ID, lines[1].ID
	status := func(id pgtype.UUID) string {
		t.Helper()
		var s, decided, by string
		if err := pool.QueryRow(ctx, `SELECT status || ':' || quantity::text, coalesce(decided_quantity::text, ''),
			coalesce(decided_by::text, '') FROM restock_lines WHERE id = $1`, id).Scan(&s, &decided, &by); err != nil {
			t.Fatal(err)
		}
		return s + ":" + decided + ":" + by
	}

	// Without purchasing.edit it is refused.
	if _, err := OrderRestockLines(ctx, pool, viewer, []OrderedDraft{{LineID: fl}}, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("with purchasing.view only: %v", err)
	}
	if _, err := OrderRestockLines(ctx, pool, buyerOf, nil, now); !errors.Is(err, ErrRestockNoLines) {
		t.Errorf("no line: %v", err)
	}
	if _, err := OrderRestockLines(ctx, pool, buyerOf, []OrderedDraft{{LineID: fl, Quantity: "0"}}, now); !errors.Is(err,
		ErrRequestQuantity) {
		t.Errorf("a quantity of zero: %v", err)
	}
	// Several at once; one corrected, what was asked stays.
	got, err := OrderRestockLines(ctx, pool, buyerOf, []OrderedDraft{{LineID: fl, Quantity: "30000"}, {LineID: cr}}, now)
	if err != nil || len(got) != 2 || got[0].Status != RestockOrdered {
		t.Fatalf("ordered = %+v %v", got, err)
	}
	const mia = "00000000-0000-0000-0000-0000000000fb"
	if s := status(fl); s != "ordered:32000.0000:30000.0000:"+mia {
		t.Errorf("flour = %s", s)
	}
	if s := status(cr); s != "ordered:30.0000:30.0000:"+mia {
		t.Errorf("croissant = %s", s)
	}
	// One line, one decision: an ordered line is not decided again.
	if _, err := DeclineRestockLines(ctx, pool, buyerOf, []pgtype.UUID{fl}, "", now); !errors.Is(err, ErrRestockNotWaiting) {
		t.Errorf("declining an ordered line: %v", err)
	}

	// Take back: nothing came, it waits again; once something came, refused.
	back, err := TakeBackRestockLine(ctx, pool, buyerOf, cr, now)
	if err != nil || back.Status != RestockWaiting || status(cr) != "waiting:30.0000::" {
		t.Fatalf("taken back = %+v %v, %s", back, err, status(cr))
	}
	if _, err := TakeBackRestockLine(ctx, pool, buyerOf, cr, now); !errors.Is(err, ErrRestockNotOrdered) {
		t.Errorf("a waiting line taken back: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO stock_movements (id, point_id, product_id, type, quantity, amount, user_id,
		restock_line_id, occurred_on, created_at) VALUES (gen_random_uuid(), $1, $2, 'supply', 1000, 10, $3, $4,
		'2026-12-27', now())`, m, flour, user, fl); err != nil {
		t.Fatal(err)
	}
	if _, err := TakeBackRestockLine(ctx, pool, buyerOf, fl, now); !errors.Is(err, ErrRestockCame) {
		t.Errorf("taken back after a supply: %v", err)
	}

	// Declined with a reason; the reason has up to 300 characters.
	long := make([]byte, 301)
	for i := range long {
		long[i] = 'a'
	}
	if _, err := DeclineRestockLines(ctx, pool, buyerOf, []pgtype.UUID{cr}, string(long), now); !errors.Is(err,
		ErrRestockReason) {
		t.Errorf("a long reason: %v", err)
	}
	got, err = DeclineRestockLines(ctx, pool, buyerOf, []pgtype.UUID{cr}, " Out of season ", now)
	if err != nil || len(got) != 1 || got[0].Status != RestockDeclined {
		t.Fatalf("declined = %+v %v", got, err)
	}
	var reason string
	if err := pool.QueryRow(ctx, `SELECT coalesce(reason, '') FROM restock_lines WHERE id = $1`, cr).Scan(&reason); err != nil ||
		reason != "Out of season" {
		t.Errorf("reason = %q %v", reason, err)
	}
	// What is still low is offered again: the croissants are declined, so they are not coming.
	_, coming, err := comingAt(ctx, db.New(pool), m)
	if err != nil || !coming[croissant].IsZero() {
		t.Errorf("croissants coming after declining = %v %v", coming[croissant], err)
	}
	// An unknown line is not found.
	var by, at string
	if err := pool.QueryRow(ctx, `SELECT coalesce(decided_by::text, ''), coalesce(decided_at::text, '')
		FROM restock_lines WHERE id = $1`, cr).Scan(&by, &at); err != nil || by != mia || at == "" {
		t.Errorf("the declined line's decision = %q %q %v", by, at, err)
	}
	if _, err := TakeBackRestockLine(ctx, pool, buyerOf, uuid(t, orgID), now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("an unknown line: %v", err)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM audit_records WHERE action IN ('orderRestockLines',
		'declineRestockLines', 'takeBackRestockLine')`); n != 3 {
		t.Errorf("audit records = %d, want 3", n)
	}
}

// The right is checked at each line's point; a batch is all or nothing; what is declined is offered again.
func TestDecisionsAcrossPoints(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	const user = "00000000-0000-0000-0000-0000000000fa"
	asker := withRights(t, pool, user, "Ona", "point.stock.edit", "point.purchasing.edit")
	viewer := withRights(t, pool, "00000000-0000-0000-0000-0000000000fc", "Ted", "point.purchasing.view")
	// Mia buys for Mira only, in a point role there.
	const mia = "00000000-0000-0000-0000-0000000000fb"
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'Mia', now(), now())`, []any{mia}},
		{`WITH r AS (INSERT INTO roles (id, level, org_id, name, created_at, updated_at)
				VALUES (gen_random_uuid(), 'point', $1, 'Buyer at Mira', now(), now()) RETURNING id),
			rr AS (INSERT INTO role_rights (id, role_id, "right") SELECT gen_random_uuid(), id, 'point.purchasing.edit' FROM r),
			e AS (INSERT INTO employees (id, org_id, user_id, display_name, created_at, updated_at)
				VALUES (gen_random_uuid(), $1, $2, 'Mia', now(), now()) RETURNING id),
			er AS (INSERT INTO employee_roles (id, employee_id, role_id, starts_on, created_at, updated_at)
				SELECT gen_random_uuid(), e.id, r.id, '2026-01-01', now(), now() FROM e, r RETURNING id)
			INSERT INTO employee_role_points (id, employee_role_id, point_id, created_at)
			SELECT gen_random_uuid(), er.id, $3, now() FROM er`, []any{orgID, mia, mira}},
	} {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatalf("%s: %v", stmt.sql, err)
		}
	}
	buyerAtMira := subject(t, pool, mia)
	m, so := uuid(t, mira), uuid(t, soho)
	flour, croissant := productID(t, pool, "flour"), productID(t, pool, "Croissant")
	if _, err := SetLimits(ctx, pool, asker, m, croissant, strp("10"), strp("30"), now); err != nil {
		t.Fatal(err)
	}
	atMira, err := AskToRestock(ctx, pool, asker, m, RestockDraft{Lines: []RequestLineDraft{
		{ProductID: flour, Quantity: "1", Unit: "kg"}, {ProductID: croissant, Quantity: "30", Unit: "pcs"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	atSoho, err := AskToRestock(ctx, pool, asker, so, RestockDraft{Lines: []RequestLineDraft{
		{ProductID: flour, Quantity: "2", Unit: "kg"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	statusOf := func(id pgtype.UUID) string {
		t.Helper()
		var st string
		if err := pool.QueryRow(ctx, `SELECT status FROM restock_lines WHERE id = $1`, id).Scan(&st); err != nil {
			t.Fatal(err)
		}
		return st
	}
	// A line at Soho is outside Mia's right: the whole batch is refused and nothing changes.
	if _, err := OrderRestockLines(ctx, pool, buyerAtMira, []OrderedDraft{{LineID: atMira[0].ID}, {LineID: atSoho[0].ID}},
		now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("a batch with a line outside the right: %v", err)
	}
	if statusOf(atMira[0].ID) != RestockWaiting {
		t.Error("the line at Mira was decided")
	}
	// Decline and Take back are refused without purchasing.edit.
	if _, err := DeclineRestockLines(ctx, pool, viewer, []pgtype.UUID{atMira[0].ID}, "", now); !errors.Is(err,
		access.ErrNotFound) {
		t.Errorf("declined with purchasing.view: %v", err)
	}
	if _, err := OrderRestockLines(ctx, pool, buyerAtMira, []OrderedDraft{{LineID: atMira[0].ID}}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := TakeBackRestockLine(ctx, pool, viewer, atMira[0].ID, now); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("taken back with purchasing.view: %v", err)
	}
	// Across points, with the right at both: one decision. A batch with a line no longer waiting is refused whole.
	if _, err := DeclineRestockLines(ctx, pool, asker, []pgtype.UUID{atSoho[0].ID, atMira[0].ID}, "", now); !errors.Is(err,
		ErrRestockNotWaiting) {
		t.Errorf("a batch with an ordered line: %v", err)
	}
	if statusOf(atSoho[0].ID) != RestockWaiting {
		t.Error("the line at Soho was declined")
	}
	got, err := DeclineRestockLines(ctx, pool, asker, []pgtype.UUID{atSoho[0].ID, atMira[1].ID}, "Not this week", now)
	if err != nil || len(got) != 2 {
		t.Fatalf("declined across points = %+v %v", got, err)
	}
	// What is still low is offered again.
	offer, err := RestockOffer(ctx, pool, asker, m, now)
	if err != nil || len(offer) != 1 || offer[0].Card.Name != "Croissant" || offer[0].Quantity != "30.0000" {
		t.Errorf("offer after declining = %+v %v", offer, err)
	}
}
