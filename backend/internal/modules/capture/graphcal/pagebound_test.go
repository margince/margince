// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package graphcal

import (
	"context"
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
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		size := strings.TrimPrefix(r.Header.Values("Prefer")[0], "odata.maxpagesize=")
		*asked = append(*asked, size)
		length := eventLen
		if len(size) > len(largestAsk) {
			length = maxPageLen
		}
		if _, err := io.WriteString(w, `{"value":[{"id":"e1","body":"`+strings.Repeat("x", length)+
			`"}],"@odata.deltaLink":"`+srv.URL+`/delta"}`); err != nil {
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
		{"ordinary page", "100", 100, []string{"100"}},
		{"fewer events fit", "10", 100, []string{"100", "10"}},
		{"one event over the page bound", "1", maxPageLen, []string{"100", "10", "1"}},
	} {
		var asked []string
		events, link, err := bigEventServer(t, tc.largestAsk, tc.eventLen, &asked).ViewInitial(context.Background(), "tok")
		if err != nil || len(events) != 1 || link == "" {
			t.Errorf("%s: %d events, link %q, err %v", tc.name, len(events), link, err)
		}
		if !slices.Equal(asked, tc.asked) {
			t.Errorf("%s: asked for %v, want %v", tc.name, asked, tc.asked)
		}
	}
}

func TestAnEventPastTheLargestBoundFailsAsUnreachable(t *testing.T) {
	var asked []string
	_, _, err := bigEventServer(t, "1", maxSingleEventLen, &asked).ViewInitial(context.Background(), "tok")
	if !errors.Is(err, ErrUnreachable) {
		t.Fatalf("err = %v, want ErrUnreachable", err)
	}
}
