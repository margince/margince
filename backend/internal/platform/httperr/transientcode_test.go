// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package httperr

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// A client holding only an answer's code reads the same verdict the Fault gives.
func TestAnAnswersCodeTellsWhetherItClearsOnItsOwn(t *testing.T) {
	t.Parallel()
	for code, want := range map[string]bool{
		WriteContentionCode: true, IdempotencyUnavailableCode: true, WebsiteFormBusyCode: true, requestTimedOutCode: true, schemaChangedCode: true,
		"not_found": false, "service_unavailable": false, "": false,
	} {
		if got := TransientCode(code); got != want || (Fault{Code: code}).Transient() != want {
			t.Errorf("TransientCode(%q) = %v, want %v, the same as the Fault's", code, got, want)
		}
	}
}

// A refusal that asks for the same call again goes out as one a client retries.
func TestARefusalThatAsksForTheSameCallAgainIsTransient(t *testing.T) {
	t.Parallel()
	for name, refusal := range map[string]error{
		"write contention":        WriteContention("the record was being changed"),
		"idempotency unavailable": IdempotencyUnavailable("this call"),
	} {
		answer := httptest.NewRecorder()
		Write(answer, httptest.NewRequest(http.MethodPost, "/v1/anything", nil), refusal)
		fault, known := Classify(refusal)
		if !known || !fault.Transient() || answer.Code != http.StatusServiceUnavailable || answer.Header().Get("Retry-After") == "" {
			t.Errorf("%s answers %d (Retry-After %q) and reads transient=%v; want a 503 a client sends again",
				name, answer.Code, answer.Header().Get("Retry-After"), fault.Transient())
		}
	}
}
