// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The company type directory (GET /v1/company-types): the types installed
// extensions add beside core's own, with the label a screen shows.

import (
	"net/http"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// ListCompanyTypes (GET /v1/company-types) is served beside the transport
// directory, whose receiver it borrows: both answer from the composition. Any signed-in seat may read it, because a rep's company list shows
// and filters on these types. Values and labels are declared in code, never typed
// by an administrator, so no workspace data is disclosed.
func (h channelProvidersHandlers) ListCompanyTypes(w http.ResponseWriter, r *http.Request) {
	declared := h.extensions.CompanyTypes().All()
	data := make([]companiesapi.CompanyTypeOption, 0, len(declared))
	for _, d := range declared {
		data = append(data, companiesapi.CompanyTypeOption{Value: d.Value, Label: d.Label, Unit: string(d.Unit)})
	}
	httperr.WriteJSON(w, http.StatusOK, companiesapi.CompanyTypeDirectory{Data: data})
}
