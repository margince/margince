// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package collections

import (
	"errors"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	tagsapi "github.com/margince/margince/backend/internal/contracts/tags"
	viewsapi "github.com/margince/margince/backend/internal/contracts/views"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/recordkinds"
)

// pathID asserts a contract path id as entity K's id — the widening
// point between the wire and the typed store surface (the route already
// names the entity, so the assertion lives here, not in the store).
func pathID[K ids.EntityKind](id commonapi.Id) ids.ID[K] {
	return ids.From[K](ids.UUID(id))
}

// Handlers is the module's transport slice; compose embeds it so the
// generated list/tag stubs are shadowed by real code.
type Handlers struct {
	store *Store
	// listsOn is the installation's lists.enabled; off, the list routes
	// answer 404.
	listsOn bool
}

// NewHandlers wires the transport over a store the caller already built.
// Taking the store rather than a pool is what keeps one spelling of "the
// collections store with its catalogue": the transport and the export surface
// are built through the same constructor, so their filter vocabularies cannot
// diverge and a cf_* column cannot be accepted by one surface while the other
// refuses it as unknown.
func NewHandlers(store *Store) Handlers {
	return Handlers{store: store}
}

// ListTags implements GET /tags.
func (h Handlers) ListTags(w http.ResponseWriter, r *http.Request, params tagsapi.ListTagsParams) {
	archived := storekit.LiveOnly
	if params.IncludeArchived != nil && *params.IncludeArchived {
		archived = storekit.IncludeArchived
	}
	var tags []tagRow
	var reach map[ids.TagID]int
	var truncated bool
	var err error
	if params.WithCarriedBy != nil && *params.WithCarriedBy {
		tags, reach, truncated, err = h.store.ListTagsCarried(r.Context(), archived)
	} else {
		tags, truncated, err = h.store.ListTags(r.Context(), archived)
	}
	if err != nil {
		writeErr(w, r, err)
		return
	}
	data := make([]commonapi.Tag, 0, len(tags))
	for _, t := range tags {
		tag := wireTag(t)
		if reach != nil {
			carriedBy := reach[t.ID]
			tag.CarriedBy = &carriedBy
		}
		data = append(data, tag)
	}
	httperr.WriteJSON(w, http.StatusOK, tagsapi.TagListResponse{Data: data, Page: commonapi.PageInfo{HasMore: truncated}})
}

// CreateTag implements POST /tags.
func (h Handlers) CreateTag(w http.ResponseWriter, r *http.Request) {
	var req tagsapi.CreateTagRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	// The generated palette type is a string underneath; the store speaks the
	// column's own type, and the CHECK is what actually holds the value.
	var color *string
	if req.Color != nil {
		c := string(*req.Color)
		color = &c
	}
	tag, err := h.store.CreateTag(r.Context(), req.Name, color, TagDescriptionOrNone(req.Description))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, wireTag(tag))
}

// ArchiveTag implements DELETE /tags/{id}.
func (h Handlers) ArchiveTag(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	tag, err := h.store.ArchiveTag(r.Context(), pathID[ids.TagKind](id))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireTag(tag))
}

// ApplyTag implements POST /tags/{id}/apply.
func (h Handlers) ApplyTag(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req tagsapi.ApplyTagRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	// req.EntityId is a polymorphic tag target (any entity), so it stays an
	// untyped ids.UUID; the store row-scope-gates it as a link target. The
	// entity_type is not checked here either: the store refuses an
	// out-of-vocabulary one with the same 422, AFTER its own auth gate, which
	// is the order this repo keeps — a door check would tell an unauthorized
	// caller about their input instead of refusing them.
	applied, err := h.store.ApplyTag(r.Context(), pathID[ids.TagKind](id), string(req.EntityType), ids.UUID(req.EntityId))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, wireTaggable(applied))
}

// RemoveTag is applyTag's undo, and the reason it exists is that archiveTag is
// not one: retiring a tag for the whole workspace to correct one mistaken
// tagging is a wider act than the mistake.
//
// Same posture as ApplyTag above: the polymorphic target stays untyped and the
// store gates it, and the entity_type vocabulary is the store's refusal to
// make, after its own auth gate.
func (h Handlers) RemoveTag(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req tagsapi.ApplyTagRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	removal, err := h.store.RemoveTag(r.Context(), pathID[ids.TagKind](id), string(req.EntityType), ids.UUID(req.EntityId))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if removal == ids.Nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, commonapi.RemovalUndo{AuditId: openapi_types.UUID(removal)})
}

// RestoreTagApplication puts back a tagging the caller's own removal took off.
func (h Handlers) RestoreTagApplication(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req commonapi.RemovalUndo
	if !httperr.Decode(w, r, &req) {
		return
	}
	restored, err := h.store.RestoreTagRemoval(r.Context(), pathID[ids.TagKind](id), ids.UUID(req.AuditId))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireTaggable(restored))
}

// GetFilterVocabulary answers what a filter may say about one record type.
//
// `resource` is a core record type or `ext:<unit>:<kind>`. The contract cannot
// list the second, so it does not close the set. A kind no installed extension
// declares, or one the caller may not read, answers 404 as the contract says.
// Any other name no engine serves, such as a typo, earns a 422 naming the
// parameter, because a bare 404 would not say what to do.
func (h Handlers) GetFilterVocabulary(w http.ResponseWriter, r *http.Request, params viewsapi.GetFilterVocabularyParams) {
	resource := string(params.Resource)
	fields, ok, err := h.store.FilterVocabulary(r.Context(), resource)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if !ok && recordkinds.IsExtensionName(resource) {
		httperr.Write(w, r, apperrors.ErrNotFound)
		return
	}
	if !ok {
		httperr.Write(w, r, httperr.Validation("resource", "unknown_resource",
			"no record type or extension kind has this name; the contract lists the core types, and an extension kind is spelled ext:<unit>:<kind>"))
		return
	}
	data := make([]viewsapi.FilterVocabularyField, 0, len(fields))
	for _, f := range fields {
		data = append(data, wireVocabularyField(f))
	}
	httperr.WriteJSON(w, http.StatusOK, viewsapi.FilterVocabulary{
		Resource: resource,
		Fields:   data,
	})
}

// ListSavedViews implements GET /views.
func (h Handlers) ListSavedViews(w http.ResponseWriter, r *http.Request, params viewsapi.ListSavedViewsParams) {
	var resource *string
	if params.Resource != nil {
		v := string(*params.Resource)
		resource = &v
	}
	archived := storekit.LiveOnly
	if params.IncludeArchived != nil && *params.IncludeArchived {
		archived = storekit.IncludeArchived
	}
	views, truncated, err := h.store.ListSavedViews(r.Context(), resource, archived)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	data := make([]viewsapi.SavedView, 0, len(views))
	for _, v := range views {
		data = append(data, wireSavedView(v))
	}
	httperr.WriteJSON(w, http.StatusOK, viewsapi.SavedViewListResponse{Data: data, Page: commonapi.PageInfo{HasMore: truncated}})
}

// CreateSavedView implements POST /views.
func (h Handlers) CreateSavedView(w http.ResponseWriter, r *http.Request) {
	var req viewsapi.CreateSavedViewRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	view, err := h.store.CreateSavedView(r.Context(), CreateSavedViewInput{
		Resource: string(req.Resource),
		Name:     req.Name,
		Query:    req.Query,
	})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, wireSavedView(view))
}

// GetSavedView implements GET /views/{id}.
func (h Handlers) GetSavedView(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	view, err := h.store.GetSavedView(r.Context(), pathID[ids.SavedViewKind](id))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireSavedView(view))
}

// UpdateSavedView implements PATCH /views/{id}.
func (h Handlers) UpdateSavedView(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ viewsapi.UpdateSavedViewParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req viewsapi.UpdateSavedViewRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	if err := httperr.RefuseNull(r, "name"); err != nil {
		writeErr(w, r, err)
		return
	}
	in := UpdateSavedViewInput{Name: req.Name, IfVersion: ifVersion}
	if req.Query != nil {
		q := *req.Query
		in.Query = &q
	}
	view, err := h.store.UpdateSavedView(r.Context(), pathID[ids.SavedViewKind](id), in)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireSavedView(view))
}

// ArchiveSavedView implements DELETE /views/{id}.
func (h Handlers) ArchiveSavedView(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	view, err := h.store.ArchiveSavedView(r.Context(), pathID[ids.SavedViewKind](id))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireSavedView(view))
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	// A rejected dynamic-segment / saved-view filter surfaces the offending
	// field and machine-readable code (data-model §13.5 → 422).
	if pred, ok := errors.AsType[*storekit.PredicateError](err); ok {
		httperr.Write(w, r, httperr.Validation(pred.Field, pred.Code, pred.Message))
		return
	}
	httperr.Write(w, r, err)
}
