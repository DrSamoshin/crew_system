package server

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/stock"
)

// WithConversion turns on the conversion feature: one ingredient at a point is converted into another
// (#994). It needs the stock feature (WithStock). See docs/operations/stock/conversion.md.
func (s *Server) WithConversion() *Server {
	s.conversion = true
	return s
}

func conversionSide(c stock.ConversionSide) api.ConversionSide {
	return api.ConversionSide{ProductId: c.ProductID.Bytes, ProductName: c.ProductName,
		BaseUnit: api.ConversionSideBaseUnit(c.BaseUnit), Quantity: c.Quantity}
}

func conversionToAPI(c stock.Conversion) api.Conversion {
	out := api.Conversion{Id: c.ID.Bytes, PointId: c.PointID.Bytes, From: conversionSide(c.From),
		To: conversionSide(c.To), OccurredOn: openapi_types.Date{Time: c.OccurredOn}, EnteredAt: c.EnteredAt}
	if c.Amount != "" {
		amount := c.Amount
		out.Amount = &amount
	}
	if c.EnteredBy.Valid {
		by := openapi_types.UUID(c.EnteredBy.Bytes)
		out.EnteredBy = &by
	}
	if c.CancelledAt != nil {
		at := *c.CancelledAt
		out.CancelledAt = &at
		if c.CancelledBy.Valid {
			by := openapi_types.UUID(c.CancelledBy.Bytes)
			out.CancelledBy = &by
		}
	}
	return out
}

// CancelConversion cancels a conversion made by mistake.
func (s *Server) CancelConversion(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	conversionID openapi_types.UUID) {
	if !s.conversion {
		notFound(w, r)
		return
	}
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	got, err := stock.CancelConversion(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true},
		pgtype.UUID{Bytes: conversionID, Valid: true}, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, conversionToAPI(got))
}

// ConvertStock converts one ingredient into another at a point.
func (s *Server) ConvertStock(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId) {
	if !s.conversion {
		notFound(w, r)
		return
	}
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewConversion
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		!body.FromUnit.Valid() || !body.ToUnit.Valid() {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d := stock.ConversionDraft{FromProductID: pgtype.UUID{Bytes: body.FromProductId, Valid: true},
		FromQuantity: body.FromQuantity, FromUnit: string(body.FromUnit),
		ToProductID: pgtype.UUID{Bytes: body.ToProductId, Valid: true}, ToQuantity: body.ToQuantity,
		ToUnit: string(body.ToUnit)}
	if body.Date != nil {
		day := body.Date.Time
		d.Day = &day
	}
	got, err := stock.Convert(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, d,
		s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, conversionToAPI(got))
}

// PreviewConversion says what a conversion would give and cost.
func (s *Server) PreviewConversion(w http.ResponseWriter, r *http.Request, orgID api.OrgId, pointID api.PointId,
	params api.PreviewConversionParams) {
	if !s.conversion {
		notFound(w, r)
		return
	}
	subject := s.stockSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if (params.Unit != nil && !params.Unit.Valid()) || (params.ToUnit != nil && !params.ToUnit.Valid()) {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	d := stock.PreviewDraft{FromProductID: pgtype.UUID{Bytes: params.From, Valid: true}}
	if params.Quantity != nil {
		d.FromQuantity = *params.Quantity
	}
	if params.Unit != nil {
		d.FromUnit = string(*params.Unit)
	}
	if params.To != nil {
		d.ToProductID = pgtype.UUID{Bytes: *params.To, Valid: true}
	}
	if params.ToQuantity != nil {
		d.ToQuantity = *params.ToQuantity
	}
	if params.ToUnit != nil {
		d.ToUnit = string(*params.ToUnit)
	}
	got, err := stock.PreviewConversion(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: pointID, Valid: true}, d,
		s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	out := api.ConversionPreview{FromBaseUnit: api.ConversionPreviewFromBaseUnit(got.FromBaseUnit),
		Available: got.Available, ComesOut: opt(got.ComesOut), Amount: opt(got.Amount), Price: opt(got.Price)}
	if got.ToBaseUnit != "" {
		u := api.ConversionPreviewToBaseUnit(got.ToBaseUnit)
		out.ToBaseUnit = &u
	}
	writeJSON(w, http.StatusOK, out)
}
