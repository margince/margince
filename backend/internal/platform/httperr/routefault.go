// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package httperr

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
)

// RouteFault is a server-side answer of a route that a tool runs in process,
// or nil when the route did not fail on the server's side. A refusal with a
// transient code keeps its code and wait, so the caller learns the same call
// can succeed later. Any other 5xx but a 501 is a fault whose cause stays in
// the server's log. verb names the call in that fault.
func RouteFault(verb string, res *http.Response, body []byte) error {
	if res.StatusCode < http.StatusInternalServerError || res.StatusCode == http.StatusNotImplemented {
		return nil
	}
	var problem struct {
		Code    string         `json:"code"`
		Detail  string         `json:"detail"`
		Details map[string]any `json:"details"`
	}
	if json.Unmarshal(body, &problem) != nil || !TransientCode(problem.Code) || problem.Detail == "" {
		return fmt.Errorf("%s: the route failed with %d", verb, res.StatusCode)
	}
	wait, err := strconv.Atoi(res.Header.Get("Retry-After"))
	if err != nil {
		wait = 0 // an absent Retry-After names no wait
	}
	return &DetailedError{
		Status: res.StatusCode, Code: problem.Code, Detail: problem.Detail, Details: problem.Details,
		RetryAfterSeconds: wait,
	}
}
