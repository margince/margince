// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"context"
	"log/slog"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/agentvolume"
)

// PassportUsageReader reads the running window of each subject
// (agentvolume.SubjectOf) in one round trip, each against the allowance its
// human's roles give. compose wires the meter.
type PassportUsageReader interface {
	Usage(ctx context.Context, subjects []agentvolume.Holder) (map[string]agentvolume.Usage, error)
	AllowanceFor(ctx context.Context, roles []string) agentvolume.Allowance
	ResetsAt(ctx context.Context) time.Time
}

// WithPassportUsage wires the meter the passport list reports usage from.
// Without it the list carries no usage.
func (h Handlers) WithPassportUsage(r PassportUsageReader) Handlers {
	h.passportUsage = r
	return h
}

// liveUsage answers the usage of every live row, keyed by subject, against the
// allowance roles give: the rows are the caller's own passports. A failure is
// logged and answers nothing: the list is still worth showing without it.
func (h Handlers) liveUsage(ctx context.Context, rows []PassportRow, roles []string, now time.Time) map[string]agentvolume.Usage {
	if h.passportUsage == nil {
		return nil
	}
	subjects := make([]agentvolume.Holder, 0, len(rows))
	for _, p := range rows {
		if p.live(now) {
			subjects = append(subjects, agentvolume.Holder{Subject: p.UsageSubject(), Roles: roles})
		}
	}
	usage, err := h.passportUsage.Usage(ctx, subjects)
	if err != nil {
		slog.WarnContext(ctx, "the passport list is answered without usage; the agent counters could not be read", "err", err)
		return nil
	}
	return usage
}

func toAgentUsage(u agentvolume.Usage) identityapi.AgentUsage {
	counter := func(c agentvolume.CounterUsage) commonapi.AgentCounterUsage {
		return commonapi.AgentCounterUsage{Used: c.Used, Limit: c.Limit, Released: c.Released}
	}
	return identityapi.AgentUsage{
		Writes: counter(u.Writes), Egress: counter(u.Egress), Calls: counter(u.Calls),
		ResetsAt: u.ResetsAt, State: commonapi.AgentUsageState(u.State()),
	}
}
