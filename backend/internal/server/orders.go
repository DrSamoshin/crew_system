package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
)

// Orders to stock (#796): open, list, read, change and cancel them, while the stock and
// orders_to_stock features are on.

// ordersSubject returns the subject for the orders endpoints: 404 while either feature is off.
func (s *Server) ordersSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.ordersToStock {
		notFound(w, r)
		return nil
	}
	return s.stockSubject(w, r, orgID)
}

func orderLineToAPI(l stock.OrderLine) api.OrderLine {
	out := api.OrderLine{ProductId: l.ProductID.Bytes, Name: l.Name, BaseUnit: api.OrderLineBaseUnit(l.BaseUnit),
		Planned: l.Planned, Made: opt(l.Made), UnitCost: opt(l.UnitCost), Cost: opt(l.Cost), Asked: opt(l.Asked),
		Missing: opt(l.Missing), UnitPrice: opt(l.UnitPrice), Total: opt(l.Total)}
	if l.CardDeleted {
		out.CardDeleted = &l.CardDeleted
	}
	return out
}

// optDate is a day, absent when not set.
func optDate(d *time.Time) *openapi_types.Date {
	if d == nil {
		return nil
	}
	return &openapi_types.Date{Time: *d}
}

func orderToAPI(o stock.Order) api.Order {
	out := api.Order{Id: o.ID.Bytes, PointId: o.PointID.Bytes, Number: int(o.Number),
		Date: openapi_types.Date{Time: o.Day}, Status: api.OrderStatus(o.Status), CreatedByName: o.CreatedByName,
		CompletedAt: o.CompletedAt, Lines: make([]api.OrderLine, 0, len(o.Lines)),
		Ingredients: make([]api.OrderIngredient, 0, len(o.Ingredients)), Cost: opt(o.Cost),
		Unpriced: make([]api.NamedCard, 0, len(o.Unpriced)), Cancellable: o.Cancellable,
		CancelledAt: o.CancelledAt, CancelledByName: opt(o.CancelledByName)}
	// Of the shipments feature (#938): set by stock only while it is on.
	if o.Type != "" {
		kind, customer := api.OrderType(o.Type), api.OrderCustomer(o.Customer)
		out.Type, out.Customer = &kind, &customer
	}
	out.CustomerPointId, out.CustomerPointName = optUUID(o.CustomerPointID), opt(o.CustomerPointName)
	out.GuestName, out.GuestPhone, out.GuestAddress = opt(o.GuestName), opt(o.GuestPhone), opt(o.GuestAddress)
	out.DeliveryPrice, out.NeededOn, out.Comment = opt(o.DeliveryPrice), optDate(o.NeededOn), opt(o.Comment)
	out.RequestId, out.Brings = optUUID(o.RequestID), opt(o.Brings)
	out.CreatedAt, out.RequestedByName = o.CreatedAt, opt(o.RequestedByName)
	if o.PaymentMethod != "" {
		pm := api.OrderPaymentMethod(o.PaymentMethod)
		out.PaymentMethod = &pm
	}
	if o.ShipmentID.Valid {
		status := api.OrderShipmentStatus(o.ShipmentStatus)
		out.ShipmentId, out.ShipmentStatus = optUUID(o.ShipmentID), &status
		shipped := make([]api.ShippedLine, 0, len(o.Shipped))
		for _, l := range o.Shipped {
			shipped = append(shipped, api.ShippedLine{ProductId: l.ProductID.Bytes, Name: l.Name,
				BaseUnit: api.ShippedLineBaseUnit(l.BaseUnit), Sent: l.Sent, Came: opt(l.Came)})
		}
		out.Shipped = &shipped
	}
	// Its refunds (#927).
	if o.Refunds != nil {
		refunds := make([]api.OrderRefund, 0, len(o.Refunds))
		for _, r := range o.Refunds {
			at := r.RefundedAt
			refunds = append(refunds, api.OrderRefund{Id: r.ID.Bytes, ProductId: r.ProductID.Bytes, Name: r.Name,
				BaseUnit: api.OrderRefundBaseUnit(r.BaseUnit), Quantity: r.Quantity, Total: opt(r.Total),
				BackInStock: r.BackInStock, Date: openapi_types.Date{Time: r.Day}, Reason: opt(r.Reason),
				RefundedAt: &at, RefundedByName: opt(r.RefundedByName)})
		}
		out.Refunds = &refunds
	}
	if o.Refunded != "" {
		state := api.OrderRefunded(o.Refunded)
		out.Refunded = &state
	}
	out.BringsNow, out.DeliveryRefundedOn = opt(o.BringsNow), optDate(o.DeliveryRefundedOn)
	for _, l := range o.Lines {
		out.Lines = append(out.Lines, orderLineToAPI(l))
	}
	for _, i := range o.Ingredients {
		out.Ingredients = append(out.Ingredients, api.OrderIngredient{ProductId: i.ProductID.Bytes, Name: i.Name,
			BaseUnit: api.OrderIngredientBaseUnit(i.BaseUnit), Leaves: i.Leaves, OnHand: opt(i.OnHand),
			Stays: opt(i.Stays), Short: i.Short, Cost: opt(i.Cost)})
	}
	for _, n := range o.Unpriced {
		out.Unpriced = append(out.Unpriced, api.NamedCard{Id: n.ID.Bytes, Name: n.Name})
	}
	if o.Short != nil {
		short := make([]api.NamedCard, 0, len(o.Short))
		for _, n := range o.Short {
			short = append(short, api.NamedCard{Id: n.ID.Bytes, Name: n.Name})
		}
		out.Short = &short
	}
	return out
}

func orderDrafts(lines []api.OrderLineDraft) ([]stock.OrderLineDraft, bool) {
	out := make([]stock.OrderLineDraft, 0, len(lines))
	for _, l := range lines {
		if !l.Unit.Valid() {
			return nil, false
		}
		out = append(out, stock.OrderLineDraft{ProductID: pgtype.UUID{Bytes: l.ProductId, Valid: true},
			Quantity: l.Quantity, Unit: string(l.Unit)})
	}
	return out, true
}

// ListOrders answers the orders to stock of a point.
func (s *Server) ListOrders(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	params api.ListOrdersParams) {
	subject := s.ordersSubject(w, r, orgID)
	if subject == nil {
		return
	}
	status := ""
	if params.Status != nil {
		if !params.Status.Valid() {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		status = string(*params.Status)
	}
	kind := ""
	if params.Type != nil {
		if !params.Type.Valid() {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		kind = string(*params.Type)
	}
	got, err := stock.Orders(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, status,
		kind, s.shipments, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.OrderList{Orders: make([]api.OrderSummary, 0, len(got))}
	for _, o := range got {
		sum := api.OrderSummary{Id: o.ID.Bytes, Number: int(o.Number), Date: openapi_types.Date{Time: o.Day},
			Status: api.OrderSummaryStatus(o.Status), CreatedByName: o.CreatedByName,
			Lines: make([]api.OrderLine, 0, len(o.Lines)), MaterialCost: opt(o.MaterialCost),
			CancelledAt: o.CancelledAt, CancelledByName: opt(o.CancelledByName)}
		if o.Type != "" {
			kind, customer := api.OrderSummaryType(o.Type), api.OrderSummaryCustomer(o.Customer)
			sum.Type, sum.Customer = &kind, &customer
		}
		sum.CustomerPointId, sum.CustomerPointName = optUUID(o.CustomerPointID), opt(o.CustomerPointName)
		sum.GuestName, sum.NeededOn, sum.RequestId = opt(o.GuestName), optDate(o.NeededOn), optUUID(o.RequestID)
		sum.Brings = opt(o.Brings)
		if o.Refunded != "" {
			state := api.OrderSummaryRefunded(o.Refunded)
			sum.Refunded = &state
		}
		for _, l := range o.Lines {
			sum.Lines = append(sum.Lines, orderLineToAPI(l))
		}
		out.Orders = append(out.Orders, sum)
	}
	writeJSON(w, http.StatusOK, out)
}

// OpenOrder opens an order to stock.
func (s *Server) OpenOrder(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.ordersSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewOrder
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	if body.Type != nil && *body.Type == api.NewOrderTypeShipment {
		s.openShipmentOrder(w, r, subject, pointID, body)
		return
	}
	if body.Type != nil && *body.Type != api.NewOrderTypeToStock || body.Complete != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	lines, ok := orderDrafts(body.Lines)
	if !ok {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	var day *time.Time
	if body.Date != nil {
		d := body.Date.Time
		day = &d
	}
	var got stock.Order
	var err error
	if body.Made != nil {
		made, ok := orderDrafts(*body.Made)
		if !ok {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		got, err = stock.OpenCompletedOrder(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
			lines, made, day, s.orgs.Now())
	} else {
		got, err = stock.OpenOrder(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, lines,
			day, s.orgs.Now())
	}
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, orderToAPI(got))
}

// GetOrder answers an order to stock with what leaves stock for it.
func (s *Server) GetOrder(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	orderID openapi_types.UUID, params api.GetOrderParams) {
	subject := s.ordersSubject(w, r, orgID)
	if subject == nil {
		return
	}
	made := map[pgtype.UUID]string{}
	if params.Made != nil {
		for _, m := range *params.Made {
			id, quantity, found := strings.Cut(m, ":")
			var product pgtype.UUID
			if !found || product.Scan(id) != nil {
				apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
				return
			}
			made[product] = quantity
		}
	}
	got, err := stock.ReadOrder(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: orderID, Valid: true}, made, s.shipments, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, orderToAPI(got))
}

// ChangeOrderLines replaces the lines of an open order.
func (s *Server) ChangeOrderLines(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	orderID openapi_types.UUID) {
	subject := s.ordersSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.OrderLinesChange
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	lines, ok := orderDrafts(body.Lines)
	if !ok {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	got, err := stock.ChangeOrderLines(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: orderID, Valid: true}, lines, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, orderToAPI(got))
}

// CancelOrder cancels an open order.
func (s *Server) CancelOrder(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	orderID openapi_types.UUID) {
	subject := s.ordersSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.CancelOrder(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: orderID, Valid: true}, s.shipments, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, orderToAPI(got))
}

// CompleteOrder completes an open order with what was made.
func (s *Server) CompleteOrder(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	orderID openapi_types.UUID) {
	subject := s.ordersSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.OrderCompletion
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	var made []stock.OrderLineDraft
	if body.Made != nil {
		var ok bool
		if made, ok = orderDrafts(*body.Made); !ok {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
	}
	payment := ""
	if body.PaymentMethod != nil {
		if !s.shipments || !body.PaymentMethod.Valid() {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		payment = string(*body.PaymentMethod)
	}
	got, err := stock.CompleteOrder(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: orderID, Valid: true}, made, payment, s.shipments, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, orderToAPI(got))
}

// openShipmentOrder opens an order to ship (#938): only with the shipments feature; the day needed is
// required, a date or made is not taken.
func (s *Server) openShipmentOrder(w http.ResponseWriter, r *http.Request, subject *access.Subject,
	pointID api.PointId, body api.NewOrder) {
	if !s.shipments || body.NeededOn == nil || body.Date != nil || body.Made != nil ||
		body.Complete != nil && *body.Complete && body.Guest != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d, ok := shipDraft(body.NeededOn, body.CustomerPointId, body.Guest, body.Comment, body.Lines)
	if !ok {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d.Complete = body.Complete != nil && *body.Complete
	got, err := stock.OpenShipmentOrder(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, orderToAPI(got))
}

// shipDraft reads an order to ship from a request; false for a unit that is not one of the contract's.
func shipDraft(neededOn *openapi_types.Date, customerPointID *openapi_types.UUID, guest *api.OrderGuest,
	comment *string, lines []api.OrderLineDraft) (stock.ShipOrderDraft, bool) {
	d := stock.ShipOrderDraft{Lines: make([]stock.ShipLineDraft, 0, len(lines))}
	if neededOn != nil {
		d.NeededOn = neededOn.Time
	}
	for _, l := range lines {
		if !l.Unit.Valid() {
			return stock.ShipOrderDraft{}, false
		}
		d.Lines = append(d.Lines, stock.ShipLineDraft{ProductID: pgtype.UUID{Bytes: l.ProductId, Valid: true},
			Quantity: l.Quantity, Unit: string(l.Unit)})
	}
	if customerPointID != nil {
		d.CustomerPointID = pgtype.UUID{Bytes: *customerPointID, Valid: true}
	}
	if guest != nil {
		d.Guest = &stock.Guest{Name: guest.Name, Phone: guest.Phone, Address: guest.Address,
			DeliveryPrice: guest.DeliveryPrice}
	}
	if comment != nil {
		d.Comment = *comment
	}
	return d, true
}

// ChangeOrder changes an open order (#925), which keeps its type (#1365): only with the shipments feature; an order to
// ship needs the day needed.
func (s *Server) ChangeOrder(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	orderID openapi_types.UUID) {
	subject := s.ordersSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if !s.shipments {
		notFound(w, r)
		return
	}
	var body api.OrderChange
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		!body.Type.Valid() || body.Type == api.OrderChangeTypeShipment && body.NeededOn == nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d, ok := shipDraft(body.NeededOn, body.CustomerPointId, body.Guest, body.Comment, body.Lines)
	if !ok {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	got, err := stock.ChangeOrder(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: orderID, Valid: true}, stock.OrderChangeDraft{Type: string(body.Type), Ship: d},
		s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, orderToAPI(got))
}

// shipmentsOrderSubject returns the subject for the endpoints of a completed order to ship: 404 while the
// orders or shipments feature is off.
func (s *Server) shipmentsOrderSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.shipments {
		notFound(w, r)
		return nil
	}
	return s.ordersSubject(w, r, orgID)
}

// ShipOrderAgain makes a new shipment of a completed order to ship whose shipment was cancelled or not
// accepted (#927).
func (s *Server) ShipOrderAgain(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	orderID openapi_types.UUID) {
	subject := s.shipmentsOrderSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.ShipOrderAgain(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: orderID, Valid: true}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, orderToAPI(got))
}

// RefundOrder refunds a completed order to ship by line and quantity (#927).
func (s *Server) RefundOrder(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	orderID openapi_types.UUID) {
	subject := s.shipmentsOrderSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.RefundDraft
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d := stock.RefundDraft{Lines: make([]stock.RefundLineDraft, 0, len(body.Lines))}
	for _, l := range body.Lines {
		if !l.Unit.Valid() {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		d.Lines = append(d.Lines, stock.RefundLineDraft{ProductID: pgtype.UUID{Bytes: l.ProductId, Valid: true},
			Quantity: l.Quantity, Unit: string(l.Unit), BackInStock: l.BackInStock != nil && *l.BackInStock})
	}
	d.Delivery = body.Delivery != nil && *body.Delivery
	d.Method, d.Reason = deref(body.Method), deref(body.Reason)
	got, err := stock.RefundOrder(s.restockingContext(r), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: orderID, Valid: true}, d, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, orderToAPI(got))
}
