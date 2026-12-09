// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package httperr

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func answered(refusal error) *httptest.ResponseRecorder {
	answer := httptest.NewRecorder()
	Write(answer, httptest.NewRequest(http.MethodPost, "/v1/custom-fields", nil), refusal)
	return answer
}

// A route's refusal that clears on its own reaches the tool as the same refusal,
// at any status. It keeps its code, its detail and its wait, so the caller sends it again.
func TestARoutedRefusalThatClearsOnItsOwnKeepsItsCodeAndWait(t *testing.T) {
	t.Parallel()
	for _, sent := range []*DetailedError{
		WriteContention("the target table is busy; send the same change again"),
		{Status: http.StatusConflict, Code: IdempotencyInProgressCode, Detail: "the first attempt is still running"},
		{Status: http.StatusTooManyRequests, Code: "rate_limited", Detail: "too many calls", RetryAfterSeconds: 30},
	} {
		answer := answered(sent)
		fault, known := Classify(RouteFault("create_custom_field", answer.Result(), answer.Body.Bytes()))
		if !known || !fault.Transient() || fault.Code != sent.Code || fault.Detail != sent.Detail ||
			fault.Status != sent.Status || fault.RetryAfterSeconds != sent.RetryAfterSeconds {
			t.Errorf("a routed %d %s reads %+v (classified %v), want the route's own refusal", sent.Status, sent.Code, fault, known)
		}
	}
}

// A server fault keeps its cause in the log. A 500, a 503 no retry clears and a
// 503 with no problem body each reach the tool as an error the taxonomy does not know.
func TestARoutedServerFaultStaysUnclassified(t *testing.T) {
	t.Parallel()
	bare := httptest.NewRecorder()
	bare.WriteHeader(http.StatusServiceUnavailable)
	for name, answer := range map[string]*httptest.ResponseRecorder{
		"500":              answered(errors.New("the driver lost its connection")),
		"settled 503":      answered(&DetailedError{Status: http.StatusServiceUnavailable, Code: "not_bootstrapped", Detail: "set up first"}),
		"503 with no body": bare,
	} {
		err := RouteFault("create_custom_field", answer.Result(), answer.Body.Bytes())
		if _, known := Classify(err); err == nil || known {
			t.Errorf("%s reads %v (classified %v), want an unclassified fault of the server", name, err, known)
		}
	}
}

// A refusal of the caller's own, and a route this installation does not
// serve, are not server faults.
func TestARoutedRefusalOrNotOfferedIsNoServerFault(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusOK, http.StatusConflict, http.StatusNotImplemented} {
		if err := RouteFault("create_custom_field", &http.Response{StatusCode: status, Header: http.Header{}}, nil); err != nil {
			t.Errorf("status %d reads as a server fault: %v", status, err)
		}
	}
}
