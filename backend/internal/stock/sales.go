package stock

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/discounts"
	"github.com/DrSamoshin/crew_system/backend/internal/economics"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/db"
)

// Guests' orders on site and to go (#1117, the sales feature, story #1101): an order is written when the
// guest pays, with point.sales.edit at a point that has the order type, apart from stock — no stock right
// and no price right is needed. Its lines snapshot the name, the category and the external price in force
// at the point that day; a line's total is rounded on its own and the order is the sum of its lines. The
// method is required and the point's day is the day it was paid. It is open — In progress on the screens —
// and reserves as every open order does: a product kept in stock itself, one made by its recipe its
// ingredients, one without a recipe nothing. Its lines are fixed and it is never cancelled. See
// docs/operations/selling/order.md#a-guests-order.
//
// A line carries one discount of the organisation's shown list or none (#1118): a percentage or a sum taken off
// the line, never below zero. One on the whole order replaces those of the lines: a percentage goes to every
// line, a sum is spread over the lines in proportion to their totals, the last line taking the rest of the
// rounding. The line keeps the discount, its name and the money taken off. See
// docs/operations/discounts/directory.md#what-an-entry-carries.
//
// An order carries any number of tags of the organisation's list and a comment of up to 500 characters (#1119),
// chosen when it is written and changed at any time with point.sales.edit, a completed order too. A hidden tag
// is not offered and stays on the orders that carry it. Tags move no price, no discount and no stock. See
// docs/operations/selling/tags.md.
//
// A delivery to a guest is a guest's order of Sales too (#1124): written paid at a point with the order type
// Shipment, with the guest's name, telephone and address, the day it is needed, the delivery price and the
// method; its lines are anything with an external price at the point, priced, discounted and tagged as any
// guest's. It has no Paid and completed: its shipment is made when it is completed. See
// docs/operations/transfers/shipment-and-receipt.md#delivery-to-a-guest.

// The operationIds of a guest's order's writes, recorded as their actions.
const (
	ActionCreateSaleOrder     = "createSaleOrder"
	ActionChangeSaleOrderTags = "changeSaleOrderTags"
)

// The order types a guest's order is written with here, and its methods of payment.
const (
	OrderTypeOnSite   = "on_site"
	OrderTypeTakeaway = "takeaway"
	PaymentCash       = "cash"
	PaymentCard       = "card"
	PaymentTransfer   = "transfer"
)

var (
	// ErrSaleOrderType is returned for a type other than on site or takeaway, or one the point does not
	// work with.
	ErrSaleOrderType = errors.New("stock: the point does not take orders of this type")
	// ErrSalePayment is returned for a method of payment that is missing or is not cash, card or transfer.
	ErrSalePayment = errors.New("stock: a guest's order is paid by cash, card or transfer")
	// ErrSaleProduct is returned for a line of a card that is not a shown product of the organisation with
	// an external price at the point that day.
	ErrSaleProduct = errors.New("stock: only a shown product with an external price at the point is sold")
	// ErrSaleDiscount is returned for a discount that is not a shown one of the organisation's list.
	ErrSaleDiscount = errors.New("stock: a discount comes from the organisation's shown list")
	// ErrSaleTag is returned for a tag that is not a shown one of the organisation's list, unless the order
	// already carries it.
	ErrSaleTag = errors.New("stock: a tag comes from the organisation's shown list")
	// ErrSaleComment is returned for a comment over 500 characters.
	ErrSaleComment = errors.New("stock: an order's comment has up to 500 characters")
	// ErrSaleDeliveryComplete is returned for a delivery written and completed in one act: it has no Paid and
	// completed (#1124).
	ErrSaleDeliveryComplete = errors.New("stock: a delivery is completed when its shipment is made, not when it is paid")
)

// SaleLineDraft is a line as it is entered: a product and how many, in its unit or in kg / l.
type SaleLineDraft struct {
	ProductID pgtype.UUID
	Quantity  string
	Unit      string
	// DiscountID is the discount of the line, none when not valid (#1118).
	DiscountID pgtype.UUID
}

// SaleOrderDraft is a guest's order as it is entered: its type, the method of payment and its lines.
type SaleOrderDraft struct {
	Type          string
	PaymentMethod string
	Lines         []SaleLineDraft
	// DiscountID is a discount on the whole order, none when not valid; it replaces those of the lines (#1118).
	DiscountID pgtype.UUID
	// TagIDs are the tags it carries and Comment its comment (#1119).
	TagIDs  []pgtype.UUID
	Comment string
	// Complete writes and completes it in one act: Paid and completed (#1120).
	Complete bool
	// Delivery is the guest a delivery goes to, with the order type Shipment (#1124).
	Delivery *SaleDelivery
}

// SaleDelivery is a delivery's guest: name, telephone and address, the day it is needed and the delivery price,
// zero or more.
type SaleDelivery struct {
	Name          string
	Phone         string
	Address       string
	NeededOn      time.Time
	DeliveryPrice string
}

// SaleTag is a tag of the organisation's list, by its name now.
type SaleTag struct {
	ID   pgtype.UUID
	Name string
}

// SaleDiscount is a shown discount of the organisation's list: its name, and a percentage or a sum.
type SaleDiscount struct {
	ID    pgtype.UUID
	Name  string
	Kind  string
	Value string
}

// SaleProduct is a product sold at a point, for a tile: its name, unit and category, and the external
// price of a kilogram, litre or piece.
type SaleProduct struct {
	ID           pgtype.UUID
	Name         string
	BaseUnit     string
	CategoryID   pgtype.UUID
	CategoryName string
	Price        string
}

// SaleLine is a line of a guest's order as it was written: the snapshots, how many in the base unit, the
// price of a kilogram, litre or piece, and the line's total.
type SaleLine struct {
	ID           pgtype.UUID
	ProductID    pgtype.UUID
	Name         string
	CategoryName string
	BaseUnit     string
	Quantity     string
	UnitPrice    string
	Total        string
	// The discount the line took, its name and the money taken off (#1118); empty for none.
	DiscountID     pgtype.UUID
	DiscountName   string
	DiscountAmount string
	// Refunded is how much of it was given back, in the base unit; Quantity and Total are then what is left
	// (#1121).
	Refunded string
	// FromStock is what the line takes from stock, in the base unit; empty or zero for nothing.
	// Only that may come back into stock on a refund (#1135).
	FromStock string
	// CardDeleted says its card is deleted: nothing of it comes back into stock with a refund (#1392).
	CardDeleted bool
}

// SaleOrder is a guest's order: its number on its day, its type and status, how and on which day it was
// paid, its total, who wrote it and when, and its lines in their order.
type SaleOrder struct {
	ID            pgtype.UUID
	PointID       pgtype.UUID
	Number        int32
	Day           time.Time
	Type          string
	Status        string
	PaymentMethod string
	PaidOn        time.Time
	// PaidAt is the moment it was paid, of its payment in order_transactions (#1376).
	PaidAt        time.Time
	Total         string
	CreatedByName string
	CreatedAt     time.Time
	Lines         []SaleLine
	// Tags are the tags it carries, by name, and Comment its comment (#1119).
	Tags    []SaleTag
	Comment string
	// CompletedAt and CompletedOn say when it was completed and the point's day its cost stands on (#1120).
	CompletedAt *time.Time
	CompletedOn *time.Time
	// Of a delivery (#1124): the guest, the day needed, the delivery price and the day it was given back.
	GuestName          string
	GuestPhone         string
	GuestAddress       string
	NeededOn           *time.Time
	DeliveryPrice      string
	DeliveryRefundedOn *time.Time
	// Its refunds; Refunded says how far it is refunded (RefundedPartly, RefundedWhole or nothing), Refundable
	// whether anything is left to refund of a completed one, BringsNow its total less what was given back (#1121).
	Refunds    []SaleRefund
	Refunded   string
	Refundable bool
	BringsNow  string
	// ShipsAgain says a completed delivery whose latest shipment was cancelled or not accepted, with something not
	// refunded, may be shipped again (#1155).
	ShipsAgain bool
	// ShipmentStatus is the status of a completed delivery's latest shipment (#1368).
	ShipmentStatus string
}

// salesAt finds the point and answers its today, for whoever holds the right there.
func salesAt(ctx context.Context, q *db.Queries, s *access.Subject, right access.Right, pointID pgtype.UUID,
	now time.Time) (time.Time, error) {
	if _, err := s.Can(right, access.PointResource{ID: pointID, OrgID: s.OrgID}); err != nil {
		return time.Time{}, err
	}
	return pointToday(ctx, q, s, pointID, now)
}

// SaleProducts answers what is sold at the point today, for the tiles: the shown products of the
// organisation with an external price in force there, with a recipe or without, by category and name, each
// with its category and that price. It needs point.sales.edit, and neither catalog.view nor prices.view: an
// external price is known to everybody. See docs/web/sales.md#new-order.
func SaleProducts(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID,
	now time.Time) ([]SaleProduct, error) {
	q := db.New(conn)
	today, err := salesAt(ctx, q, s, access.PointSalesEdit, pointID, now)
	if err != nil {
		return nil, err
	}
	rows, err := q.SaleProducts(ctx, db.SaleProductsParams{PointID: pointID, Day: pgtype.Date{Time: today, Valid: true},
		OrgID: s.OrgID})
	if err != nil {
		return nil, fmt.Errorf("stock: read what is sold: %w", err)
	}
	out := make([]SaleProduct, 0, len(rows))
	for _, r := range rows {
		price, err := parseDec(r.Price)
		if err != nil {
			return nil, err
		}
		out = append(out, SaleProduct{ID: r.ID, Name: r.Name, BaseUnit: r.BaseUnit, CategoryID: r.CategoryID,
			CategoryName: r.CategoryName, Price: price.StringFixed(2)})
	}
	return out, nil
}

// SaleDiscounts answers the shown discounts of the organisation's list, by name: what the till chooses from.
// It needs point.sales.edit at the point, and not settings.view. See
// docs/operations/discounts/directory.md#what-an-entry-carries.
func SaleDiscounts(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID,
	now time.Time) ([]SaleDiscount, error) {
	q := db.New(conn)
	if _, err := salesAt(ctx, q, s, access.PointSalesEdit, pointID, now); err != nil {
		return nil, err
	}
	rows, err := q.SaleDiscounts(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("stock: read the discounts: %w", err)
	}
	out := make([]SaleDiscount, 0, len(rows))
	for _, r := range rows {
		v, err := parseDec(r.Value)
		if err != nil {
			return nil, err
		}
		out = append(out, SaleDiscount{ID: r.ID, Name: r.Name, Kind: r.Kind, Value: v.StringFixed(2)})
	}
	return out, nil
}

// SaleTags answers the shown tags of the organisation's list, by name: what the till chooses from. It needs
// point.sales.edit at the point, and not settings.view. See docs/operations/selling/tags.md.
func SaleTags(ctx context.Context, conn db.DBTX, s *access.Subject, pointID pgtype.UUID, now time.Time) ([]SaleTag, error) {
	q := db.New(conn)
	if _, err := salesAt(ctx, q, s, access.PointSalesEdit, pointID, now); err != nil {
		return nil, err
	}
	rows, err := q.SaleTags(ctx, s.OrgID)
	if err != nil {
		return nil, fmt.Errorf("stock: read the tags: %w", err)
	}
	out := make([]SaleTag, 0, len(rows))
	for _, r := range rows {
		out = append(out, SaleTag{ID: r.ID, Name: r.Name})
	}
	return out, nil
}

// saleTags checks the tags of an order: each a shown tag of the organisation, or one the order already carries
// (kept), each once in the answer, in the order given.
func saleTags(ctx context.Context, q *db.Queries, s *access.Subject, ids []pgtype.UUID,
	kept map[pgtype.UUID]bool) ([]pgtype.UUID, error) {
	out := make([]pgtype.UUID, 0, len(ids))
	seen := map[pgtype.UUID]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		t, err := q.SaleTag(ctx, db.SaleTagParams{OrgID: s.OrgID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrSaleTag
		}
		if err != nil {
			return nil, fmt.Errorf("stock: read the tag: %w", err)
		}
		if !t.IsActive && !kept[id] {
			return nil, ErrSaleTag
		}
		out = append(out, id)
	}
	return out, nil
}

// writeTags puts the tags and the comment on an order.
func writeTags(ctx context.Context, q *db.Queries, orderID pgtype.UUID, tags []pgtype.UUID, comment string,
	now time.Time) error {
	if err := q.DeleteOrderTags(ctx, orderID); err != nil {
		return fmt.Errorf("stock: take the tags off: %w", err)
	}
	for _, id := range tags {
		if err := q.InsertOrderTag(ctx, db.InsertOrderTagParams{OrderID: orderID, TagID: id}); err != nil {
			return fmt.Errorf("stock: put the tag on: %w", err)
		}
	}
	if err := q.SetOrderComment(ctx, db.SetOrderCommentParams{Comment: textOf(comment), Now: ts(now), ID: orderID}); err != nil {
		return fmt.Errorf("stock: write the comment: %w", err)
	}
	return nil
}

// tagsOf is the tags as the audit log records them.
func tagsOf(ids []pgtype.UUID) []pgtype.UUID {
	if ids == nil {
		return []pgtype.UUID{}
	}
	return ids
}

// ChangeSaleOrderTags replaces the tags and the comment of a guest's order on site or to go, at any time, a
// completed one included: each tag a shown one of the list or one the order already carries, the comment up to
// 500 characters. Nothing else of the order changes: no price, no discount, no stock. It needs point.sales.edit
// and is recorded. See docs/operations/selling/tags.md and docs/operations/selling/order.md#tags-and-a-comment.
func ChangeSaleOrderTags(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID, orderID pgtype.UUID,
	tagIDs []pgtype.UUID, comment string, now time.Time) (SaleOrder, error) {
	g, err := s.Can(access.PointSalesEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return SaleOrder{}, err
	}
	op := audit.Operation{Action: ActionChangeSaleOrderTags, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: map[string]any{"point_id": pointID, "order_id": orderID, "tag_ids": tagsOf(tagIDs),
			"comment": comment}}
	var out SaleOrder
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		if _, err := pointToday(ctx, q, s, pointID, now); err != nil {
			return err
		}
		o, err := q.LockGuestOrderAny(ctx, db.LockGuestOrderAnyParams{ID: orderID, PointID: pointID})
		if errors.Is(err, pgx.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("stock: find the order: %w", err)
		}
		if err := checkSaleComment(comment); err != nil {
			return err
		}
		carried, err := q.OrderTagsOf(ctx, []pgtype.UUID{orderID})
		if err != nil {
			return fmt.Errorf("stock: read the tags: %w", err)
		}
		kept := map[pgtype.UUID]bool{}
		before := make([]pgtype.UUID, 0, len(carried))
		for _, t := range carried {
			kept[t.ID] = true
			before = append(before, t.ID)
		}
		tags, err := saleTags(ctx, q, s, tagIDs, kept)
		if err != nil {
			return err
		}
		if err := writeTags(ctx, q, orderID, tags, comment, now); err != nil {
			return err
		}
		change.Target("orders", orderID)
		if err := change.Updated("orders", orderID, audit.Fields{"tag_ids": before, "comment": o.Comment},
			audit.Fields{"tag_ids": tags, "comment": comment}); err != nil {
			return err
		}
		out, err = readSaleOrder(ctx, q, pointID, orderID)
		return err
	})
	if err != nil {
		return SaleOrder{}, err
	}
	return out, nil
}

// checkSaleComment refuses a comment over 500 characters.
func checkSaleComment(comment string) error {
	if utf8.RuneCountInString(comment) > 500 {
		return ErrSaleComment
	}
	return nil
}

// saleLine is a checked line of a guest's order: gross is the price of its quantity before rounding.
type saleLine struct {
	draft    SaleLineDraft
	card     db.SaleProductRow
	quantity decimal.Decimal
	price    decimal.Decimal
	gross    decimal.Decimal
	total    decimal.Decimal
	discount *db.SaleDiscountRow
	off      decimal.Decimal
}

// saleDiscount finds a shown discount of the organisation, refusing any other.
func saleDiscount(ctx context.Context, q *db.Queries, s *access.Subject, id pgtype.UUID) (*db.SaleDiscountRow, error) {
	d, err := q.SaleDiscount(ctx, db.SaleDiscountParams{OrgID: s.OrgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrSaleDiscount
	}
	if err != nil {
		return nil, fmt.Errorf("stock: read the discount: %w", err)
	}
	if !d.IsActive {
		return nil, ErrSaleDiscount
	}
	return &d, nil
}

// applyDiscounts takes the discounts off the lines: each line's own, or the whole order's in place of them. A
// percentage is taken off each line; a sum off a line, never below zero, and a sum on the whole order is spread
// in proportion to the lines' totals, the last line taking the rest of the rounding. Each total is then
// round(price × quantity − discount), half up.
func applyDiscounts(ctx context.Context, q *db.Queries, s *access.Subject, lines []saleLine, whole pgtype.UUID) error {
	hundred := decimal.NewFromInt(100)
	percentOff := func(l *saleLine, d *db.SaleDiscountRow) error {
		v, err := parseDec(d.Value)
		if err != nil {
			return err
		}
		l.off = l.gross.Mul(v).Div(hundred).Round(2)
		return nil
	}
	if whole.Valid {
		d, err := saleDiscount(ctx, q, s, whole)
		if err != nil {
			return err
		}
		for i := range lines {
			lines[i].discount = d
		}
		if d.Kind == discounts.KindPercent {
			for i := range lines {
				if err := percentOff(&lines[i], d); err != nil {
					return err
				}
			}
		} else {
			v, err := parseDec(d.Value)
			if err != nil {
				return err
			}
			sum := decimal.Zero
			for _, l := range lines {
				sum = sum.Add(l.gross.Round(2))
			}
			v = decimal.Min(v, sum)
			left := v
			for i := range lines {
				l := &lines[i]
				share := left
				if i < len(lines)-1 && sum.IsPositive() {
					share = v.Mul(l.gross.Round(2)).Div(sum).Round(2)
				}
				l.off = decimal.Min(share, l.gross.Round(2))
				left = left.Sub(l.off)
			}
		}
	} else {
		for i := range lines {
			l := &lines[i]
			if !l.draft.DiscountID.Valid {
				continue
			}
			d, err := saleDiscount(ctx, q, s, l.draft.DiscountID)
			if err != nil {
				return err
			}
			l.discount = d
			if d.Kind == discounts.KindPercent {
				if err := percentOff(l, d); err != nil {
					return err
				}
				continue
			}
			v, err := parseDec(d.Value)
			if err != nil {
				return err
			}
			l.off = decimal.Min(v, l.gross.Round(2))
		}
	}
	for i := range lines {
		l := &lines[i]
		l.total = decimal.Max(l.gross.Sub(l.off).Round(2), decimal.Zero)
	}
	return nil
}

// saleLines checks the lines of a guest's order: each a shown product of the organisation sold with an
// external price in force at the point on day, on one line, how many above zero in its unit or in kg / l.
// Each takes that price, and its total is rounded on its own.
func saleLines(ctx context.Context, q *db.Queries, s *access.Subject, pointID pgtype.UUID, lines []SaleLineDraft,
	day time.Time) ([]saleLine, error) {
	if len(lines) == 0 {
		return nil, ErrOrderNoLines
	}
	out := make([]saleLine, 0, len(lines))
	seen := map[pgtype.UUID]bool{}
	for _, l := range lines {
		if seen[l.ProductID] {
			return nil, ErrOrderProductTwice
		}
		seen[l.ProductID] = true
		n, ok := number(l.Quantity, 4, 10, true)
		if !ok {
			return nil, ErrOrderQuantity
		}
		card, err := q.SaleProduct(ctx, db.SaleProductParams{OrgID: s.OrgID, ID: l.ProductID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrSaleProduct
		}
		if err != nil {
			return nil, fmt.Errorf("stock: read the card: %w", err)
		}
		if !card.IsSold || !card.IsActive {
			return nil, ErrSaleProduct
		}
		f, ok := factor(l.Unit, card.BaseUnit)
		if !ok {
			return nil, ErrSupplyUnit
		}
		base := n.Mul(f)
		if base.GreaterThanOrEqual(decimal.New(1, 10)) || !base.Round(4).IsPositive() {
			return nil, ErrOrderQuantity
		}
		row, err := q.ProductPointPriceInForce(ctx, db.ProductPointPriceInForceParams{ProductID: card.ID,
			PointID: pointID, Kind: "external", Day: pgtype.Date{Time: day, Valid: true}})
		if errors.Is(err, pgx.ErrNoRows) || err == nil && row.Price == "" {
			return nil, ErrSaleProduct
		}
		if err != nil {
			return nil, fmt.Errorf("stock: read the external price: %w", err)
		}
		price, err := parseDec(row.Price)
		if err != nil {
			return nil, err
		}
		quantity := base.Round(4)
		out = append(out, saleLine{draft: l, card: card, quantity: quantity, price: price,
			gross: price.Mul(quantity).Div(perPriceUnit(card.BaseUnit)),
			total: lineWorth(price, quantity, card.BaseUnit)})
	}
	return out, nil
}

// saleTakes says whether the point works with the order type.
func saleTakes(ctx context.Context, q *db.Queries, pointID pgtype.UUID, kind string) (bool, error) {
	types, err := q.PointOrderTypes(ctx, []pgtype.UUID{pointID})
	if err != nil {
		return false, fmt.Errorf("stock: read the order types: %w", err)
	}
	if len(types) == 0 {
		return false, nil
	}
	switch kind {
	case OrderTypeOnSite:
		return types[0].OrdersOnSite, nil
	case OrderTypeTakeaway:
		return types[0].OrdersTakeaway, nil
	case OrderTypeShipment:
		return types[0].OrdersShipment, nil
	}
	return false, nil
}

// CreateSaleOrder writes a guest's order on site or to go at a point that works with its type, when the
// guest pays: its lines (see saleLines), the method — cash, card or transfer — and the point's today as the
// day it is written and paid. It is open; its total is the sum of the lines; the number is taken inside the
// insert, per point and day, one sequence for every type. Each line takes from stock all of a product kept
// in stock and nothing of one made by its recipe, so it reserves as every open order does. Nothing leaves
// stock. It needs point.sales.edit and is recorded. See docs/operations/selling/order.md#a-guest-pays-first,
// #lines, #payment and #numbering.
func CreateSaleOrder(ctx context.Context, conn audit.Beginner, s *access.Subject, pointID pgtype.UUID,
	d SaleOrderDraft, now time.Time) (SaleOrder, error) {
	g, err := s.Can(access.PointSalesEdit, access.PointResource{ID: pointID, OrgID: s.OrgID})
	if err != nil {
		return SaleOrder{}, err
	}
	lines := make([]map[string]any, 0, len(d.Lines))
	for _, l := range d.Lines {
		line := map[string]any{"product_id": l.ProductID, "quantity": l.Quantity, "unit": l.Unit}
		if l.DiscountID.Valid {
			line["discount_id"] = l.DiscountID
		}
		lines = append(lines, line)
	}
	request := map[string]any{"point_id": pointID, "type": d.Type, "payment_method": d.PaymentMethod, "lines": lines,
		"tag_ids": tagsOf(d.TagIDs), "comment": d.Comment, "complete": d.Complete}
	if d.DiscountID.Valid {
		request["discount_id"] = d.DiscountID
	}
	op := audit.Operation{Action: ActionCreateSaleOrder, OrgID: s.OrgID, UserID: s.UserID, Actor: s.Actor(g),
		PointID: pointID, Request: request}
	var out SaleOrder
	err = audit.Write(ctx, conn, op, func(ctx context.Context, tx pgx.Tx, change *audit.Change) error {
		q := db.New(tx)
		today, err := pointToday(ctx, q, s, pointID, now)
		if err != nil {
			return err
		}
		takes, err := saleTakes(ctx, q, pointID, d.Type)
		if err != nil {
			return err
		}
		if !takes {
			return ErrSaleOrderType
		}
		switch d.PaymentMethod {
		case PaymentCash, PaymentCard, PaymentTransfer:
		default:
			return ErrSalePayment
		}
		// A delivery goes to a guest with a name, telephone and address, and is never paid and completed at once.
		delivering := d.Type == OrderTypeShipment
		if delivering != (d.Delivery != nil) {
			return ErrOrderCustomer
		}
		var deliveryPrice decimal.Decimal
		if delivering {
			if d.Complete {
				return ErrSaleDeliveryComplete
			}
			if deliveryPrice, err = checkShipGuest(Guest{Name: d.Delivery.Name, Phone: d.Delivery.Phone,
				Address: d.Delivery.Address, DeliveryPrice: d.Delivery.DeliveryPrice}); err != nil {
				return err
			}
		}
		checked, err := saleLines(ctx, q, s, pointID, d.Lines, today)
		if err != nil {
			return err
		}
		if err := applyDiscounts(ctx, q, s, checked, d.DiscountID); err != nil {
			return err
		}
		if err := checkSaleComment(d.Comment); err != nil {
			return err
		}
		tags, err := saleTags(ctx, q, s, d.TagIDs, nil)
		if err != nil {
			return err
		}
		w := saleWrite{kind: d.Type, method: d.PaymentMethod, day: today, lines: checked,
			comment: d.Comment, tags: tags}
		if delivering {
			w.delivery, w.deliveryPrice = d.Delivery, deliveryPrice
		}
		orderID, created, err := writeSaleOrder(ctx, q, s, change, pointID, w, now)
		if err != nil {
			return err
		}
		on := today.Format(time.DateOnly)
		if d.Complete {
			if err := completeSaleOrder(ctx, q, s, change, pointID, orderID, today, now, false); err != nil {
				return err
			}
			// Recorded once, as it stands at the end of the write: created, and completed.
			created["status"], created["completed_at"], created["completed_on"] = OrderCompleted, now, on
			change.Created("orders", orderID, created)
		}
		out, err = readSaleOrder(ctx, q, pointID, orderID)
		return err
	})
	if err != nil {
		return SaleOrder{}, err
	}
	return out, nil
}

// readSaleOrder answers a guest's order of the point on site or to go, with its lines: a list of one.
func readSaleOrder(ctx context.Context, q *db.Queries, pointID, orderID pgtype.UUID) (SaleOrder, error) {
	out, err := readSaleOrders(ctx, q, pointID, []pgtype.UUID{orderID})
	if err != nil {
		return SaleOrder{}, err
	}
	return out[0], nil
}

// readSaleOrders answers the guests' orders of the point given, in their order, each with its lines, tags and
// refunds. The number of queries does not depend on how many there are (#1395). One that is not there is not found.
func readSaleOrders(ctx context.Context, q *db.Queries, pointID pgtype.UUID, ids []pgtype.UUID) ([]SaleOrder, error) {
	out := make([]SaleOrder, 0, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	heads, err := q.GuestOrders(ctx, db.GuestOrdersParams{Ids: ids, PointID: pointID})
	if err != nil {
		return nil, fmt.Errorf("stock: find the orders: %w", err)
	}
	byID := make(map[pgtype.UUID]db.GuestOrdersRow, len(heads))
	var deliveries []pgtype.UUID
	for _, o := range heads {
		byID[o.ID] = o
		if o.Status == OrderCompleted && o.Type == OrderTypeShipment {
			deliveries = append(deliveries, o.ID)
		}
	}
	for _, id := range ids {
		if _, ok := byID[id]; !ok {
			return nil, access.ErrNotFound
		}
	}
	tagRows, err := q.OrderTagsOf(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("stock: read the tags: %w", err)
	}
	tags := byOrder(tagRows, func(r db.OrderTagsOfRow) pgtype.UUID { return r.OrderID })
	lineRows, err := q.GuestOrderLines(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("stock: read the lines: %w", err)
	}
	lines := byOrder(lineRows, func(r db.GuestOrderLinesRow) pgtype.UUID { return r.OrderID })
	refundRows, err := q.SaleOrderRefunds(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("stock: read the refunds: %w", err)
	}
	refunds := byOrder(refundRows, func(r db.SaleOrderRefundsRow) pgtype.UUID { return r.OrderID })
	shipments, err := latestShipments(ctx, q, deliveries)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		o := saleHead(byID[id], pointID)
		for _, t := range tags[id] {
			o.Tags = append(o.Tags, SaleTag{ID: t.ID, Name: t.Name})
		}
		for _, r := range lines[id] {
			quantity, err := parseDec(r.Quantity)
			if err != nil {
				return nil, err
			}
			o.Lines = append(o.Lines, SaleLine{ID: r.ID, ProductID: r.ProductID, Name: r.Name,
				CategoryName: r.CategoryName, BaseUnit: r.BaseUnit, Quantity: quantity.StringFixed(4),
				UnitPrice: r.UnitPrice, Total: r.Total, DiscountID: r.DiscountID, DiscountName: r.DiscountName,
				DiscountAmount: r.DiscountAmount, FromStock: r.FromStock, CardDeleted: r.CardDeleted})
		}
		if err := saleRefunds(&o, refunds[id], shipments[id].Status); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

// byOrder puts rows read for many orders apart by their order, each order's in the order they were read.
func byOrder[R any](rows []R, order func(R) pgtype.UUID) map[pgtype.UUID][]R {
	out := map[pgtype.UUID][]R{}
	for _, r := range rows {
		out[order(r)] = append(out[order(r)], r)
	}
	return out
}

// latestShipments answers the latest shipment of each order that has one.
func latestShipments(ctx context.Context, q *db.Queries, ids []pgtype.UUID) (map[pgtype.UUID]db.ShipmentsOfOrdersRow, error) {
	out := map[pgtype.UUID]db.ShipmentsOfOrdersRow{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.ShipmentsOfOrders(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("stock: read the orders' shipments: %w", err)
	}
	for _, r := range rows {
		out[r.OrderID] = r
	}
	return out, nil
}

// saleHead is a guest's order's head as GuestOrders reads it.
func saleHead(o db.GuestOrdersRow, pointID pgtype.UUID) SaleOrder {
	out := SaleOrder{ID: o.ID, PointID: pointID, Number: o.Number, Day: o.OccurredOn.Time, Type: o.Type,
		Status: o.Status, PaymentMethod: o.PaymentMethod, PaidOn: o.PaidOn.Time, PaidAt: o.PaidAt.Time, Total: o.Total,
		CreatedByName: o.CreatedByName, CreatedAt: o.CreatedAt.Time, Lines: []SaleLine{}, Tags: []SaleTag{},
		Comment: o.Comment}
	if o.CompletedAt.Valid {
		at := o.CompletedAt.Time
		out.CompletedAt = &at
	}
	if o.CompletedOn.Valid {
		on := o.CompletedOn.Time
		out.CompletedOn = &on
	}
	out.GuestName, out.GuestPhone, out.GuestAddress = o.GuestName, o.GuestPhone, o.GuestAddress
	if o.DeliveryPrice != "" {
		out.DeliveryPrice = fixed2(o.DeliveryPrice)
	}
	if o.NeededOn.Valid {
		needed := o.NeededOn.Time
		out.NeededOn = &needed
	}
	if o.DeliveryRefundedOn.Valid {
		back := o.DeliveryRefundedOn.Time
		out.DeliveryRefundedOn = &back
	}
	return out
}

// saleWrite is a guest's order as it is written paid: its type, how it was paid, the day it is written and
// paid, a delivery's guest and price, the checked lines, the tags and comment.
type saleWrite struct {
	kind, method  string
	day           time.Time
	delivery      *SaleDelivery
	deliveryPrice decimal.Decimal
	lines         []saleLine
	comment       string
	tags          []pgtype.UUID
}

// writeSaleOrder writes a guest's order paid and open, on w.day, with its lines, tags and comment, and records
// it. Its total is the sum of the lines and a delivery's price. It answers the order's id and the fields it was
// recorded with.
func writeSaleOrder(ctx context.Context, q *db.Queries, s *access.Subject, change *audit.Change,
	pointID pgtype.UUID, w saleWrite, now time.Time) (pgtype.UUID, audit.Fields, error) {
	none := pgtype.UUID{}
	// The order is the sum of its lines, and a delivery's price.
	total := w.deliveryPrice
	for _, l := range w.lines {
		total = total.Add(l.total)
	}
	totalN, err := numeric(total, 2)
	if err != nil {
		return none, nil, err
	}
	if _, err := q.LockPointForOrder(ctx, pointID); err != nil {
		return none, nil, fmt.Errorf("stock: lock the point: %w", err)
	}
	params := db.InsertGuestOrderParams{PointID: pointID, OccurredOn: pgtype.Date{Time: w.day, Valid: true},
		Type: w.kind, Total: totalN, CreatedBy: s.UserID, Now: ts(now)}
	if w.delivery != nil {
		price, err := numeric(w.deliveryPrice, 2)
		if err != nil {
			return none, nil, err
		}
		params.GuestName, params.GuestPhone = textOf(w.delivery.Name), textOf(w.delivery.Phone)
		params.GuestAddress, params.DeliveryPrice = textOf(w.delivery.Address), price
		params.NeededOn = pgtype.Date{Time: dateOf(w.delivery.NeededOn), Valid: true}
	}
	row, err := q.InsertGuestOrder(ctx, params)
	if err != nil {
		return none, nil, fmt.Errorf("stock: write the order: %w", err)
	}
	change.Target("orders", row.ID)
	created := audit.Fields{"point_id": pointID, "number": row.Number, "occurred_on": w.day.Format(time.DateOnly),
		"type": w.kind, "customer": CustomerGuest, "status": OrderOpen,
		"total": total.StringFixed(2), "created_by": s.UserID,
		"comment": w.comment, "tag_ids": w.tags}
	if w.delivery != nil {
		created["guest_name"], created["guest_phone"], created["guest_address"] = w.delivery.Name,
			w.delivery.Phone, w.delivery.Address
		created["delivery_price"] = w.deliveryPrice.StringFixed(2)
		created["needed_on"] = dateOf(w.delivery.NeededOn).Format(time.DateOnly)
	}
	change.Created("orders", row.ID, created)
	// What the guest paid, on the day they paid (#1364).
	if err := writePayment(ctx, q, s, change, pointID, row.ID, total, w.method, w.day, now); err != nil {
		return none, nil, err
	}
	// A line keeps the rate of the day its income stands on, so a later change moves no past sale (#1321).
	var offered *decimal.Decimal
	if vatOn(ctx) {
		if offered, err = economics.RateOn(ctx, q, s.OrgID, w.day); err != nil {
			return none, nil, err
		}
	}
	for i, l := range w.lines {
		fields := audit.Fields{"order_id": row.ID, "position": i + 1, "product_id": l.card.ID,
			"quantity": l.quantity.StringFixed(4), "name": l.card.Name,
			"category_name": l.card.CategoryName, "unit_price": l.price.StringFixed(2),
			"total": l.total.StringFixed(2)}
		params := db.InsertGuestOrderLineParams{}
		rate, err := lineRate(l.card, offered)
		if err != nil {
			return none, nil, err
		}
		if rate != nil {
			fields["vat_rate"] = rate.StringFixed(2)
			if params.VatRate, err = economics.StoredRate(rate); err != nil {
				return none, nil, err
			}
		}
		if l.discount != nil {
			fields["discount_id"], fields["discount_name"] = l.discount.ID, l.discount.Name
			fields["discount_amount"] = l.off.StringFixed(2)
			off, err := numeric(l.off, 2)
			if err != nil {
				return none, nil, err
			}
			params.DiscountID, params.DiscountName = l.discount.ID, pgtype.Text{String: l.discount.Name, Valid: true}
			params.DiscountAmount = off
		}
		qn, err := numeric(l.quantity, 4)
		if err != nil {
			return none, nil, err
		}
		price, err := numeric(l.price, 2)
		if err != nil {
			return none, nil, err
		}
		lt, err := numeric(l.total, 2)
		if err != nil {
			return none, nil, err
		}
		params.OrderID, params.Position, params.ProductID, params.Quantity = row.ID, int32(i+1), l.card.ID, qn
		params.Name = pgtype.Text{String: l.card.Name, Valid: true}
		params.CategoryName = pgtype.Text{String: l.card.CategoryName, Valid: true}
		params.UnitPrice, params.Total, params.Now = price, lt, ts(now)
		id, err := q.InsertGuestOrderLine(ctx, params)
		if err != nil {
			return none, nil, fmt.Errorf("stock: write the line: %w", err)
		}
		change.Created("order_lines", id, fields)
	}
	if err := writeTags(ctx, q, row.ID, w.tags, w.comment, now); err != nil {
		return none, nil, err
	}
	return row.ID, created, nil
}
