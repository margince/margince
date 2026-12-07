// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package graph

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A gap's listing is closed at both ends. The upper bound keeps its fraction of
// a second, so mail received in the last instant of the gap is inside it.
func TestAGapListingIsBoundedOnBothSides(t *testing.T) {
	var filter string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filter = r.URL.Query().Get(paramFilter)
		writeJSON(w, map[string]any{"value": []any{}})
	}))
	t.Cleanup(srv.Close)
	from := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	to := time.Date(2026, 6, 14, 9, 6, 0, 250_000_000, time.UTC)

	if _, _, err := NewAPI(srv.Client(), srv.URL).ListBetween(context.Background(), "t", from, to, "", 10); err != nil {
		t.Fatalf("listing the gap: %v", err)
	}
	want := "receivedDateTime ge 2026-06-01T09:00:00Z and receivedDateTime lt 2026-06-14T09:06:00.25Z"
	if filter != want {
		t.Fatalf("listed with %q, want %q", filter, want)
	}
}
