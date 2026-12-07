// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The folder discovery op of the backfill wire: what a mailbox owner may pick
// for a history import, before the preview counts it.

package compose

import (
	"net/http"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

func (h backfillHandlers) ListConnectorBackfillFolders(w http.ResponseWriter, r *http.Request, provider crmcontracts.CaptureProvider, params crmcontracts.ListConnectorBackfillFoldersParams) {
	if !h.servable(w, r, "ListConnectorBackfillFolders", provider) {
		return
	}
	userID, ok := h.caller(w, r)
	if !ok {
		return
	}
	offered, err := h.registry.BackfillFolders(r.Context(), capture.MailboxNamed(string(provider), params.ConnectionId), userID)
	if err != nil {
		h.writeBackfillError(w, r, err)
		return
	}
	list := crmcontracts.BackfillFolderList{Folders: make([]crmcontracts.BackfillFolder, len(offered))}
	for i, f := range offered {
		list.Folders[i] = crmcontracts.BackfillFolder{Id: f.ID, Path: f.Path, MessageCount: f.Messages}
	}
	httperr.WriteJSON(w, http.StatusOK, list)
}

// derefStrings reads an optional request list; absent is empty.
func derefStrings(p *[]string) []string {
	if p == nil {
		return nil
	}
	return *p
}
