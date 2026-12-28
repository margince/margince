// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package bookinglimit

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/margince/margince/backend/internal/platform/ratelimit"
)

func from(method, address string) *http.Request {
	r := httptest.NewRequest(method, "/v1/public/booking/page", nil)
	r.RemoteAddr = address + ":4000"
	return r
}

func spend(t *testing.T, writes Writes, address string, times int) {
	t.Helper()
	for i := range times {
		if got := writes.Refusing(from(http.MethodPost, address), "page"); got != nil {
			t.Fatalf("write %d from %s was refused", i+1, address)
		}
	}
}

func TestOneCallerCannotSpendTheBudgetAPagesVisitorsShare(t *testing.T) {
	writes := NewWrites()
	const noisy, visitor = "192.0.2.1", "192.0.2.2"
	spend(t, writes, noisy, perCallerPerMinute)
	for range perPagePerMinute {
		if got := writes.Refusing(from(http.MethodPost, noisy), "PAGE"); got != writes.perCaller {
			t.Fatalf("a caller past its budget was answered by %v, want its own budget", got)
		}
	}
	spend(t, writes, visitor, perCallerPerMinute)
	if got := writes.Refusing(from(http.MethodGet, noisy), "page"); got != nil {
		t.Fatal("a read spent a write budget")
	}
}

func TestManyCallersTogetherStillMeetThePagesCeiling(t *testing.T) {
	writes := NewWrites()
	for i := range perPagePerMinute / perCallerPerMinute {
		spend(t, writes, "198.51.100."+strconv.Itoa(i+1), perCallerPerMinute)
	}
	var want *ratelimit.Limiter = writes.perPage
	if got := writes.Refusing(from(http.MethodPost, "203.0.113.9"), "page"); got != want {
		t.Fatalf("the write past the page's ceiling was answered by %v, want the page's budget", got)
	}
}
