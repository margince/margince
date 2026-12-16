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
	if seat == ids.Nil {
		seat = actor.UserID
	}
	var outcome ThreadAudienceOutcome
	var anchor ids.UUID
	err = withRetryingWorkspaceTx(ctx, s.pool, func(tx pgx.Tx) error {
		outcome = ThreadAudienceOutcome{}

		current, messages, every, err := ownedDecisionThread(ctx, tx, threadKey, seat, &anchor)
		if err != nil {
			return err
		}
		threadKey = current
		if err := s.threads.DecideForSeat(ctx, tx, threadKey, share, seat); err != nil {
			return err
		}
		if share {
			if err := liftHoldsOnShareTx(ctx, tx, threadKey, seat, every); err != nil {
				return err
			}
		}
		if err := activities.RecomputeAudiencesTx(ctx, tx, asActivityIDs(every)); err != nil {
			return err
		}
		outcome.Messages = len(messages)
		if seat != actor.UserID {
			if err := auditStandInDecision(ctx, tx, messages[0], seat, share); err != nil {
				return err
			}
		}
		// Import ownership does not grant access to every linked record.
		readable, err := readableActivityIDsTx(ctx, tx, messages)
		if err != nil {
			return err
		}
		outcome.ActivityIDs = readable
		held, err := othersHoldingTx(ctx, tx, messages, seat)
		if err != nil {
			return err
		}
		outcome.HeldByOthers = held
		outcome.Shared = share && held == 0
		return nil
	})
	if err != nil {
		return ThreadAudienceOutcome{}, err
	}
	if outcome.Shared {
		s.released.releaseThread(ctx, threadKey)
	}
	return outcome, nil
}

// authorizeThreadDecision answers who may decide a thread's audience, and
// returns the caller's own principal.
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

// othersHoldingTx counts the OTHER seats whose contribution still holds the
// caller's OWN messages.
//
// It is what makes a share honest: an owner who shares a thread a colleague is
// holding gets a 200 and a message that stayed private, and being told the
// count is the difference between "the product ignored me" and "somebody else
// has a say here too".
//
// Over the activity ids the caller imported, NEVER over the thread key. A
// thread key is the RFC822 References root taken verbatim from a sender's
// header, so it is both guessable and forgeable, and the workspace shares one
// namespace of them. Counting by thread key would walk messages the caller
// never received — and a capture_import row is itself an arm of the audience
// gate (platform/auth ActivityContentClause), so the count would read exactly
// the membership a held message hides. A seat could then map which colleagues
// are on which private conversations, one thread key at a time, without ever
// reading a word of them.
//
// It is also the honest number: the caller is owed how many colleagues co-hold
// THEIR messages, not how many hold a stranger's message that happens to carry
// the same header value.
//
// Whether one row holds is activities' question, answered by the same
// predicate the audience derivation runs (activities.ImportRowHolds). The
// count and the recompute read the same rows, so a second spelling here is a
// second answer, and the one time this had one they disagreed: the last owner
// to share a two-mailbox message was told a colleague still held it while the
// recompute opened it to the workspace.
func othersHoldingTx(ctx context.Context, tx pgx.Tx, messages []ids.UUID, user ids.UUID) (int, error) {
	if len(messages) == 0 {
		return 0, nil
	}
	// A shared mailbox holding the message is one holder too: its readers keep it closed.
	rows, err := tx.Query(ctx, `
		SELECT coalesce(i.user_id, i.connection_id), i.posture_at_import, i.verdict_status
		  FROM capture_import i
		 WHERE i.activity_id = ANY($1) AND (i.user_id IS NULL OR i.user_id <> $2)`,
		messages, user)
	if err != nil {
		return 0, fmt.Errorf("compose: counting the seats still holding a thread: %w", err)
	}
	defer rows.Close()
	holding := map[ids.UUID]struct{}{}
	for rows.Next() {
		var seat ids.UUID
		var posture, status *string
		if err := rows.Scan(&seat, &posture, &status); err != nil {
			return 0, fmt.Errorf("compose: counting the seats still holding a thread: %w", err)
		}
		if activities.ImportRowHolds(posture, status) {
			holding[seat] = struct{}{}
		}
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("compose: counting the seats still holding a thread: %w", err)
	}
	return len(holding), nil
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

// auditRoleKey names the evidence field that says in what capacity the caller acted.
const auditRoleKey = "role"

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
		map[string]any{"acting_for_user": member, auditRoleKey: "mail_stand_in"})
	return err
}
