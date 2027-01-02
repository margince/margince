// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/assurance"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// closeFacts is what a close reads besides the input check's evidence.
type closeFacts struct {
	// undoneAt is when the owner last undid a close of this deal.
	undoneAt *time.Time
	// workedAt is the newest note, call or meeting a colleague logged after it.
	workedAt *time.Time
	// anyProgressAt and refusalAt count every customer message, those only
	// their participants may read included. Only the dates are read: a private
	// reply keeps a deal open without its content reaching any report.
	anyProgressAt *time.Time
	// sharedProgressAt is anyProgressAt over what every member may read.
	sharedProgressAt *time.Time
	// anyProgressDateOnly says anyProgressAt names only a date.
	anyProgressDateOnly bool
	refusalAt           *time.Time
	// refusal is the newest message judged a refusal; zero when none was.
	refusal ids.UUID
	// replyOwed is a current customer request on the deal that nobody has
	// settled, whether or not we replied on its thread.
	replyOwed bool
	// unanswered is a request past the waiting horizon that nobody answered,
	// with no later word from the customer.
	unanswered bool
	// requestPrivate says the request behind either is one not every member may
	// read, so nothing may say that it exists.
	requestPrivate bool
	// waitUntil is the instant the wait ends (deals.PauseEndsSQL); meetingAhead
	// is a meeting still to come that a customer guest accepted. meeting and
	// meetingAt name the soonest one.
	waitUntil    *time.Time
	meetingAhead bool
	meeting      ids.UUID
	meetingAt    *time.Time
	legalHold    bool
	// ownerGone is an owner who left; noLostStage a pipeline that cannot close.
	ownerGone   bool
	noLostStage bool
	// switchedOn is the owner's close switch. mailRead says every mailbox the
	// deal's mail came through was read on time.
	switchedOn bool
	mailRead   bool
	// mailboxes are the mail connections that delivered the deal's mail, of
	// every audience, hidden mail included (closeMailboxesSQL).
	mailboxes []string
}

// keptOpenAt is when a colleague last said the deal is alive, after an Undo. Nil
// when nobody undid a close, or nobody logged anything since.
func (f closeFacts) keptOpenAt() *time.Time {
	if f.undoneAt == nil {
		return nil
	}
	return f.workedAt
}

// closeFactsSQL reads closeFacts for the deals in $1, keyed by deal id.
var closeFactsSQL = `
	SELECT d.id::text, u.undone_at,
	       (SELECT max(a.created_at) FROM activity a JOIN activity_link al ON al.activity_id = a.id
	         WHERE al.deal_id = d.id AND a.archived_at IS NULL AND a.kind IN ('note', 'call', 'meeting')
	           AND a.origin = $4 AND starts_with(a.captured_by, $5) AND a.created_at > u.undone_at),
	       progress.at, progress.shared_at, progress.precision,
	       refusal.id, refusal.occurred_at,
	       ` + deals.PauseEndsSQL("d") + `,
	       meeting.id, meeting.occurred_at, d.legal_hold, %[6]s,
	       NOT EXISTS (SELECT 1 FROM stage st WHERE st.pipeline_id = d.pipeline_id
	                    AND st.semantic = $6 AND st.archived_at IS NULL),
	       %[4]s
	  FROM deal d
	  LEFT JOIN LATERAL (SELECT max(c.reversed_at) AS undone_at FROM deal_correction c
	                      WHERE c.deal_id = d.id AND c.correction = $3) u ON true
	  LEFT JOIN LATERAL (SELECT a.id, a.occurred_at FROM activity a JOIN activity_link al ON al.activity_id = a.id
	                      WHERE al.deal_id = d.id AND a.archived_at IS NULL AND %[2]s
	                      ORDER BY a.occurred_at DESC, a.id DESC LIMIT 1) refusal ON true
	  LEFT JOIN LATERAL (SELECT a.id, a.occurred_at FROM activity a JOIN activity_link al ON al.activity_id = a.id
	                      WHERE al.deal_id = d.id AND a.archived_at IS NULL AND a.kind = 'meeting' AND %[3]s
	                        AND EXISTS (SELECT 1 FROM activity_participant p
	                                     WHERE p.activity_id = a.id AND p.contact_id IS NOT NULL
	                                       AND p.response = 'accepted')
	                      ORDER BY a.occurred_at, a.id LIMIT 1) meeting ON true
	  CROSS JOIN LATERAL (SELECT max(a.occurred_at) AS at, max(a.occurred_at) FILTER (WHERE %[5]s) AS shared_at,
	                             ` + occurredday.LatestPrecisionSQL("a", "") + ` AS precision
	                        FROM activity a JOIN activity_link al ON al.activity_id = a.id
	                       WHERE al.deal_id = d.id AND a.archived_at IS NULL AND %[1]s) progress
	 WHERE d.id::text = ANY($1)`

func closeFactsFor(
	ctx context.Context, tx pgx.Tx, now time.Time, subjects []assurance.Subject,
) (map[string]closeFacts, error) {
	dealIDs := make([]string, 0, len(subjects))
	for _, subject := range subjects {
		dealIDs = append(dealIDs, subject.DealID)
	}
	out, err := closeFactsRead(ctx, tx, now, dealIDs)
	if err != nil {
		return nil, err
	}
	owed, err := repliesOwed(ctx, tx, now, dealIDs)
	if err != nil {
		return nil, err
	}
	asked, err := requestsNeverAnswered(ctx, tx, now, dealIDs)
	if err != nil {
		return nil, err
	}
	for deal, f := range out {
		out[deal] = f.withRequests(owed[deal], asked[deal])
	}
	return out, nil
}

// withRequests sets what the customer still awaits. An unanswered request holds
// only while the customer said nothing later.
func (f closeFacts) withRequests(current, unanswered buyerRequests) closeFacts {
	f.replyOwed = !current.newest.IsZero()
	f.unanswered = !f.replyOwed && f.stillLatest(unanswered.newest)
	f.requestPrivate = f.replyOwed && current.shared.IsZero() || f.unanswered && !f.stillLatest(unanswered.shared)
	return f
}

// stillLatest reports a request the customer said nothing after.
func (f closeFacts) stillLatest(asked time.Time) bool {
	return !asked.IsZero() && !after(f.anyProgressAt, &asked)
}

func closeFactsRead(ctx context.Context, tx pgx.Tx, now time.Time, dealIDs []string) (map[string]closeFacts, error) {
	keptOpen := relstrength.DealKeptOpenSQL("a", "al.deal_id")
	query := fmt.Sprintf(closeFactsSQL, customerProgressAnyAudienceSQL("a", keptOpen, "$2"), customerRefusalAnyAudienceSQL("a", "al.deal_id", "$2"),
		dealMeetingAheadSQL("a", keptOpen, "$2"), closeMailboxesSQL("d"), visibleToAllSQL("a"),
		deals.NoLiveOwnerSQL("d"))
	rows, err := tx.Query(ctx, query, dealIDs, now, deals.CloseLostCorrection,
		activities.OriginHuman, principal.HumanIDPrefix, string(deals.SemanticLost))
	if err != nil {
		return nil, fmt.Errorf("compose: reading what keeps a deal open: %w", err)
	}
	defer rows.Close()
	out := make(map[string]closeFacts, len(dealIDs))
	for rows.Next() {
		var deal string
		var f closeFacts
		var refusal, meeting *ids.UUID
		var progressPrecision *string
		if err := rows.Scan(&deal, &f.undoneAt, &f.workedAt, &f.anyProgressAt, &f.sharedProgressAt, &progressPrecision, &refusal, &f.refusalAt,
			&f.waitUntil, &meeting, &f.meetingAt, &f.legalHold, &f.ownerGone, &f.noLostStage, &f.mailboxes); err != nil {
			return nil, fmt.Errorf("compose: reading what keeps a deal open: %w", err)
		}
		if refusal != nil {
			f.refusal = *refusal
		}
		if meeting != nil {
			f.meeting, f.meetingAhead = *meeting, true
		}
		f.anyProgressDateOnly = occurredday.IsStatedDay(progressPrecision)
		out[deal] = f
	}
	return out, rows.Err()
}

// buyerRequests is when a deal's newest awaited request arrived: of every
// audience, and of those every member may read.
type buyerRequests struct{ newest, shared time.Time }

// repliesOwed is, per deal, the customer requests that are still current.
func repliesOwed(ctx context.Context, tx pgx.Tx, now time.Time, dealIDs []string) (map[string]buyerRequests, error) {
	mail := string(commonapi.ActivityKindEmail)
	return requestsAwaited(ctx, tx, dealIDs, activities.ListActivitiesInput{Kind: &mail, RequestCurrentAsOf: &now})
}

// requestsNeverAnswered is, per deal, the requests of any age and channel that
// nobody replied to.
func requestsNeverAnswered(ctx context.Context, tx pgx.Tx, now time.Time, dealIDs []string) (map[string]buyerRequests, error) {
	return requestsAwaited(ctx, tx, dealIDs, activities.ListActivitiesInput{RequestCurrentAsOf: &now, RequestUnansweredAnyAge: true})
}

// requestsAwaited reads as the sweep, not as the caller. The re-check under the
// row lock runs as the owner's agent, which cannot list a colleague's private
// thread.
func requestsAwaited(
	ctx context.Context, tx pgx.Tx, dealIDs []string, in activities.ListActivitiesInput,
) (map[string]buyerRequests, error) {
	parsed := make([]ids.UUID, 0, len(dealIDs))
	for _, raw := range dealIDs {
		if id, err := ids.Parse(raw); err == nil {
			parsed = append(parsed, id)
		}
	}
	if len(parsed) == 0 {
		return map[string]buyerRequests{}, nil
	}
	most := 200
	in.Limit, in.RequestOwedToBuyer = &most, true
	found, err := activities.ListActivitiesByDealTx(principal.SystemActing(ctx, closeDateSweepActor), tx, parsed, in)
	if err != nil {
		return nil, fmt.Errorf("compose: reading whether a deal is owed a reply: %w", err)
	}
	shared, err := readByEveryMember(ctx, tx, found)
	if err != nil {
		return nil, err
	}
	out := make(map[string]buyerRequests, len(found))
	for deal, list := range found {
		var asked buyerRequests
		for _, request := range list.Activities {
			if request.OccurredAt.After(asked.newest) {
				asked.newest = request.OccurredAt
			}
			if shared[ids.UUID(request.Id)] && request.OccurredAt.After(asked.shared) {
				asked.shared = request.OccurredAt
			}
		}
		out[deal.String()] = asked
	}
	return out, nil
}

// readByEveryMember picks the listed activities every member may read.
func readByEveryMember(ctx context.Context, tx pgx.Tx, found map[ids.UUID]activities.DealActivityList) (map[ids.UUID]bool, error) {
	var listed []ids.UUID
	for _, list := range found {
		for _, a := range list.Activities {
			listed = append(listed, ids.UUID(a.Id))
		}
	}
	rows, err := tx.Query(ctx, `SELECT a.id FROM activity a WHERE a.id = ANY($1) AND a.restricted_at IS NULL AND `+visibleToAllSQL("a"), listed)
	if err != nil {
		return nil, fmt.Errorf("compose: reading who may read a request: %w", err)
	}
	readable, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("compose: reading who may read a request: %w", err)
	}
	out := make(map[ids.UUID]bool, len(readable))
	for _, id := range readable {
		out[id] = true
	}
	return out, nil
}
