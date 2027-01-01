package server

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
)

// WithStock turns on the stock feature: in the roles endpoints the stock and inventory rights are
// offered and a role can be given them, and the points a user may open in Stock and the stock
// directory are served. See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue and
// docs/web/stock.md.
func (s *Server) WithStock() *Server {
	s.stock = true
	return s
}

// WithStockLimits turns on the stock_limits feature: in the roles endpoints the purchasing rights are
// offered and a role can be given them, and the limits of a product at a point are set and removed.
// See docs/operations/supply/restocking.md#rights and #limits.
func (s *Server) WithStockLimits() *Server {
	s.stockLimits = true
	return s
}

// WithLimitsTabAndCard turns on the limits_tab_and_card feature: the points of Stock say where the user
// holds purchasing, and those where they hold only that are answered too (#1231); the limits of a product at
// every point are read by its catalogue card (#1232), which needs the catalogue and restocking too. See
// docs/web/stock.md#limits and docs/web/catalogue.md#a-card.
func (s *Server) WithLimitsTabAndCard() *Server {
	s.limitsTabAndCard = true
	return s
}

// stockSubject returns the subject for the stock endpoints: 404 while the feature is off.
func (s *Server) stockSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.stock {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

// ListStockPoints answers the points the user may open in Stock.
func (s *Server) ListStockPoints(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	list, err := stock.Points(r.Context(), s.orgs.Pool, subject, s.limitsTabAndCard)
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.StockPoint, 0, len(list))
	for _, p := range list {
		sp := api.StockPoint{Id: p.ID.Bytes, Name: p.Name, Stock: p.Stock, Inventory: p.Inventory}
		if s.ordersToStock {
			toStock := p.ToStock
			sp.ToStock = &toStock
		}
		if s.limitsTabAndCard {
			purchasing := p.Purchasing
			sp.Purchasing = &purchasing
		}
		if p.ClosesOn != nil {
			sp.ClosesOn = &openapi_types.Date{Time: *p.ClosesOn}
		}
		out = append(out, sp)
	}
	writeJSON(w, http.StatusOK, out)
}

// GetStockDirectory answers the names a stock worker reads.
func (s *Server) GetStockDirectory(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	d, err := stock.ReadDirectory(r.Context(), s.orgs.Pool, subject, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.StockDirectory{Cards: make([]api.StockCard, 0, len(d.Cards)),
		Categories: make([]api.StockCategory, 0, len(d.Categories)),
		Points:     make([]api.StockDirectoryPoint, 0, len(d.Points))}
	for _, c := range d.Cards {
		card := api.StockCard{Id: c.ID.Bytes, Name: c.Name, CategoryId: c.CategoryID.Bytes,
			CategoryName: c.CategoryName, BaseUnit: api.StockCardBaseUnit(c.BaseUnit)}
		if s.ordersToStock {
			recipe := c.Recipe
			card.Recipe = &recipe
		}
		out.Cards = append(out.Cards, card)
	}
	for _, c := range d.Categories {
		out.Categories = append(out.Categories, api.StockCategory{Id: c.ID.Bytes, Name: c.Name})
	}
	for _, p := range d.Points {
		dp := api.StockDirectoryPoint{Id: p.ID.Bytes, Name: p.Name}
		if s.shipments {
			// Only a point with the order type shipment may be asked for goods (#937).
			shipment := p.Shipment
			dp.Shipment = &shipment
		}
		out.Points = append(out.Points, dp)
	}
	writeJSON(w, http.StatusOK, out)
}

func supplyToAPI(sp stock.Supply) api.Supply {
	out := api.Supply{Id: sp.ID.Bytes, PointId: sp.PointID.Bytes, ProductId: sp.ProductID.Bytes,
		ProductName: sp.ProductName, BaseUnit: api.SupplyBaseUnit(sp.BaseUnit), Quantity: sp.Quantity,
		Amount: sp.Amount, OccurredOn: openapi_types.Date{Time: sp.OccurredOn}, EnteredAt: sp.EnteredAt}
	if sp.Price != "" {
		price := sp.Price
		out.Price = &price
	}
	out.VatRate = opt(sp.VATRate)
	if sp.EnteredBy.Valid {
		by := openapi_types.UUID(sp.EnteredBy.Bytes)
		out.EnteredBy = &by
	}
	if sp.CancelledAt != nil {
		at := *sp.CancelledAt
		out.CancelledAt = &at
		if sp.CancelledBy.Valid {
			by := openapi_types.UUID(sp.CancelledBy.Bytes)
			out.CancelledBy = &by
		}
	}
	return out
}

// EnterSupply records goods received at a point, one ingredient.
func (s *Server) EnterSupply(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewSupply
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil || !body.Unit.Valid() {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d := stock.SupplyDraft{ProductID: pgtype.UUID{Bytes: body.ProductId, Valid: true}, Quantity: body.Quantity,
		Unit: string(body.Unit), VAT: s.vatEntry(body.VatRate)}
	if body.Price != nil {
		d.Price = *body.Price
	}
	if body.Total != nil {
		d.Total = *body.Total
	}
	if body.Date != nil {
		day := body.Date.Time
		d.Day = &day
	}
	// Receiving an ordered restock line, with the restocking feature (#1030).
	if s.restocking && body.RestockLineId != nil {
		d.RestockLineID = pgtype.UUID{Bytes: *body.RestockLineId, Valid: true}
		d.RestComing = body.RestComing != nil && *body.RestComing
	}
	got, err := stock.EnterSupply(s.restockingContext(r), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, d,
		s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, supplyToAPI(got))
}

// CancelSupply cancels a supply entered by mistake.
func (s *Server) CancelSupply(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	supplyID openapi_types.UUID) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.CancelSupply(s.restockingContext(r), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: supplyID, Valid: true}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, supplyToAPI(got))
}

func optUUID(id pgtype.UUID) *openapi_types.UUID {
	if !id.Valid {
		return nil
	}
	u := openapi_types.UUID(id.Bytes)
	return &u
}

func balanceToAPI(b stock.Balance, limits bool) api.StockBalance {
	out := api.StockBalance{ProductId: b.Card.ID.Bytes, Name: b.Card.Name, CategoryName: b.Card.CategoryName,
		BaseUnit: api.StockBalanceBaseUnit(b.Card.BaseUnit), Hidden: b.Card.Hidden, OnHand: b.OnHand,
		Reserved: b.Reserved, Available: b.Available, LastPrice: opt(b.LastPrice), Sum: opt(b.Sum)}
	// With the stock_limits feature: its limits and whether it is low (#1017).
	if limits {
		low := b.Low
		out.Low = &low
		if b.Limits != nil {
			out.Limits = &api.StockLimits{Minimum: b.Limits.Minimum, UpTo: b.Limits.UpTo}
		}
	}
	return out
}

func comingToAPI(list []stock.Coming) []api.Coming {
	out := make([]api.Coming, 0, len(list))
	for _, c := range list {
		out = append(out, api.Coming{Kind: api.ComingKind(c.Kind), PointName: opt(c.PointName), Quantity: c.Quantity})
	}
	return out
}

// GetPointStock answers the balances of a point.
func (s *Server) GetPointStock(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	ctx := r.Context()
	if s.stockLimits {
		ctx = stock.WithLimits(ctx)
	}
	if s.restocking {
		ctx = stock.WithComing(ctx)
	}
	got, err := stock.PointStock(ctx, s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.StockBalances{Products: make([]api.StockBalance, 0, len(got.Products)), Sum: opt(got.Sum),
		WithVat: got.PaysVAT}
	if got.Month != "" {
		out.Bought = &api.BoughtInMonth{Month: got.Month, Sum: got.Bought}
	}
	if s.stockLimits {
		low := got.Low
		out.Low = &low
	}
	for _, b := range got.Products {
		row := balanceToAPI(b, s.stockLimits)
		// What is coming, with the restocking feature (#1025).
		if s.restocking {
			coming := comingToAPI(b.Coming)
			row.Coming = &coming
		}
		out.Products = append(out.Products, row)
	}
	if err := s.balanceFields(r.Context(), got.Products, &out); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// GetProductStock answers a product at a point.
func (s *Server) GetProductStock(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	productID api.ProductId) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	ctx := r.Context()
	if s.conversion {
		ctx = stock.WithConversions(ctx)
	}
	if s.stockLimits {
		ctx = stock.WithLimits(ctx)
	}
	got, err := stock.ProductAtPoint(ctx, s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: productID, Valid: true}, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.ProductStock{Balance: balanceToAPI(got.Balance, s.stockLimits), Batches: make([]api.StockBatch, 0, len(got.Batches)),
		Movements: make([]api.StockMovement, 0, len(got.Movements)), WithVat: got.PaysVAT}
	if got.CountedOn != nil {
		out.CountedOn = &openapi_types.Date{Time: *got.CountedOn}
	}
	if s.packContents && got.ContentQuantity != "" {
		q, u := got.ContentQuantity, api.ProductStockContentUnit(got.ContentUnit)
		out.ContentQuantity, out.ContentUnit = &q, &u
	}
	if s.shipments {
		reserving := make([]api.ReservingOrder, 0, len(got.Reserving))
		for _, h := range got.Reserving {
			reserving = append(reserving, api.ReservingOrder{OrderId: h.OrderID.Bytes, Number: int(h.Number),
				Type: api.ReservingOrderType(h.Type), Customer: api.ReservingOrderCustomer(h.Customer),
				CustomerPointName: opt(h.CustomerPointName), GuestName: opt(h.GuestName),
				Use: api.ReservingOrderUse(h.Use), Making: opt(h.Making), Since: h.Since, Quantity: h.Quantity})
		}
		out.Reserving = &reserving
	}
	for _, b := range got.Batches {
		out.Batches = append(out.Batches, api.StockBatch{Id: b.ID.Bytes, UnitPrice: opt(b.UnitPrice), VatRate: opt(b.VATRate),
			InternalPrice: opt(b.InternalPrice), Quantity: b.Quantity, Since: b.Since, Sum: opt(b.Sum)})
	}
	for _, m := range got.Movements {
		mv := api.StockMovement{Id: m.ID.Bytes, Type: m.Type, Quantity: m.Quantity,
			Amount: opt(m.Amount), OccurredOn: openapi_types.Date{Time: m.OccurredOn}, EnteredAt: m.EnteredAt,
			UserId: optUUID(m.UserID), UserName: opt(m.UserName), InventoryId: optUUID(m.InventoryID),
			OrderId: optUUID(m.OrderID), CancelsId: optUUID(m.CancelsID), OnHandAfter: m.OnHandAfter,
			CancelledAt: m.CancelledAt, CancelledBy: optUUID(m.CancelledBy), CancelledByName: opt(m.CancelledByName)}
		// A conversion's other side and whether it can be cancelled, with the conversion feature (#998).
		if c := m.Conversion; s.conversion && c != nil {
			mc := api.MovementConversion{Id: c.ID.Bytes, ProductId: c.ProductID.Bytes, ProductName: c.ProductName,
				BaseUnit: api.MovementConversionBaseUnit(c.BaseUnit), Quantity: c.Quantity, Cancellable: c.Cancellable}
			if c.NotCancellable != "" {
				why := api.MovementConversionNotCancellable(c.NotCancellable)
				mc.NotCancellable = &why
			}
			mv.Conversion = &mc
		}
		out.Movements = append(out.Movements, mv)
	}
	writeJSON(w, http.StatusOK, out)
}

// ChangeBatchPrice corrects a batch's price.
func (s *Server) ChangeBatchPrice(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	batchID openapi_types.UUID) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.ChangeBatchPriceJSONBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	b, err := stock.ChangeBatchPrice(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: batchID, Valid: true}, body.Price, s.vatEntry(body.VatRate), s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.StockBatch{Id: b.ID.Bytes, UnitPrice: opt(b.UnitPrice), VatRate: opt(b.VATRate),
		InternalPrice: opt(b.InternalPrice), Quantity: b.Quantity, Since: b.Since, Sum: opt(b.Sum)})
}

// countLineToAPI maps a line of a count; what was ready to go only with the shipments feature (#940).
func countLineToAPI(l stock.CountLine, shipments bool) api.CountLine {
	out := api.CountLine{ProductId: l.ProductID.Bytes, Name: l.Name, CategoryName: l.CategoryName,
		BaseUnit: api.CountLineBaseUnit(l.BaseUnit), HasPrice: l.HasPrice, Counted: opt(l.Counted),
		CountedAt: l.CountedAt, UnitPrice: opt(l.UnitPrice), Expected: opt(l.Expected), Difference: opt(l.Difference),
		Cost: opt(l.Cost), Opening: l.Opening}
	if shipments {
		out.Ready = opt(l.Ready)
	}
	return out
}

func countToAPI(c stock.Count, shipments bool) api.Count {
	out := api.Count{Id: c.ID.Bytes, PointId: c.PointID.Bytes, CategoryId: optUUID(c.CategoryID),
		CategoryName: opt(c.CategoryName), CountedOn: openapi_types.Date{Time: c.CountedOn},
		CreatedByName: c.CreatedByName, AppliedAt: c.AppliedAt, Lines: make([]api.CountLine, 0, len(c.Lines)),
		NotCounted: c.NotCounted, Shortage: opt(c.Shortage), Surplus: opt(c.Surplus), Difference: opt(c.Difference),
		Opening: opt(c.Opening)}
	for _, l := range c.Lines {
		out.Lines = append(out.Lines, countLineToAPI(l, shipments))
	}
	return out
}

// ListCounts answers the counts of a point.
func (s *Server) ListCounts(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.Counts(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.CountList{Counts: make([]api.CountSummary, 0, len(got.Counts))}
	if got.LastCountedOn != nil {
		out.LastCountedOn = &openapi_types.Date{Time: *got.LastCountedOn}
	}
	for _, c := range got.Counts {
		out.Counts = append(out.Counts, api.CountSummary{Id: c.ID.Bytes, CategoryId: optUUID(c.CategoryID),
			CategoryName: opt(c.CategoryName), CountedOn: openapi_types.Date{Time: c.CountedOn},
			CreatedByName: c.CreatedByName, Counted: int(c.Counted), Of: int(c.Of), Difference: opt(c.Difference),
			Opening: opt(c.Opening), OpeningOnly: c.OpeningOnly, AppliedAt: c.AppliedAt})
	}
	writeJSON(w, http.StatusOK, out)
}

// StartCount starts a count at a point.
func (s *Server) StartCount(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewCount
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	var category pgtype.UUID
	if body.CategoryId != nil {
		category = pgtype.UUID{Bytes: *body.CategoryId, Valid: true}
	}
	var day *time.Time
	if body.CountedOn != nil {
		d := body.CountedOn.Time
		day = &d
	}
	got, err := stock.StartCount(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, category,
		day, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, countToAPI(got, s.shipments))
}

// GetCount answers a count with its products.
func (s *Server) GetCount(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	countID openapi_types.UUID) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.ReadCount(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: countID, Valid: true}, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, countToAPI(got, s.shipments))
}

// ApplyCount applies an open count.
func (s *Server) ApplyCount(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	countID openapi_types.UUID) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.ApplyCount(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: countID, Valid: true}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, countToAPI(got, s.shipments))
}

// DeleteCount deletes a count that is not applied.
func (s *Server) DeleteCount(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	countID openapi_types.UUID) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := stock.DeleteCount(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: countID, Valid: true}, s.orgs.Now()); err != nil {
		failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SaveCountLine saves what was found of a product.
func (s *Server) SaveCountLine(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	countID openapi_types.UUID, productID api.ProductId) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.CountLineDraft
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil || !body.Unit.Valid() {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d := stock.LineDraft{Counted: body.Counted, Unit: string(body.Unit)}
	if body.UnitPrice != nil {
		d.UnitPrice = *body.UnitPrice
	}
	got, err := stock.SaveCountLine(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: countID, Valid: true}, pgtype.UUID{Bytes: productID, Valid: true}, d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, countLineToAPI(got, s.shipments))
}

// ClearCountLine leaves a product not counted.
func (s *Server) ClearCountLine(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	countID openapi_types.UUID, productID api.ProductId) {
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := stock.ClearCountLine(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: countID, Valid: true}, pgtype.UUID{Bytes: productID, Valid: true}, s.orgs.Now()); err != nil {
		failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
