// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package search

import (
	"context"
	"net/http"
	"slices"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	searchapi "github.com/margince/margince/backend/internal/contracts/search"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Handlers is the module's transport slice; compose embeds it so the
// generated Search stub is shadowed by real code.
type Handlers struct {
	store     *Store
	retriever *Retriever
}

// NewHandlers builds the module's HTTP surface over a workspace-bound handle.
// NewHandlers binds the HTTP search surface. `tagReach` counts what a tag hit
// is on for the asking caller; compose supplies the collections store's own
// counter, and a nil one leaves every hit's count absent rather than zero.
// `emailRows` answers the canonical email row behind an activity hit; compose
// supplies the activities store's own reader, and a nil one leaves every email
// hit rendering the generic way. `partnerMarks` answers which companies carry a
// live partner programme; compose supplies the contacts store's own reader, and
// a nil one leaves every company hit unmarked rather than marked "no".
// `companyLogos` answers a company hit's logo the same way, and a nil one
// leaves every company hit without one.
func NewHandlers(
	db *database.DB, tagReach TagReachCounter,
	emailRows EmailSummaryReader, partnerMarks PartnerMarker, companyLogos CompanyLogoReader,
) Handlers {
	// THE CEILING RIDES THE HANDLE THE CALLER PASSES, and compose passes a
	// bounded one (server.go). It is not armed here, and that is deliberate:
	// the ceiling is a statement about who is WAITING, and the same constructor
	// would otherwise impose a request-path budget on any surface that reuses
	// it. Arming it at the wiring site puts it where every other seam of this
	// server is chosen, and lets a caller that answers nobody say so.
	//
	// Riding the HANDLE rather than one call site is what reaches both lanes
	// this surface opens — the lexical ranking, and the vector one through the
	// retriever. A ceiling armed at a single Query would leave the other lane as
	// unbounded as it was before anybody thought about it.
	store := NewStore(db).WithTagReach(tagReach).WithEmailSummaries(emailRows).
		WithPartnerMarks(partnerMarks).WithCompanyLogos(companyLogos)
	// Embedder is nil, and stays nil: the only thing this retriever serves is
	// AssembleContext, which walks the context graph and never embeds. The
	// request-path embed lane compose binds is for the RANKED half, and
	// `GET /v1/search` does not use it — it calls the lexical lane directly,
	// which is what its contract describes.
	return Handlers{store: store, retriever: NewRetriever(store, nil)}
}

// Search implements GET /search.
func (h Handlers) Search(w http.ResponseWriter, r *http.Request, params searchapi.SearchParams) {
	in := Input{Query: params.Q, AddressCompanies: true}
	if params.Types != nil {
		in.Types = *params.Types
	}
	if params.ExcludeIds != nil {
		for _, id := range *params.ExcludeIds {
			in.Exclude = append(in.Exclude, ids.UUID(id))
		}
	}
	in.WithExtensions = true
	if params.Cursor != nil {
		in.Cursor = *params.Cursor
	}
	if params.Limit != nil {
		in.Limit = *params.Limit
	}
	in.PerType = params.PerType
	in.WithEmployees = params.WithEmployees != nil && *params.WithEmployees
	in.Typeahead = typeaheadFor(r.Context(), params.Typeahead)
	in.NearMatches = true

	page, err := h.store.Search(r.Context(), in)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}

	httperr.WriteJSON(w, http.StatusOK, wirePage(page))
}

// wirePage renders a page as the contract's response. `types_with_more` and
// `types_timed_out` are present on a grouped page alone. They are empty when
// every type fit, so a client can tell "nothing more of any type" from "this was a ranked page".
func wirePage(page Page) searchapi.SearchResponse {
	pageInfo := commonapi.PageInfo{HasMore: page.HasMore}
	if page.NextCursor != "" {
		pageInfo.NextCursor = &page.NextCursor
	}
	response := searchapi.SearchResponse{Data: wireHits(page.Hits), Page: pageInfo}
	if page.TypesWithMore != nil {
		more := slices.Clone(page.TypesWithMore)
		response.TypesWithMore = &more
	}
	if page.TypesTimedOut != nil {
		timedOut := slices.Clone(page.TypesTimedOut)
		response.TypesTimedOut = &timedOut
	}
	if len(page.NearMatches) > 0 {
		response.NearMatches = wireNearMatches(page.NearMatches)
	}
	return response
}

// wireHits renders a page of hits as the contract's results.
//
// Its own function rather than a loop in the handler, so the one claim the
// contract makes about every result — that it carries a trust tier, and that
// the tier is `authoritative` — is a property a test can assert without a
// database behind it.
func wireHits(hits []Hit) []searchapi.SearchResult {
	data := make([]searchapi.SearchResult, 0, len(hits))
	for _, hit := range hits {
		result := searchapi.SearchResult{
			Id:    openapi_types.UUID(hit.ID),
			Type:  hit.Type,
			Score: new(float32(hit.Score)),
			// Unconditionally, on every hit: this search reads the store the
			// record lives in, so a hit is never a copy of somebody else's
			// and there is no case here that could be anything but
			// authoritative. Leaving it nil would say UNKNOWN, which is a
			// different and weaker statement than the one we can make.
			TrustTier: new(searchapi.SearchResultTrustTierSearchResultTrustTierAuthoritative),
		}
		result.IdentifierMatch = hit.IdentifierMatch
		if hit.Title != "" {
			result.Title = new(hit.Title)
		}
		if hit.Snippet != "" {
			result.Snippet = new(hit.Snippet)
		}
		// Copied by VALUE, so the response owns what it carries and shares no
		// pointee with the page it was rendered from.
		if hit.CarriedBy != nil {
			result.CarriedBy = new(*hit.CarriedBy)
		}
		if hit.EmailSummary != nil {
			result.EmailSummary = new(*hit.EmailSummary)
		}
		if hit.Activity != nil {
			result.Activity = new(*hit.Activity)
		}
		if hit.IsPartner != nil {
			result.IsPartner = new(*hit.IsPartner)
		}
		if hit.WorksAt != nil {
			result.WorksAt = &searchapi.SearchHitEmployer{
				CompanyId: openapi_types.UUID(hit.WorksAt.CompanyID), CompanyName: hit.WorksAt.CompanyName,
			}
		}
		if hit.LogoURL != nil {
			result.LogoUrl = new(*hit.LogoURL)
		}
		if hit.DealID != nil {
			result.DealId = new(openapi_types.UUID(*hit.DealID))
		}
		if hit.Standing != nil {
			result.Standing = new(*hit.Standing)
		}
		data = append(data, result)
	}
	return data
}

// wireNearMatches renders the suggested names, leaving the field to the caller
// to omit when there are none.
func wireNearMatches(matches []NearMatch) *[]searchapi.SearchNearMatch {
	out := make([]searchapi.SearchNearMatch, 0, len(matches))
	for _, m := range matches {
		near := searchapi.SearchNearMatch{
			Id: openapi_types.UUID(m.ID), Type: searchapi.SearchNearMatchType(m.Type), Title: m.Title,
		}
		if m.Snippet != "" {
			near.Snippet = new(m.Snippet)
		}
		out = append(out, near)
	}
	return &out
}

// typeaheadFor honours the typeahead flag for a human's search box alone. An
// agent or connector that sends it still gets every message it matches.
func typeaheadFor(ctx context.Context, asked *bool) bool {
	actor, ok := principal.Actor(ctx)
	return asked != nil && *asked && ok && actor.Type == principal.PrincipalHuman
}
