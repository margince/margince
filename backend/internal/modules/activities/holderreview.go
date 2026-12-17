// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// A newer exchange on an open deal that the deal owner may not open has a
// holder, the colleague whose mailbox keeps it back. The holder gets one review
// task for the whole conversation, to share it, keep it private or say it is
// not about the deal. The task carries no word of the mail. Only the holder
// sees it, and its subject is a fixed sentence.
//
// This file reads what is hidden, picks the holder, and opens and closes the
// task. Which deals to look at, and as whose seat, is compose's call.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
)

// HolderReviewTaskSource marks the review task of a held deal mail.
const HolderReviewTaskSource = provenance.HolderReviewTaskSource

// holderReviewHorizonDays bounds how old a mail may be and still open a review.
// A sweep of old deals must not ask a holder about last quarter's mail.
const holderReviewHorizonDays = 14

// HiddenDealMail is a mail on a deal that its owner may not open.
type HiddenDealMail struct {
	Message ids.UUID
	At      time.Time
}

// HiddenNewerMailTx lists the live mail on deal that the seat in owner may not
// open. It lists only mail newer than the newest mail the seat may open.
// A mail marked unrelated to the deal, or judged personal, is left out.
// Only the system reads it, because it names mail the seat cannot see.
func HiddenNewerMailTx(ctx context.Context, tx pgx.Tx, owner context.Context, deal ids.UUID, asOf time.Time) ([]HiddenDealMail, error) { //nolint:revive // owner is the seat whose reading is asked
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	dealSQL := fmt.Sprintf("$%d::uuid", arg(deal))
	opens, err := auth.ActivityContentClause(owner, "a", arg)
	if err != nil {
		return nil, err
	}
	since, until := arg(asOf.AddDate(0, 0, -holderReviewHorizonDays)), arg(asOf)
	// The content gate is rendered once, in the CTE. Both the newest mail the
	// owner opens and the mail it does not read that one column.
	rows, err := tx.Query(ctx, `
		WITH deal_mail AS (
		  SELECT a.id, a.occurred_at, (`+opens+`) AS owner_opens FROM activity a
		    JOIN activity_link l ON l.activity_id = a.id AND l.deal_id = `+dealSQL+`
		   WHERE a.kind = 'email' AND a.archived_at IS NULL AND a.restricted_at IS NULL
		     AND `+occurredday.FromSQL("a", fmt.Sprintf("$%d", since))+` AND `+occurredday.HappenedSQL("a", fmt.Sprintf("$%d", until))+`
		     AND `+relstrength.DealEvidenceSQL("a", dealSQL)+`)
		SELECT id, occurred_at FROM deal_mail
		 WHERE NOT owner_opens
		   AND occurred_at > coalesce((SELECT max(occurred_at) FROM deal_mail WHERE owner_opens), '-infinity'::timestamptz)
		 ORDER BY occurred_at DESC, id`, args...)
	if err != nil {
		return nil, fmt.Errorf("activities: reading the mail the deal owner may not open: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[HiddenDealMail])
}

// ReviewHolderTx names the one colleague asked about a hidden mail, or none.
// The holder may open the mail, is a live seat that may take work, and is not
// skipped below.
//
// HoldersTx orders the seats that hold it, and the strictest import goes first.
// Mail that reached only shared mailboxes goes to the colleague
// storekit.SharedMailWorkOwnerSQL names, who already reads it.
func ReviewHolderTx(ctx context.Context, tx pgx.Tx, message ids.UUID) (ids.UUID, bool, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return ids.Nil, false, err
	}
	holders, err := HoldersTx(ctx, tx, []ids.UUID{message})
	if err != nil {
		return ids.Nil, false, err
	}
	var seats []ids.UUID
	for _, held := range holders {
		if held.Seat != nil {
			seats = append(seats, *held.Seat)
		}
	}
	for _, seat := range seats {
		may, err := seatMayHoldReviewTx(ctx, tx, message, seat)
		if err != nil || may {
			return seat, may, err
		}
	}
	var shared *ids.UUID
	if err := tx.QueryRow(ctx, `SELECT `+storekit.SharedMailWorkOwnerSQL("a")+` FROM activity a WHERE a.id = $1 AND a.archived_at IS NULL`, message).Scan(&shared); err != nil {
		return ids.Nil, false, fmt.Errorf("activities: reading who holds a shared mailbox's mail: %w", err)
	}
	if shared == nil {
		return ids.Nil, false, nil
	}
	may, err := seatMayHoldReviewTx(ctx, tx, message, *shared)
	return *shared, may, err
}

// seatMayHoldReviewTx says the seat is a live member who may take work and
// may open the message.
func seatMayHoldReviewTx(ctx context.Context, tx pgx.Tx, message, seat ids.UUID) (bool, error) {
	var eligible bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM app_user u WHERE u.id = $1 AND `+auth.AssigneeEligibleSQL("u")+`)`, seat).Scan(&eligible); err != nil || !eligible {
		return false, err
	}
	nobody := ids.Nil
	return auth.SeatMayHoldPrivateWorkTx(ctx, tx, message, &nobody, seat)
}

// HeldConversation is a conversation the deal owner may not read, and the
// holder asked about it. The key holds Epoch, so a mail hidden after an answer asks again.
type HeldConversation struct {
	Deal, Conversation, Holder, Epoch, Newest ids.UUID
}

// SameQuestion says both name one deal, conversation and holder.
func (c HeldConversation) SameQuestion(other HeldConversation) bool {
	return c.Deal == other.Deal && c.Conversation == other.Conversation && c.Holder == other.Holder
}

func (c HeldConversation) questionKey() string {
	return strings.Join([]string{c.Deal.String(), c.Conversation.String(), c.Holder.String()}, ":") + ":"
}

func (c HeldConversation) key() string { return c.questionKey() + c.Epoch.String() }

// parseHolderReviewKey reads a key of the current shape. A key built from one
// mail and a holder is older, and reads as none.
func parseHolderReviewKey(key string) (HeldConversation, bool) {
	parts := strings.Split(key, ":")
	if len(parts) != 4 {
		return HeldConversation{}, false
	}
	var parsed [4]ids.UUID
	for i, part := range parts {
		id, err := ids.Parse(part)
		if err != nil {
			return HeldConversation{}, false
		}
		parsed[i] = id
	}
	return HeldConversation{Deal: parsed[0], Conversation: parsed[1], Holder: parsed[2], Epoch: parsed[3]}, true
}

// HolderReview is one open review task. Current is false for a task opened
// under the older key, one per mail, which the next pass settles.
type HolderReview struct {
	Task     ids.ActivityID
	Version  int64
	Question HeldConversation
	Current  bool
}

// OpenHolderReviewTx opens the question about a held conversation, and says
// whether it did. An open question about the same deal, conversation and holder takes new mail in.
func (s *Store) OpenHolderReviewTx(ctx context.Context, tx pgx.Tx, held HeldConversation) (bool, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return false, err
	}
	var asked bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM activity
		 WHERE source_system = $1 AND kind = 'task' AND NOT is_done AND archived_at IS NULL
		   AND starts_with(source_id, $2))`, HolderReviewTaskSource, held.questionKey()).Scan(&asked); err != nil {
		return false, fmt.Errorf("activities: reading whether the holder was asked: %w", err)
	}
	if asked {
		return false, nil
	}
	_, created, err := s.LogActivityTx(ctx, tx, holderReviewTaskInput(held, s.now()))
	return created, err
}

// holderReviewTaskInput is the task as the holder alone reads it. Its subject
// is a fixed sentence, never the mail's subject or parties.
func holderReviewTaskInput(held HeldConversation, at time.Time) LogActivityInput {
	subject := systemtext.Literal("task.review_held_mail")
	source, key, assignee := HolderReviewTaskSource, held.key(), ids.From[ids.UserKind](held.Holder)
	in := LogActivityInput{
		SystemText: &systemtext.Message{Subject: systemtext.Sentence("task.review_held_mail")},
		Kind:       string(crmcontracts.ActivityKindTask), Subject: &subject, OccurredAt: &at, AssigneeID: &assignee,
		TaskType:     new(crmcontracts.TaskTypeReview),
		SourceSystem: &source, SourceID: &key, SourceActivityID: &held.Newest,
		Links:  []ActivityLinkInput{{EntityType: linkEntityDeal, EntityID: held.Deal}},
		Source: provenance.RecordSourceAutomation, Origin: OriginSystemRemediation,
	}
	in.VisibleOnlyTo(assignee.UUID)
	return in
}

// ConversationKeptPrivateTx says holder decided to keep the conversation of
// message private. The question about it is then answered, and stays so.
func ConversationKeptPrivateTx(ctx context.Context, tx pgx.Tx, message, holder ids.UUID) (bool, error) {
	var kept bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM activity m
		  JOIN capture_thread_verdict v ON v.thread_key = m.thread_key AND v.user_id = $2
		 WHERE m.id = $1 AND m.restricted_at IS NULL AND m.thread_key <> '' AND v.status = $3)`,
		message, holder, threadverdict.HeldByOwner).Scan(&kept)
	if err != nil {
		return false, fmt.Errorf("activities: reading whether the holder kept a conversation private: %w", err)
	}
	return kept, nil
}

// OpenHolderReviewsOfDealsTx lists the open review tasks filed on any of the
// deals.
func OpenHolderReviewsOfDealsTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) ([]HolderReview, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT t.id, t.version, t.source_id FROM activity t
		  JOIN activity_link l ON l.activity_id = t.id AND l.deal_id = ANY($2)
		 WHERE t.source_system = $1 AND t.kind = 'task' AND NOT t.is_done AND t.archived_at IS NULL`,
		HolderReviewTaskSource, dealIDs)
	if err != nil {
		return nil, fmt.Errorf("activities: reading the open holder reviews: %w", err)
	}
	defer rows.Close()
	var out []HolderReview
	for rows.Next() {
		var review HolderReview
		var key string
		if err := rows.Scan(&review.Task, &review.Version, &key); err != nil {
			return nil, err
		}
		review.Question, review.Current = parseHolderReviewKey(key)
		out = append(out, review)
	}
	return out, rows.Err()
}

// CompleteHolderReviewsTx completes the holder's open questions about the
// conversation of message, because they answered it. A nil deal answers the
// questions of every deal the conversation is filed on.
func CompleteHolderReviewsTx(ctx context.Context, tx pgx.Tx, message, holder ids.UUID, deal *ids.UUID) error {
	anchor, _, err := HolderConversationTx(ctx, tx, message, holder)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT id, version FROM activity
		 WHERE source_system = $1 AND kind = 'task' AND NOT is_done AND archived_at IS NULL
		   AND assignee_id = $2 AND split_part(source_id, ':', 2) = $3
		   AND ($4::uuid IS NULL OR split_part(source_id, ':', 1) = $4::text)
		 ORDER BY id FOR UPDATE`, HolderReviewTaskSource, holder, anchor.String(), deal)
	if err != nil {
		return fmt.Errorf("activities: reading the holder's open questions: %w", err)
	}
	type answered struct {
		Task    ids.ActivityID
		Version int64
	}
	open, err := pgx.CollectRows(rows, pgx.RowToStructByPos[answered])
	if err != nil {
		return fmt.Errorf("activities: reading the holder's open questions: %w", err)
	}
	for _, question := range open {
		in := UpdateActivityInput{IfVersion: &question.Version, IsDone: new(true), answersHolderReview: true}
		if _, err := updateActivityInTx(ctx, tx, question.Task, in); err != nil {
			return err
		}
	}
	return nil
}

// HolderQuestionOpenTx says holder has an open question about deal and the
// conversation of message. It is who may answer for the conversation as a
// whole when the answer is not the thread's own audience.
func HolderQuestionOpenTx(ctx context.Context, tx pgx.Tx, message, holder, deal ids.UUID) (bool, error) {
	anchor, _, err := HolderConversationTx(ctx, tx, message, holder)
	if err != nil {
		return false, err
	}
	var open bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM activity
		 WHERE source_system = $1 AND kind = 'task' AND NOT is_done AND archived_at IS NULL
		   AND assignee_id = $2 AND starts_with(source_id, $3))`,
		HolderReviewTaskSource, holder, HeldConversation{Deal: deal, Conversation: anchor, Holder: holder}.questionKey()).Scan(&open)
	if err != nil {
		return false, fmt.Errorf("activities: reading whether the holder has an open question: %w", err)
	}
	return open, nil
}

// AnsweredThroughTx is when the newest mail stood that an earlier, answered
// question on the same deal, conversation and holder covered. Mail at or before
// it is not asked about again, however the hidden set changes.
func AnsweredThroughTx(ctx context.Context, tx pgx.Tx, held HeldConversation) (time.Time, bool, error) {
	var through *time.Time
	err := tx.QueryRow(ctx, `SELECT max(src.occurred_at) FROM activity t
		  JOIN activity src ON src.id = t.source_activity_id AND src.restricted_at IS NULL
		 WHERE t.source_system = $1 AND t.kind = 'task' AND t.is_done AND starts_with(t.source_id, $2)`,
		HolderReviewTaskSource, held.questionKey()).Scan(&through)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("activities: reading what an answered question covered: %w", err)
	}
	if through == nil {
		return time.Time{}, false, nil
	}
	return *through, true, nil
}

// refuseUnansweredHolderReview keeps a question about who may read a
// conversation from being marked done by anything but its answers.
func refuseUnansweredHolderReview(current crmcontracts.Activity, in UpdateActivityInput) error {
	if in.IsDone == nil || !*in.IsDone || in.answersHolderReview {
		return nil
	}
	if current.SourceSystem == nil || *current.SourceSystem != HolderReviewTaskSource {
		return nil
	}
	return httperr.Validation("is_done", "answer_required",
		"answer this question instead: share the conversation with the company, keep it private, or say it is not about this deal")
}

// SettleHolderReviewTx completes a review task that nothing calls for any
// more: the conversation was shared, left the deal, or the deal closed.
func (s *Store) SettleHolderReviewTx(ctx context.Context, tx pgx.Tx, review HolderReview) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	at := s.now()
	in := UpdateActivityInput{IfVersion: &review.Version, IsDone: new(true), recordedAt: &at, recordZone: s.recordZone, answersHolderReview: true}
	_, err := updateActivityInTx(ctx, tx, review.Task, in)
	return err
}

// HolderReviewCounts counts the review tasks the workspace has open and has
// settled. A task a user archived counts as settled.
func HolderReviewCounts(ctx context.Context, tx pgx.Tx) (open, settled int64, err error) {
	err = tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE NOT is_done AND archived_at IS NULL),
		count(*) FILTER (WHERE is_done OR archived_at IS NOT NULL)
		FROM activity WHERE source_system = $1 AND kind = 'task'`, HolderReviewTaskSource).Scan(&open, &settled)
	if err != nil {
		return 0, 0, fmt.Errorf("activities: counting the holder reviews: %w", err)
	}
	return open, settled, nil
}
