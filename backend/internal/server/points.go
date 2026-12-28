package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/access"
	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/points"
)

// WithPoints turns the points endpoints on; without it they answer 404. It is given only while
// the points flag is on, and needs the organisation endpoints (WithOrgs), which authenticate the
// request.
func (s *Server) WithPoints() *Server {
	s.points = true
	return s
}

// WithPointCloseNamesEmployee turns on naming each shift in the way of closing a point by its
// employee's name too (the point_close_names_employee feature). See
// docs/operations/points/points.md#points.
func (s *Server) WithPointCloseNamesEmployee() *Server {
	s.pointCloseNamesEmployee = true
	return s
}

// WithOrdersToStock turns on the orders_to_stock feature: a point answers and takes its three order
// types, and the points of Stock say which work with "to stock". See
// docs/operations/points/capabilities.md.
func (s *Server) WithOrdersToStock() *Server {
	s.ordersToStock = true
	return s
}

// pointsSubject returns the subject for the points endpoints: 404 while the feature is off.
func (s *Server) pointsSubject(w http.ResponseWriter, r *http.Request, orgID api.OrgId) *access.Subject {
	if !s.points {
		notFound(w, r)
		return nil
	}
	return s.subject(w, r, pgtype.UUID{Bytes: orgID, Valid: true})
}

// weekDays pairs each weekday with its field of the API's weekly hours.
func weekDays(h *api.WeekHours) map[string]**api.DayHours {
	return map[string]**api.DayHours{
		"monday": &h.Monday, "tuesday": &h.Tuesday, "wednesday": &h.Wednesday, "thursday": &h.Thursday,
		"friday": &h.Friday, "saturday": &h.Saturday, "sunday": &h.Sunday,
	}
}

func hoursToAPI(h points.Hours) api.WeekHours {
	var out api.WeekHours
	for weekday, d := range weekDays(&out) {
		if day, ok := h[weekday]; ok {
			*d = &api.DayHours{Open: day.Open, Close: day.Close}
		}
	}
	return out
}

// pointToAPI answers a point; one seen without org.points.view shows its name, address and hours
// only.
func pointToAPI(p points.Point) api.Point {
	out := api.Point{Id: p.ID.Bytes, Name: p.Name, Hours: hoursToAPI(p.Hours)}
	if p.Address != "" {
		address := p.Address
		out.Address = &address
	}
	if !p.Full {
		return out
	}
	timezone, status := p.Timezone, api.PointStatus(p.Status)
	out.Timezone, out.Status = &timezone, &status
	out.OpensOn = &openapi_types.Date{Time: p.OpensOn}
	if p.ClosesOn != nil {
		out.ClosesOn = &openapi_types.Date{Time: *p.ClosesOn}
	}
	if p.Types != nil {
		out.OrderTypes = &api.OrderTypes{OnSite: p.Types.OnSite, Takeaway: p.Types.Takeaway, ToStock: p.Types.ToStock,
			Shipment: p.Types.Shipment}
	}
	return out
}

// orderTypes reads the order types of a request, only with the orders_to_stock feature; shipment only
// with the shipments feature (#937), nil when absent.
func (s *Server) orderTypes(t *api.OrderTypes) *points.OrderTypes {
	if !s.ordersToStock || t == nil {
		return nil
	}
	out := &points.OrderTypes{OnSite: t.OnSite, Takeaway: t.Takeaway, ToStock: t.ToStock}
	if s.shipments && t.Shipment != nil {
		shipment := *t.Shipment
		out.Shipment = &shipment
	}
	return out
}

// withOrderTypes adds the order types to points read with org.points.view, with the orders_to_stock
// feature.
func (s *Server) withOrderTypes(ctx context.Context, list []points.Point) error {
	if !s.ordersToStock {
		return nil
	}
	return points.WithOrderTypes(ctx, s.orgs.Pool, list, s.shipments)
}

// ListPoints lists the organisation's points the user may see.
func (s *Server) ListPoints(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.pointsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	out, err := s.readPoints(r.Context(), subject)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// readPoints is what listPoints answers; Claude's list_points answers the same.
func (s *Server) readPoints(ctx context.Context, subject *access.Subject) ([]api.Point, error) {
	list, err := points.List(ctx, s.orgs.Pool, subject, s.orgs.Now())
	if err != nil {
		return nil, err
	}
	if err := s.withOrderTypes(ctx, list); err != nil {
		return nil, err
	}
	out := make([]api.Point, 0, len(list))
	for _, p := range list {
		out = append(out, pointToAPI(p))
	}
	return out, nil
}

// CreatePoint creates a point with its weekly hours.
func (s *Server) CreatePoint(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.pointsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewPoint
	hours, ok := readHours(w, r, &body)
	if !ok {
		return
	}
	if body.OpensOn.IsZero() {
		refuseCode(w, http.StatusBadRequest, api.ErrorCodeOpeningDateMissing)
		return
	}
	d := points.Draft{Name: body.Name, Timezone: body.Timezone, OpensOn: body.OpensOn.Time, Hours: hours}
	if s.ordersToStock {
		// All off when none are given.
		d.Types = &points.OrderTypes{}
		if t := s.orderTypes(body.OrderTypes); t != nil {
			d.Types = t
		}
		if s.shipments && d.Types.Shipment == nil {
			off := false
			d.Types.Shipment = &off
		}
	}
	if body.Address != nil {
		d.Address = *body.Address
	}
	created, err := points.Create(r.Context(), s.orgs.Pool, subject, d, s.orgs.Now())
	if err != nil {
		pointFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, pointToAPI(created))
}

// pointFailed answers an error of creating or changing a point.
func pointFailed(w http.ResponseWriter, r *http.Request, err error) {
	failed(w, r, err)
}

// readHours reads a request body with weekly hours as they came, so an unknown weekday is refused
// instead of dropped. into receives the rest of the body.
func readHours(w http.ResponseWriter, r *http.Request, into any) (points.Hours, bool) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
	var hours struct {
		Hours *points.Hours `json:"hours"`
	}
	if err != nil || json.Unmarshal(raw, into) != nil || json.Unmarshal(raw, &hours) != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return nil, false
	}
	if hours.Hours == nil {
		failed(w, r, points.ErrHours)
		return nil, false
	}
	return *hours.Hours, true
}

// UpdatePoint changes a point's name, address, timezone and opening date.
func (s *Server) UpdatePoint(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.pointsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.PointChange
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	if body.OpensOn.IsZero() {
		refuseCode(w, http.StatusBadRequest, api.ErrorCodeOpeningDateMissing)
		return
	}
	c := points.Change{Name: body.Name, Timezone: body.Timezone, OpensOn: body.OpensOn.Time,
		Types: s.orderTypes(body.OrderTypes), Shipments: s.shipments}
	if body.Address != nil {
		c.Address = *body.Address
	}
	updated, err := points.Update(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, c,
		s.orgs.Now())
	if err != nil {
		pointFailed(w, r, err)
		return
	}
	if updated.Types == nil {
		list := []points.Point{updated}
		if err := s.withOrderTypes(r.Context(), list); err != nil {
			fail(w, r, err)
			return
		}
		updated = list[0]
	}
	writeJSON(w, http.StatusOK, pointToAPI(updated))
}

func pointHours(h points.HoursRow) api.PointHours {
	return api.PointHours{Id: h.ID.Bytes, StartsOn: openapi_types.Date{Time: h.StartsOn}, Hours: hoursToAPI(h.Hours)}
}

// ListPointHours reads the history of a point's hours, the latest first.
func (s *Server) ListPointHours(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.pointsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	rows, err := points.History(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true})
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.PointHours, 0, len(rows))
	for _, h := range rows {
		out = append(out, pointHours(h))
	}
	writeJSON(w, http.StatusOK, out)
}

// CreatePointHours changes a point's hours from a day: today or later. Hours already from a later
// day are replaced.
func (s *Server) CreatePointHours(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.pointsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewPointHours
	hours, ok := readHours(w, r, &body)
	if !ok {
		return
	}
	if body.StartsOn.IsZero() {
		refuseCode(w, http.StatusBadRequest, api.ErrorCodeHoursStartMissing)
		return
	}
	h, err := points.ChangeHours(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		hours, body.StartsOn.Time, s.orgs.Now())
	if err != nil {
		pointFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, pointHours(h))
}

// ClosePoint closes a point from a day: today or later. It does not reopen.
func (s *Server) ClosePoint(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	subject := s.pointsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.PointClosing
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	if body.ClosesOn.IsZero() {
		refuseCode(w, http.StatusBadRequest, api.ErrorCodeClosingDateMissing)
		return
	}
	closed, err := points.Close(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		body.ClosesOn.Time, s.orgs.Now(), s.pointCloseNamesEmployee, s.costs, s.equipment, s.stock, s.ordersToStock,
		s.shipments)
	if err != nil {
		pointFailed(w, r, err)
		return
	}
	list := []points.Point{closed}
	if err := s.withOrderTypes(r.Context(), list); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, pointToAPI(list[0]))
}
