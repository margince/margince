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

// A gap's listing holds mail from its start up to, and not at, its end. The
// upper bound keeps its fraction of a second, so mail just before it is inside.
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

// The connector lists a recovery's span with both of its ends, not the open
// window a history import reads.
func TestAGapPageListsBetweenTheSpansEnds(t *testing.T) {
	api := &fakeAPI{listIDs: []string{"m1"}, raws: map[string][]byte{"m1": rawMsg("m1@mail.example", "alice@acme.com")}}
	from := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	to := time.Date(2026, 6, 14, 9, 6, 0, 0, time.UTC)

	res, err := pinnedConn(api).BackfillGapPage(context.Background(), authBytes(t), from, to, "", &recordingSink{})
	if err != nil || res.Captured != 1 {
		t.Fatalf("gap page = %+v, %v; want the listed message captured", res, err)
	}
	if !api.listedAfter.Equal(from) || !api.listedBefore.Equal(to) {
		t.Fatalf("listed %v to %v, want %v to %v", api.listedAfter, api.listedBefore, from, to)
	}
}
