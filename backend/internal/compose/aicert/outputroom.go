// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import (
	"errors"
	"time"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
)

var errUnpricedRoute = errors.New("the route has no seeded rate")

// sizeOutput gives a case the output budget production admits on these routes,
// priced from the seeded rate sheet. A route with no seeded rate leaves the
// case's own budget: the lane measures, and an unpriced model is no reason to
// stop it.
func sizeOutput(prepared aitasks.PreparedCase, routes []ai.ModelRef, day time.Time) {
	sizing, ok := prepared.(interface {
		SizeOutput(room func(input, want int) int)
	})
	if !ok {
		return
	}
	sizing.SizeOutput(func(input, want int) int {
		room, err := ai.LadderOutputRoom(routes, func(route ai.ModelRef) (*ai.ModelRate, error) {
			if rate, ok := seedRateFor(route.Provider, route.Model, day); ok {
				return &rate, nil
			}
			return nil, errUnpricedRoute
		}, input, want)
		if err != nil {
			return want
		}
		return room
	})
}
