// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package httperr

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/retryafter"
)

// RouteFault is a route's refusal as a tool that runs it in process passes it
// on, or nil when the tool reads the answer itself. A refusal that clears on its
// own keeps its code and wait at any status, so the caller sends it again. Any
// other 5xx but a 501 is a fault whose cause stays in the server's log.
func RouteFault(verb string, res *http.Response, body []byte) error {
	var answered problem
	if res.StatusCode >= http.StatusBadRequest && json.Unmarshal(body, &answered) == nil &&
		answered.Status == res.StatusCode && TransientCode(answered.Code) && answered.Detail != "" {
		return &DetailedError{
			Status: answered.Status, Code: answered.Code, Detail: answered.Detail, Details: answered.Details,
			RetryAfterSeconds: int(retryafter.OfHeader(res.Header) / time.Second),
		}
	}
	if res.StatusCode < http.StatusInternalServerError || res.StatusCode == http.StatusNotImplemented {
		return nil
	}
	return fmt.Errorf("%s: the route failed with %d", verb, res.StatusCode)
}
