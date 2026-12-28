// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package bookinglimit meters the anonymous writes aimed at one public booking page.
package bookinglimit

import (
	"net/http"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/platform/httpserver"
	"github.com/margince/margince/backend/internal/platform/ratelimit"
)

// A page's shared ceiling is above one caller's, so no single address can
// spend the budget its other visitors need.
const (
	perCallerPerMinute = 20
	perPagePerMinute   = 100
)

// Writes holds the two budgets a booking page's writes spend.
type Writes struct{ perCaller, perPage *ratelimit.Limiter }

// NewWrites builds the budgets.
func NewWrites() Writes {
	return Writes{
		perCaller: ratelimit.New("public-booking/per-caller", ratelimit.FailClosed, perCallerPerMinute, time.Minute),
		perPage:   ratelimit.New("public-booking/per-slug", ratelimit.FailClosed, perPagePerMinute, time.Minute),
	}
}

// Refusing returns the budget that refuses r, or nil to admit it. A request
// its caller's budget refuses spends nothing from the page's.
func (l Writes) Refusing(r *http.Request, slug string) *ratelimit.Limiter {
	if r.Method == http.MethodGet {
		return nil
	}
	// Lowercased, so the case variants of one alias share a budget.
	page := strings.ToLower(slug)
	if !l.perCaller.Allow(page + " " + httpserver.ClientIP(r)) {
		return l.perCaller
	}
	if !l.perPage.Allow(page) {
		return l.perPage
	}
	return nil
}
