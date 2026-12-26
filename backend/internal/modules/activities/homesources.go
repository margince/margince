// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// What a Home row says about the passage it rests on, and about a passage the
// reader may not open.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/mailquote"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// HomeSource is the outline of one activity a Home row cites: what kind it is,
// when it happened and who it concerns. Only an open task carries its title and assignee.
type HomeSource struct {
	FollowUpMove        *commonapi.WorklistMove
	taskSource, taskKey string
	version             int64
	EmailExcerpt        *string
	DeliveryIssue       *commonapi.HomeDealSourceDeliveryIssue
	TaskDone            bool
	PastDealSuggestion  bool
	ReplySettled        bool
	TaskTitle           *string
	TaskAssignee        *ids.UUID
	ID                  ids.UUID
	Kind                string
	OccurredAt          time.Time
	// Inbound is true when the exchange came from the other side.
	Inbound bool
	// AuthorID is the colleague who wrote it, when a colleague did.
	AuthorID *ids.UUID
	// ContactID is the first contact the activity is filed under.
	ContactID *ids.UUID
	// BookedByBuyer is true for a meeting the buyer booked through the public
	// booking page, and CreatedAt is when the booking was made.
	BookedByBuyer bool
	CreatedAt     time.Time
	// IsReply is true for a buyer mail that answers mail we sent. It shares the
	// thread of that mail and comes from the address it went to.
	IsReply bool
}

// HomeSourcesTx reads the outline of each activity the reader may open.
// One that the reader may not open, or that is archived, is absent.
func HomeSourcesTx(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID) (map[ids.UUID]HomeSource, error) {
	out := map[ids.UUID]HomeSource{}
	if len(activityIDs) == 0 {
		return out, nil
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT a.id, a.kind, a.version, coalesce(a.source_system,''), coalesce(a.source_id,''), a.occurred_at, COALESCE(a.direction = 'inbound', false), a.source_author_id,
            CASE WHEN a.kind = 'email' AND a.direction = 'outbound' THEN (`+deliveryIssueSQL("a", confirmedPark)+`) END,
            CASE WHEN a.kind = 'email' AND a.direction = 'inbound' THEN left(a.body, 2048) END,
            CASE WHEN a.kind = 'email' AND a.direction = 'inbound' THEN a.subject END, a.body_completeness,
            a.kind = 'task' AND a.is_done IS TRUE, `+pastDealSuggestionSQL+`,
            CASE WHEN a.kind = 'task' AND a.is_done IS NOT TRUE THEN a.subject END,
            CASE WHEN a.kind = 'task' AND a.is_done IS NOT TRUE THEN a.assignee_id END,
			(SELECT l.contact_id FROM activity_link l WHERE l.activity_id = a.id AND l.contact_id IS NOT NULL
			  ORDER BY l.created_at, l.id LIMIT 1),
			(a.kind = 'meeting' AND a.captured_by = '`+publicBookingActor+`'), a.created_at,
			(a.kind IN ('email', 'message') AND COALESCE(a.direction, '') = 'inbound'
			  AND EXISTS (SELECT 1 FROM activity o WHERE `+answersOurMailSQL("a", "o")+`))
		FROM activity a WHERE a.id = ANY($1) AND `+activityLive+` AND `+auth.ActivityReadableClause("a"), activityIDs)
	if err != nil {
		return nil, fmt.Errorf("read the outline of the activities a row cites: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var s HomeSource
		var body, subject *string
		var completeness string
		if err := rows.Scan(&s.ID, &s.Kind, &s.version, &s.taskSource, &s.taskKey, &s.OccurredAt, &s.Inbound, &s.AuthorID, &s.DeliveryIssue, &body, &subject, &completeness, &s.TaskDone, &s.PastDealSuggestion, &s.TaskTitle, &s.TaskAssignee, &s.ContactID, &s.BookedByBuyer, &s.CreatedAt, &s.IsReply); err != nil {
			return nil, err
		}
		s.EmailExcerpt = homeEmailExcerpt(body, subject, completeness)
		out[s.ID] = s
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, keepReadable(ctx, tx, out)
}

// Keep the sender's own text. A forwarded message or quoted history alone
// cannot establish what the sender said about the next step.
func homeEmailExcerpt(body, subject *string, completeness string) *string {
	// Only a body read in full or in part is known to be the sender's. A forwarded,
	// unreadable or unchecked one may hold another author's words.
	if body == nil || completeness != "complete" && completeness != "partial" {
		return nil
	}
	title := ""
	if subject != nil {
		title = *subject
	}
	_, text := mailquote.Preamble(*body)
	lines := strings.Split(text, "\n")
	end := mailquote.OwnTextEnd(lines, title)
	if blocks := mailquote.ForwardedBlocks(lines, title); len(blocks) > 0 {
		end = min(end, blocks[0].Header)
	}
	for _, line := range lines[:end] {
		if strings.HasPrefix(strings.TrimSpace(line), ">") {
			return nil
		}
	}
	own := strings.TrimSpace(strings.Join(lines[:end], "\n"))
	if own == "" {
		return nil
	}
	excerpt := mailcopy.WordSnippet(EmailSummaryText(own, title), 180)
	if excerpt == "" {
		return nil
	}
	return &excerpt
}

// HomeHolder names who holds an activity and when it happened, and nothing of
// its content.
type HomeHolder struct {
	HolderID *ids.UUID
	At       time.Time
}

// HomeWithheldSourcesTx answers, for each deal, when the source its standing
// rests on happened. The reader may have no access to that source, so nothing
// else of it is read. A source that was archived, restricted or taken off the
// deal is absent, because no colleague holds it for this deal any more.
func HomeWithheldSourcesTx(ctx context.Context, tx pgx.Tx, sources map[ids.UUID]ids.UUID) (map[ids.UUID]time.Time, error) {
	out := map[ids.UUID]time.Time{}
	if len(sources) == 0 {
		return out, nil
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	dealIDs, activityIDs := make([]ids.UUID, 0, len(sources)), make([]ids.UUID, 0, len(sources))
	for deal, activity := range sources {
		dealIDs, activityIDs = append(dealIDs, deal), append(activityIDs, activity)
	}
	rows, err := tx.Query(ctx, `SELECT w.deal_id, a.occurred_at
		FROM unnest($1::uuid[], $2::uuid[]) AS w(deal_id, activity_id)
		JOIN activity a ON a.id = w.activity_id AND a.restricted_at IS NULL AND `+activityLive+`
		WHERE EXISTS (SELECT 1 FROM activity_link l WHERE l.activity_id = a.id AND l.deal_id = w.deal_id)`, dealIDs, activityIDs)
	if err != nil {
		return nil, fmt.Errorf("read when the exchanges a reader may not open happened: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var deal ids.UUID
		var at time.Time
		if err := rows.Scan(&deal, &at); err != nil {
			return nil, err
		}
		out[deal] = at
	}
	return out, rows.Err()
}

// HomeReviewHoldersTx names, for each deal, the colleague asked to share the
// newest mail the reader may not open, and when that mail arrived. The open
// review task decides who that is, so a Home row and the task never name two
// colleagues. A reader who holds the mail, or may open it, is told nothing.
func HomeReviewHoldersTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, reader ids.UUID) (map[ids.UUID]HomeHolder, error) {
	out := map[ids.UUID]HomeHolder{}
	if len(dealIDs) == 0 {
		return out, nil
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	asked, err := openHolderReviews(ctx, tx, dealIDs, reader)
	if err != nil {
		return nil, err
	}
	mails := make([]ids.UUID, len(asked))
	for i, review := range asked {
		mails[i] = review.mail
	}
	opens, err := auth.ActivityContentSubset(ctx, tx, mails, true)
	if err != nil {
		return nil, err
	}
	for _, review := range asked {
		if _, named := out[review.deal]; !named && !opens[review.mail] {
			out[review.deal] = review.holder
		}
	}
	return out, nil
}

// holderReview is one open request to a colleague to share a deal's mail.
type holderReview struct {
	deal, mail ids.UUID
	holder     HomeHolder
}

// openHolderReviews reads the requests colleagues of the reader hold on these
// deals, newest mail first. It does not say whether the reader may open one.
func openHolderReviews(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, reader ids.UUID) ([]holderReview, error) {
	rows, err := tx.Query(ctx, `SELECT l.deal_id, a.id, t.assignee_id, a.occurred_at
		  FROM activity t
		  JOIN activity a ON a.id = t.source_activity_id AND a.archived_at IS NULL AND a.restricted_at IS NULL
		  JOIN activity_link l ON l.activity_id = a.id AND l.deal_id = ANY($1)
		 WHERE t.source_system = $2 AND t.kind = 'task' AND NOT t.is_done AND t.archived_at IS NULL
		   AND t.assignee_id <> $3
		 ORDER BY l.deal_id, a.occurred_at DESC, a.id`, dealIDs, HolderReviewTaskSource, reader)
	if err != nil {
		return nil, fmt.Errorf("read who is asked to share a deal's mail: %w", err)
	}
	asked, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (r holderReview, err error) {
		return r, row.Scan(&r.deal, &r.mail, &r.holder.HolderID, &r.holder.At)
	})
	if err != nil {
		return nil, fmt.Errorf("read who is asked to share a deal's mail: %w", err)
	}
	return asked, nil
}

// HomeRepliesTx checks admitted citations, including replies filed outside the deal.
// A second inbound message alone never proves a reply. Confirmed requests keep their own lifecycle.
func HomeRepliesTx(ctx context.Context, tx pgx.Tx, incoming []ids.UUID, asOf time.Time) ([]ids.UUID, error) {
	if len(incoming) == 0 {
		return nil, nil
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	args := []any{incoming, asOf}
	scope, err := auth.ActivityContentClause(ctx, "a", func(v any) int { args = append(args, v); return len(args) })
	if err != nil {
		return nil, err
	}
	if scope != "" {
		scope = " AND " + scope
	}
	rows, err := tx.Query(ctx, `SELECT a.id FROM activity a
 WHERE a.id=ANY($1) AND a.direction='inbound' AND a.kind IN ('email','message')
 AND `+activityLive+scope+`
 AND NOT COALESCE((`+outstandingRequestSQL+`),false)
 AND EXISTS (`+storekit.ThreadNewestReplySQL("a", "$2")+`)`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}
