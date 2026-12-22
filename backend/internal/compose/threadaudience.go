// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// An owner deciding, for themselves, whether a thread is the team's to read.
//
// The classifier answers first and is usually right; this is what happens when
// it is not. A founder whose customer thread was held as `legal` shares it; a
// rep whose ordinary-looking thread turned personal keeps it private. Either
// way the decision is the owner's OWN contribution to the message's audience —
// it never overrules a colleague, because a message reaching two mailboxes
// ends at the strictest of what the two of them ask for.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ThreadAudienceOutcome reports what an owner's decision did, and — when it did
// less than they asked — why.
type ThreadAudienceOutcome struct {
	// Messages is how many of the thread's messages this seat imported and the
	// decision therefore reached.
	Messages int `json:"messages"`
	// Shared reports whether the messages are now readable by the workspace.
	// False after a share means somebody else still holds them.
	Shared bool `json:"shared"`
	// HeldByOthers names how many OTHER seats still ask for the thread to be
	// held. Reported by count and never by name or reason: whose mail a contact
	// keeps private is itself private, and "your colleague is holding this"
	// already says more than a held message should.
	HeldByOthers int `json:"held_by_others"`
	// ActivityIDs names the caller's own messages the decision reached, so a
	// client can refresh exactly them.
	//
	// A thread decision changes several messages at once, and they are filed
	// against whatever records each one touches — a message on this deal, a
	// second on that contact. A caller refreshing only the record it happened
	// to be looking at leaves the others reading the audience they had before
	// the press, which is the shape of a control that appeared to do nothing.
	//
	// These are ids the caller imported, so naming them discloses nothing they
	// could not already read: the same capture_import row that put a message in
	// this list is an arm of the audience gate.
	ActivityIDs []ids.UUID `json:"activity_ids"`
}

// ThreadAudienceSetter applies an owner's decision to their own view of a
// thread.
type ThreadAudienceSetter struct {
	pool    *pgxpool.Pool
	threads *capture.ThreadVerdictStore
	// released ends the contact holds a shared thread no longer justifies.
	released *heldContactReleaser
}

// NewThreadAudienceSetter builds the setter over one database. Its releases
// queue no follow-up work.
func NewThreadAudienceSetter(pool *pgxpool.Pool) *ThreadAudienceSetter {
	return threadAudienceSetterWith(pool, nil)
}

func threadAudienceSetterWith(pool *pgxpool.Pool, queues *storeQueues) *ThreadAudienceSetter {
	return &ThreadAudienceSetter{
		pool:     pool,
		threads:  capture.NewThreadVerdictStore(InstallationDB(pool)),
		released: newHeldContactReleaser(pool, slog.Default(), queues),
	}
}

// Decide records what this owner concluded and re-derives every message of the
// thread they imported.
//
// One transaction, so a reader never falls between the ledger row and the
// audience of the messages it governs — a thread that said one thing and showed
// another for even a moment is a thread somebody screenshotted.
func (s *ThreadAudienceSetter) Decide(ctx context.Context, threadKey string, share bool) (ThreadAudienceOutcome, error) {
	return s.DecideFor(ctx, threadKey, share, ids.Nil)
}

// DecideFor is Decide for the seat given: the caller's own when it is ids.Nil,
// otherwise a deactivated member's the caller stands in for. A stand-in
// decision is recorded as made by the caller for the member, and it changes
// the member's hold alone.
func (s *ThreadAudienceSetter) DecideFor(ctx context.Context, threadKey string, share bool, seat ids.UUID) (ThreadAudienceOutcome, error) {
	actor, err := authorizeThreadDecision(ctx, threadKey)
	if err != nil {
		return ThreadAudienceOutcome{}, err
	}
	var outcome ThreadAudienceOutcome
	var anchor ids.UUID
	var current string
	err = withRetryingWorkspaceTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		outcome, current, err = s.decideTx(ctx, tx, actor, threadKey, share, seat, &anchor)
		return err
	})
	if err != nil {
		return ThreadAudienceOutcome{}, err
	}
	if outcome.Shared {
		s.released.releaseThread(ctx, current)
	}
	return outcome, nil
}

// ThreadDecisionTarget names one thread of a batch and the seat whose hold
// the decision changes: ids.Nil for the caller's own.
type ThreadDecisionTarget struct {
	ThreadKey string
	Seat      ids.UUID
}

// ThreadBatchOutcome is what a batch reached. Decided holds an outcome per key
// in request order; Skipped holds the keys the caller may not decide.
// Unfinished holds the keys a failure kept the batch from reaching.
type ThreadBatchOutcome struct {
	Decided    []DecidedThread
	Skipped    []string
	Unfinished []string
}

// DecidedThread pairs a key as the caller named it with what deciding it did.
type DecidedThread struct {
	ThreadKey string
	Outcome   ThreadAudienceOutcome
}

// MaxThreadBatch bounds one batch, so a request holds the API for seconds at most.
const MaxThreadBatch = 200

// DecideMany is DecideFor over each target in turn, one transaction each, so a
// thread that cannot be decided never undoes the others. A not-found thread is
// skipped where the single decision would refuse it. Any other error stops
// the batch and comes back with the outcome so far. The threads decided before
// it stay decided, and the rest are listed as unfinished.
func (s *ThreadAudienceSetter) DecideMany(ctx context.Context, targets []ThreadDecisionTarget, share bool) (ThreadBatchOutcome, error) {
	if len(targets) == 0 || len(targets) > MaxThreadBatch {
		return ThreadBatchOutcome{}, fmt.Errorf("name between 1 and %d threads: %w", MaxThreadBatch, apperrors.ErrInvalidArgument)
	}
	out := ThreadBatchOutcome{Decided: []DecidedThread{}, Skipped: []string{}, Unfinished: []string{}}
	seen := make(map[ThreadDecisionTarget]bool, len(targets))
	for i, target := range targets {
		if seen[target] {
			continue
		}
		seen[target] = true
		outcome, err := s.DecideFor(ctx, target.ThreadKey, share, target.Seat)
		switch {
		case errors.Is(err, apperrors.ErrNotFound):
			out.Skipped = append(out.Skipped, target.ThreadKey)
		case err != nil:
			out.Unfinished = unreachedKeys(targets[i:], seen, target)
			return out, err
		default:
			out.Decided = append(out.Decided, DecidedThread{ThreadKey: target.ThreadKey, Outcome: outcome})
		}
	}
	return out, nil
}

// unreachedKeys lists the failed target and every later one not already
// decided, each once, in request order.
func unreachedKeys(rest []ThreadDecisionTarget, seen map[ThreadDecisionTarget]bool, failed ThreadDecisionTarget) []string {
	keys := []string{failed.ThreadKey}
	for _, target := range rest[1:] {
		if seen[target] {
			continue
		}
		seen[target] = true
		keys = append(keys, target.ThreadKey)
	}
	return keys
}

// DecideForInTx is DecideFor inside the caller's transaction, so a decision
// commits or rolls back with the approval that asked for it. It answers the
// thread key as it stands now. The caller runs ReleaseThread after its commit.
func (s *ThreadAudienceSetter) DecideForInTx(ctx context.Context, tx pgx.Tx, threadKey string, share bool, seat ids.UUID) (ThreadAudienceOutcome, string, error) {
	actor, err := authorizeThreadDecision(ctx, threadKey)
	if err != nil {
		return ThreadAudienceOutcome{}, "", err
	}
	var anchor ids.UUID
	return s.decideTx(ctx, tx, actor, threadKey, share, seat, &anchor)
}

// ReleaseThread releases the contacts a shared thread was holding. It is the
// step DecideFor takes after its commit, for a caller that decided in its own.
func (s *ThreadAudienceSetter) ReleaseThread(ctx context.Context, threadKey string) {
	s.released.releaseThread(ctx, threadKey)
}

func authorizeThreadDecision(ctx context.Context, threadKey string) (principal.Principal, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.HumanOrItsAgent() || actor.UserID == ids.Nil {
		return principal.Principal{}, apperrors.ErrPermissionDenied
	}
	// A read seat is licensed to look, not to change what colleagues can read.
	// The same pair the purge takes, and for the same reason: being a contact is
	// not a grant, and RequireHuman inside the store reads none.
	if !actor.SeatType.CanMutate() {
		return principal.Principal{}, apperrors.ErrPermissionDenied
	}
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return principal.Principal{}, err
	}
	if threadKey == "" {
		return principal.Principal{}, apperrors.ErrNotFound
	}
	return actor, nil
}

// liftHoldsOnShareTx lifts classifier and members-only holds on a shared
// thread. Sender and counterparty holds remain independent of the owner's
// thread verdict.
func liftHoldsOnShareTx(ctx context.Context, tx pgx.Tx, threadKey string, seat ids.UUID, every []ids.UUID) error {
	activityIDs := asActivityIDs(every)
	if err := activities.ClearMembersOnlyHoldTx(ctx, tx, activityIDs); err != nil {
		return err
	}
	judged, err := capture.ThreadJudgedByClassifierTx(ctx, tx, threadKey, seat)
	if err != nil {
		return err
	}
	if judged {
		return activities.ClearConfidentialityVerdictHoldTx(ctx, tx, activityIDs)
	}
	return nil
}

func (s *ThreadAudienceSetter) decideTx(ctx context.Context, tx pgx.Tx, actor principal.Principal, threadKey string, share bool, seat ids.UUID, anchor *ids.UUID) (ThreadAudienceOutcome, string, error) {
	if seat == ids.Nil {
		seat = actor.UserID
	}
	var outcome ThreadAudienceOutcome
	current, messages, every, err := ownedDecisionThread(ctx, tx, threadKey, seat, anchor)
	if err != nil {
		return outcome, "", err
	}
	threadKey = current
	if err := s.threads.DecideForSeat(ctx, tx, threadKey, share, seat); err != nil {
		return outcome, "", err
	}
	if share {
		if err := liftHoldsOnShareTx(ctx, tx, threadKey, seat, every); err != nil {
			return outcome, "", err
		}
	}
	if err := activities.RecomputeAudiencesTx(ctx, tx, asActivityIDs(every)); err != nil {
		return outcome, "", err
	}
	outcome.Messages = len(messages)
	if seat != actor.UserID {
		if err := auditStandInDecision(ctx, tx, messages[0], seat, share); err != nil {
			return outcome, "", err
		}
	} else if err := activities.CompleteHolderReviewsTx(ctx, tx, *anchor, seat, nil); err != nil {
		return outcome, "", err
	}
	// Import ownership does not grant access to every linked record.
	readable, err := readableActivityIDsTx(ctx, tx, messages)
	if err != nil {
		return outcome, "", err
	}
	outcome.ActivityIDs = readable
	held, err := othersHoldingTx(ctx, tx, messages, seat)
	if err != nil {
		return outcome, "", err
	}
	outcome.HeldByOthers = held
	outcome.Shared = share && held == 0
	return outcome, threadKey, nil
}

// readableActivityIDsTx keeps only the ids the caller may actually read.
//
// ActivityDiscoverClause is the weaker of the two activity gates and the one
// that answers the question at issue here: may this caller learn the row
// EXISTS. The audience arm is already satisfied for every id in this list by
// the import row that put it there, so discoverability is the whole of what
// is left to ask.
func readableActivityIDsTx(ctx context.Context, tx pgx.Tx, ids0 []ids.UUID) ([]ids.UUID, error) {
	if len(ids0) == 0 {
		return nil, nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	idsPos := arg(ids0)
	scope, err := auth.ActivityDiscoverClause(ctx, "a", arg)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(
		`SELECT a.id FROM activity a WHERE a.id = ANY($%d) AND (%s) ORDER BY a.id`,
		idsPos, scope), args...)
	if err != nil {
		return nil, fmt.Errorf("compose: narrowing a thread decision to what the caller reads: %w", err)
	}
	defer rows.Close()
	out := []ids.UUID{}
	for rows.Next() {
		var id ids.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("compose: narrowing a thread decision to what the caller reads: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// othersHoldingTx counts the other seats whose contribution still holds the
// caller's own messages.
//
// It counts over the activity ids the caller imported, never the thread key.
// A key comes from a sender's header, so a count by it would read a membership
// a held message hides.
//
// Who holds is activities.HoldersTx, the answer the audience recompute uses.
// Two spellings once disagreed, and a share was reported as held after it opened.
func othersHoldingTx(ctx context.Context, tx pgx.Tx, messages []ids.UUID, user ids.UUID) (int, error) {
	holders, err := activities.HoldersTx(ctx, tx, messages)
	if err != nil {
		return 0, fmt.Errorf("compose: counting the seats still holding a thread: %w", err)
	}
	// A shared mailbox holding the message is one holder too: its readers keep it closed.
	others := 0
	for _, held := range holders {
		if held.Seat == nil || *held.Seat != user {
			others++
		}
	}
	return others, nil
}

// ownedDecisionThread locks the thread of anchor. It answers the current key,
// the messages of seat the caller may decide about, and every message of seat.
// The lists differ only for a stand-in, who decides by what they may open.
// The decision still changes the member's hold on the whole thread.
func ownedDecisionThread(ctx context.Context, tx pgx.Tx, key string, seat ids.UUID, anchor *ids.UUID) (current string, decided, all []ids.UUID, err error) {
	if *anchor == ids.Nil {
		decided, err = capture.DecisionThreadMessagesTx(ctx, tx, key, seat)
		if err != nil {
			return "", nil, nil, err
		}
		if len(decided) == 0 {
			return "", nil, nil, apperrors.ErrNotFound
		}
		*anchor = decided[0]
	}
	current, err = storekit.LockActivityThreadTx(ctx, tx, *anchor)
	if err != nil {
		return "", nil, nil, err
	}
	if decided, err = capture.DecisionThreadMessagesTx(ctx, tx, current, seat); err != nil {
		return "", nil, nil, err
	}
	if !slices.Contains(decided, *anchor) {
		return "", nil, nil, apperrors.ErrNotFound
	}
	if all, err = capture.ThreadActivityIDsTx(ctx, tx, current, seat); err != nil {
		return "", nil, nil, err
	}
	return current, decided, all, nil
}

// auditStandInDecision records a decision a stand-in made for a departed member.
// The audit row names the member the caller acted for, on the first message the
// decision reached. The import rows and the verdict stay the
// member's.
func auditStandInDecision(ctx context.Context, tx pgx.Tx, first ids.UUID, member ids.UUID, share bool) error {
	decision := "kept"
	if share {
		decision = "shared"
	}
	_, err := storekit.AuditEventWithEvidence(ctx, tx, "update", "activity", first,
		map[string]any{"thread_decision": decision},
		map[string]any{"acting_for_user": member, "role": "mail_stand_in"}) //nolint:goconst // an evidence key, not a shared name
	return err
}
