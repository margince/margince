// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// LeadSLAWorkflows returns the system handlers that read a captured
// activity against the leads it touches: one stamps the first response off
// an outbound activity (formulas §18.1) — the one first-response trigger
// that arrives as an event rather than as a lead write — and one climbs the
// status ladder (an outbound touch makes a new lead contacted; an inbound
// reply or a booked or held meeting makes an open lead engaged). Same shape
// as LeadScoreWorkflows: every activity.captured is matched, and whether it
// touches a lead is the Apply-side query. A third follows a call that was
// corrected or deleted after it was captured.
func LeadSLAWorkflows(store *Store) []workflow.Handler {
	return []workflow.Handler{leadFirstResponse{store: store}, leadStatusLadder{store: store}, leadCallCorrection{store: store}}
}

type leadFirstResponse struct{ store *Store }

func (leadFirstResponse) Spec() workflow.Spec {
	return workflow.Spec{
		Name:    "lead_first_response",
		Trigger: workflow.Trigger{EventType: "activity.captured"},
		Tier:    mcp.TierAutoExecute,
		// The stamp is the EARLIEST response, not the latest pass: a stamp
		// later than or equal to the one already on the lead is a replay and
		// writes nothing, which is what an at-least-once bus needs anyway.
		RedrivableWithoutDuplicating: true,
	}
}

func (leadFirstResponse) Match(context.Context, workflow.Event) (bool, error) { return true, nil }

func (leadFirstResponse) Plan(_ context.Context, ev workflow.Event) (workflow.Effect, error) {
	return workflow.Effect{Actions: []workflow.Action{{
		Kind: workflow.ActionUpdateRecord, Target: ev.Entity,
	}}}, nil
}

func (w leadFirstResponse) Apply(ctx context.Context, ev workflow.Event, eff workflow.Effect, _ *workflow.ApprovalToken) (workflow.RunResult, error) {
	activity := ids.From[ids.ActivityKind](ev.Entity.ID)
	touches, err := w.store.leadResponseTouches(ctx, activity)
	if err != nil {
		return workflow.RunResult{}, err
	}
	applied := false
	for _, t := range touches {
		if _, answers := answersByNow(ctx, t); !answers {
			continue
		}
		set, err := w.store.recordAnswer(ctx, t.lead, activity)
		if err != nil {
			return workflow.RunResult{}, fmt.Errorf("record first response on lead %s: %w", t.lead, err)
		}
		applied = applied || set
	}
	if !applied {
		return workflow.RunResult{}, nil
	}
	return workflow.RunResult{Applied: eff.Actions}, nil
}

// answersByNow is when the touch answers, and whether it is a first response
// already. A day touch dated today is not one yet. The SLA scan stamps it once
// its date ends (stampDayAnswers).
func answersByNow(ctx context.Context, t leadResponseTouch) (time.Time, bool) {
	at, passed := touchFirstResponse(t, time.Time{}, slaNow(ctx))
	return at, passed && isFirstResponseActivity(t)
}

// recordAnswer stamps the lead's first response from the activity as it stands
// once the lead is locked. A correction that landed since the caller read the
// activity has either been seen here, or waits for the lock and finds the stamp.
func (s *Store) recordAnswer(ctx context.Context, leadID ids.LeadID, activity ids.ActivityID) (bool, error) {
	if err := auth.Require(ctx, "lead", principal.ActionUpdate); err != nil {
		return false, err
	}
	set := false
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureWritableLive(ctx, tx, "lead", leadID.UUID); err != nil {
			return err
		}
		if _, err := storekit.LockRow(ctx, tx, "lead", leadID.UUID, storekit.LiveOnly); err != nil {
			return err
		}
		touches, err := leadResponseTouchesTx(ctx, tx, activity)
		if err != nil {
			return err
		}
		for _, t := range touches {
			at, answers := answersByNow(ctx, t)
			if t.lead != leadID || !answers {
				continue
			}
			if set, err = recordFirstResponseTx(ctx, tx, leadID, at); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) {
		return false, nil // closed or gone: it owes no reply
	}
	return set, err
}

func (leadFirstResponse) IdempotencyKey(ev workflow.Event) string {
	return "lead_first_response:" + ev.ID.String()
}

// leadStatusLadder climbs the open ladder from captured activity. It never
// steps down and never touches a terminal lead; a human may still place the
// lead by hand, and the row records which of the two last moved it.
type leadStatusLadder struct{ store *Store }

func (leadStatusLadder) Spec() workflow.Spec {
	return workflow.Spec{
		Name:    "lead_status_ladder",
		Trigger: workflow.Trigger{EventType: "activity.captured"},
		Tier:    mcp.TierAutoExecute,
		// The ladder only climbs. A second pass asks Advances() about a status
		// its own first pass already moved, which answers false.
		RedrivableWithoutDuplicating: true,
	}
}

func (leadStatusLadder) Match(context.Context, workflow.Event) (bool, error) { return true, nil }

func (leadStatusLadder) Plan(_ context.Context, ev workflow.Event) (workflow.Effect, error) {
	return workflow.Effect{Actions: []workflow.Action{{
		Kind: workflow.ActionUpdateRecord, Target: ev.Entity,
	}}}, nil
}

func (w leadStatusLadder) Apply(ctx context.Context, ev workflow.Event, eff workflow.Effect, _ *workflow.ApprovalToken) (workflow.RunResult, error) {
	touches, err := w.store.leadResponseTouches(ctx, ids.From[ids.ActivityKind](ev.Entity.ID))
	if err != nil {
		return workflow.RunResult{}, err
	}
	applied := false
	for _, t := range touches {
		target, ok := ladderStepFor(t)
		if !ok {
			continue
		}
		moved, err := w.store.AdvanceLeadStatus(ctx, t.lead, target, t.occurredAt)
		if err != nil {
			return workflow.RunResult{}, fmt.Errorf("advance lead %s to %s: %w", t.lead, target, err)
		}
		applied = applied || moved
	}
	if !applied {
		return workflow.RunResult{}, nil
	}
	return workflow.RunResult{Applied: eff.Actions}, nil
}

func (leadStatusLadder) IdempotencyKey(ev workflow.Event) string {
	return "lead_status_ladder:" + ev.ID.String()
}

// ladderStepFor reads one touch as the step it earns. An inbound reply or a
// meeting meetingProof counts is engagement, if current as captured. Any other
// outbound touch is contact. A
// system-captured outbound with no prior inbound — a cold sequence mail — is
// still contact: we reached out, whoever pressed send.
//
// A note a HUMAN typed into the composer is contact too: it is how a rep
// records "I wrote to them" when the mail itself was not captured, and
// refusing the step would leave a worked lead reading as untouched. The
// source=manual guard keeps every import out — an imported note arrives
// stamped with the OPERATOR's human identity, and replaying history must not
// walk today's ladder. A note never reaches
// engagement: writing about a lead is not the lead writing back. A call the
// rep typed is contact once they said how it ended, a voicemail included.
func ladderStepFor(t leadResponseTouch) (LeadStatus, bool) {
	switch {
	case t.direction == "inbound", t.kind == "meeting" && meetingProves(t.meetingStatus, t.declined):
		if !t.currentWhenCaptured {
			return "", false
		}
		return LeadStatusEngaged, true
	case t.direction == touchOutbound, humanLoggedNote(t), humanLoggedCall(t):
		return LeadStatusContacted, true
	}
	return "", false
}

// leadResponseTouch is one (activity, lead) pair with what §18.1 needs to
// decide whether the activity was a genuine response, and what the ladder
// needs to decide which step it earns.
type leadResponseTouch struct {
	lead       ids.LeadID
	direction  string
	capturedBy string
	occurredAt time.Time
	// respondedAt is when the touch counts as an answer (occurredday.ProvenSQL):
	// a day touch once its whole date has ended.
	respondedAt   time.Time
	hadInbound    bool
	kind          string
	meetingStatus string
	source        string
	// callOutcome is how a call ended, and empty for anything that is no call.
	callOutcome string
	// declined is leadDeclinedSQL: the lead said no to the meeting's invitation.
	declined bool
	// currentWhenCaptured is leadTouchCurrentSQL: an import of old engagement
	// earns no step.
	currentWhenCaptured bool
}

// An RSVP changes the calendar. Only correspondence can answer an enquiry.
var leadResponseEvidenceSQL = auth.ActivityExternalEvidenceClause("a") + " AND (a.kind <> 'email' OR a.calendar_method IS NULL)"

// leadTouchColumns are the columns a leadResponseTouch scans, in order after
// lead, for the activity `a` linked to the lead leadRef names.
func leadTouchColumns(ctx context.Context, leadRef string, arg func(any) int) string {
	return `coalesce(a.direction, ''), a.captured_by, a.occurred_at, ` + inboundBeforeSQL(leadRef, "a") + `,
	       a.kind, coalesce(a.meeting_status, ''), a.source, coalesce(a.call_outcome, ''), ` + occurredday.ProvenSQL("a") + `,
	       ` + leadDeclinedSQL(leadRef, "a") + `, ` + leadTouchCurrentSQL(ctx, leadRef, arg)
}

// leadTouchCurrentSQL is whether the activity `a` fell inside the waiting
// horizon when it was captured, the horizon lead evidence is held to. Judged
// at capture, a later archive re-derives the same steps it first earned.
func leadTouchCurrentSQL(ctx context.Context, leadRef string, arg func(any) int) string {
	return storekit.SourceWithinHorizonAtSQL("a", "a.created_at", slaNow(ctx), arg) + " AND " + leadTouchEvidenceSQL(leadRef, "a")
}

// Filing a message or meeting under a lead does not identify its sender or guest.
func leadTouchEvidenceSQL(leadRef, alias string) string {
	return "(CASE WHEN " + alias + ".kind='meeting' THEN " + meetingCountsSQL(alias) + " AND " + leadTookPartSQL(leadRef, alias) +
		" WHEN " + relstrength.InboundMessageSQL(alias) + " THEN " + relstrength.InboundReplySQL(alias) + " AND " + leadTookPartSQL(leadRef, alias) + " ELSE TRUE END)"
}

// scanLeadTouch reads leadTouchColumns into t.
func scanLeadTouch(rows pgx.Rows, t *leadResponseTouch, lead ...any) error {
	return rows.Scan(append(lead, &t.direction, &t.capturedBy, &t.occurredAt, &t.hadInbound,
		&t.kind, &t.meetingStatus, &t.source, &t.callOutcome, &t.respondedAt, &t.declined, &t.currentWhenCaptured)...)
}

// activitySourceManual is the activity `source` the Log composer stamps: the
// marker that a human typed the entry, where an import or sync stamps its
// provenance instead.
const activitySourceManual = "manual"

// touchOutbound, touchNote and touchCall are the direction and kinds the first-response
// rule compares, so mayAnswerSQL renders the literals the Go rule reads.
const (
	touchOutbound = "outbound"
	touchNote     = "note"
	touchCall     = "call"
)

// humanCapturedPrefix is the captured_by namespace of a human author.
var humanCapturedPrefix = string(principal.PrincipalHuman) + ":"

// mayAnswerSQL is isFirstResponseActivity for the activity under alias, linked
// to lead. It admits a human's outbound, and any outbound after the lead wrote
// in. It also admits a note a rep typed, or such a call that reached somebody.
// TestMayAnswerSQLAgreesWithTheGoRule holds the two together.
func mayAnswerSQL(lead, alias string) string {
	human := fmt.Sprintf(`%s.captured_by LIKE '%s%%'`, alias, humanCapturedPrefix)
	return fmt.Sprintf(`(NOT (%[1]s.kind = '%[7]s' AND NOT %[8]s)
		AND ((%[1]s.direction = '%[2]s' AND (%[5]s OR %[6]s))
		OR (%[1]s.source = '%[4]s' AND %[5]s AND (%[1]s.kind = '%[3]s'
			OR (%[1]s.kind = '%[7]s' AND %[1]s.direction IS NULL AND %[1]s.call_outcome IS NOT NULL)))))`,
		alias, touchOutbound, touchNote, activitySourceManual, human, inboundBeforeSQL(lead, alias),
		touchCall, relstrength.CallCountsSQL(alias))
}

// inboundBeforeSQL is a touch's hadInbound: the lead had written in before the
// activity under alias.
func inboundBeforeSQL(lead, alias string) string {
	return fmt.Sprintf(`EXISTS (SELECT 1 FROM activity_link li JOIN activity ai ON ai.id = li.activity_id
		WHERE li.lead_id = %[1]s AND ai.direction = 'inbound' AND ai.archived_at IS NULL AND %[3]s
		  AND ai.occurred_at < %[2]s.occurred_at -- occurred_at raw: an inbound before the touch, an ordering of rows
		)`, lead, alias, auth.ActivityExternalEvidenceClause("ai")+" AND ("+leadTouchEvidenceSQL("li.lead_id", "ai")+" OR ("+relstrength.InboundReplySQL("ai")+" AND "+auth.UnattributedMailSQL("ai")+"))")
}

// humanLoggedNote is the ONE spelling of "a rep typed this note into the
// composer" — the ladder's contact arm and the first-response rule
// (isFirstResponseActivity) both read it, so they cannot drift apart.
//
// Held by: TestEachRuleBearingTouchFieldHasOneReader (backend/internal/modules/contacts/responsetouch_test.go)
func humanLoggedNote(t leadResponseTouch) bool {
	return t.kind == touchNote && humanTyped(t)
}

// humanLoggedCall is a call a rep typed into the composer with how it ended. The
// composer asks for no direction, so a call that carries one came another way.
// A call saved with no outcome says nothing about whether anyone was spoken to.
func humanLoggedCall(t leadResponseTouch) bool {
	return t.kind == touchCall && t.direction == "" && t.callOutcome != "" && humanTyped(t)
}

// humanTyped is an entry a human made in the composer, not an import or a sync.
func humanTyped(t leadResponseTouch) bool {
	return t.source == activitySourceManual && humanCaptured(t)
}

// humanCaptured reads the captured_by grammar's human namespace off a touch.
//
// Its own function because §18.1 asks the question twice and about different
// touches — once as one conjunct of "a rep typed this note", once on its own
// for an outbound that a contact sent. Both are the same question, and the
// grammar's prefix is a thing that can change; spelled twice it would change in
// one of the two, and the ladder and the first-response clock would then
// disagree about whether a contact was involved.
func humanCaptured(t leadResponseTouch) bool {
	return strings.HasPrefix(t.capturedBy, humanCapturedPrefix)
}

// leadResponseTouches answers which leads the activity is linked to, with
// the activity's direction and author, and whether the lead had already
// written in before it — usually none.
func (s *Store) leadResponseTouches(ctx context.Context, activityID ids.ActivityID) ([]leadResponseTouch, error) {
	var out []leadResponseTouch
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = leadResponseTouchesTx(ctx, tx, activityID)
		return err
	})
	return out, err
}

// leadResponseTouchesTx is leadResponseTouches inside the caller's transaction.
func leadResponseTouchesTx(ctx context.Context, tx pgx.Tx, activityID ids.ActivityID) ([]leadResponseTouch, error) {
	args := []any{activityID}
	arg := func(value any) int { args = append(args, value); return len(args) }
	q := `SELECT l.lead_id, ` + leadTouchColumns(ctx, "l.lead_id", arg) + `
		FROM activity_link l JOIN activity a ON a.id = l.activity_id
		WHERE l.activity_id = $1 AND l.lead_id IS NOT NULL AND a.archived_at IS NULL
		  AND ` + leadResponseEvidenceSQL
	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []leadResponseTouch
	for rows.Next() {
		var t leadResponseTouch
		if err := scanLeadTouch(rows, &t, &t.lead); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// AdvanceLeadStatus climbs the open ladder for one lead from captured
// activity: the move happens only when target is a step ABOVE the current
// one and the lead is open, so a replayed or out-of-order event can never
// pull a lead back, and a terminal lead is never touched. Answers whether
// this call moved it. One audit row and lead.updated, under the row lock,
// with status_set_by recording that the system did it.
func (s *Store) AdvanceLeadStatus(ctx context.Context, leadID ids.LeadID, target LeadStatus, at time.Time) (bool, error) {
	moved := false
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		moved, err = advanceLeadStatusTx(ctx, tx, leadID, target, at)
		return err
	})
	return moved, err
}

// advanceLeadStatusTx is AdvanceLeadStatus inside the caller's transaction.
func advanceLeadStatusTx(ctx context.Context, tx pgx.Tx, leadID ids.LeadID, target LeadStatus, at time.Time) (bool, error) {
	if err := auth.Require(ctx, "lead", principal.ActionUpdate); err != nil {
		return false, err
	}
	// A lead outside the caller's row scope reads as absent, and an absent
	// lead owes no step. The caller is told nothing of a row it cannot see.
	if err := auth.EnsureWritable(ctx, tx, "lead", leadID.UUID); errors.Is(err, apperrors.ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	lock, err := storekit.LockRow(ctx, tx, "lead", leadID.UUID, storekit.LiveOnly)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false, nil // archived or gone: a terminal lead owes no step
	}
	if err != nil {
		return false, err
	}
	var current string
	var setBy *string
	if err := tx.QueryRow(ctx, `SELECT status, status_set_by FROM lead WHERE id = $1`, leadID).Scan(&current, &setBy); err != nil {
		return false, err
	}
	if !LeadStatus(current).Advances(target) {
		return false, nil
	}
	p := storekit.NewPatch()
	p.Set(leadStatusColumn, current, string(target))
	p.Set(leadStatusSetByColumn, setBy, string(commonapi.LeadStatusSetByLeadStatusSetBySystem))
	if err := p.ApplyLocked(ctx, tx, lock); err != nil {
		return false, err
	}
	auditID, err := storekit.Audit(ctx, tx, "update", "lead", leadID.UUID, p.Before(), p.After())
	if err != nil {
		return false, err
	}
	return true, storekit.EmitEvent(ctx, tx, auditID, leadID.UUID, eventsapi.PublicEventLeadUpdated{
		ChangedFields: map[string]any{eventKeyDelta: map[string]any{leadStatusColumn: string(target), "at": at}},
	})
}
