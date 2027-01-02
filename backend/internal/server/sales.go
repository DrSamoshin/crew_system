package server

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/shopspring/decimal"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
)

// WithSales turns on the sales feature: in the roles endpoints the sales rights are offered and a role
// can be given them; guests' orders are written at a point (#1117). Selling is apart from stock: it needs
// neither the stock feature nor a stock right. See docs/operations/access/rights-and-roles.md#stock-and-the-catalogue
// and docs/operations/selling/order.md#a-guests-order.
func (s *Server) WithSales() *Server {
	s.sales = true
	return s
}

// salesSubject returns the subject for the sales endpoints: 404 while the feature is off.
func (s *Server) salesSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.sales {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

// ListSalePoints answers the points the reader opens in Sales (#1128).
func (s *Server) ListSalePoints(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.SalePoints(r.Context(), s.orgs.Pool, subject)
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.SalePointList{Points: make([]api.SalePoint, 0, len(got))}
	for _, p := range got {
		point := api.SalePoint{Id: p.ID.Bytes, Name: p.Name, OnSite: p.OnSite, Takeaway: p.Takeaway,
			Shipment: p.Shipment, Edit: p.Edit, Timezone: p.Timezone}
		if p.ClosesOn != nil {
			point.ClosesOn = &openapi_types.Date{Time: *p.ClosesOn}
		}
		out.Points = append(out.Points, point)
	}
	writeJSON(w, http.StatusOK, out)
}

// ListSaleProducts answers what is sold at a point today, for the tiles of a new order (#1117).
func (s *Server) ListSaleProducts(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.SaleProducts(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.SaleProductList{Products: make([]api.SaleProduct, 0, len(got))}
	for _, p := range got {
		out.Products = append(out.Products, api.SaleProduct{Id: p.ID.Bytes, Name: p.Name,
			BaseUnit: api.SaleProductBaseUnit(p.BaseUnit), CategoryId: p.CategoryID.Bytes,
			CategoryName: p.CategoryName, Price: p.Price})
	}
	writeJSON(w, http.StatusOK, out)
}

// CreateSaleOrder writes a guest's order on site or to go when the guest pays (#1117).
func (s *Server) CreateSaleOrder(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewSaleOrder
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil || !body.Type.Valid() {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	lines := make([]stock.SaleLineDraft, 0, len(body.Lines))
	for _, l := range body.Lines {
		if !l.Unit.Valid() {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		line := stock.SaleLineDraft{ProductID: pgtype.UUID{Bytes: l.ProductId, Valid: true},
			Quantity: l.Quantity, Unit: string(l.Unit)}
		if l.DiscountId != nil {
			line.DiscountID = pgtype.UUID{Bytes: *l.DiscountId, Valid: true}
		}
		lines = append(lines, line)
	}
	d := stock.SaleOrderDraft{Type: string(body.Type), PaymentMethod: body.PaymentMethod, Lines: lines}
	if body.DiscountId != nil {
		d.DiscountID = pgtype.UUID{Bytes: *body.DiscountId, Valid: true}
	}
	if body.TagIds != nil {
		d.TagIDs = tagIDs(*body.TagIds)
	}
	d.Comment = deref(body.Comment)
	d.Complete = body.Complete != nil && *body.Complete
	if body.Delivery != nil {
		d.Delivery = &stock.SaleDelivery{Name: body.Delivery.GuestName, Phone: body.Delivery.GuestPhone,
			Address: body.Delivery.GuestAddress, NeededOn: body.Delivery.NeededOn.Time,
			DeliveryPrice: body.Delivery.DeliveryPrice}
	}
	got, err := stock.CreateSaleOrder(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, saleOrderToAPI(got))
}

// ListSaleDiscounts answers the shown discounts the till chooses from (#1118).
func (s *Server) ListSaleDiscounts(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.SaleDiscounts(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.SaleDiscountList{Discounts: make([]api.SaleDiscount, 0, len(got))}
	for _, d := range got {
		out.Discounts = append(out.Discounts, api.SaleDiscount{Id: d.ID.Bytes, Name: d.Name,
			Kind: api.SaleDiscountKind(d.Kind), Value: d.Value})
	}
	writeJSON(w, http.StatusOK, out)
}

func tagIDs(ids []openapi_types.UUID) []pgtype.UUID {
	out := make([]pgtype.UUID, 0, len(ids))
	for _, id := range ids {
		out = append(out, pgtype.UUID{Bytes: id, Valid: true})
	}
	return out
}

// ListSaleTags answers the shown tags the till chooses from (#1119).
func (s *Server) ListSaleTags(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.SaleTags(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.SaleTagList{Tags: make([]api.SaleTag, 0, len(got))}
	for _, t := range got {
		out.Tags = append(out.Tags, api.SaleTag{Id: t.ID.Bytes, Name: t.Name})
	}
	writeJSON(w, http.StatusOK, out)
}

// ChangeSaleOrderTags replaces the tags and the comment of a guest's order (#1119).
func (s *Server) ChangeSaleOrderTags(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	orderID openapi_types.UUID) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.SaleOrderTags
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	got, err := stock.ChangeSaleOrderTags(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: orderID, Valid: true}, tagIDs(body.TagIds), body.Comment, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, saleOrderToAPI(got))
}

// CompleteSaleOrder completes a guest's order in progress (#1120).
func (s *Server) CompleteSaleOrder(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	orderID openapi_types.UUID) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.CompleteSaleOrder(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: orderID, Valid: true}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, saleOrderToAPI(got))
}

// ShipSaleOrderAgain ships a guest's delivery again from Sales (#1154).
func (s *Server) ShipSaleOrderAgain(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	orderID openapi_types.UUID) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.ShipSaleOrderAgain(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: orderID, Valid: true}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, saleOrderToAPI(got))
}

// ChangeSaleOrderType changes the type of a guest's order in progress between on site and takeaway (#1120).
func (s *Server) ChangeSaleOrderType(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	orderID openapi_types.UUID) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.SaleOrderTypeChange
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil || !body.Type.Valid() {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	got, err := stock.ChangeSaleOrderType(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: orderID, Valid: true}, string(body.Type), s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, saleOrderToAPI(got))
}

// GetSaleDay answers a point's completed orders of a day and what the day brought (#1122).
func (s *Server) GetSaleDay(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	params api.GetSaleDayParams) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var f stock.SaleDayFilter
	if params.Date != nil {
		f.Day = &params.Date.Time
	}
	if params.Number != nil {
		if *params.Number < 1 || *params.Number > 1000000 {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		n := int32(*params.Number)
		f.Number = &n
	}
	if params.Type != nil {
		if !params.Type.Valid() {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		f.Type = string(*params.Type)
	}
	if params.Payment != nil {
		if !params.Payment.Valid() {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		f.Payment = string(*params.Payment)
	}
	if params.TagId != nil {
		f.TagID = pgtype.UUID{Bytes: *params.TagId, Valid: true}
	}
	got, err := stock.ReadSaleDay(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, f,
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.SaleDay{Date: openapi_types.Date{Time: got.Day}, Orders: make([]api.SaleOrder, 0, len(got.Orders)),
		Sum: got.Sum, Count: got.Count, Cash: got.Cash, Card: got.Card, Transfer: got.Transfer}
	for _, o := range got.Orders {
		out.Orders = append(out.Orders, saleOrderToAPI(o))
	}
	out.PointOrders = pointOrdersToAPI(got.PointOrders)
	writeJSON(w, http.StatusOK, out)
}

func pointOrdersToAPI(orders []stock.Order) []api.Order {
	out := make([]api.Order, 0, len(orders))
	for _, o := range orders {
		out = append(out, orderToAPI(o))
	}
	return out
}

// GetForPoint answers what an order for another point is written from: the points and the products (#1367).
func (s *Server) GetForPoint(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.ReadForPoint(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.ForPoint{Points: make([]api.NamedCard, 0, len(got.Points)),
		Products: make([]api.ForPointProduct, 0, len(got.Products))}
	for _, p := range got.Points {
		out.Points = append(out.Points, api.NamedCard{Id: p.ID.Bytes, Name: p.Name})
	}
	for _, p := range got.Products {
		out.Products = append(out.Products, api.ForPointProduct{Id: p.ID.Bytes, Name: p.Name,
			BaseUnit: api.ForPointProductBaseUnit(p.BaseUnit), CategoryId: p.CategoryID.Bytes,
			CategoryName: p.CategoryName, Available: p.Available})
	}
	writeJSON(w, http.StatusOK, out)
}

// ListSaleOrders answers the orders in progress at a point: the guests' (#1121) and those for other points (#1367).
func (s *Server) ListSaleOrders(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.SaleOrders(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	points, err := stock.PointOrdersInProgress(r.Context(), s.orgs.Pool, subject,
		pgtype.UUID{Bytes: pointID, Valid: true}, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.SaleOrderList{Orders: make([]api.SaleOrder, 0, len(got)), PointOrders: pointOrdersToAPI(points),
		Count: len(got) + len(points)}
	for _, o := range got {
		out.Orders = append(out.Orders, saleOrderToAPI(o))
	}
	writeJSON(w, http.StatusOK, out)
}

// GetSaleOrder answers a guest's order with everything it carries (#1121).
func (s *Server) GetSaleOrder(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	orderID openapi_types.UUID) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.ReadSaleOrder(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: orderID, Valid: true}, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, saleOrderToAPI(got))
}

// RefundSaleOrder refunds a completed guest's order by line and quantity, with an optional reason (#1123).
func (s *Server) RefundSaleOrder(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	orderID openapi_types.UUID) {
	subject := s.salesSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.SaleRefundDraft
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d := stock.SaleRefundDraft{Lines: make([]stock.SaleRefundLineDraft, 0, len(body.Lines)),
		Method: body.Method, Reason: deref(body.Reason)}
	for _, l := range body.Lines {
		if !l.Unit.Valid() {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		d.Lines = append(d.Lines, stock.SaleRefundLineDraft{LineID: pgtype.UUID{Bytes: l.LineId, Valid: true},
			Quantity: l.Quantity, Unit: string(l.Unit), BackInStock: l.BackInStock != nil && *l.BackInStock})
	}
	got, err := stock.RefundSaleOrder(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: orderID, Valid: true}, d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, saleOrderToAPI(got))
}

func saleOrderToAPI(o stock.SaleOrder) api.SaleOrder {
	out := api.SaleOrder{Id: o.ID.Bytes, Number: int(o.Number), Date: openapi_types.Date{Time: o.Day},
		Type: api.SaleOrderType(o.Type), Status: api.SaleOrderStatus(o.Status),
		PaymentMethod: api.SaleOrderPaymentMethod(o.PaymentMethod), PaidOn: openapi_types.Date{Time: o.PaidOn},
		PaidAt: o.PaidAt, Total: o.Total, CreatedByName: o.CreatedByName, CreatedAt: o.CreatedAt,
		Lines: make([]api.SaleLine, 0, len(o.Lines)), Tags: make([]api.SaleTag, 0, len(o.Tags)),
		Comment: o.Comment}
	for _, t := range o.Tags {
		out.Tags = append(out.Tags, api.SaleTag{Id: t.ID.Bytes, Name: t.Name})
	}
	out.CompletedAt = o.CompletedAt
	out.Refundable, out.BringsNow, out.ShipsAgain = o.Refundable, o.BringsNow, o.ShipsAgain
	out.GuestName, out.GuestPhone, out.GuestAddress = opt(o.GuestName), opt(o.GuestPhone), opt(o.GuestAddress)
	out.DeliveryPrice = opt(o.DeliveryPrice)
	if o.NeededOn != nil {
		out.NeededOn = &openapi_types.Date{Time: *o.NeededOn}
	}
	if o.DeliveryRefundedOn != nil {
		out.DeliveryRefundedOn = &openapi_types.Date{Time: *o.DeliveryRefundedOn}
	}
	if o.ShipmentStatus != "" {
		status := api.SaleOrderShipmentStatus(o.ShipmentStatus)
		out.ShipmentStatus = &status
	}
	if o.Refunded != "" {
		state := api.SaleOrderRefunded(o.Refunded)
		out.Refunded = &state
	}
	out.Refunds = make([]api.SaleRefund, 0, len(o.Refunds))
	for _, f := range o.Refunds {
		refund := api.SaleRefund{Id: f.ID.Bytes, LineId: f.LineID.Bytes, ProductId: f.ProductID.Bytes,
			Name: f.Name, BaseUnit: api.SaleRefundBaseUnit(f.BaseUnit), Quantity: f.Quantity, Total: f.Total,
			BackInStock: f.BackInStock, Date: openapi_types.Date{Time: f.Day}, Reason: opt(f.Reason),
			RefundedAt: f.RefundedAt, RefundedByName: f.RefundedByName}
		if f.Method != "" {
			method := api.SaleRefundMethod(f.Method)
			refund.Method = &method
		}
		out.Refunds = append(out.Refunds, refund)
	}
	if o.CompletedOn != nil {
		out.CompletedOn = &openapi_types.Date{Time: *o.CompletedOn}
	}
	for _, l := range o.Lines {
		line := api.SaleLine{Id: l.ID.Bytes, ProductId: l.ProductID.Bytes, Name: l.Name,
			CategoryName: l.CategoryName, BaseUnit: api.SaleLineBaseUnit(l.BaseUnit), Quantity: l.Quantity,
			UnitPrice: l.UnitPrice, Total: l.Total, Refunded: opt(l.Refunded)}
		// What it took from stock, which alone may come back on a refund (#1135); absent for nothing.
		if d, err := decimal.NewFromString(l.FromStock); err == nil && d.IsPositive() {
			s := d.StringFixed(4)
			line.FromStock = &s
		}
		if l.CardDeleted {
			line.CardDeleted = &l.CardDeleted
		}
		if l.DiscountID.Valid {
			id := openapi_types.UUID(l.DiscountID.Bytes)
			line.DiscountId, line.DiscountName, line.DiscountAmount = &id, opt(l.DiscountName), opt(l.DiscountAmount)
		}
		out.Lines = append(out.Lines, line)
	}
	return out
}
