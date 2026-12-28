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
	return api.OrderLine{ProductId: l.ProductID.Bytes, Name: l.Name, BaseUnit: api.OrderLineBaseUnit(l.BaseUnit),
		Planned: l.Planned, Made: opt(l.Made), UnitCost: opt(l.UnitCost), Cost: opt(l.Cost)}
}

func orderToAPI(o stock.Order) api.Order {
	out := api.Order{Id: o.ID.Bytes, PointId: o.PointID.Bytes, Number: int(o.Number),
		Date: openapi_types.Date{Time: o.Day}, Status: api.OrderStatus(o.Status), CreatedByName: o.CreatedByName,
		CompletedAt: o.CompletedAt, Lines: make([]api.OrderLine, 0, len(o.Lines)),
		Ingredients: make([]api.OrderIngredient, 0, len(o.Ingredients)), Cost: opt(o.Cost),
		Unpriced: make([]api.NamedCard, 0, len(o.Unpriced)), Cancellable: o.Cancellable,
		CancelledAt: o.CancelledAt, CancelledByName: opt(o.CancelledByName)}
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
	got, err := stock.Orders(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, status,
		s.orgs.Now())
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
	writeJSON(w, http.StatusCreated, s.withOffers(r, subject, got))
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
		pgtype.UUID{Bytes: orderID, Valid: true}, made, s.orgs.Now())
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
		pgtype.UUID{Bytes: orderID, Valid: true}, s.orgs.Now())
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
	made, ok := orderDrafts(body.Made)
	if !ok {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	got, err := stock.CompleteOrder(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: orderID, Valid: true}, made, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.withOffers(r, subject, got))
}
