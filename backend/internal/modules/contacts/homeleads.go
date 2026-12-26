// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The open leads Home lists for one reader. They are the leads the reader owns
// and the unassigned leads whose first reply is overdue. New leads that a website
// form leaves to a team they are on come with them. One statement over the lead table, plus the
// one that snapshots the mail seats the open-task rule reads.

import (
	"cmp"
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// homeLeadRows bounds the unassigned arm, which is the only one that grows with
// the team and not with the reader. The owned arm is never cut.
const homeLeadRows = 500

// HomeLead is one open lead as Home draws it.
type HomeLead struct {
	ID                  ids.UUID
	Version             int64
	Name                string
	Company             *string
	Title               *string
	Status              string
	AssessmentStatus    string
	UpcomingMeeting     *ids.UUID
	LastActivityAt      *time.Time
	LastCaptureAt       *time.Time
	ActivityIDs         []ids.UUID
	Score               int
	ScoreReason         *string
	HasEngagement       bool
	ScoreHidden         *bool
	ScoreOverrideReason *string
	OwnerID             *ids.UUID
	// Source is the channel the lead arrived by, Origin the label of its origin.
	Source         string
	Origin         *string
	OriginLabelKey *string
	CreatedAt      time.Time
	HasEmail       bool
	HasPhone       bool
	// Phone is the lead's number as stored, for the row to show beside the call
	// control. A field mask on the number blanks it with HasPhone.
	Phone string
	// OwesReply says the lead wrote in and nobody has answered. Deadline and
	// SLAState are the reply clock, set only then.
	OwesReply bool
	Deadline  *time.Time
	SLAState  *commonapi.LeadSlaState
	// LastInboundAt and LastOutboundAt are the newest message each way.
	SharedEmailAt        *time.Time
	SharedEmailPrecision *commonapi.OccurredPrecision
	FirstResponseAt      *time.Time
	LastInboundAt        *time.Time
	LastInboundPrecision *commonapi.OccurredPrecision
	// InboundFrom is when their newest message can begin at the earliest, which
	// differs from LastInboundAt for one logged by date alone.
	InboundFrom    *time.Time
	InboundIDs     []ids.UUID
	LastOutboundAt *time.Time
	// OutboundOver is when our newest reply is over at the latest.
	OutboundOver *time.Time
	// LastMeetingAt is the newest meeting, held or booked, that proves engagement.
	LastMeetingAt *time.Time
	// BuyerConfirmed outlives a masked override reason, which blanks ScoreReason.
	BuyerConfirmed bool
	// NextTaskSubject and NextTaskDueAt describe the earliest open task.
	NextTaskID        *ids.UUID
	NextTaskSubject   *string
	NextTaskBySystem  bool
	NextTaskDueAt     *time.Time
	NextTaskDueIntent *commonapi.IntentTime
	NextTaskHasTime   bool
	// ContactIDs are the contacts that hold this lead's address.
	ContactIDs []ids.UUID
	// Masked names the fields the reader's role withholds, which are blank here.
	Masked []string
}

// Historical separates past context from a current promise or meeting.
func (l HomeLead) Historical(now time.Time) bool {
	return l.LastActivityAt != nil && l.LastActivityAt.Before(now.Add(-dormantAge)) && l.UpcomingMeeting == nil && l.NextTaskID == nil && !l.OwesReply
}

// RecentEnquiry uses the buyer's message date. Import time, copies and a
// seller's own mail say nothing about whether the buyer has been in touch.
func (l HomeLead) RecentEnquiry(now time.Time) bool {
	return withinDormantAge(l.LastInboundAt, now)
}

// WroteAgain reports whether the lead wrote after our newest reply, by mail or
// by a first response of another kind.
func (l HomeLead) WroteAgain() bool {
	return leadWroteSince(cmp.Or(l.InboundFrom, l.LastInboundAt), cmp.Or(l.OutboundOver, l.LastOutboundAt), l.FirstResponseAt, l.CreatedAt)
}

// CurrentEngagement limits how long a message or meeting can raise a quiet lead.
// A date the reader may not see raises nothing, so the order cannot reveal it.
// Buyer evidence a rep confirmed stands until the rep clears it.
func (l HomeLead) CurrentEngagement(now time.Time) bool {
	if !l.HasEngagement || l.Score <= 0 {
		return false
	}
	return l.BuyerConfirmed || l.RecentEnquiry(now) || withinDormantAge(l.LastMeetingAt, now)
}

func withinDormantAge(at *time.Time, now time.Time) bool {
	return at != nil && !at.Before(now.Add(-dormantAge))
}

// HomeLeadsTx lists the leads Home shows the reader, under the reader's own
// row scope and field masks. now is the instant the reply clock is judged at.
// onTeam is a SQL predicate on the reader, bound as $1, that holds for a seat on
// the SDR team. Only such a seat is offered the unassigned overdue leads.
func HomeLeadsTx(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time, onTeam string) ([]HomeLead, error) {
	return readHomeLeads(ctx, tx, reader, now, onTeam, true, nil)
}

// PersonalLeadsTx leaves dormant imports to the list's ordinary keyset.
func PersonalLeadsTx(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time) ([]HomeLead, error) {
	return readHomeLeads(ctx, tx, reader, now, "FALSE", false, nil)
}

// The projection bounds the columns that can change a lead card. The
// trigger comparison must cover both sides of this projection.
const homeLeadColumns = `id, full_name, company_name, title, email, phone, owner_id, status, score, score_override_reason, source, origin, created_at, routed_at, first_response_at, archived_at, merged_into_id, colleague_test_at, status_set_by, partner_company_id, from_contact_id, qualified_deal_id, source_system`

func readHomeLeads(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time, onTeam string, includeDormant bool, page *LeadCardWindow) ([]HomeLead, error) {
	if err := auth.Require(ctx, leadEntity, principal.ActionRead); err != nil {
		return nil, err
	}
	ctx = withPinnedSLANow(ctx, now)
	policy, err := loadLeadSLAPolicy(ctx, tx, config.Bound(ctx))
	if err != nil {
		return nil, err
	}
	ctx, err = withLeadTaskIdentities(ctx, tx)
	if err != nil {
		return nil, err
	}
	args := []any{reader}
	arg := func(v any) int { args = append(args, v); return len(args) }
	work, err := leadTaskWorkSQL(ctx, arg)
	if err != nil {
		return nil, err
	}
	scope, err := auth.ScopeClauseFor(ctx, leadEntity, "", arg)
	if err != nil {
		return nil, err
	}
	where := "TRUE"
	if scope != "" {
		where = "(" + scope + ")"
	}
	pool := homeLeadPool{policy: policy, isBackup: policy.backup == reader.String(), mayTake: auth.Allows(ctx, leadEntity, principal.ActionUpdate), readsPosts: auth.Allows(ctx, "activity", principal.ActionRead), onTeam: onTeam, scope: where}
	if !includeDormant {
		where += " AND NOT (" + dormantLeadSQL(ctx, arg) + ")"
	}
	const source = `(SELECT version, ` + homeLeadColumns + ` FROM lead) lead`
	const evidence = `
        CROSS JOIN LATERAL (
            SELECT ` + leadScoreReasonSQL + ` AS reason,
                COALESCE(bool_or((factor.value->>'factor' IN ('meeting_booked','meeting_held','reply','inbound_message')
                    OR starts_with(factor.value->>'factor','` + buyerFactorPrefix + `'))
                    AND (factor.value->>'points')::numeric >= 1), false) AS engaged
            ` + leadScoreFactorsSQL + `
        ) evidence`
	contactIDs := `ARRAY(SELECT ce.contact_id FROM contact_email ce WHERE ce.email = lead.email AND ce.archived_at IS NULL)`
	counts := "0, 0"
	prefix := ""
	from := source + evidence + " WHERE " + where + " AND " + pool.where(ctx, arg)
	if page != nil {
		// Only the full review needs every matching contact as evidence.
		contactIDs = "NULL::uuid[]"
		if len(page.ShownContacts) > 0 {
			from += storekit.SQLf(` AND NOT EXISTS (SELECT 1 FROM contact_email ce WHERE ce.contact_id = ANY($%d::uuid[]) AND ce.archived_at IS NULL AND ce.email = lead.email)`, arg(page.ShownContacts))
		}
		masked, err := auth.MasksAnyFieldOf(ctx, leadEntity, []string{maskScore, "score_reason", leadScoreOverrideReasonField})
		if err != nil {
			return nil, err
		}
		if !masked {
			prefix = page.rankedSQL(ctx, from, arg)
			from = source + " JOIN selected evidence USING (id)"
			counts = "evidence.folded, evidence.dormant"
		}
	}
	cards := `SELECT id, version,
			COALESCE(NULLIF(btrim(full_name), ''), NULLIF(company_name, ''), email, ''), NULLIF(company_name, ''),
			NULLIF(btrim(title), ''), status, score, evidence.reason, evidence.engaged, score_override_reason, owner_id, source, ` + leadOriginLabelSQL + `, (SELECT o.label_key FROM lead_origin o WHERE o.key = lead.origin), created_at,
			COALESCE(email, '') <> '', COALESCE(phone, '') <> '', COALESCE(phone, ''),
			` + leadOwesAReplySQL + `, ` + policy.clockSQL() + `, first_response_at,
			` + leadAssessmentSQL(ctx, true, arg) + `,
			` + leadTaskSummarySQL(work) + `,
			` + contactIDs + ", " + counts
	query := prefix + cards + " FROM " + from + " ORDER BY id"
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read the leads Home lists: %w", err)
	}
	defer rows.Close()
	return collectHomeLeads(ctx, tx, rows, policy, now, page)
}

func collectHomeLeads(ctx context.Context, tx pgx.Tx, rows pgx.Rows, policy leadSLAPolicy, now time.Time, page *LeadCardWindow) ([]HomeLead, error) {
	var out []HomeLead
	for rows.Next() {
		l, err := scanHomeLead(rows, policy, now, systemtext.Locale(ctx), page)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, withholdHomeLeadFields(ctx, tx, out)
}

// The lead fields a mask names, as the wire spells them.
const (
	maskFullName    = "full_name"
	maskCompany     = "company_name"
	maskScore       = "score"
	maskSource      = "source"
	maskEmail       = "email"
	maskPhone       = "phone"
	maskTaskSubject = "next_task_subject"
)

// homeLeadWithheld blanks what each maskable lead field shows on a Home row.
var homeLeadWithheld = map[string]func(*HomeLead){
	leadOriginField: func(l *HomeLead) { l.Origin, l.OriginLabelKey = nil, nil },
	maskFullName:    func(l *HomeLead) { l.Name = "" },
	fieldTitle:      func(l *HomeLead) { l.Title = nil },
	maskCompany:     func(l *HomeLead) { l.Company = nil },
	maskScore: func(l *HomeLead) {
		l.Score, l.ScoreReason, l.ScoreOverrideReason = 0, nil, nil
		l.ScoreHidden = new(true)
		l.HasEngagement, l.BuyerConfirmed = false, false
	},
	"score_reason": func(l *HomeLead) { l.ScoreReason = nil; l.HasEngagement, l.BuyerConfirmed = false, false },
	leadScoreOverrideReasonField: func(l *HomeLead) {
		if l.ScoreOverrideReason != nil {
			l.ScoreReason, l.ScoreOverrideReason = nil, nil
		}
	},
	maskSource:      func(l *HomeLead) { l.Source, l.Origin, l.OriginLabelKey = "", nil, nil },
	maskEmail:       func(l *HomeLead) { l.HasEmail = false },
	maskPhone:       func(l *HomeLead) { l.HasPhone, l.Phone = false, "" },
	maskTaskSubject: func(l *HomeLead) { l.NextTaskSubject = nil },
}

// withholdHomeLeadFields applies the reader's field masks to the rows, as the
// other record reads do, and names on each row what it withheld.
func withholdHomeLeadFields(ctx context.Context, tx pgx.Tx, leads []HomeLead) error {
	return auth.ApplyFieldMasks(ctx, tx, leadEntity, leads,
		func(l HomeLead) ids.UUID { return l.ID }, homeLeadWithheld,
		func(l *HomeLead, names []string) {
			l.Masked = names
			l.ScoreReason = visibleScoreReason(l.ScoreReason, names)
		}, nil, nil)
}

// homeLeadPool decides which open leads a reader is offered. $1 is the reader.
type homeLeadPool struct {
	policy leadSLAPolicy
	// isBackup holds for the colleague who also hears of leads nobody has.
	isBackup, mayTake, readsPosts bool
	// onTeam holds for a reader on the SDR team, scope is the reader's row scope.
	onTeam, scope string
}

// OpenHomeLeadSQL keeps the queue and dated priorities on the same set of live prospects.
const OpenHomeLeadSQL = `archived_at IS NULL AND merged_into_id IS NULL AND status IN ('new', 'contacted', 'engaged') AND colleague_test_at IS NULL`

// where is the open lead the reader owns. For a reader who may take one, it is
// also the unassigned lead that owes a reply. A member of a website form's team
// gets the ones it hands out, also when one we answered writes in again. The
// backup gets those left past their deadline, and a reader on the SDR team any
// overdue one. That arm keeps the oldest homeLeadRows among the leads the reader
// may see.
func (p homeLeadPool) where(ctx context.Context, arg func(any) int) string {
	const open = OpenHomeLeadSQL
	if !p.mayTake {
		return `(` + open + ` AND owner_id = $1)`
	}
	// A website lead is shared out among those who may read its post.
	offered := "FALSE"
	if p.readsPosts {
		offered = auth.OfferedWebsiteLeadSQL(leadEntity, "$1")
	}
	if p.isBackup {
		offered += " OR " + auth.WaitingForBackupSQL(leadEntity)
	}
	offered = `(` + leadOwesAReplySQL + ` OR ` + leadWroteAgainSQL(ctx, arg) + `) AND (` + offered + `)`
	if p.policy.enabled {
		offered += ` OR (` + leadOwesAReplySQL + ` AND ` + p.policy.waitedSQL(p.policy.target, p.policy.asOf, arg) + ` AND ` + p.onTeam + `)`
	}
	return `(` + open + ` AND (owner_id = $1 OR (owner_id IS NULL AND id IN (SELECT id FROM lead WHERE ` + open +
		` AND owner_id IS NULL AND ` + p.scope + ` AND (` + offered + `) ORDER BY ` + leadArrivedAtSQL +
		fmt.Sprintf(`, id LIMIT %d))))`, homeLeadRows)
}

func scanHomeLead(rows pgx.Rows, policy leadSLAPolicy, now time.Time, reader textlang.Lang, page *LeadCardWindow) (HomeLead, error) {
	var l HomeLead
	var assessment leadAssessment
	var clock leadClock
	var firstResponseAt *time.Time
	var openTasks, folded, dormant int
	var nextTask []byte
	var dueAt *time.Time
	if err := rows.Scan(&l.ID, &l.Version, &l.Name, &l.Company, &l.Title, &l.Status, &l.Score, &l.ScoreReason, &l.HasEngagement, &l.ScoreOverrideReason, &l.OwnerID, &l.Source, &l.Origin, &l.OriginLabelKey, &l.CreatedAt,
		&l.HasEmail, &l.HasPhone, &l.Phone, &l.OwesReply, &clock.arrived, &clock.handlers, &firstResponseAt, assessment.scan(),
		pgtype.CompositeFields{&openTasks, &nextTask, &dueAt}, &l.ContactIDs, &folded, &dormant); err != nil {
		return l, err
	}
	if page != nil {
		page.Folded += folded
		page.Dormant += dormant
	}
	l.BuyerConfirmed = l.ScoreReason != nil && isBuyerFactor(*l.ScoreReason)
	l.AssessmentStatus = string(assessment.status(l.CreatedAt, now))
	l.LastInboundAt, l.LastOutboundAt = assessment.inbound, assessment.outbound
	l.UpcomingMeeting, l.LastMeetingAt = assessment.upcoming, assessment.met
	l.LastActivityAt, l.ActivityIDs = assessment.last, assessment.activityIDs
	l.LastCaptureAt = assessment.capture
	if at := assessment.sharedEmail; at != nil && assessment.last != nil && !at.Before(now.Add(-dormantAge)) && at.Equal(*assessment.last) {
		l.SharedEmailAt, l.SharedEmailPrecision = at, assessment.sharedPrecision
	}
	l.InboundIDs = assessment.inboundIDs
	l.FirstResponseAt = firstResponseAt
	l.LastInboundPrecision = assessment.inboundPrecision
	l.InboundFrom, l.OutboundOver = assessment.inboundFrom, assessment.outboundOver
	if l.OwesReply {
		l.Deadline, l.SLAState = leadSLAFields(now, policy, clock, firstResponseAt, nil)
	}
	task, subject, err := decodeNextTask(nextTask, reader)
	if err != nil {
		return l, err
	}
	l.NextTaskSubject, l.NextTaskDueAt = subject, dueAt
	if task != nil {
		l.NextTaskID = task.ID
		l.NextTaskBySystem = task.subjectBySystem()
		l.NextTaskDueIntent = task.DueIntent
		l.NextTaskHasTime = task.DueHasTime && dueAt != nil
	}
	return l, nil
}

// LeadCardWindow keeps the counts of leads outside the visible cards.
// The personal list and the reviewer still need their complete input.
type LeadCardWindow struct {
	Reviewed        []string
	ShownContacts   []ids.UUID
	Folded, Dormant int
}

// QuietCardLimit bounds both the SQL ranking window and the final list.
const QuietCardLimit = 50

// ReadTx keeps actionable leads and counts quiet leads beyond the window.
func (page *LeadCardWindow) ReadTx(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time, onTeam string) ([]HomeLead, error) {
	page.Folded, page.Dormant = 0, 0
	return readHomeLeads(ctx, tx, reader, now, onTeam, true, page)
}

// Each unreviewed lead without links has no reply, task, meeting or last
// activity, so only confirmed buyer evidence can raise it. Within each
// quietPriority group only score, arrival and id break ties. Keep a full
// window per group so merging with richer leads stays exact.
func (page *LeadCardWindow) rankedSQL(ctx context.Context, from string, arg func(any) int) string {
	reviewed := fmt.Sprintf("$%d::text[]", arg(page.Reviewed))
	limit := fmt.Sprintf("$%d::int", arg(QuietCardLimit))
	return `WITH candidates AS MATERIALIZED (
 SELECT lead.id, score, created_at, evidence.reason, evidence.engaged,
 CASE WHEN lead.id::text = ANY(` + reviewed + `) OR EXISTS (SELECT 1 FROM activity_link touched WHERE touched.lead_id = lead.id)
      THEN 'all'
      WHEN ` + dormantLeadSQL(ctx, arg) + ` THEN 'dormant'
      WHEN evidence.engaged AND score>0 AND starts_with(evidence.reason,'` + buyerFactorPrefix + `')
      THEN CASE WHEN score_override_reason IS NULL THEN 'buyer' ELSE 'engaged' END
      ELSE 'quiet' END AS lane
 FROM ` + from + `
), ranked AS (
 SELECT id,reason,engaged,lane,
 row_number() OVER (PARTITION BY lane ORDER BY score DESC,created_at DESC,id) AS position,
 count(*) OVER (PARTITION BY lane) AS total
 FROM candidates
), selected AS MATERIALIZED (
 SELECT id,reason,engaged,
 CASE WHEN position=1 AND lane NOT IN ('all','dormant') THEN greatest(total-` + limit + `,0) ELSE 0 END AS folded,
 CASE WHEN position=1 AND lane='dormant' THEN total-1 ELSE 0 END AS dormant
 FROM ranked WHERE lane='all' OR position<=CASE WHEN lane='dormant' THEN 1 ELSE ` + limit + ` END
) `
}
