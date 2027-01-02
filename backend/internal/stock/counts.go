package stock

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Counts (#783, the stock feature): an open count of a point with point.inventory.view to read it and
// point.inventory.edit to start, fill and delete it. Whoever counts enters what they found without
// seeing what should be there: it is answered only beside a quantity entered. Applying it is in apply.go (#784).
// See docs/operations/stock/inventory.md and inventories.md.

// The operationIds of a count's writes, recorded as their actions.
const (
	ActionStartCount     = "startCount"
	ActionDeleteCount    = "deleteCount"
	ActionSaveCountLine  = "saveCountLine"
	ActionClearCountLine = "clearCountLine"
)

var (
	// ErrCountFuture is returned for a count dated after the point's today.
	ErrCountFuture = errors.New("stock: a count is for today or an earlier day")
	// ErrCountOpen is returned for a second open count at a point.
	ErrCountOpen = errors.New("stock: the point has an open count; finish or delete it first")
	// ErrCountApplied is returned for changing or deleting an applied count: it is not edited.
	ErrCountApplied = errors.New("stock: the count is applied; it is not edited")
	// ErrCountQuantity is returned for a quantity found that is below zero or has more than four
	// decimals.
	ErrCountQuantity = errors.New("stock: a quantity found is zero or more with up to four decimals")
	// ErrCountOutOfScope is returned for a line of a product that is not an active ingredient of the
	// count's scope.
	ErrCountOutOfScope = errors.New("stock: the product is not among the count's ingredients")
	// ErrCountPriceNotAsked is returned for a unit price of a product that has a price at the point:
	// only one with none asks for it.
	ErrCountPriceNotAsked = errors.New("stock: the product has a price at the point; none is typed")
)

// CountLine is a product of a count: its card, whether it has a price at the point, and once a
// quantity is entered, the quantity in the base unit, when, the unit price typed for a product with
// none (per kilogram, litre or piece), what should be there and the difference.
type CountLine struct {
	ProductID    pgtype.UUID
	Name         string
	CategoryName string
	BaseUnit     string
	HasPrice     bool
	Counted      string
	CountedAt    *time.Time
	UnitPrice    string
	Expected     string
	Difference   string
	// Cost is what the difference costs, signed, two decimals, with point.prices.view: for an applied
	// count what it wrote, for an open one an estimate; empty for an opening with no price typed.
	Cost string
	// Opening is a product's first arrival at the point by this count.
	Opening bool
	// OnTheWay is what shipments of the point carried of it on the way (#812): beside a quantity entered,
	// when it was entered, else at the end of the count's day. It is added to what was found; empty when
	// nothing was. Without the shipments feature only.
	OnTheWay string
	// Ready is, with the shipments feature, what the shipments of the point's orders held of it ready to go
	// (#940): beside a quantity entered, when it was entered, else at the end of the count's day. It left
	// stock when the order was completed and stands on the shelf: it is not to be counted, and what should
	// be there is the balance, already without it. Empty when nothing was.
	Ready string
}

// Count is a count of a point: its day and scope, who started it, whether it is applied, and its lines
// — every active ingredient of its scope, and of an applied one all it counted, by name. Of a deleted category it has
// the name and no id (#1392).
type Count struct {
	ID            pgtype.UUID
	PointID       pgtype.UUID
	CategoryID    pgtype.UUID
	CategoryName  string
	CountedOn     time.Time
	CreatedByName string
	AppliedAt     *time.Time
	Lines         []CountLine
	// NotCounted is how many products of its scope were left empty.
	NotCounted int
	// The sums at cost, two decimals, with point.prices.view: the shortages and the surpluses, both
	// above zero, their difference, openings left out of all three, and the opening stock apart. For
	// an open count they are an estimate, an opening with no price typed left out.
	Shortage   string
	Surplus    string
	Difference string
	Opening    string
}

// CountSummary is a count as the list of a point shows it: its day and scope, who started it, how many
// products were counted of how many, and for an applied one the sum of its differences and of its
// openings — both empty without point.prices.view; OpeningOnly when it holds nothing but openings.
type CountSummary struct {
	ID            pgtype.UUID
	CategoryID    pgtype.UUID
	CategoryName  string
	CountedOn     time.Time
	CreatedByName string
	Counted       int64
	Of            int64
	Difference    string
	Opening       string
	OpeningOnly   bool
	AppliedAt     *time.Time
}

// CountList is the counts of a point, newest first, and the day it was last counted.
type CountList struct {
	Counts        []CountSummary
	LastCountedOn *time.Time
}

// LineDraft is a line as it is entered: what was found, in the unit given, and a unit price per
// kilogram, litre or piece for a product with no price at the point.
type LineDraft struct {
	Counted   string
	Unit      string
	UnitPrice string
}

func optionalUUID(id pgtype.UUID) any {
	if !id.Valid {
		return nil
	}
	return id
}

// StartCount starts a count at a point: of the whole stock or of one category, for a day — the point's
// today when nil, not later, and not before the last applied count of a product in it. A point has one
// open count at a time. It needs point.inventory.edit at the point and is recorded. See
// docs/operations/stock/inventory.md#how-it-goes.
func StartCount(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, categoryID pgtype.UUID,
	day *time.Time, now time.Time) (Count, error) {
	g, err := s.Can(access.PointInventoryEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return Count{}, err
	}
	op := audit.Operation{Action: ActionStartCount, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "category_id": optionalUUID(categoryID),
			"counted_on": day}}
	var out Count
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		today, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		if categoryID.Valid {
			if _, err := q.CategoryOfOrg(ctx, db.CategoryOfOrgParams{OrgID: s.OrgID, ID: categoryID}); errors.Is(err, pgx.ErrNoRows) {
				return access.ErrNotFound
			} else if err != nil {
				return fmt.Errorf("stock: find the category: %w", err)
			}
		}
		on := today
		if day != nil {
			on = dateOf(*day)
		}
		if on.After(today) {
			return ErrCountFuture
		}
		last, err := q.LastCountInScope(ctx, db.LastCountInScopeParams{PointID: pointID, CategoryID: categoryID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("stock: read the last count: %w", err)
		}
		if last.Valid && on.Before(last.Time) {
			return &CountedError{CountedOn: last.Time}
		}
		if _, err := q.OpenCountOfPoint(ctx, pointID); err == nil {
			return ErrCountOpen
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("stock: look for an open count: %w", err)
		}
		id, err := q.InsertCount(ctx, db.InsertCountParams{PointID: pointID, CategoryID: categoryID,
			CountedOn: pgtype.Date{Time: on, Valid: true}, CreatedBy: s.UserID, Now: ts(now)})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "inventories_open_point_key" {
			// Another count was started meanwhile.
			return ErrCountOpen
		}
		if err != nil {
			return fmt.Errorf("stock: start the count: %w", err)
		}
		change.Target("inventories", id)
		change.Created("inventories", id, audit.Fields{"point_id": pointID, "category_id": optionalUUID(categoryID),
			"counted_on": on.Format(time.DateOnly), "created_by": s.UserID})
		out, err = readCount(ctx, q, s, pointID, id)
		return err
	})
	if err != nil {
		return Count{}, err
	}
	return out, nil
}

// lockOpenCount finds and locks a count of the point that is still open.
func lockOpenCount(ctx context.Context, q *db.Queries, pointID, countID pgtype.UUID) (db.LockCountRow, error) {
	c, err := q.LockCount(ctx, db.LockCountParams{ID: countID, PointID: pointID})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.LockCountRow{}, access.ErrNotFound
	}
	if err != nil {
		return db.LockCountRow{}, fmt.Errorf("stock: find the count: %w", err)
	}
	if c.AppliedAt.Valid {
		return db.LockCountRow{}, ErrCountApplied
	}
	return c, nil
}

// DeleteCount deletes a count that is not applied, with what was entered in it. It needs
// point.inventory.edit at the point and is recorded.
func DeleteCount(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, countID pgtype.UUID,
	now time.Time) error {
	g, err := s.Can(access.PointInventoryEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionDeleteCount, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "count_id": countID}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		c, err := lockOpenCount(ctx, q, pointID, countID)
		if err != nil {
			return err
		}
		lines, err := q.CountLines(ctx, countID)
		if err != nil {
			return fmt.Errorf("stock: read the lines: %w", err)
		}
		if err := q.DeleteCountLines(ctx, countID); err != nil {
			return fmt.Errorf("stock: remove the lines: %w", err)
		}
		if err := q.DeleteCount(ctx, countID); err != nil {
			return fmt.Errorf("stock: delete the count: %w", err)
		}
		change.Target("inventories", countID)
		for _, l := range lines {
			change.Deleted("inventory_lines", l.ID, audit.Fields{"inventory_id": countID, "product_id": l.ProductID,
				"counted": l.Counted, "counted_at": l.CountedAt.Time, "unit_price": orNil(l.UnitPrice)})
		}
		change.Deleted("inventories", countID, audit.Fields{"point_id": pointID,
			"category_id": optionalUUID(c.CategoryID), "counted_on": c.CountedOn.Time.Format(time.DateOnly),
			"created_by": c.CreatedBy})
		return nil
	})
}

// SaveCountLine saves what was found of a product, in its unit or in kg / l, as it is entered, with
// when; a product with no price at the point may take a unit price per kilogram, litre or piece, and
// one with a price takes none. It answers the line, with what should be there and the difference. It
// needs point.inventory.edit at the point and is recorded. See
// docs/operations/stock/inventory.md#what-the-difference-costs.
func SaveCountLine(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, countID,
	productID pgtype.UUID, d LineDraft, now time.Time) (CountLine, error) {
	g, err := s.Can(access.PointInventoryEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return CountLine{}, err
	}
	found, ok := number(d.Counted, 4, 10, false)
	if !ok {
		return CountLine{}, ErrCountQuantity
	}
	var price *decimal.Decimal
	if d.UnitPrice != "" {
		p, ok := number(d.UnitPrice, 2, 10, false)
		if !ok {
			return CountLine{}, ErrSupplyPrice
		}
		price = &p
	}
	op := audit.Operation{Action: ActionSaveCountLine, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "count_id": countID, "product_id": productID,
			"counted": d.Counted, "unit": d.Unit, "unit_price": d.UnitPrice}}
	var out CountLine
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		c, err := lockOpenCount(ctx, q, pointID, countID)
		if err != nil {
			return err
		}
		// The card is not deleted until the line is written (#1392).
		if _, err := q.StockProduct(ctx, db.StockProductParams{OrgID: s.OrgID, ID: productID}); errors.Is(err, pgx.ErrNoRows) {
			return ErrCountOutOfScope
		} else if err != nil {
			return fmt.Errorf("stock: find the card: %w", err)
		}
		scope, err := q.CountScope(ctx, db.CountScopeParams{OrgID: s.OrgID, Consumables: consumablesOn(ctx),
			CategoryID: c.CategoryID})
		if err != nil {
			return fmt.Errorf("stock: read the count's ingredients: %w", err)
		}
		var card *db.CountScopeRow
		for i := range scope {
			if scope[i].ID == productID {
				card = &scope[i]
			}
		}
		if card == nil {
			return ErrCountOutOfScope
		}
		f, ok := factor(d.Unit, card.BaseUnit)
		if !ok {
			return ErrSupplyUnit
		}
		quantity := found.Mul(f)
		if quantity.GreaterThanOrEqual(decimal.New(1, 10)) {
			return ErrCountQuantity
		}
		_, priced, err := LastPrice(ctx, q, pointID, productID)
		if err != nil {
			return err
		}
		if priced && price != nil {
			return ErrCountPriceNotAsked
		}
		qn, err := numeric(quantity, 4)
		if err != nil {
			return err
		}
		var pn pgtype.Numeric
		unit := ""
		if price != nil {
			u := price.DivRound(perPriceUnit(card.BaseUnit), 6)
			if pn, err = numeric(u, 6); err != nil {
				return err
			}
			unit = u.StringFixed(6)
		}
		before, err := q.CountLines(ctx, countID)
		if err != nil {
			return fmt.Errorf("stock: read the lines: %w", err)
		}
		id, err := q.UpsertCountLine(ctx, db.UpsertCountLineParams{InventoryID: countID, ProductID: productID,
			Counted: qn, UnitPrice: pn, Now: ts(now)})
		if err != nil {
			return fmt.Errorf("stock: save the line: %w", err)
		}
		after := audit.Fields{"inventory_id": countID, "product_id": productID, "counted": quantity.StringFixed(4),
			"counted_at": now, "unit_price": orNil(unit)}
		change.Target("inventories", countID)
		recorded := false
		for _, l := range before {
			if l.ID == id {
				recorded = true
				if err := change.Updated("inventory_lines", id, audit.Fields{"counted": l.Counted,
					"counted_at": l.CountedAt.Time, "unit_price": orNil(l.UnitPrice)}, after); err != nil {
					return err
				}
			}
		}
		if !recorded {
			change.Created("inventory_lines", id, after)
		}
		count, err := readCount(ctx, q, s, pointID, countID)
		if err != nil {
			return err
		}
		for _, l := range count.Lines {
			if l.ProductID == productID {
				out = l
			}
		}
		return nil
	})
	if err != nil {
		return CountLine{}, err
	}
	return out, nil
}

// orNil is a figure read as text for the audit log: nil when it is empty.
func orNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ClearCountLine leaves a product not counted again: its line goes. It needs point.inventory.edit at
// the point and is recorded.
func ClearCountLine(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, countID,
	productID pgtype.UUID, now time.Time) error {
	g, err := s.Can(access.PointInventoryEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return err
	}
	op := audit.Operation{Action: ActionClearCountLine, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "count_id": countID, "product_id": productID}}
	return audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		if _, err := lockOpenCount(ctx, q, pointID, countID); err != nil {
			return err
		}
		lines, err := q.CountLines(ctx, countID)
		if err != nil {
			return fmt.Errorf("stock: read the lines: %w", err)
		}
		change.Target("inventories", countID)
		for _, l := range lines {
			if l.ProductID == productID {
				change.Deleted("inventory_lines", l.ID, audit.Fields{"inventory_id": countID, "product_id": productID,
					"counted": l.Counted, "counted_at": l.CountedAt.Time, "unit_price": orNil(l.UnitPrice)})
			}
		}
		if err := q.DeleteCountLine(ctx, db.DeleteCountLineParams{InventoryID: countID, ProductID: productID}); err != nil {
			return fmt.Errorf("stock: clear the line: %w", err)
		}
		return nil
	})
}

// expected is what should be there of a product for a line entered at a moment: for a count of the
// same day the balance at that moment, for an earlier day what the movements up to its end add up to;
// without the shipments feature less what was on the way from the point then (#812), which cannot be
// counted and is added to what was found. It answers it and what was aside then. See
// docs/operations/stock/inventory.md#goods-in-open-shipments.
func expected(ctx context.Context, q *db.Queries, pointID, productID pgtype.UUID, on time.Time,
	countedAt time.Time, loc *time.Location) (decimal.Decimal, aside, error) {
	params := db.MovementsUpToParams{PointID: pointID, ProductID: productID}
	if dateOf(countedAt.In(loc)).Equal(on) {
		params.Until = ts(countedAt)
	} else {
		params.Day = pgtype.Date{Time: on, Valid: true}
	}
	sum, err := q.MovementsUpTo(ctx, params)
	if err != nil {
		return decimal.Zero, aside{}, fmt.Errorf("stock: add the movements up: %w", err)
	}
	balance, err := parseDec(sum)
	if err != nil {
		return decimal.Zero, aside{}, err
	}
	a, err := asideAt(ctx, q, pointID, productID, params.Until, params.Day)
	if err != nil {
		return decimal.Zero, aside{}, err
	}
	return balance.Sub(a.away), a, nil
}

// aside is what a count names under a product and does not count: without the shipments feature what
// the point's shipments carried on the way (#812); with it what the shipments of its orders held ready to
// go (#940), whose goods already left the balance.
type aside struct {
	away  decimal.Decimal
	ready decimal.Decimal
}

// asideAt answers what was aside of a product at a moment, or at the end of a day of the point.
func asideAt(ctx context.Context, q *db.Queries, pointID, productID pgtype.UUID, until pgtype.Timestamptz,
	day pgtype.Date) (aside, error) {
	if !ordersReserve(ctx) {
		away, err := onTheWayAt(ctx, q, pointID, productID, until, day)
		return aside{away: away}, err
	}
	ready, err := q.ReadyAt(ctx, db.ReadyAtParams{PointID: pointID, ProductID: productID, Until: until, Day: day})
	if err != nil {
		return aside{}, fmt.Errorf("stock: read what is ready to go: %w", err)
	}
	r, err := parseDec(ready)
	return aside{ready: r}, err
}

// set names what was aside on a line.
func (a aside) set(line *CountLine) {
	if a.away.IsPositive() {
		line.OnTheWay = a.away.StringFixed(4)
	}
	if a.ready.IsPositive() {
		line.Ready = a.ready.StringFixed(4)
	}
}

// onTheWayAt answers what the point's shipments carried of a product on the way at a moment, or at the
// end of a day of the point.
func onTheWayAt(ctx context.Context, q *db.Queries, pointID, productID pgtype.UUID, until pgtype.Timestamptz,
	day pgtype.Date) (decimal.Decimal, error) {
	away, err := q.OnTheWayAt(ctx, db.OnTheWayAtParams{PointID: pointID, ProductID: productID, Until: until, Day: day})
	if err != nil {
		return decimal.Zero, fmt.Errorf("stock: read what is on the way: %w", err)
	}
	return parseDec(away)
}

// ReadCount answers a count of a point: its day, scope and lines — every active ingredient of its
// scope, by name, each saying whether it has a price at the point; what should be there and the
// difference only beside a quantity entered. It needs point.inventory.view at the point. See
// docs/operations/stock/inventory.md#how-it-goes.
func ReadCount(ctx context.Context, conn db.DBTX, s *access.Subject, pointID, countID pgtype.UUID,
	now time.Time) (Count, error) {
	if _, err := s.Can(access.PointInventoryView, access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
		return Count{}, err
	}
	q := db.New(conn)
	if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
		return Count{}, err
	}
	return readCount(ctx, q, s, pointID, countID)
}

// cardsOfCount are the cards a count shows, by name: the active ingredients of its scope today, and for an applied one
// also what it counted, whatever became of the card since — hidden, moved or deleted (#1392). Of a deleted category
// only what was counted is left. See docs/operations/stock/inventories.md#inventories.
func cardsOfCount(ctx context.Context, q *db.Queries, s *access.Subject, c db.LockCountRow) ([]db.CountScopeRow, error) {
	var out []db.CountScopeRow
	if !c.CategoryDeleted {
		scope, err := q.CountScope(ctx, db.CountScopeParams{OrgID: s.OrgID, Consumables: consumablesOn(ctx),
			CategoryID: c.CategoryID})
		if err != nil {
			return nil, fmt.Errorf("stock: read the count's ingredients: %w", err)
		}
		out = scope
	}
	if !c.AppliedAt.Valid {
		return out, nil
	}
	counted, err := q.CountedCards(ctx, c.ID)
	if err != nil {
		return nil, fmt.Errorf("stock: read what the count counted: %w", err)
	}
	listed := make(map[pgtype.UUID]bool, len(out))
	for _, card := range out {
		listed[card.ID] = true
	}
	for _, card := range counted {
		if !listed[card.ID] {
			out = append(out, db.CountScopeRow(card))
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return strings.ToLower(out[a].Name) < strings.ToLower(out[b].Name) })
	return out, nil
}

// readCount reads a count with its lines. Inside a write the count is already locked; outside one the
// lock ends with the statement.
func readCount(ctx context.Context, q *db.Queries, s *access.Subject, pointID, countID pgtype.UUID) (Count, error) {
	c, err := q.LockCount(ctx, db.LockCountParams{ID: countID, PointID: pointID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Count{}, access.ErrNotFound
	}
	if err != nil {
		return Count{}, fmt.Errorf("stock: find the count: %w", err)
	}
	p, err := q.GetPoint(ctx, db.GetPointParams{OrgID: s.OrgID, ID: pointID})
	if err != nil {
		return Count{}, fmt.Errorf("stock: find the point: %w", err)
	}
	loc, err := time.LoadLocation(p.Timezone)
	if err != nil {
		return Count{}, fmt.Errorf("stock: the point's timezone %q: %w", p.Timezone, err)
	}
	out := Count{ID: c.ID, PointID: pointID, CategoryID: c.CategoryID, CategoryName: c.CategoryName,
		CountedOn: c.CountedOn.Time, CreatedByName: c.CreatedByName, Lines: []CountLine{}}
	if c.AppliedAt.Valid {
		at := c.AppliedAt.Time
		out.AppliedAt = &at
	}
	scope, err := cardsOfCount(ctx, q, s, c)
	if err != nil {
		return Count{}, err
	}
	lines, err := q.CountLines(ctx, countID)
	if err != nil {
		return Count{}, fmt.Errorf("stock: read the lines: %w", err)
	}
	byProduct := make(map[pgtype.UUID]db.CountLinesRow, len(lines))
	for _, l := range lines {
		byProduct[l.ProductID] = l
	}
	prices, err := holds(s, access.PointPricesView, pointID)
	if err != nil {
		return Count{}, err
	}
	// What an applied count wrote, by product.
	type written struct {
		amount  decimal.Decimal
		opening bool
	}
	wrote := map[pgtype.UUID]written{}
	if c.AppliedAt.Valid {
		moves, err := q.CountMovements(ctx, countID)
		if err != nil {
			return Count{}, fmt.Errorf("stock: read what the count wrote: %w", err)
		}
		for _, m := range moves {
			a, err := parseDec(m.Amount)
			if err != nil {
				return Count{}, err
			}
			w := wrote[m.ProductID]
			w.amount = w.amount.Add(a)
			w.opening = w.opening || m.Type == MoveOpening
			wrote[m.ProductID] = w
		}
	}
	shortage, surplus, opening := decimal.Zero, decimal.Zero, decimal.Zero
	for _, card := range scope {
		_, priced, err := LastPrice(ctx, q, pointID, card.ID)
		if err != nil {
			return Count{}, err
		}
		line := CountLine{ProductID: card.ID, Name: card.Name, CategoryName: card.CategoryName, BaseUnit: card.BaseUnit,
			HasPrice: priced}
		if l, ok := byProduct[card.ID]; ok {
			found, err := parseDec(l.Counted)
			if err != nil {
				return Count{}, err
			}
			at := l.CountedAt.Time
			line.Counted, line.CountedAt = found.StringFixed(4), &at
			if l.UnitPrice != "" {
				u, err := parseDec(l.UnitPrice)
				if err != nil {
					return Count{}, err
				}
				line.UnitPrice = u.Mul(perPriceUnit(card.BaseUnit)).Round(2).StringFixed(2)
			}
			var exp decimal.Decimal
			var held aside
			if l.Expected != "" {
				// Applied: what should be there is kept; what was aside is read for the moment it was.
				if exp, err = parseDec(l.Expected); err != nil {
					return Count{}, err
				}
				until, day := pgtype.Timestamptz{}, pgtype.Date{}
				if dateOf(at.In(loc)).Equal(out.CountedOn) {
					until = ts(at)
				} else {
					day = pgtype.Date{Time: out.CountedOn, Valid: true}
				}
				if held, err = asideAt(ctx, q, pointID, card.ID, until, day); err != nil {
					return Count{}, err
				}
			} else if exp, held, err = expected(ctx, q, pointID, card.ID, out.CountedOn, at, loc); err != nil {
				return Count{}, err
			}
			held.set(&line)
			diff := found.Sub(exp)
			line.Expected, line.Difference = exp.StringFixed(4), diff.StringFixed(4)
			var cost decimal.Decimal
			known := true
			if c.AppliedAt.Valid {
				w := wrote[card.ID]
				cost, line.Opening = w.amount, w.opening
			} else if cost, known, line.Opening, err = estimate(ctx, q, pointID, card.ID, diff, priced, l.UnitPrice); err != nil {
				return Count{}, err
			}
			switch {
			case line.Opening:
				opening = opening.Add(cost)
			case cost.IsNegative():
				shortage = shortage.Sub(cost)
			default:
				surplus = surplus.Add(cost)
			}
			if prices && known {
				line.Cost = cost.Round(2).StringFixed(2)
			}
		} else {
			out.NotCounted++
			held, err := asideAt(ctx, q, pointID, card.ID, pgtype.Timestamptz{},
				pgtype.Date{Time: out.CountedOn, Valid: true})
			if err != nil {
				return Count{}, err
			}
			held.set(&line)
		}
		out.Lines = append(out.Lines, line)
	}
	if prices {
		out.Shortage, out.Surplus = shortage.Round(2).StringFixed(2), surplus.Round(2).StringFixed(2)
		out.Difference = surplus.Sub(shortage).Round(2).StringFixed(2)
		out.Opening = opening.Round(2).StringFixed(2)
	}
	return out, nil
}

// estimate is what a difference of an open count would cost: a shortage by batches, oldest first, a
// surplus at the last price, and for a product with no price at the point, at the price typed on its
// line, as an opening; known is false for an opening with no price typed.
func estimate(ctx context.Context, q *db.Queries, pointID, productID pgtype.UUID, diff decimal.Decimal, priced bool,
	typed string) (cost decimal.Decimal, known, opening bool, err error) {
	switch {
	case diff.IsZero():
		return decimal.Zero, true, false, nil
	case diff.IsNegative():
		batches, err := q.ProductBatches(ctx, db.ProductBatchesParams{PointID: pointID, ProductID: productID})
		if err != nil {
			return decimal.Zero, false, false, fmt.Errorf("stock: read the batches: %w", err)
		}
		taken, err := walkCost(batches, diff.Neg())
		return taken.Neg(), err == nil, false, err
	case priced:
		last, _, err := LastPrice(ctx, q, pointID, productID)
		return diff.Mul(last), err == nil, false, err
	case typed == "":
		return decimal.Zero, false, true, nil
	default:
		price, err := parseDec(typed)
		return diff.Mul(price), err == nil, true, err
	}
}

// Counts lists the counts of a point, newest first: day, scope, who started each, how many products
// were counted of how many in its scope, and for an applied one the sum of its differences — or, for
// a count of openings only, its opening stock — with point.prices.view; and the day the point was last
// counted. It needs point.inventory.view at the point. See docs/web/stock.md#counts.
func Counts(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID, now time.Time) (CountList, error) {
	if _, err := s.Can(access.PointInventoryView, access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
		return CountList{}, err
	}
	q := db.New(conn)
	if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
		return CountList{}, err
	}
	prices, err := holds(s, access.PointPricesView, pointID)
	if err != nil {
		return CountList{}, err
	}
	rows, err := q.PointCounts(ctx, pointID)
	if err != nil {
		return CountList{}, fmt.Errorf("stock: read the counts: %w", err)
	}
	out := CountList{Counts: make([]CountSummary, 0, len(rows))}
	for _, r := range rows {
		// Nothing is left of the scope of a deleted category but what was counted (#1392).
		of := r.Counted
		if !r.CategoryDeleted {
			if of, err = q.ScopeSize(ctx, db.ScopeSizeParams{OrgID: s.OrgID, Consumables: consumablesOn(ctx),
				CategoryID: r.CategoryID}); err != nil {
				return CountList{}, fmt.Errorf("stock: count the ingredients: %w", err)
			}
		}
		c := CountSummary{ID: r.ID, CategoryID: r.CategoryID, CategoryName: r.CategoryName, CountedOn: r.CountedOn.Time,
			CreatedByName: r.CreatedByName, Counted: r.Counted, Of: of}
		if r.AppliedAt.Valid {
			at := r.AppliedAt.Time
			c.AppliedAt = &at
			c.OpeningOnly = r.Openings > 0 && r.Differences == 0
			if prices {
				diff, err := parseDec(r.Difference)
				if err != nil {
					return CountList{}, err
				}
				opening, err := parseDec(r.Opening)
				if err != nil {
					return CountList{}, err
				}
				c.Difference, c.Opening = diff.Round(2).StringFixed(2), opening.Round(2).StringFixed(2)
			}
		}
		out.Counts = append(out.Counts, c)
	}
	last, err := q.LastCountOfPoint(ctx, pointID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return CountList{}, fmt.Errorf("stock: read the last count: %w", err)
	}
	if last.Valid {
		d := last.Time
		out.LastCountedOn = &d
	}
	return out, nil
}
