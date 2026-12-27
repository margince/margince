// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"net/http"
	"strings"

	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

// sameOriginWrites reads Sec-Fetch-Site, and Origin against Host where a browser
// sends none. A request carrying neither came from no browser and passes.
var sameOriginWrites = http.NewCrossOriginProtection()

// refuseForeignCookieWrite answers 403 to a mutation that would ride the
// session cookie from another origin, and reports whether it did.
//
// SameSite=Strict still sends the cookie from a sibling host of the same site,
// so the cookie alone never proves the app made the request. The anonymous
// /v1/public/ surface is exempt: it reads no seat session, and website forms
// post to it cross-origin.
func refuseForeignCookieWrite(w http.ResponseWriter, r *http.Request) bool {
	if _, err := r.Cookie(SessionCookieName); err != nil || strings.HasPrefix(r.URL.Path, publicBookingPrefix) {
		return false
	}
	if sameOriginWrites.Check(r) == nil {
		return false
	}
	httperr.Write(w, r, apperrors.ErrPermissionDenied)
	return true
}
