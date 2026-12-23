// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// How long a lead has waited for its first reply. The clock starts when the
// lead first writes in and handing it to a colleague does not restart it.

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/workweek"
)

// leadArrivedAtSQL is when the response clock of a `lead` row starts.
var leadArrivedAtSQL = auth.LeadArrivedAtSQL(leadEntity)

// leadSLAPolicy is the resolved first-response target every SLA computation reads.
type leadSLAPolicy struct {
	enabled bool
	target  time.Duration
	// asOf is the instant a scanned row's SLA state is judged against.
	asOf time.Time
	// backup is the id of the colleague who also hears of a lead nobody has.
	backup string
	// hours is nil while every hour of the day counts.
	hours *leadWorkingHours
}

// leadWorkingHours is each colleague's working hours, and the ones a lead with
// no colleague behind it is judged by.
type leadWorkingHours struct {
	of       map[ids.UUID]workweek.Hours
	standard workweek.Hours
}

// atRiskAfter is the wait after which an unanswered lead reads as at_risk
// rather than within_target: three quarters of the target.
func (p leadSLAPolicy) atRiskAfter() time.Duration { return p.target - p.target/4 }

func (p leadSLAPolicy) targetMinutes() int { return int(p.target / time.Minute) }

// leadClock is one lead's clockSQL, read.
type leadClock struct {
	arrived  time.Time
	handlers []ids.UUID
}

// spentAt is when a lead has waited for d. A team hands out some leads, so the
// first of its members to reach d decides.
func (p leadSLAPolicy) spentAt(clock leadClock, d time.Duration) time.Time {
	start := clock.arrived
	if p.hours == nil {
		return start.Add(d)
	}
	var earliest time.Time
	for _, who := range clock.handlers {
		hours, known := p.hours.of[who]
		if !known {
			continue
		}
		if at, err := hours.DueAt(start, d); err == nil && (earliest.IsZero() || at.Before(earliest)) {
			earliest = at
		}
	}
	if !earliest.IsZero() {
		return earliest.UTC()
	}
	at, err := p.hours.standard.DueAt(start, d)
	if err != nil {
		return start.Add(d)
	}
	return at.UTC()
}

// waitedSQL holds for a `lead` row that had waited longer than d at now. It is
// spentAt read backwards, so the list and the row agree about each lead.
func (p leadSLAPolicy) waitedSQL(d time.Duration, now time.Time, arg func(any) int) string {
	if p.hours == nil {
		return storekit.SQLf(leadArrivedAtSQL+" < $%d", arg(now.Add(-d)))
	}
	who := make([]ids.UUID, 0, len(p.hours.of))
	since := make([]time.Time, 0, len(p.hours.of))
	for id, hours := range p.hours.of {
		if at, err := hours.StartedBy(now, d); err == nil {
			who, since = append(who, id), append(since, at)
		}
	}
	standard, err := p.hours.standard.StartedBy(now, d)
	if err != nil {
		standard = now.Add(-d)
	}
	return storekit.SQLf(leadArrivedAtSQL+` < COALESCE((SELECT max(handler.since)
		FROM unnest($%d::uuid[], $%d::timestamptz[]) AS handler(id, since)
		WHERE handler.id = ANY(`+auth.LeadHandlersSQL(leadEntity)+`)), $%d)`, arg(who), arg(since), arg(standard))
}

// clockSQL is what spentAt reads for a `lead` row: its arrival and the
// colleagues whose hours count, none while every hour does.
func (p leadSLAPolicy) clockSQL() string {
	if p.hours == nil {
		return leadArrivedAtSQL + ", CAST('{}' AS uuid[])"
	}
	return leadArrivedAtSQL + ", " + auth.LeadHandlersSQL(leadEntity)
}

// loadLeadSLAPolicy reads the settings ungated: the policy feeds a lead read
// already gated by lead:read. One read of all of them is one snapshot under
// `READ COMMITTED`, so a write of several cannot land between two reads.
func loadLeadSLAPolicy(ctx context.Context, tx pgx.Tx, cfg *config.Config) (leadSLAPolicy, error) {
	policy := leadSLAPolicy{target: DefaultFirstResponseTarget, asOf: slaNow(ctx)}
	enabled, minutes, businessHours, backup, err := config.StoredApplyQuadTx(ctx, tx, cfg,
		FirstResponseEnabled, FirstResponseTargetMinutes, FirstResponseBusinessHours, UnassignedEscalationUserID)
	if err != nil {
		return policy, fmt.Errorf("load lead sla policy: %w", err)
	}
	policy.enabled, policy.target = enabled, time.Duration(minutes)*time.Minute
	if !enabled {
		return policy, nil
	}
	policy.backup = backup
	if businessHours {
		policy.hours, err = loadLeadWorkingHours(ctx, tx, policy.backup)
	}
	return policy, err
}

// loadLeadWorkingHours reads the hours of every colleague who may claim a lead,
// so one lead list needs one read. A lead with none of them behind it goes by
// the backup's hours.
func loadLeadWorkingHours(ctx context.Context, tx pgx.Tx, backup string) (*leadWorkingHours, error) {
	var installation string
	if err := tx.QueryRow(ctx, "SELECT "+occurredday.InstallationZoneSQL).Scan(&installation); err != nil {
		return nil, fmt.Errorf("load the installation zone: %w", err)
	}
	fallback, err := time.LoadLocation(storekit.EffectiveZone(ctx, installation))
	if err != nil {
		fallback = time.UTC
	}
	out := &leadWorkingHours{of: map[ids.UUID]workweek.Hours{}, standard: workweek.DefaultHours(fallback)}
	rows, err := tx.Query(ctx, `
		SELECT id, COALESCE(timezone, ''), COALESCE(work_start_minute, 0)::int, COALESCE(work_end_minute, 0)::int, COALESCE(work_days, '{}')::int[]
		  FROM app_user u WHERE `+auth.AssigneeEligibleSQL("u"))
	if err != nil {
		return nil, fmt.Errorf("load working hours for the lead clock: %w", err)
	}
	var id ids.UUID
	var zone string
	var chosen workweek.Hours
	_, err = pgx.ForEachRow(rows, []any{&id, &zone, &chosen.StartMinute, &chosen.EndMinute, &chosen.Days}, func() error {
		hours := chosen
		hours.Loc = fallback
		if own, err := time.LoadLocation(zone); err == nil && zone != "" {
			hours.Loc = own
		}
		if !hours.Valid() {
			hours = workweek.DefaultHours(hours.Loc)
		}
		out.of[id] = hours
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("load working hours for the lead clock: %w", err)
	}
	if named, err := ids.Parse(backup); err == nil {
		if hours, known := out.of[named]; known {
			out.standard = hours
		}
	}
	claimants, err := auth.LeadClaimants(ctx, tx, slices.Collect(maps.Keys(out.of)))
	if err != nil {
		return nil, err
	}
	maps.DeleteFunc(out.of, func(id ids.UUID, _ workweek.Hours) bool { return !slices.Contains(claimants, id) })
	return out, nil
}
