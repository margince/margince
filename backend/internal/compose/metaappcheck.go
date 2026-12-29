// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"errors"
	"net/http"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/httperr"
	opt "github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// CheckMetaApp implements (POST /installation/oauth-apps/meta/check): the
// stored Meta app read back from Meta, behind the gate of the app's write.
func (h connectorAppHandlers) CheckMetaApp(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.ready(w, r, string(capture.AppProviderMeta), principal.ActionUpdate); !ok {
		return
	}
	check, err := h.store.CheckMetaApp(r.Context())
	switch {
	case errors.Is(err, capture.ErrNoVault), errors.Is(err, capture.ErrNoMetaGraph):
		httperr.ServiceUnavailable(w, r, err.Error())
		return
	case err != nil:
		httperr.Write(w, r, err)
		return
	}
	lines := make([]identityapi.MetaAppCheckLine, 0, len(check.Lines))
	for _, line := range check.Lines {
		lines = append(lines, identityapi.MetaAppCheckLine{
			Check:  identityapi.MetaAppCheckLineCheck(line.Check),
			Result: identityapi.MetaAppCheckLineResult(line.Result),
		})
	}
	httperr.WriteJSON(w, http.StatusOK, identityapi.MetaAppCheckResult{AppName: opt.NonEmpty(check.AppName), Lines: lines})
}
