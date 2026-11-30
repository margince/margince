// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"

	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// SchedulePreflight asks the send engine about a prepared message without
// staging it, with the decision staging takes at send time. It answers nil when
// the message may go and the refusal staging would raise when it may not.
//
// It sits on the delivery stager because compose builds the one stager that
// owns the engine. A stager that cannot preflight fails closed with
// errNoSchedulePreflight, so no schedule is accepted unchecked.
type SchedulePreflight interface {
	PreflightSend(ctx context.Context, req commsauthz.Request) error
}

var errNoSchedulePreflight = errors.New("activities: scheduling has no send authorization check wired")

// preflightSchedule runs the engine over a prepared message at schedule time.
func preflightSchedule(ctx context.Context, stager DeliveryStager, prepared PreparedSend) error {
	preflight, ok := stager.(SchedulePreflight)
	if !ok {
		return errNoSchedulePreflight
	}
	return preflight.PreflightSend(ctx, prepared.Authorization())
}
