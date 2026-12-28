// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

// A send leaves the workspace and cannot be taken back, so its allowance is
// reserved before the handler runs. Sends in flight together then share one
// ceiling.

import (
	"context"
	"log/slog"
	"time"

	"github.com/margince/margince/backend/internal/platform/agentvolume"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// settleBudget bounds the counter write that settles a finished send.
const settleBudget = 5 * time.Second

// EgressHold is one send's reserved allowance. The zero value holds nothing.
type EgressHold struct {
	volume VolumeCharger
	tool   string
	bucket int64
}

// HoldEgress reserves a send's allowance, or refuses the call when the window
// cannot pay for it. A call that sends nothing holds nothing.
func (r *Registry) HoldEgress(ctx context.Context, spec mcp.ToolSpec) (EgressHold, error) {
	if r.volume == nil || agentvolume.CounterFor(spec) != agentvolume.Egress {
		return EgressHold{}, nil
	}
	reading, err := r.reserveOne(ctx, spec.Name, agentvolume.Egress)
	if err != nil {
		return EgressHold{}, err
	}
	return EgressHold{volume: r.volume, tool: spec.Name, bucket: reading.Bucket}, nil
}

// reserveOne takes one unit of c, answering the refusal a caller reads when it
// cannot. A counter that cannot be reached refuses.
func (r *Registry) reserveOne(ctx context.Context, tool string, c agentvolume.Counter) (agentvolume.Reading, error) {
	reading, admitted, err := r.volume.Reserve(ctx, c, 1)
	switch {
	case err != nil:
		slog.ErrorContext(ctx, "reserving an agent call against its volume budget failed",
			"tool", tool, "counter", string(c), "err", err)
		return reading, &auth.VolumeUnansweredError{Tool: tool, Counter: c}
	case reading.Unanswered:
		return reading, &auth.VolumeUnansweredError{Tool: tool, Counter: c}
	case !admitted:
		return reading, &auth.VolumeExceededError{Tool: tool, Reading: reading}
	}
	return reading, nil
}

// Settle keeps the reservation when the send ran, and returns it when it did
// not. A call that reports its own count, such as a replay's zero, pays that.
func (h EgressHold) Settle(ctx context.Context, ran bool) {
	if h.volume == nil {
		return
	}
	acts := 0
	if ran {
		acts = agentvolume.ActsCharged(ctx)
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleBudget)
	defer cancel()
	var err error
	switch {
	case acts == 0:
		err = h.volume.Refund(ctx, agentvolume.Egress, 1, h.bucket)
	case acts > 1:
		err = h.volume.Consume(ctx, agentvolume.Egress, acts-1)
	}
	if err != nil {
		slog.ErrorContext(ctx, "settling a send against its quota failed",
			"tool", h.tool, "acts", acts, "err", err)
	}
}
