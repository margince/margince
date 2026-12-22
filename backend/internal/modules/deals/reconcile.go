// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// The overnight follow-up reconciliation pass. An open deal with a recent
// call, mail or meeting and no open follow-up gets one. A task lands on the
// deal owner's list as their own work. A reply to an inbound email is drafted
// and waits for their approval, because it would leave the building. The pass
// reads each live workspace once, over an injectable clock, and writes through
// a seam the composition root fills.
//
// Scope note (B-E06.2a): the value-judgement proposals in §8a — a stage
// / next-step / amount change inferred from what was SAID on a call —
// are model reasoning (ai-operational-spec §3.2, AIUC-15) that ride the
// Surface-B runner, not this deterministic sweep; the corrected
// expected_close_date is already the close-date corrector's job
// (formulas §11). This pass owns the one reconciliation discrepancy that
// is honestly deterministic: a real interaction with no next step
// planned.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/meetingoutcome"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/ports/baselanguage"
)

// FollowUpReconcileKind is the approvals staging kind the pass surfaces
// through; its decision grant lives in the approvals module and its
// confirm effect is injected at the composition root.
const FollowUpReconcileKind = provenance.FollowUpApprovalKind

const (
	// reconcileLookback is the interaction window the pass reconciles: a
	// deal counts as "touched" when a call/mail/meeting landed on it
	// within it. Set a little wider than the nightly cadence so a skipped
	// run does not silently drop a follow-up — the pending-check keeps a
	// still-undecided proposal from being restaged.
	reconcileLookback = 48 * time.Hour
	// followUpLeadDays is how far ahead the proposed follow-up is due.
	// §8a names no cadence, so this is the smallest sensible default (the
	// human edits the date on confirm); it is not a spec constant.
	followUpLeadDays = 3
	// reconcileBatch bounds how many follow-ups one workspace pass stages
	// — a first run over a migrated backlog drains across nights.
	reconcileBatch = 200
)

// FollowUpProposal is the staged proposed_change payload: everything a
// human needs to confirm (or edit) the drafted follow-up, and the
// confirm effect needs to create it. Its evidence is resolvable (the
// triggering activity id) — a proposal never floats free of the record
// it came from (P5/P12).
type FollowUpProposal struct {
	SystemText *systemtext.Message `json:"-"`
	DealID     ids.DealID          `json:"deal_id"`
	// DueDate is the proposed follow-up due date, date-only wire form.
	DueDate string `json:"due_date"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
	// EvidenceActivityID resolves to the interaction that triggered the
	// proposal; EvidenceKind/EvidenceOccurredAt render it without a join.
	EvidenceActivityID ids.ActivityID `json:"evidence_activity_id"`
	EvidenceKind       string         `json:"evidence_kind"`
	// EvidenceDirection says whether the evidence was a message TO us or FROM
	// us. Only the first can be replied to.
	EvidenceDirection  string    `json:"evidence_direction,omitempty"`
	EvidenceOccurredAt time.Time `json:"evidence_occurred_at"`
	// DoerID is the colleague the accepter hands the follow-up to; empty
	// leaves it with the deal's owner.
	DoerID string `json:"doer_id"`
}

// UnmarshalFollowUpProposal decodes a staged (possibly human-edited)
// proposal back into the typed form the confirm effect creates.
func UnmarshalFollowUpProposal(raw json.RawMessage) (FollowUpProposal, error) {
	var p FollowUpProposal
	if err := json.Unmarshal(raw, &p); err != nil {
		return FollowUpProposal{}, fmt.Errorf("deal_follow_up payload: %w", err)
	}
	if p.DealID.IsZero() {
		return FollowUpProposal{}, errors.New("deal_follow_up payload names no deal")
	}
	if _, err := time.Parse(time.DateOnly, p.DueDate); err != nil {
		return FollowUpProposal{}, fmt.Errorf("deal_follow_up payload due date: %w", err)
	}
	if p.Subject == "" {
		return FollowUpProposal{}, errors.New("deal_follow_up payload carries no subject")
	}
	return p, nil
}

// FollowUpStager is the seam the composition root fills, as a module never
// imports a sibling. It files one deal's follow-up. It also reports a drafted
// reply already waiting, so a nightly sweep cannot stack a second on it.
type FollowUpStager interface {
	HasPendingFollowUp(ctx context.Context, dealID ids.UUID) (bool, error)
	StageFollowUp(ctx context.Context, dealID ids.UUID, proposal FollowUpProposal) error
}

// FollowUpReconciler drives the pass; the worker ticks it nightly.
type FollowUpReconciler struct {
	// db binds the workspace this store runs for (ADR-0091 §9 step 3).
	db     *database.DB
	stager FollowUpStager
	log    *slog.Logger
	// now is the pass's clock so the reconciliation window and the
	// proposed due date reproduce under a fixed test clock.
	now func() time.Time
	// language is the installation's base language the staged summary is
	// written in; nil writes English.
	language baselanguage.Resolver
}

// NewFollowUpReconciler builds the follow-up pass over a workspace-bound
// handle, staging what it proposes through the given stager.
func NewFollowUpReconciler(db *database.DB, stager FollowUpStager, log *slog.Logger) *FollowUpReconciler {
	return &FollowUpReconciler{db: db, stager: stager, log: log, now: time.Now}
}

// SetClock keeps the pass window and proposed dates on the same clock.
func (r *FollowUpReconciler) SetClock(now func() time.Time) *FollowUpReconciler {
	if now != nil {
		r.now = now
	}
	return r
}

// ReconcileWorkspace is one follow-up reconciliation pass over the workspace
// already bound in ctx. The fleet fan-out lives in the job layer, so a failed
// workspace fails its own job row.
func (r *FollowUpReconciler) ReconcileWorkspace(ctx context.Context) error {
	return r.reconcileWorkspace(ctx)
}

// followUpCandidate is one open deal the pass found touched-but-without-
// a-next-step, carrying the interaction that is its evidence.
type followUpCandidate struct {
	dealID       ids.DealID
	dealName     string
	activityID   ids.ActivityID
	activityKind string
	// activityDirection is 'inbound' or 'outbound' on a message, and empty on
	// a kind that has no direction. It travels because "can this be answered"
	// is a different question from "what kind was it": our own last email is a
	// real interaction and not a message anybody is waiting for a reply to.
	activityDirection string
	occurredAt        time.Time
	subject           *string
}

// reconcileCandidatesSQL finds the discrepancy this pass exists for: an open
// deal whose most recent real interaction landed inside the window, and which
// has NO next step planned.
//
// Two bounds on the evidence, and the upper one is the fix. $1 opens the window
// and $3 closes it at the sweep's clock: without $3 a meeting booked for
// TOMORROW satisfied "landed inside the window", and because the LATERAL takes
// the newest row it also outranked the real call or mail the follow-up should
// have been about. The rep was then told a meeting "left no next step planned"
// days before it happened. A day entry counts from the start of its date
// (occurredday.BegunSQL), not from its stored noon.
//
// A meeting is evidence only once it is over, the waiting queue's reading: a
// meeting running right now is not yet a touch to reconcile. It must also be
// recorded held (meetingoutcome.HeldSQL): storekit.MeetingIsOverSQL calls a
// canceled one over too, and a past meeting nobody reported is no conversation.
//
// Extracted from reconcileWorkspace so the statement, its two bounds and the
// reason for them sit together rather than being read past on the way to the
// scan loop.
func reconcileCandidatesSQL(ctx context.Context, tx pgx.Tx, now time.Time) (string, []any, error) {
	args := []any{now.Add(-reconcileLookback), reconcileBatch, now}
	arg := func(v any) int { args = append(args, v); return len(args) }
	identities, err := storekit.MailSeatIdentitiesSQL(ctx, tx, arg)
	if err != nil {
		return "", nil, err
	}
	current := storekit.CurrentTaskClause("t", now, identities, arg)
	return fmt.Sprintf(`
		SELECT d.id, d.name, ev.activity_id, ev.kind, ev.direction, ev.occurred_at, ev.subject
		FROM deal d
		JOIN LATERAL (
			SELECT a.id AS activity_id, a.kind, coalesce(a.direction, '') AS direction, a.occurred_at, a.subject
			FROM activity a
			JOIN activity_link l ON l.activity_id = a.id AND l.deal_id = d.id
			WHERE a.kind IN ('call','email','meeting')
			  AND a.archived_at IS NULL AND a.restricted_at IS NULL
			  -- The subject lands in an approval every decider of the
			  -- deal reads, so only a message the whole workspace may
			  -- read is evidence here; a limited one is its audience's.
			  -- Spelled inline rather than through auth.AudienceWorkspaceOnly
			  -- because this statement is a plain string with no format
			  -- verbs; the predicate is the helper's, and a change to one
			  -- is a change to both.
			  AND `+auth.WorkspaceAudienceSQL("a")+`
			  AND %[5]s
			  AND %[4]s
			  AND (a.kind <> 'meeting' OR (%[1]s AND %[3]s))
			  -- A call grounds a follow-up only when it reached somebody: a
			  -- voicemail is no conversation to follow up on.
			  AND (a.kind <> 'call' OR %[6]s)
			  -- A first offer can need a reminder. A follow-up on an
			  -- existing thread is itself the next step.
			  AND (a.kind <> 'email' OR coalesce(a.thread_key,'')='' OR NOT EXISTS (
			      SELECT 1 FROM activity sibling
			      JOIN activity_link linked ON linked.activity_id=sibling.id AND linked.deal_id=d.id
			      WHERE sibling.kind='email' AND sibling.thread_key=a.thread_key
			        AND sibling.channel_provider IS NOT DISTINCT FROM a.channel_provider
			        AND sibling.archived_at IS NULL AND sibling.restricted_at IS NULL
			        AND `+auth.WorkspaceAudienceSQL("sibling")+`
			        AND sibling.id<>a.id AND %[7]s
			        AND (%[8]s OR sibling.id IN (%[9]s))
			  ))
			ORDER BY a.occurred_at DESC, a.id DESC
			LIMIT 1
		) ev ON true
		WHERE d.status = 'open' AND d.archived_at IS NULL
		  AND NOT %[2]s
		ORDER BY d.id
		LIMIT $2`,
		storekit.MeetingIsOverSQL("a", "$3"),
		OpenNextStepSQL("d.id", "$3", current),
		meetingoutcome.HeldSQL("a"),
		occurredday.BegunSQL("a", "$3"),
		occurredday.FromSQL("a", "$1"),
		relstrength.CallCountsSQL("a"), occurredday.BegunSQL("sibling", "$3"),
		relstrength.WeWroteSQL("a"), storekit.ThreadAnswerIDsSQL("a", "$3")), args, nil
}

func (r *FollowUpReconciler) reconcileWorkspace(ctx context.Context) error {
	now := r.now().UTC()
	var candidates []followUpCandidate
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		query, args, err := reconcileCandidatesSQL(ctx, tx, now)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c followUpCandidate
			if err := rows.Scan(&c.dealID, &c.dealName, &c.activityID, &c.activityKind,
				&c.activityDirection, &c.occurredAt, &c.subject); err != nil {
				return err
			}
			candidates = append(candidates, c)
		}
		return rows.Err()
	})
	if err != nil {
		return err
	}

	if len(candidates) == 0 {
		return nil
	}
	// One settings read per pass, not per deal: every proposal in it is written
	// in the same installation's language.
	words := followUpWordsIn(ctx, r.language)
	for _, cand := range candidates {
		if err := r.stage(ctx, cand, now, words); err != nil {
			return fmt.Errorf("follow-up reconcile on %s: %w", cand.dealID, err)
		}
	}
	return nil
}

// stage files one deal's follow-up unless one is already waiting for a
// decision.
func (r *FollowUpReconciler) stage(ctx context.Context, cand followUpCandidate, now time.Time, words followUpWords) error {
	pending, err := r.stager.HasPendingFollowUp(ctx, cand.dealID.UUID)
	if err != nil {
		return err
	}
	if pending {
		return nil
	}
	dueDate := dateOnly(now).AddDate(0, 0, followUpLeadDays)
	proposal := FollowUpProposal{
		DealID:             cand.dealID,
		DueDate:            dueDate.Format(time.DateOnly),
		Subject:            fmt.Sprintf(words.said.followUpSubject, cand.dealName),
		Body:               followUpBody(cand, words),
		EvidenceActivityID: cand.activityID,
		EvidenceKind:       cand.activityKind,
		EvidenceDirection:  cand.activityDirection,
		EvidenceOccurredAt: cand.occurredAt,
	}
	day := words.day(cand.occurredAt)
	proposal.SystemText = &systemtext.Message{Subject: systemtext.Sentence("deals.followUpSubject", systemtext.Label(cand.dealName)), Body: followUpBodyComponent(cand, day)}
	return r.stager.StageFollowUp(ctx, cand.dealID.UUID, proposal)
}

// followUpBody grounds the drafted follow-up in the real last exchange
// (P5) — the human sees what it is answering before they approve.
func followUpBody(cand followUpCandidate, words followUpWords) string {
	when := words.day(cand.occurredAt)
	if cand.subject != nil && *cand.subject != "" {
		return fmt.Sprintf(words.said.followUpBodyQuoted, cand.activityKind, *cand.subject, when)
	}
	return fmt.Sprintf(words.said.followUpBody, cand.activityKind, when)
}

func followUpBodyComponent(cand followUpCandidate, day string) *systemtext.Component {
	kind, when := systemtext.ActivityKindArgument(cand.activityKind), systemtext.Text(day)
	if cand.subject != nil && *cand.subject != "" {
		return systemtext.Sentence("deals.followUpBodyQuoted", kind, systemtext.Label(*cand.subject), when)
	}
	return systemtext.Sentence("deals.followUpBody", kind, when)
}
