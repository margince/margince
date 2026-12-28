// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// A message every rung of a sweep's ladder declined — a safety filter
// withholding the answer, a validator refusing every reply — is recorded as
// declined, one stamp per question, and that sweep's backlog leaves it out. Left
// unstamped it would be the oldest row in the backlog forever, so every tick
// would re-send it and split the batch it rode in into single calls.
//
// A DECLINE IS FINAL ONLY FOR THE PROMPT THAT WAS DECLINED. The stamp names the
// digest of that prompt, and a sweep asking under any other digest offers the
// row again: a reworded prompt may get an answer from the same models, and a
// decline recorded against wording that no longer ships says nothing about the
// wording that does. The price is one more call per declined row each time the
// prompt moves, which is the same price a stale verdict pays in OwedRestale.
// The digest names the prompt alone: a loosened validator or response schema
// does not re-offer what the old one refused (see capturelabel.Ruleset).
// While two builds with different prompts serve side by side in a rolling
// deploy, each reads the other's stamp as stale: the row costs one call per tick
// of each build, never more within one, and settles the first tick after one
// prompt is left. Held by: TestTwoPromptsServedSideBySideOfferADeclinedRowOncePerTickEach
// (backend/internal/modules/activities/declineruleset_integration_test.go).
//
// A solo answer below the confidence floor takes the same stamp. It is kept
// as neither a label nor a verdict. The same prompt would be unsure again, so
// the row waits for a new prompt as a decline does.
//
// The stamp is bookkeeping about the sweep, not a judgement of the message: it
// states no verdict, so it mints no audit entry and no event, the posture
// SetCaptureLabel takes for the label beside it.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// declineStamp is one question's pair of columns: when every rung declined it,
// and which prompt they declined. Paired in one value so no write can stamp the
// one without the other.
type declineStamp struct {
	at, ruleset, question string
}

var (
	captureLabelDecline = declineStamp{"capture_label_declined_at", "capture_label_declined_ruleset", "capture_label"}
	owedVerdictDecline  = declineStamp{"owed_verdict_declined_at", "owed_verdict_declined_ruleset", owedVerdictField}
)

// captureLabelRetryAt is when a message whose labelling call failed is offered
// to the classify backlog again.
const captureLabelRetryAt = "capture_label_retry_at"

// declineStampsClearedWhen is the SET list that offers a row to both sweeps
// again when changed holds. Every write that changes text a model reads uses
// it. A stamp or a wait answered for the old text says nothing about the new.
func declineStampsClearedWhen(changed string) string {
	columns := []string{captureLabelRetryAt, "owed_verdict_retried_at"}
	for _, stamp := range []declineStamp{captureLabelDecline, owedVerdictDecline} {
		columns = append(columns, stamp.at, stamp.ruleset)
	}
	sets := make([]string, 0, len(columns))
	for _, column := range columns {
		col := pgx.Identifier{column}.Sanitize()
		sets = append(sets, col+" = CASE WHEN "+changed+" THEN NULL ELSE "+col+" END")
	}
	return strings.Join(sets, ", ")
}

// captureLabelDueSQL is "the message's labelling call is not waiting out a
// failure". The backlog and the pipeline trace both read it.
const captureLabelDueSQL = "(capture_label_retry_at IS NULL OR capture_label_retry_at <= now())"

// patchChangesTextSQL holds when the patch's subject ($%[2]d) or body ($%[3]d)
// differs from the stored text, in applyActivityPatch's own placeholders.
const patchChangesTextSQL = `(($%[2]d::text IS NOT NULL AND $%[2]d::text IS DISTINCT FROM subject)
		    OR ($%[3]d::text IS NOT NULL AND nullif($%[3]d::text, '') IS DISTINCT FROM body))`

// errRulesetUnnamed refuses a read or write that names no prompt digest. Every
// stamp is stale against an empty digest: a backlog read for none would hand
// back every row already judged or declined, and a stamp naming none would be
// re-offered on the very next tick.
var errRulesetUnnamed = errors.New("no prompt digest was named")

// offeredSQL is "this question is still to be asked of the row under the prompt
// named by param": never declined, or declined under another prompt. Shared by
// every backlog that leaves declined rows out and by the write that stamps
// them, because the two must agree on what "declined" means — a backlog wider
// than the write's CAS re-sends a row the write then refuses to stamp, which
// is the per-tick loop the stamp exists to end.
func (d declineStamp) offeredSQL(qualifier, param string) string {
	offer := qualifier + d.at + " IS NULL OR " + rulesetStaleSQL(qualifier+d.ruleset, param)
	if d == owedVerdictDecline {
		offer += " OR (" + qualifier + "owed_verdict_retried_at IS NULL AND " + qualifier + d.at + " <= now() - interval '3 days')"
	}
	return "(" + offer + ")"
}

// MarkCaptureLabelDeclined takes one message out of the classify backlog because
// the models declined to label it under ruleset, reporting whether this write
// stamped it.
func (s *Store) MarkCaptureLabelDeclined(ctx context.Context, id ids.UUID, ruleset string) (bool, error) {
	return s.markDeclined(ctx, id, captureLabelDecline, ruleset, nil)
}

// MarkCaptureLabelUnsure takes one message out of the classify backlog because
// its solo answer under ruleset fell below the floor. Like SetCaptureLabel it
// applies only to readVersion: text that changed during the call is asked again.
func (s *Store) MarkCaptureLabelUnsure(ctx context.Context, id ids.UUID, ruleset string, readVersion int64) (bool, error) {
	return s.markDeclined(ctx, id, captureLabelDecline, ruleset, &readVersion)
}

// DelayCaptureLabel keeps one message out of the classify backlog for backoff.
// Its labelling call failed for a reason that is neither a decline nor a
// deferral. It applies only to readVersion: text that changed during the call
// is offered again at once. Like the decline stamp it states no verdict, so it
// mints no audit entry and no event.
func (s *Store) DelayCaptureLabel(ctx context.Context, id ids.UUID, readVersion int64, backoff time.Duration) (applied bool, err error) {
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE activity SET capture_label_retry_at = now() + make_interval(secs => $3)
			WHERE id = $1 AND version = $2 AND capture_label IS NULL
			  AND restricted_at IS NULL AND hidden_at IS NULL AND archived_at IS NULL`, id, readVersion, backoff.Seconds())
		if err != nil {
			return fmt.Errorf("activities: delaying a message whose labelling call failed: %w", err)
		}
		applied = tag.RowsAffected() > 0
		return nil
	})
	return applied, err
}

// MarkOwedVerdictDeclined takes one message out of the owed backlog and the
// re-judge sweep because the models declined or stayed unsure under ruleset.
// A verdict already on the row stands: declining to re-judge it is not a
// judgement that it was wrong. It applies only to readVersion.
func (s *Store) MarkOwedVerdictDeclined(ctx context.Context, id ids.UUID, ruleset string, readVersion int64) (bool, error) {
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return false, err
	}
	return s.markDeclined(ctx, id, owedVerdictDecline, ruleset, &readVersion)
}

// markDeclined stamps the question as declined under ruleset. offeredSQL is the
// CAS: a second pass that reached the same message under the same prompt first
// leaves its stamp standing, and a stamp naming an older prompt is replaced. The
// hold and archive clauses are what the backlogs test: activity_refuse_restricted_mutation
// rejects any write to a held row, and an archived row is out of every backlog
// already, so neither may fail or be touched by the sweep.
// A non-nil readVersion also requires the row to be the version the model read.
func (s *Store) markDeclined(ctx context.Context, id ids.UUID, stamp declineStamp, ruleset string, readVersion *int64) (applied bool, err error) {
	if ruleset == "" {
		return false, fmt.Errorf("activities: recording a declined %s needs the prompt that was declined: %w", stamp.question, errRulesetUnnamed)
	}
	args := []any{id, ruleset}
	retry := ""
	if stamp == owedVerdictDecline {
		retry = ", owed_verdict_retried_at = CASE WHEN owed_verdict_declined_ruleset = $2 AND owed_verdict_declined_at IS NOT NULL THEN now() END"
	}
	versionClause := ""
	if readVersion != nil {
		args = append(args, *readVersion)
		versionClause = fmt.Sprintf(" AND version = $%d", len(args))
	}
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		at, rulesetCol := pgx.Identifier{stamp.at}.Sanitize(), pgx.Identifier{stamp.ruleset}.Sanitize()
		tag, err := tx.Exec(ctx, `
			UPDATE activity SET `+at+` = now(), `+rulesetCol+` = $2`+retry+`
			WHERE id = $1 AND `+stamp.offeredSQL("", "$2")+versionClause+`
			  AND restricted_at IS NULL AND hidden_at IS NULL AND archived_at IS NULL`, args...)
		if err != nil {
			return fmt.Errorf("activities: recording that the models declined the %s: %w", stamp.question, err)
		}
		applied = tag.RowsAffected() > 0
		return nil
	})
	return applied, err
}
