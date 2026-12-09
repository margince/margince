// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aiactivity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/textbounds"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Actor scopes. 'personal' with a zero user means the contact is GONE and the
// occurrence is shown to nobody; 'workspace' means it belonged to nobody from
// the start. Two facts, never one nullable column, because conflating them
// relabels a leaver's work as a system sweep.
const (
	ScopePersonal  = "personal"
	ScopeWorkspace = "workspace"
)

// Change is one state change, already resolved: the actor comes from the
// envelope and the rest from the payload, so the store never re-derives either.
type Change struct {
	Source        string
	OccurrenceKey string
	Kind          string
	// AITask is the api/ai-tasks.yaml task that did the model work, empty when
	// no model call of the occurrence's own did any.
	AITask      string
	Attempt     int
	ActorScope  string
	ActorUserID ids.UUID
	PassportID  ids.UUID

	State      string
	QueuedAt   time.Time
	StartedAt  *time.Time
	FinishedAt *time.Time
	StaleAfter *time.Time

	SubjectType string
	SubjectID   ids.UUID
	// SubjectLabel is what that record is CALLED, as the source knew it when it
	// emitted. Stored rather than resolved: this package reaches back into no
	// source's tables, so a name it is not handed is a name it cannot have.
	SubjectLabel string
	Quantity     *int
	QuantityUnit string

	// Processed and Total are a live occurrence's position, in its source's own
	// unit. Nil is unknown, never zero; Total without Processed is refused by the
	// table.
	Processed *int
	Total     *int

	DegradeReason string
	Summary       string
}

// Store projects state changes into ai_task_run. It writes no audit or outbox
// row of its own: this is derived read-model state, and the events that feed it
// carry the write shape at their own writers.
type Store struct {
	db *database.DB
}

// NewStore opens the projection on an already-bound database handle.
func NewStore(db *database.DB) *Store {
	return &Store{db: db}
}

// applyStateChangeSQL projects one event.
//
// The guard is the tuple comparison, and it is lexicographic on purpose:
// attempt first, then rank within the attempt. A higher attempt always wins,
// even when its state ranks LOWER — that is a release or a re-arm reopening the
// occurrence, and refusing it would leave the row claiming to be running when
// the source says queued. Within one attempt, rank is monotonic and settled is
// terminal. An equal (attempt, rank) redelivery matches no row and updates
// nothing, which is what makes the at-least-once bus harmless here.
//
// The one write admitted at an EQUAL tuple is a lease renewal: the same attempt
// in the same live state, believable for longer than the row already says. A
// source whose work spans several model calls announces once and then renews
// before each further call, so no single lease has to be sized for the longest
// work it could ever cover — and a lease sized that way is, by construction,
// how long a dead process is believed. The comparison on stale_after keeps the
// bus harmless in this branch too: an exact redelivery carries an equal
// instant, a renewal delivered out of order carries an earlier one, and a
// settled row carries none at all, and every one of those compares false.
//
// A source's own terminal state also lands at an equal tuple over a row the
// abandoned-run sweep closed. The sweep only closed what nothing had settled;
// the source's state says what happened.
//
// The other equal-tuple write is progress: the same attempt and state with a
// higher processed count than the row holds. At an equal tuple the lease only
// lengthens and the count pair only advances. A delayed renewal cannot erase
// newer progress, and a delayed progress event cannot shorten the lease.
// Only a higher tuple replaces both outright.
//
// Every column is written from EXCLUDED rather than merged: a reopened
// occurrence must LOSE the previous attempt's finished_at, degrade_reason and
// summary, and a partial update is how a row ends up reading as live and failed
// at once. A renewal therefore carries the whole claim it extends, not only the
// new lease.
const applyStateChangeSQL = `
INSERT INTO ai_task_run (
  source, occurrence_key, kind, ai_task, attempt,
  actor_scope, actor_user_id, passport_id,
  state, queued_at, started_at, finished_at, stale_after,
  subject_type, subject_id, subject_label, quantity, quantity_unit,
  degrade_reason, summary, progress_processed, progress_total)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22)
ON CONFLICT (source, occurrence_key) DO UPDATE SET
  kind = EXCLUDED.kind, ai_task = EXCLUDED.ai_task, attempt = EXCLUDED.attempt,
  actor_scope = EXCLUDED.actor_scope, actor_user_id = EXCLUDED.actor_user_id,
  passport_id = EXCLUDED.passport_id,
  state = EXCLUDED.state, queued_at = EXCLUDED.queued_at,
  started_at = EXCLUDED.started_at, finished_at = EXCLUDED.finished_at,
  stale_after = CASE
    WHEN (EXCLUDED.attempt, ai_task_run_state_rank(EXCLUDED.state))
       > (ai_task_run.attempt, ai_task_run_state_rank(ai_task_run.state))
    THEN EXCLUDED.stale_after
    ELSE GREATEST(ai_task_run.stale_after, EXCLUDED.stale_after) END,
  subject_type = EXCLUDED.subject_type, subject_id = EXCLUDED.subject_id,
  subject_label = EXCLUDED.subject_label,
  quantity = EXCLUDED.quantity, quantity_unit = EXCLUDED.quantity_unit,
  degrade_reason = EXCLUDED.degrade_reason, summary = EXCLUDED.summary,
  progress_processed = CASE
    WHEN (EXCLUDED.attempt, ai_task_run_state_rank(EXCLUDED.state))
       > (ai_task_run.attempt, ai_task_run_state_rank(ai_task_run.state))
      OR EXCLUDED.progress_processed > COALESCE(ai_task_run.progress_processed, -1)
    THEN EXCLUDED.progress_processed ELSE ai_task_run.progress_processed END,
  progress_total = CASE
    WHEN (EXCLUDED.attempt, ai_task_run_state_rank(EXCLUDED.state))
       > (ai_task_run.attempt, ai_task_run_state_rank(ai_task_run.state))
      OR EXCLUDED.progress_processed > COALESCE(ai_task_run.progress_processed, -1)
    THEN EXCLUDED.progress_total ELSE ai_task_run.progress_total END,
  seq = nextval('ai_task_run_seq')
WHERE (EXCLUDED.attempt, ai_task_run_state_rank(EXCLUDED.state))
    > (ai_task_run.attempt, ai_task_run_state_rank(ai_task_run.state))
   OR (EXCLUDED.attempt = ai_task_run.attempt
       AND EXCLUDED.state = ai_task_run.state
       AND EXCLUDED.stale_after > ai_task_run.stale_after)
   OR (EXCLUDED.attempt = ai_task_run.attempt
       AND EXCLUDED.state = ai_task_run.state
       AND EXCLUDED.progress_processed > COALESCE(ai_task_run.progress_processed, -1))
   OR (EXCLUDED.attempt = ai_task_run.attempt
       AND ai_task_run.state = 'failed' AND ai_task_run.degrade_reason = '` + abandonedReason + `'
       AND EXCLUDED.state IN ('done','degraded','failed')
       AND (EXCLUDED.state, EXCLUDED.degrade_reason) IS DISTINCT FROM ('failed', '` + abandonedReason + `'))
RETURNING seq`

// ApplyStateChange projects one change and reports whether it landed.
//
// applied=false is the guard working, not a failure: the event was delivered,
// it described a state this occurrence has already moved past, and ACKing it is
// right. Only a real database error is an error.
func (s *Store) ApplyStateChange(ctx context.Context, c Change) (bool, error) {
	if err := c.validate(); err != nil {
		return false, err
	}
	applied := false
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var seq int64
		switch err := tx.QueryRow(ctx, applyStateChangeSQL, c.args()...).Scan(&seq); {
		case errors.Is(err, pgx.ErrNoRows):
			return nil
		case err != nil:
			return fmt.Errorf("aiactivity: projecting %s/%s: %w", c.Source, c.OccurrenceKey, err)
		}
		applied = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return applied, nil
}

// validate refuses the two shapes the table's CHECKs would refuse anyway, so
// the refusal names the field rather than arriving as a constraint violation a
// consumer can only retry into forever.
func (c Change) validate() error {
	if c.Attempt < 1 {
		return fmt.Errorf("aiactivity: attempt must be at least 1, got %d", c.Attempt)
	}
	if c.ActorScope != ScopePersonal && c.ActorScope != ScopeWorkspace {
		return fmt.Errorf("aiactivity: actor scope %q is neither %q nor %q", c.ActorScope, ScopePersonal, ScopeWorkspace)
	}
	return nil
}

// The free-text columns a source writes, cut to their column's limit on the way
// in. A terminal state refused for its length would leave the row live for good,
// because every redelivery is refused the same way.
const (
	summaryColumn       = "public.ai_task_run.summary"
	degradeReasonColumn = "public.ai_task_run.degrade_reason"
	subjectLabelColumn  = "public.ai_task_run.subject_label"
)

// args orders the change's columns for applyStateChangeSQL. It exists so the
// projection above stays one readable statement rather than a wall of
// arguments — and so the two cannot drift, because there is only one caller.
func (c Change) args() []any {
	c.Summary = textbounds.Fit(summaryColumn, c.Summary)
	c.DegradeReason = textbounds.Fit(degradeReasonColumn, c.DegradeReason)
	c.SubjectLabel = textbounds.Fit(subjectLabelColumn, c.SubjectLabel)
	return []any{
		c.Source, c.OccurrenceKey, c.Kind, textOrNil(c.AITask), c.Attempt,
		c.ActorScope, uuidOrNil(c.ActorUserID), uuidOrNil(c.PassportID),
		c.State, c.QueuedAt, c.StartedAt, c.FinishedAt, c.StaleAfter,
		textOrNil(c.SubjectType), uuidOrNil(c.SubjectID), textOrNil(c.SubjectLabel),
		c.Quantity, textOrNil(c.QuantityUnit),
		textOrNil(c.DegradeReason), textOrNil(c.Summary),
		c.Processed, c.Total,
	}
}

// abandonedReason is why a live occurrence was closed by the sweep rather than
// by its own source. Server-authored and closed, like every other value that
// reaches this column.
const abandonedReason = "abandoned"

// closeAbandonedSQL settles the live occurrences whose source will never settle
// them, each past its own lease by its source's grace. The router holds no
// durable claim and gets the short grace ($1); every other source the long one
// ($3). A carrier that still works re-arms with a higher attempt, which the
// upsert guard admits over a row this closed. Without it, a lost terminal event
// leaves a row live for good, because the purge sees only settled rows. It
// settles rather than deletes: the work did start, and a settled row ages out
// through the ordinary retention window.
//
// finished_at is set because ai_task_run_settled_has_finish requires it, and the
// lease is cleared because a settled row has nothing left to miss.
const closeAbandonedSQL = `
UPDATE ai_task_run
   SET state = 'failed',
       finished_at = now(),
       stale_after = NULL,
       degrade_reason = $2,
       seq = nextval('ai_task_run_seq')
 WHERE state IN ('queued','running')
   AND stale_after IS NOT NULL
   AND ((source = 'ai_router' AND stale_after < $1)
     OR (source <> 'ai_router' AND stale_after < $3))`

// CloseAbandonedRuns settles live occurrences whose lease ran out before their
// source's cutoff, returning how many went.
//
// The cutoffs are the caller's, not now(). A row closed the instant its lease
// expired would race the settle about to land. The caller knows each source's slack.
func (s *Store) CloseAbandonedRuns(ctx context.Context, routerCutoff, otherCutoff time.Time) (int64, error) {
	var closed int64
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, closeAbandonedSQL, routerCutoff, abandonedReason, otherCutoff)
		if err != nil {
			return fmt.Errorf("aiactivity: closing abandoned occurrences (router before %s, others before %s): %w", routerCutoff, otherCutoff, err)
		}
		closed = tag.RowsAffected()
		return nil
	})
	if err != nil {
		return 0, err
	}
	return closed, nil
}

// purgeSettledSQL drops what the feed no longer reaches. Only settled rows: a
// live one has no finished_at to compare, and deleting one would erase an
// occurrence the source still holds a claim on.
const purgeSettledSQL = `
DELETE FROM ai_task_run
 WHERE state IN ('done','degraded','failed')
   AND finished_at < $1`

// PurgeSettledBefore removes settled occurrences older than cutoff, returning
// how many went.
func (s *Store) PurgeSettledBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	var deleted int64
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, purgeSettledSQL, cutoff)
		if err != nil {
			return fmt.Errorf("aiactivity: purging settled occurrences before %s: %w", cutoff, err)
		}
		deleted = tag.RowsAffected()
		return nil
	})
	if err != nil {
		return 0, err
	}
	return deleted, nil
}

// textOrNil maps an empty string to SQL NULL: an absent kind, task or reason is
// absent, and an empty string in the column would satisfy every `IS NOT NULL`
// the read later writes.
func textOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// uuidOrNil maps a zero UUID to SQL NULL — a foreign key has no zero value that
// means anything, and the actor columns are nullable exactly so absence is
// expressible.
func uuidOrNil(id ids.UUID) *ids.UUID {
	if id.IsZero() {
		return nil
	}
	return &id
}
