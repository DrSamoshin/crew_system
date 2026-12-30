package server

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DrSamoshin/crew_system/backend/internal/apierror"
	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/tags"
)

// The organisation's list of tags for orders, the discounts_and_tags feature (#1112): read with
// org.settings.view and kept with org.settings.edit, 404 while the feature is off (discountsAndTagsSubject).
// See docs/operations/selling/tags.md.

func tag(t tags.Tag) api.Tag {
	return api.Tag{Id: t.ID.Bytes, Name: t.Name, Hidden: t.Hidden, Used: t.Used}
}

// ListTags lists the organisation's tags, hidden ones last.
func (s *Server) ListTags(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.discountsAndTagsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	list, err := tags.List(r.Context(), s.orgs.Pool, subject)
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]api.Tag, 0, len(list))
	for _, t := range list {
		out = append(out, tag(t))
	}
	writeJSON(w, http.StatusOK, out)
}

// CreateTag adds a tag.
func (s *Server) CreateTag(w http.ResponseWriter, r *http.Request, orgID api.OrgId) {
	subject := s.discountsAndTagsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	var body api.NewTag
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	created, err := tags.Create(r.Context(), s.orgs.Pool, subject, body.Name, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, tag(created))
}

// UpdateTag renames a tag, hides it or shows it again.
func (s *Server) UpdateTag(w http.ResponseWriter, r *http.Request, orgID api.OrgId, tagID api.TagId) {
	subject := s.discountsAndTagsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	// api.TagChange with hidden as a pointer: a change that leaves it out is refused rather than read as
	// shown.
	var body struct {
		Name   string `json:"name"`
		Hidden *bool  `json:"hidden"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil ||
		body.Hidden == nil {
		apierror.Write(w, http.StatusBadRequest, api.ErrorCodeInvalidRequest)
		return
	}
	updated, err := tags.Update(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: tagID, Valid: true}, body.Name,
		*body.Hidden, s.orgs.Now())
	if err != nil {
		failed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, tag(updated))
}

// DeleteTag deletes a tag no order carries.
func (s *Server) DeleteTag(w http.ResponseWriter, r *http.Request, orgID api.OrgId, tagID api.TagId) {
	subject := s.discountsAndTagsSubject(w, r, orgID)
	if subject == nil {
		return
	}
	if err := tags.Delete(r.Context(), s.orgs.Pool, subject, pgtype.UUID{Bytes: tagID, Valid: true}); err != nil {
		failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
