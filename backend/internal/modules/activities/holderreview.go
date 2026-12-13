// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// A newer exchange on an open deal that the deal owner may not open has a
// holder, the colleague whose mailbox keeps it back. The holder gets one review
// task to share the mail or to say it is not about the deal. The task carries
// no word of the mail. Only the holder sees it, and its subject is a fixed
// sentence.
//
// This file reads what is hidden, picks the holder, and opens and closes the
// task. Which deals to look at, and as whose seat, is compose's call.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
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
// A mailbox of a seat holds the mail. When several seats imported it, the one
// whose import asks the most of the audience goes first, because only that
// seat can lift the hold. Among equals the one whose mailbox received it first
// goes first, and then the lower seat id. Mail that reached only shared
// mailboxes goes to the colleague storekit.SharedMailWorkOwnerSQL names, who
// already reads it. A seat that cannot open the mail is never chosen.
func ReviewHolderTx(ctx context.Context, tx pgx.Tx, message ids.UUID) (ids.UUID, bool, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return ids.Nil, false, err
	}
	contributions, err := importContributionsTx(ctx, tx, ids.From[ids.ActivityKind](message))
	if err != nil {
		return ids.Nil, false, err
	}
	seats, err := importOrderTx(ctx, tx, message)
	if err != nil {
		return ids.Nil, false, err
	}
	rank := map[ids.UUID]int{}
	for _, c := range contributions {
		if c.User != nil {
			rank[*c.User] = audienceRank[c.Audience]
		}
	}
	slices.SortStableFunc(seats, func(a, b ids.UUID) int { return rank[b] - rank[a] })
	for _, seat := range seats {
		may, err := seatMayHoldReviewTx(ctx, tx, message, seat)
		if err != nil || may {
			return seat, may, err
		}
	}
	var shared *ids.UUID
	if err := tx.QueryRow(ctx, `SELECT `+storekit.SharedMailWorkOwnerSQL("a")+` FROM activity a WHERE a.id = $1`, message).Scan(&shared); err != nil {
		return ids.Nil, false, fmt.Errorf("activities: reading who holds a shared mailbox's mail: %w", err)
	}
	if shared == nil {
		return ids.Nil, false, nil
	}
	may, err := seatMayHoldReviewTx(ctx, tx, message, *shared)
	return *shared, may, err
}

// importOrderTx lists the seats whose own mailbox imported the message, the
// earliest import first.
func importOrderTx(ctx context.Context, tx pgx.Tx, message ids.UUID) ([]ids.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT user_id FROM capture_import
		WHERE activity_id = $1 AND user_id IS NOT NULL ORDER BY imported_at, user_id`, message)
	if err != nil {
		return nil, fmt.Errorf("activities: reading the seats that imported a message: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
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

// HolderReview is one open review task.
type HolderReview struct {
	Task    ids.ActivityID
	Version int64
	Message ids.UUID
	Holder  ids.UUID
}

func holderReviewKey(message, holder ids.UUID) string {
	return message.String() + ":" + holder.String()
}

// OpenHolderReviewTx opens the review of message for holder, filed on deal. A
// pair that has a task already, open or settled, opens no second one. It says
// whether it opened one.
func (s *Store) OpenHolderReviewTx(ctx context.Context, tx pgx.Tx, deal, message, holder ids.UUID) (bool, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return false, err
	}
	_, created, err := s.LogActivityTx(ctx, tx, holderReviewTaskInput(deal, message, holder, s.now()))
	return created, err
}

// holderReviewTaskInput is the task as the holder alone reads it. Its subject
// is a fixed sentence, never the mail's subject or parties.
func holderReviewTaskInput(deal, message, holder ids.UUID, at time.Time) LogActivityInput {
	subject := systemtext.Literal("task.review_held_mail")
	source, key, assignee := HolderReviewTaskSource, holderReviewKey(message, holder), ids.From[ids.UserKind](holder)
	in := LogActivityInput{
		SystemText: &systemtext.Message{Subject: systemtext.Sentence("task.review_held_mail")},
		Kind:       string(crmcontracts.ActivityKindTask), Subject: &subject, OccurredAt: &at, AssigneeID: &assignee,
		TaskType:     new(crmcontracts.TaskTypeReview),
		SourceSystem: &source, SourceID: &key, SourceActivityID: &message,
		Links:  []ActivityLinkInput{{EntityType: linkEntityDeal, EntityID: deal}},
		Source: provenance.RecordSourceAutomation, Origin: OriginSystemRemediation,
	}
	in.VisibleOnlyTo(assignee.UUID)
	return in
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
		message, holder, found := strings.Cut(key, ":")
		var errMessage, errHolder error
		review.Message, errMessage = ids.Parse(message)
		review.Holder, errHolder = ids.Parse(holder)
		if !found || errors.Join(errMessage, errHolder) != nil {
			continue
		}
		out = append(out, review)
	}
	return out, rows.Err()
}

// SettleHolderReviewTx completes a review task, because the holder shared the
// mail, the mail left the deal, or the deal closed.
func (s *Store) SettleHolderReviewTx(ctx context.Context, tx pgx.Tx, review HolderReview) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	at := s.now()
	in := UpdateActivityInput{IfVersion: &review.Version, IsDone: new(true), recordedAt: &at, recordZone: s.recordZone}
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
