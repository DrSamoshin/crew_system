package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
)

// Shipments between points (#808): list, read, make, change, send and cancel them, while the stock and
// shipments features are on.

func shipmentToAPI(sh stock.Shipment) api.Shipment {
	out := api.Shipment{Id: sh.ID.Bytes, Direction: api.ShipmentDirection(sh.Direction),
		Point: api.NamedCard{Id: sh.PointID.Bytes, Name: sh.PointName}, Customer: api.ShipmentCustomer(sh.Customer),
		GuestName: opt(sh.GuestName), RequestId: optUUID(sh.RequestID), Comment: opt(sh.Comment),
		Lines: make([]api.ShipmentLine, 0, len(sh.Lines)), Status: api.ShipmentStatus(sh.Status),
		Since: openapi_types.Date{Time: sh.Since}, CreatedAt: sh.CreatedAt}
	if sh.Customer == "point" {
		out.CustomerPoint = &api.NamedCard{Id: sh.CustomerPointID.Bytes, Name: sh.CustomerPointName}
	}
	if sh.NeededOn != nil {
		out.NeededOn = &openapi_types.Date{Time: *sh.NeededOn}
	}
	if sh.DaysWaiting > 0 {
		days := sh.DaysWaiting
		out.DaysWaiting = &days
	}
	for _, l := range sh.Lines {
		out.Lines = append(out.Lines, api.ShipmentLine{ProductId: l.ProductID.Bytes, Name: l.Name,
			BaseUnit: api.ShipmentLineBaseUnit(l.BaseUnit), Quantity: l.Quantity, Accepted: opt(l.Accepted),
			Pays: opt(l.Pays), Settled: opt(l.Settled)})
	}
	out.Pays, out.Settled = opt(sh.Pays), opt(sh.Settled)
	return out
}

// shipmentDrafts reads the lines of a shipment as entered; false when a unit is not one of the contract.
func shipmentDrafts(lines []api.ShipmentLineDraft) ([]stock.ShipmentLineDraft, bool) {
	out := make([]stock.ShipmentLineDraft, 0, len(lines))
	for _, l := range lines {
		if !l.Unit.Valid() {
			return nil, false
		}
		out = append(out, stock.ShipmentLineDraft{ProductID: pgtype.UUID{Bytes: l.ProductId, Valid: true},
			Quantity: l.Quantity, Unit: string(l.Unit)})
	}
	return out, true
}

// ListShipments answers the shipments of a point, out and in.
func (s *Server) ListShipments(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	params api.ListShipmentsParams) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	status, direction := "", stock.ShipmentBoth
	if params.Status != nil {
		if !params.Status.Valid() {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		status = string(*params.Status)
	}
	if params.Direction != nil {
		if !params.Direction.Valid() {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		direction = string(*params.Direction)
	}
	got, err := stock.Shipments(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, status,
		direction, s.orgs.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := api.ShipmentList{Shipments: make([]api.Shipment, 0, len(got))}
	for _, sh := range got {
		out.Shipments = append(out.Shipments, shipmentToAPI(sh))
	}
	writeJSON(w, http.StatusOK, out)
}

// GetShipment answers a shipment of a point with its lines, and before the receipt what the receiver
// would pay.
func (s *Server) GetShipment(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	shipmentID api.ShipmentId, params api.GetShipmentParams) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	accepted := map[pgtype.UUID]string{}
	if params.Accepted != nil {
		for _, a := range *params.Accepted {
			id, quantity, found := strings.Cut(a, ":")
			var product pgtype.UUID
			if !found || product.Scan(id) != nil {
				apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
				return
			}
			accepted[product] = quantity
		}
	}
	got, err := stock.ReadShipment(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: shipmentID, Valid: true}, accepted, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, shipmentToAPI(got))
}

// CreateShipment makes a shipment to another point.
func (s *Server) CreateShipment(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewShipment
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d := stock.ShipmentDraft{Comment: deref(body.Comment)}
	if body.RequestId != nil {
		d.RequestID = pgtype.UUID{Bytes: *body.RequestId, Valid: true}
	}
	if body.PointId != nil {
		d.ToPointID = pgtype.UUID{Bytes: *body.PointId, Valid: true}
	}
	if body.Lines != nil {
		lines, ok := shipmentDrafts(*body.Lines)
		if !ok {
			apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
			return
		}
		d.Lines = lines
	}
	got, err := stock.CreateShipment(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, d,
		s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, shipmentToAPI(got))
}

// ChangeShipmentLines replaces the lines of a ready shipment.
func (s *Server) ChangeShipmentLines(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	shipmentID api.ShipmentId) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.ShipmentLinesChange
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	lines, ok := shipmentDrafts(body.Lines)
	if !ok {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	got, err := stock.ChangeShipmentLines(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: shipmentID, Valid: true}, lines, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, shipmentToAPI(got))
}

// SendShipment sends a ready shipment.
func (s *Server) SendShipment(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	shipmentID api.ShipmentId) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.SendShipment(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: shipmentID, Valid: true}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, shipmentToAPI(got))
}

// CancelShipment cancels a shipment that is not received.
func (s *Server) CancelShipment(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	shipmentID api.ShipmentId) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.CancelShipment(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: shipmentID, Valid: true}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, shipmentToAPI(got))
}

// ReceiveShipment receives a shipment to the point with the quantity accepted of every line (#809).
func (s *Server) ReceiveShipment(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	shipmentID api.ShipmentId) {
	subject := s.requestsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.ShipmentLinesChange
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	lines, ok := shipmentDrafts(body.Lines)
	if !ok {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	got, err := stock.ReceiveShipment(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: shipmentID, Valid: true}, lines, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, shipmentToAPI(got))
}
