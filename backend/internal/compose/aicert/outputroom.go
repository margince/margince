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

// outputSizer is a case that takes the output room its routes are admitted
// with. It answers the room it took, or why production would refuse the run.
type outputSizer interface {
	SizeOutput(room func(input, want int) int) (int, error)
}

// sizeOutput gives a case the output budget production admits on these routes,
// priced from the seeded rate sheet. A route with no seeded rate leaves the
// case's own budget: the lane measures, and an unpriced model is no reason to
// stop it. It answers the room the case took, 0 for a case that takes none.
func sizeOutput(prepared aitasks.PreparedCase, routes []ai.ModelRef, day time.Time) (int, error) {
	return takeOutput(prepared, func(input, want int) int {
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

// replayOutput gives a replayed case the room its live run took, so the replay
// builds the request the journal holds. A journal with no room ran unsized.
func replayOutput(prepared aitasks.PreparedCase, recorded int) error {
	_, err := takeOutput(prepared, func(_, want int) int {
		if recorded > 0 {
			return recorded
		}
		return want
	})
	return err
}

func takeOutput(prepared aitasks.PreparedCase, room func(input, want int) int) (int, error) {
	sizing, ok := prepared.(outputSizer)
	if !ok {
		return 0, nil
	}
	return sizing.SizeOutput(room)
}
