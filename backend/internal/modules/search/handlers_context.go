// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package search

import (
	"net/http"
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	searchapi "github.com/margince/margince/backend/internal/contracts/search"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/retrieval"
)

// contextMaxItemsMin/Max/Default mirror the crm.yaml `max_items` query
// parameter on GET /records/{entity_type}/{id}/context (minimum: 1,
// maximum: 25, default 5) — an out-of-range value is a client error
// (422), not a value to silently clamp or default away.
const (
	contextMaxItemsMin     = 1
	contextMaxItemsMax     = 25
	contextMaxItemsDefault = 5
)

// contextAnchorTypes renders the anchor vocabulary for the 422 message, so
// the message cannot name a set the handler does not accept. Both are the
// module's one entity table (knownEntity is the same derivation), which is
// exactly the contract's path-param enum —
// TestContextAnchorEnumMatchesTheSearchableEntities holds the two together.
//
// An ACTIVITY is among them. That does not overturn "an activity is a link,
// not a thing links hang off": an event anchor is dereferenced to the records
// it is about and the walk happens around one of THOSE (graphactivity.go).
var contextAnchorTypes = func() string {
	names := make([]string, 0, len(searchBranches))
	for _, branch := range searchBranches {
		// A text-only branch is not an anchor: a word has no neighbours to
		// return, so naming one here would advertise a read that answers
		// nothing.
		if !branch.anchors() {
			continue
		}
		names = append(names, branch.entity)
	}
	return strings.Join(names, ", ")
}()

// anchorsContext is false for a core type whose branch cannot anchor a read.
func anchorsContext(entityType string) bool {
	for _, branch := range searchBranches {
		if branch.entity == entityType {
			return branch.anchors()
		}
	}
	return true
}

// GetRecordContext shadows the generated 501 stub with the assembled
// context graph walk (Retriever.AssembleContext): anchor profile, recent
// touches, and related records, each item provenance-stamped. The walk
// runs inside the request's workspace-bound transaction and under
// platform/auth's row-scope clauses, so an anchor outside the caller's row
// scope surfaces as apperrors.ErrNotFound — the same
// existence-hiding posture as the sibling /history endpoint — never a
// leak of another tenant's neighborhood.
func (h Handlers) GetRecordContext(w http.ResponseWriter, r *http.Request,
	entityType string, id commonapi.Id, params searchapi.GetRecordContextParams,
) {
	if !knownEntity(r.Context(), entityType) || !anchorsContext(entityType) {
		httperr.Write(w, r, httperr.Validation("entity_type", "invalid_entity_type",
			"entity_type must be one of "+contextAnchorTypes))
		return
	}
	if params.MaxItems != nil && (*params.MaxItems < contextMaxItemsMin || *params.MaxItems > contextMaxItemsMax) {
		httperr.Write(w, r, httperr.Validation("max_items", "out_of_range",
			"max_items must be between 1 and 25"))
		return
	}
	maxItems := contextMaxItemsDefault
	if params.MaxItems != nil {
		maxItems = *params.MaxItems
	}

	anchor := datasource.EntityRef{Type: datasource.EntityType(entityType), ID: ids.UUID(id)}
	assembled, err := h.retriever.AssembleContext(r.Context(), anchor, retrieval.AssembleOptions{MaxItems: maxItems})
	if err != nil {
		httperr.Write(w, r, err)
		return
	}

	resp := searchapi.ContextResponse{
		Anchor: searchapi.ContextEntityRef{
			Type: searchapi.ContextEntityRefType(assembled.Anchor.Type),
			Id:   openapi_types.UUID(assembled.Anchor.ID),
		},
		Sections: make([]searchapi.ContextSection, 0, len(assembled.Sections)),
	}
	for _, section := range assembled.Sections {
		items := make([]searchapi.ContextItem, 0, len(section.Items))
		for _, item := range section.Items {
			items = append(items, contextItemWire(item))
		}
		resp.Sections = append(resp.Sections, searchapi.ContextSection{Name: section.Name, Items: items})
	}
	httperr.WriteJSON(w, http.StatusOK, resp)
}

// contextItemWire maps one assembled-context item onto the wire shape:
// summary is omitted (not empty-stringed) when the graph walk had none,
// and evidence is omitted rather than an empty array, matching the
// contract's optional fields.
func contextItemWire(item retrieval.Item) searchapi.ContextItem {
	out := searchapi.ContextItem{
		Ref: searchapi.ContextEntityRef{
			Type: searchapi.ContextEntityRefType(item.Ref.Type),
			Id:   openapi_types.UUID(item.Ref.ID),
		},
	}
	if item.Summary != "" {
		out.Summary = new(item.Summary)
	}
	// Both doors answer the same picture. Without this the MCP surface carried
	// the date and the REST one dropped it, so the same assembled activity read
	// differently depending on which door asked.
	if !item.OccurredAt.IsZero() {
		out.OccurredAt = new(item.OccurredAt)
	}
	if item.DateOnly {
		out.OccurredPrecision = new(commonapi.OccurredPrecisionOccurredPrecisionDay)
	}
	if len(item.Evidence) > 0 {
		ev := make([]searchapi.ContextEvidence, 0, len(item.Evidence))
		for _, e := range item.Evidence {
			ev = append(ev, searchapi.ContextEvidence{Snippet: e.Snippet, Source: e.Source})
		}
		out.Evidence = &ev
	}
	return out
}
