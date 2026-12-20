package server

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/platform"
)

func optionalUUID(id *openapi_types.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: *id, Valid: true}
}

func uuidPointer(id pgtype.UUID) *openapi_types.UUID {
	if !id.Valid {
		return nil
	}
	out := openapi_types.UUID(id.Bytes)
	return &out
}

func stringPointer(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ListAuditRecords reads the audit log of every organisation; the read is itself recorded.
func (s *Server) ListAuditRecords(w http.ResponseWriter, r *http.Request, params api.ListAuditRecordsParams) {
	subject := s.adminSubject(w, r)
	if subject == nil {
		return
	}
	f := platform.AuditFilter{
		OrgID:    optionalUUID(params.OrgId),
		UserID:   optionalUUID(params.UserId),
		TargetID: optionalUUID(params.TargetId),
	}
	if params.Action != nil {
		f.Action = *params.Action
	}
	if params.TargetType != nil {
		f.TargetType = *params.TargetType
	}
	if params.From != nil {
		f.From = *params.From
	}
	if params.To != nil {
		f.To = *params.To
	}
	if params.Limit != nil {
		if *params.Limit == 0 {
			// Zero means the default to the service; the contract allows 1 to 500.
			failed(w, r, platform.ErrAuditLimit)
			return
		}
		f.Limit = *params.Limit
	}
	list, err := platform.ListAuditRecords(r.Context(), s.orgs.Pool, subject, f)
	switch {
	case err != nil:
		failed(w, r, err)
		return
	}
	out := make([]api.AuditRecord, 0, len(list))
	for _, rec := range list {
		p := rec.Payload
		item := api.AuditRecord{
			Id:         rec.ID.Bytes,
			OccurredAt: rec.OccurredAt,
			OrgId:      uuidPointer(rec.OrgID),
			UserId:     uuidPointer(rec.UserID),
			Action:     rec.Action,
			TargetType: stringPointer(rec.TargetType),
			TargetId:   uuidPointer(rec.TargetID),
			Actor:      p.Actor,
			PointId:    uuidPointer(p.PointID),
			RequestId:  stringPointer(p.RequestID),
			Request:    p.Request,
			Before:     p.Before,
			After:      p.After,
		}
		// A created row has only after, a deleted one only before: the other is empty, not absent.
		if item.Before == nil {
			item.Before = map[string]map[string]any{}
		}
		if item.After == nil {
			item.After = map[string]map[string]any{}
		}
		if item.Actor == nil {
			item.Actor = map[string]any{}
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, out)
}

// WithAuditFilters turns on the audit_filters feature: the lists of who acted and of the actions in
// the log. Without it those endpoints answer 404. It needs the administrators endpoints
// (WithPlatformAdmin). See docs/web/platform.md#audit-log.
func (s *Server) WithAuditFilters() *Server {
	s.auditFilters = true
	return s
}

// ListAuditActors lists who acted in the log, within the organisation when one is given, by name.
func (s *Server) ListAuditActors(w http.ResponseWriter, r *http.Request, params api.ListAuditActorsParams) {
	if !s.auditFilters {
		notFound(w, r)
		return
	}
	subject := s.adminSubject(w, r)
	if subject == nil {
		return
	}
	list, err := platform.ListAuditActors(r.Context(), s.orgs.Pool, subject, optionalUUID(params.OrgId))
	if err != nil {
		failed(w, r, err)
		return
	}
	out := make([]api.AuditActor, 0, len(list))
	for _, a := range list {
		out = append(out, api.AuditActor{Id: a.ID.Bytes, Name: a.Name})
	}
	writeJSON(w, http.StatusOK, out)
}

// ListAuditActions lists the actions in the log, within the organisation when one is given, each
// once, in alphabetical order.
func (s *Server) ListAuditActions(w http.ResponseWriter, r *http.Request, params api.ListAuditActionsParams) {
	if !s.auditFilters {
		notFound(w, r)
		return
	}
	subject := s.adminSubject(w, r)
	if subject == nil {
		return
	}
	list, err := platform.ListAuditActions(r.Context(), s.orgs.Pool, subject, optionalUUID(params.OrgId))
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}
