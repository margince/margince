// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/openfiling"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// DealOpenTasks keeps each deal's own truncation state.
type DealOpenTasks struct {
	Tasks     []OpenTask
	Truncated bool
}

// OpenTasksByDealTx reads the same current promises as ListOpenTasksTx, per deal.
func OpenTasksByDealTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, in ListOpenTasksInput) (map[ids.UUID]DealOpenTasks, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	identities, err := storekit.MailSeatIdentitiesSQL(ctx, tx, arg)
	if err != nil {
		return nil, err
	}
	if len(in.InactiveDealOwners) > 0 {
		owners, err := storekit.InactiveOwnerMailIdentities(ctx, tx, in.InactiveDealOwners)
		if err != nil {
			return nil, err
		}
		if len(owners) > 0 {
			identities = storekit.WithOwnerMailIdentitiesSQL(identities, fmt.Sprintf("$%d::jsonb", arg(owners)), batchDealOwnerSQL)
		}
	}
	where, err := openTasksFilter(ctx, in, identities, arg)
	if err != nil {
		return nil, err
	}
	deals, err := readableDealBatchSQL(ctx, dealIDs, arg)
	if err != nil {
		return nil, err
	}
	where = append(where, `EXISTS (SELECT 1 FROM activity_link on_deal
		WHERE on_deal.activity_id = a.id AND on_deal.deal_id = d.id)`)
	if in.AssignedToDealOwner {
		where = append(where, `(a.assignee_id IS NULL OR a.assignee_id = d.owner_id)`)
	}
	limit := openTasksLimit(in.Limit)
	zoneSQL := storekit.DayZoneSQL("", arg)
	columns := openTaskColumns(openTasksMoment(in, arg), zoneSQL)
	rows, err := tx.Query(ctx, `SELECT d.id, `+columns+`
		FROM deal d CROSS JOIN LATERAL (SELECT a.id FROM activity a
		WHERE `+joinAnd(where)+` ORDER BY `+openTasksOrder(in.MostRecentlySlippedFirst, zoneSQL)+
		fmt.Sprintf(" LIMIT %d", limit+1)+`) selected JOIN activity a ON a.id = selected.id LEFT JOIN app_user u ON u.id = a.assignee_id
		WHERE `+deals+` ORDER BY d.id, `+openTasksOrder(in.MostRecentlySlippedFirst, zoneSQL), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[ids.UUID]DealOpenTasks{}
	for rows.Next() {
		var dealID ids.UUID
		var task OpenTask
		if err := rows.Scan(&dealID, &task.ID, &task.Subject, &task.DueAt, &task.DueHasTime, &task.AssigneeID, &task.AssigneeName, &task.CreatedAt, &task.DueIntent, &task.Version, &task.Overdue, &task.SourceSystem, &task.sourceKey, &task.SourceActivityID, &task.systemText); err != nil {
			return nil, err
		}
		task.DueHasTime = task.DueHasTime && task.DueAt != nil
		page := out[dealID]
		if len(page.Tasks) < limit {
			page.Tasks = append(page.Tasks, task)
		} else {
			page.Truncated = true
		}
		out[dealID] = page
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	pages := make([][]OpenTask, 0, len(out))
	for _, page := range out {
		pages = append(pages, page.Tasks)
	}
	if err := attachOpenTaskEvidence(ctx, tx, in.AsOf, pages...); err != nil {
		return nil, err
	}
	return out, nil
}

// NextBookedMeetingsByDealTx checks each deal through the shared booked predicate.
func NextBookedMeetingsByDealTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, after time.Time) (map[ids.UUID]BookedMeeting, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	where, err := bookedMeetingWhere(ctx, after, arg)
	if err != nil {
		return nil, err
	}
	deals, err := readableDealBatchSQL(ctx, dealIDs, arg)
	if err != nil {
		return nil, err
	}
	where = append(where, `EXISTS (SELECT 1 FROM activity_link on_deal
		WHERE on_deal.activity_id = a.id AND on_deal.deal_id = d.id)`)
	rows, err := tx.Query(ctx, `SELECT d.id, a.id, coalesce(a.subject, ''), a.occurred_at, a.occurred_precision
		FROM deal d CROSS JOIN LATERAL (SELECT a.id FROM activity a
		WHERE `+joinAnd(where)+` ORDER BY `+occurredday.StartSQL("a")+`, a.id LIMIT 1) selected JOIN activity a ON a.id = selected.id
		WHERE `+deals, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[ids.UUID]BookedMeeting{}
	for rows.Next() {
		var dealID ids.UUID
		var meeting BookedMeeting
		if err := rows.Scan(&dealID, &meeting.ID, &meeting.Subject, &meeting.StartsAt, &meeting.Precision); err != nil {
			return nil, err
		}
		out[dealID] = meeting
	}
	return out, rows.Err()
}

// OpenDealsFiledOnTx lists the open deals a message is filed against.
func OpenDealsFiledOnTx(ctx context.Context, tx pgx.Tx, activity ids.UUID) ([]ids.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT id FROM (`+openfiling.DealsOfActivitySQL("$1")+`) filed ORDER BY id`, activity)
	if err != nil {
		return nil, fmt.Errorf("activities: reading the deals a message is filed on: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}

// onSeveralOpenDealsSQL is true when the activity is filed on more than one
// open deal. Its words cannot be tied to one deal, so no reader counts them.
// The count covers every open deal, also ones the reader cannot see: the words may be about those.
func onSeveralOpenDealsSQL(activity string) string {
	return `(SELECT count(*) FROM (` + openfiling.DealsOfActivitySQL(activity) + `) filed) > 1`
}

// BuyerCite is an activity a finding cites and the words it cites in it.
type BuyerCite struct {
	ActivityID ids.UUID
	Passage    string
}

// BuyerWordsOnDealsTx says which cited activities hold the buyer's own words
// and sit on each deal, with the time the buyer said them. Inbound email
// counts. A call or meeting transcript counts only when the cited passage is
// a line a buyer attendee spoke. A line of the seller shows nothing of the buyer.
// Neither does a line of a speaker who is no attendee. The seller's own notes and a
// deal-room download hold none. A message filed on several open deals counts for
// none of them, as the readiness writer refuses it too. A reader only gets
// activities and deals it may read.
func BuyerWordsOnDealsTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID, cites []BuyerCite) (map[ids.UUID]map[ids.UUID]time.Time, error) {
	out := map[ids.UUID]map[ids.UUID]time.Time{}
	if len(dealIDs) == 0 || len(cites) == 0 {
		return out, nil
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	passages := map[ids.UUID][]string{}
	var activityIDs []ids.UUID
	for _, cite := range cites {
		activityIDs = append(activityIDs, cite.ActivityID)
		passages[cite.ActivityID] = append(passages[cite.ActivityID], cite.Passage)
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	where := []string{
		fmt.Sprintf("a.id = ANY($%d)", arg(activityIDs)),
		fmt.Sprintf("l.deal_id = ANY($%d)", arg(dealIDs)),
		"((a.kind = 'email' AND a.direction = 'inbound') OR (a.kind IN ('call', 'meeting') AND a.source_system = '" + transcriptSourceSystem + "'))",
		activityLive,
		"NOT " + onSeveralOpenDealsSQL("a.id"),
	}
	scope, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return nil, err
	}
	if scope != "" {
		where = append(where, scope)
	}
	dealScope, err := auth.ScopeClauseFor(ctx, "deal", "d", arg)
	if err != nil {
		return nil, err
	}
	if dealScope != "" {
		where = append(where, "("+dealScope+")")
	}
	// A reader without the contact grant learns no attendee name, so no
	// transcript line can be shown to be the buyer's.
	attendeesWanted := fmt.Sprintf("$%d::boolean", arg(auth.ReadGranted(ctx, "contact")))
	rows, err := tx.Query(ctx, `SELECT l.deal_id, a.id, a.occurred_at, a.kind IN ('call', 'meeting'),
		coalesce(a.body, ''),
		ARRAY(SELECT c.full_name FROM activity_participant ap JOIN contact c ON c.id = ap.contact_id
		       WHERE `+attendeesWanted+` AND ap.activity_id = a.id AND ap.user_id IS NULL AND a.kind IN ('call', 'meeting')
		         AND `+auth.ParticipantStandsSQL("ap", "a")+`)
		FROM activity a JOIN activity_link l ON l.activity_id = a.id JOIN deal d ON d.id = l.deal_id WHERE `+joinAnd(where), args...)
	if err != nil {
		return nil, err
	}
	return buyerWordsFrom(rows, passages)
}

// buyerWordsFrom keeps each mail row, and each transcript row whose cited
// passage a buyer attendee spoke.
func buyerWordsFrom(rows pgx.Rows, passages map[ids.UUID][]string) (map[ids.UUID]map[ids.UUID]time.Time, error) {
	defer rows.Close()
	out := map[ids.UUID]map[ids.UUID]time.Time{}
	for rows.Next() {
		var deal, activity ids.UUID
		var at time.Time
		var spoken bool
		var body string
		var attendees []string
		if err := rows.Scan(&deal, &activity, &at, &spoken, &body, &attendees); err != nil {
			return nil, err
		}
		if spoken && !buyerSpoke(body, attendees, passages[activity]) {
			continue
		}
		if !spoken && !mailHolds(body, passages[activity]) {
			continue
		}
		if out[deal] == nil {
			out[deal] = map[ids.UUID]time.Time{}
		}
		out[deal][activity] = at
	}
	return out, rows.Err()
}

// mailHolds says the buyer's own text of a mail holds a cited passage. Quoted
// history and signatures do not count, as in the readiness writer's check.
func mailHolds(body string, passages []string) bool {
	text := foldWords(textlang.CurrentMessage(body))
	for _, passage := range passages {
		if p := foldWords(passage); p != "" && strings.Contains(text, p) {
			return true
		}
	}
	return false
}

// buyerSpoke says a buyer attendee said a cited passage: some line of the
// transcript is labelled with an attendee's name and holds the passage.
func buyerSpoke(body string, attendees, passages []string) bool {
	for _, line := range transcriptLines(body) {
		speaker, said, labeled := strings.Cut(line, ":")
		if !labeled {
			continue
		}
		for _, name := range attendees {
			if strings.TrimSpace(name) == "" || !strings.EqualFold(strings.TrimSpace(speaker), strings.TrimSpace(name)) {
				continue
			}
			for _, passage := range passages {
				if p := foldWords(passage); p != "" && strings.Contains(foldWords(said), p) {
					return true
				}
			}
		}
	}
	return false
}

func foldWords(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}
