// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The held-recap surface: list what a recap hook held and release it. Thin
// transport, because the activities store owns the human-only gate, the
// right and the audited write.

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	capturecontract "github.com/margince/margince/backend/internal/contracts/capture"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type chatRecapHoldHandlers struct {
	notes *activities.Store
}

func (h chatRecapHoldHandlers) ListHeldChatRecaps(w http.ResponseWriter, r *http.Request) {
	held, err := h.notes.ListHeldChatSummaries(r.Context())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := capturecontract.HeldChatRecapListResponse{Data: make([]capturecontract.HeldChatRecap, 0, len(held))}
	for _, recap := range held {
		out.Data = append(out.Data, capturecontract.HeldChatRecap{
			Id: openapi_types.UUID(recap.ID), Title: recap.Title, RecordType: recap.RecordType, RecordId: openapi_types.UUID(recap.RecordID), HeldAt: recap.HeldAt,
		})
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

func (h chatRecapHoldHandlers) ReleaseHeldChatRecap(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if err := h.notes.ReleaseHeldChatSummary(r.Context(), ids.ActivityID{UUID: ids.UUID(id)}); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
