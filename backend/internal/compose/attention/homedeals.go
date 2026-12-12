// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"net/http"

	"github.com/margince/margince/backend/internal/platform/httperr"
)

// GetHomeDeals answers what Home shows on first paint.
func (h Handlers) GetHomeDeals(w http.ResponseWriter, r *http.Request) {
	httperr.NotImplemented(w, r, "GetHomeDeals")
}
