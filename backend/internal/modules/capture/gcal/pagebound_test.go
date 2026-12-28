// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gcal

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// bigEventServer answers a full page for any request whose page size is over
// largestAsk, and one event of eventLen bytes at or under it.
func bigEventServer(t *testing.T, largestAsk string, eventLen int, asked *[]string) API {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		size := r.URL.Query().Get("maxResults")
		*asked = append(*asked, size)
		length := eventLen
		if len(size) > len(largestAsk) {
			length = maxPageLen
		}
		if _, err := io.WriteString(w, `{"items":[{"id":"e1","description":"`+strings.Repeat("x", length)+
			`"}],"nextSyncToken":"sync-1"}`); err != nil {
			t.Logf("writing the page: %v", err)
		}
	}))
	t.Cleanup(srv.Close)
	return NewAPI(srv.Client(), srv.URL)
}

func TestAPageTooLongToReadIsAskedForInSmallerPieces(t *testing.T) {
	for _, tc := range []struct {
		name       string
		largestAsk string
		eventLen   int
		asked      []string
	}{
		{"ordinary page", "250", 100, []string{"250"}},
		{"fewer events fit", "25", 100, []string{"250", "25"}},
		{"one event over the page bound", "1", maxPageLen, []string{"250", "25", "1"}},
	} {
		for list, collect := range map[string]func(API) ([][]byte, string, error){
			"initial":     collectInitial,
			"incremental": func(api API) ([][]byte, string, error) { return collectIncremental(api, "sync-0") },
		} {
			var asked []string
			events, token, err := collect(bigEventServer(t, tc.largestAsk, tc.eventLen, &asked))
			if err != nil || len(events) != 1 || token != "sync-1" {
				t.Errorf("%s, %s: %d events, token %q, err %v", tc.name, list, len(events), token, err)
			}
			if !slices.Equal(asked, tc.asked) {
				t.Errorf("%s, %s: asked for %v, want %v", tc.name, list, asked, tc.asked)
			}
		}
	}
}

func TestAnEventPastTheLargestBoundFailsAsUnreachable(t *testing.T) {
	var asked []string
	if _, _, err := collectInitial(bigEventServer(t, "1", maxSingleEventLen, &asked)); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("err = %v, want ErrUnreachable", err)
	}
}
