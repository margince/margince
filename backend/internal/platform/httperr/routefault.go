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

// RouteFault is the server-side answer of a route a tool runs in process, or
// nil when the route did not fail on the server's side. A refusal with a
// transient code keeps its code and wait, so the caller sends it again. Any
// other 5xx but a 501 is a fault whose cause stays in the server's log.
func RouteFault(verb string, res *http.Response, body []byte) error {
	if res.StatusCode < http.StatusInternalServerError || res.StatusCode == http.StatusNotImplemented {
		return nil
	}
	var answered problem
	if json.Unmarshal(body, &answered) != nil || answered.Status != res.StatusCode ||
		!TransientCode(answered.Code) || answered.Detail == "" {
		return fmt.Errorf("%s: the route failed with %d", verb, res.StatusCode)
	}
	return &DetailedError{
		Status: answered.Status, Code: answered.Code, Detail: answered.Detail, Details: answered.Details,
		RetryAfterSeconds: int(retryafter.OfHeader(res.Header) / time.Second),
	}
}
