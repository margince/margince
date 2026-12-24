// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"net/http"
	"testing"
)

// A user makes, lists and lifts their own standing hide rules over HTTP. Asking
// again answers the same rule, a bad value or scope is refused, and a rule that
// is gone answers not found.
func TestAUserManagesStandingHideRulesOverHTTP(t *testing.T) {
	t.Parallel()
	e := newTwoDoors(t, "hide-rules-http", "read", "write").e
	type rule struct {
		ID, Scope, Value string
	}
	var made, again rule
	body := AnyMap{"scope": "sender", "value": "News@Promo.example"}
	if status := e.Call(t, http.MethodPost, "/v1/capture/hide-rules", body, nil, &made); status != http.StatusOK || made.ID == "" || made.Value != "news@promo.example" {
		t.Fatalf("making a rule → %d %+v", status, made)
	}
	if status := e.Call(t, http.MethodPost, "/v1/capture/hide-rules", body, nil, &again); status != http.StatusOK || again.ID != made.ID {
		t.Fatalf("asking again → %d %+v, want rule %s", status, again, made.ID)
	}
	var listed struct{ Data []rule }
	if status := e.Call(t, http.MethodGet, "/v1/capture/hide-rules", nil, nil, &listed); status != http.StatusOK || len(listed.Data) != 1 {
		t.Fatalf("listing → %d %+v, want one rule", status, listed)
	}
	for name, bad := range map[string]AnyMap{
		"a sender that is no address": {"scope": "sender", "value": "not an address"},
		"a domain with no dot":        {"scope": "domain", "value": "localhost"},
	} {
		if status := e.Call(t, http.MethodPost, "/v1/capture/hide-rules", bad, nil, nil); status != http.StatusUnprocessableEntity {
			t.Errorf("%s → %d, want 422", name, status)
		}
	}
	if status := e.Call(t, http.MethodDelete, "/v1/capture/hide-rules/"+made.ID, nil, nil, nil); status != http.StatusNoContent {
		t.Errorf("lifting → %d, want 204", status)
	}
	if status := e.Call(t, http.MethodDelete, "/v1/capture/hide-rules/"+made.ID, nil, nil, nil); status != http.StatusNotFound {
		t.Errorf("lifting it again → %d, want 404", status)
	}
}
