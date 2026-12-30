// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
)

const (
	privateProcessorArg = "private"
	processorReader     = "reader"
	mailReuse           = "reuse"
	decisionsArg        = "decisions"
)

const sharedLabels = "shared_labels"

func mailProcessors() []HomeDescription {
	binding := extension.HomeBinding{Kind: homeJobBinding, Name: CaptureClassifyArgs{}.Kind()}
	labels := extension.HomePort{Name: "labels", Version: 1, Unit: "message"}
	assessment := extension.HomePort{Name: "assessment", Version: 1, Unit: processorReader}
	shared := HomeDescription{
		ID: sharedLabels,
		Definition: extension.HomeDefinition{
			Name: sharedLabels, Version: 1, Object: healthReadObject, Scope: "installation",
			Binding: binding, Capabilities: []string{"processor"}, Outputs: []extension.HomePort{labels},
		},
		Activation: extension.HomeActivation{Control: homeJobBinding, Default: "on", Resume: resumeCheckpoint},
	}
	private := HomeDescription{
		ID: string(PrivateAssessment),
		Definition: extension.HomeDefinition{
			Name: extension.Name(PrivateAssessment), Version: 1, Object: healthReadObject, Scope: processorReader,
			Binding: binding, Capabilities: []string{"processor"}, Outputs: []extension.HomePort{assessment},
			Inputs: []extension.HomeInput{{From: sharedLabels, Port: labels, Optional: true, Fallback: "read_message"}},
		},
		Activation: extension.HomeActivation{Control: processorReader, Default: "on", Resume: resumeCheckpoint},
		Outcomes: []extension.HomeOutcome{
			{Code: mailAccepted, Port: assessment.Name},
			{Code: mailLocal, Port: assessment.Name},
			{Code: mailReuse, Port: assessment.Name},
		},
	}
	return []HomeDescription{shared, private}
}

// ProcessorOutcome counts attempts separately from reader decisions.
type ProcessorOutcome struct {
	Usage         *ai.TraceCost    `json:"usage,omitempty"`
	Unlinked      *int64           `json:"attempts_without_provider_trace,omitempty"`
	Component     string           `json:"component"`
	Version       int              `json:"version"`
	Retries       int64            `json:"retries"`
	Counts        map[string]int64 `json:"counts"`
	Status        string           `json:"status"`
	Attempts      int64            `json:"attempts"`
	Decisions     int64            `json:"reader_decisions"`
	ElapsedMicros int64            `json:"elapsed_micros"`
}

// ProcessorOperations includes idle components so silence is visible.
type ProcessorOperations struct {
	SharedUsage  *ai.TraceCost
	Declared     []HomeDescription
	Observed     []ProcessorOutcome
	SharedJob    string
	PrivateQueue bool
}

// Operations restricts processor counts to a bounded interval and visible components.
func (s MailControls) Operations(ctx context.Context, x *Extensions, from, until time.Time) (ProcessorOperations, error) {
	if err := auth.Require(ctx, healthReadObject, principal.ActionRead); err != nil {
		return ProcessorOperations{}, err
	}
	if !until.After(from) || until.Sub(from) > 31*24*time.Hour {
		return ProcessorOperations{}, apperrors.ErrInvalidArgument
	}
	out := ProcessorOperations{Declared: append(mailProcessors(), x.permittedComponents(ctx)...), SharedJob: CaptureClassifyArgs{}.Kind(), PrivateQueue: capture.MailQueueEnabled(ctx)}
	visible := make([]string, 0, len(out.Declared))
	for _, component := range out.Declared {
		visible = append(visible, component.ID)
	}
	err := s.DB.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `WITH attempts AS (
 SELECT detail->>'component' AS component, COALESCE((detail->>'version')::int,1) AS version,
        detail->>'status' AS status, detail
 FROM system_log WHERE action='home_processor_attempt' AND occurred_at>=@start AND occurred_at<@end
 AND detail->>'component'=ANY(@visible)
), totals AS (
 SELECT component, version, status, count(*) AS runs,
        count(*) FILTER (WHERE (detail->>'retries')::int>0) AS retries,
        count(*) FILTER (WHERE component=@private AND status=ANY(@decisions)) AS decisions,
        array_agg((detail->>'attempt_id')::uuid) FILTER (WHERE detail ? 'attempt_id') AS traces,
        sum((detail->>'elapsed_us')::bigint)::bigint AS elapsed
 FROM attempts GROUP BY component,version,status
), outcomes AS (
 SELECT component,version,status,key,sum(value::bigint) AS amount
 FROM attempts CROSS JOIN LATERAL jsonb_each_text(detail->'counts')
 GROUP BY component,version,status,key
), counts AS (
 SELECT component,version,status,jsonb_object_agg(key,amount) AS reported
 FROM outcomes GROUP BY component,version,status
)
SELECT component,version,retries,COALESCE(reported,'{}'),status,runs,decisions,elapsed,traces
 FROM totals LEFT JOIN counts USING (component,version,status)
 ORDER BY component,version,status`, pgx.NamedArgs{"start": from, "end": until, "visible": visible, privateProcessorArg: string(PrivateAssessment), decisionsArg: []string{mailAccepted, mailLocal}})
		if err != nil {
			return err
		}
		return out.processorUsage(ctx, tx, rows)
	})
	if err != nil {
		return ProcessorOperations{}, err
	}
	return out, nil
}

// Corrections limits feedback to the reader's own mail.
func (s MailControls) Corrections(ctx context.Context) (map[string]bool, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalHuman || actor.UserID.IsZero() {
		return nil, apperrors.ErrPermissionDenied
	}
	var switches map[string]bool
	err := s.DB.Tx(ctx, func(tx pgx.Tx) error {
		live, ok, err := seatAuthorityTx(ctx, tx, actor.UserID)
		if err != nil {
			return err
		}
		if !ok {
			return apperrors.ErrPermissionDenied
		}
		switches, err = ownerVerdictSwitches(live, tx, actor.UserID)
		if err != nil {
			return err
		}
		on, err := config.StoredApplyTx(ctx, tx, config.Bound(ctx), deals.MaintenanceWritesEnabled)
		if err != nil {
			return err
		}
		if !on || !auth.AllowsWrite(live, "deal", principal.ActionUpdate) {
			for key := range switches {
				switches[key] = false
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return switches, nil
}

// Only closed outcome codes enter Operations. The trace links the diagnostic
// to usage and effects without copying a message or naming its reader.
func recordMailAttempt(ctx context.Context, db *database.DB, component, status string, revision int64, start time.Time) {
	trace, ok := principal.CorrelationID(ctx)
	if !ok {
		return
	}
	flush, cancel := context.WithTimeout(context.WithoutCancel(ctx), auditFlushBudget)
	defer cancel()
	err := db.Tx(flush, func(tx pgx.Tx) error {
		_, err := storekit.LogSystem(flush, tx, "home_processor_attempt", map[string]any{
			"attempt_id": trace.String(), "component": component, processorStatus: status,
			"policy_revision": revision, "elapsed_us": time.Since(start).Microseconds(), homeJobBinding: CaptureClassifyArgs{}.Kind(),
		})
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "mail outcome recording failed", "attempt_id", trace.String(), "error", err)
	}
}

// Group the trace IDs before expanding outcomes. A single attempt may report many counts.
func (ops *ProcessorOperations) processorUsage(ctx context.Context, tx pgx.Tx, rows pgx.Rows) error {
	var out []ProcessorOutcome
	var traces []ids.UUID
	group := map[ids.UUID][]int{}
	defer rows.Close()
	for rows.Next() {
		var o ProcessorOutcome
		var keys []ids.UUID
		if err := rows.Scan(&o.Component, &o.Version, &o.Retries, &o.Counts, &o.Status, &o.Attempts, &o.Decisions, &o.ElapsedMicros, &keys); err != nil {
			return err
		}

		for _, key := range keys {
			if key.IsZero() {
				continue
			}
			if len(group[key]) == 0 {
				traces = append(traces, key)
			}
			group[key] = append(group[key], len(out))
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	ops.Observed = out
	if !auth.Allows(ctx, "ai_diagnostics", principal.ActionRead) {
		return nil
	}
	costs, err := ai.TraceCostsTx(ctx, tx, traces)
	if err != nil {
		return err
	}
	for i := range out {
		out[i].Unlinked = new(out[i].Attempts)
	}
	for key, cost := range costs {
		indexes := group[key]
		target := &out[indexes[0]].Usage
		for _, i := range indexes {
			*out[i].Unlinked--
			if i != indexes[0] {
				target = &ops.SharedUsage
			}
		}
		if *target == nil {
			*target = &ai.TraceCost{}
		}
		usage := *target
		usage.Requests += cost.Requests
		usage.TokensIn += cost.TokensIn
		usage.TokensOut += cost.TokensOut
		usage.EstimatedMicroUSD += cost.EstimatedMicroUSD
		usage.Unknown += cost.Unknown
	}
	return nil
}
