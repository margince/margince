// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// GET /home/deals/rows: the Home row of each deal a reader names, for any deal
// the reader may read. The pipeline board draws its cards from these rows, so a
// card says what Home says. It writes nothing and calls no model.

import (
	"context"
	"fmt"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// maxHomeDealRows bounds one request. It must agree with the `maxItems` on the
// contract's `id` parameter, which enforces nothing by itself.
const maxHomeDealRows = 100

// GetHomeDealRows answers the Home rows of the deals named in the request.
func (h Handlers) GetHomeDealRows(w http.ResponseWriter, r *http.Request, params crmcontracts.GetHomeDealRowsParams) {
	if len(params.Id) > maxHomeDealRows {
		httperr.Write(w, r, httperr.Validation("id", "too_many",
			fmt.Sprintf("read at most %d deals per request", maxHomeDealRows)))
		return
	}
	out, err := h.svc.HomeDealRows(r.Context(), distinctDealIDs(params.Id))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	httperr.WriteJSON(w, http.StatusOK, out)
}

// HomeDealRows reads the rows of the named deals through the source Home reads.
func (s *Service) HomeDealRows(ctx context.Context, dealIDs []ids.UUID) (crmcontracts.HomeDealRows, error) {
	if err := auth.RequireMember(ctx); err != nil {
		return crmcontracts.HomeDealRows{}, err
	}
	if s.homeDeals == nil {
		return crmcontracts.HomeDealRows{}, errHomeDealsUnbound
	}
	asOf := s.now().UTC()
	rows, err := s.homeDeals.HomeRows(ctx, dealIDs)
	if err != nil {
		return crmcontracts.HomeDealRows{}, err
	}
	return crmcontracts.HomeDealRows{AsOf: asOf, Deals: nonNil(rows)}, nil
}

// distinctDealIDs drops repeats and keeps the order asked.
func distinctDealIDs(in []openapi_types.UUID) []ids.UUID {
	out := make([]ids.UUID, 0, len(in))
	seen := make(map[ids.UUID]struct{}, len(in))
	for _, id := range in {
		if _, repeated := seen[ids.UUID(id)]; repeated {
			continue
		}
		seen[ids.UUID(id)] = struct{}{}
		out = append(out, ids.UUID(id))
	}
	return out
}
