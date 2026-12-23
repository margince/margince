// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The open leads Home lists for one reader: the leads they own, and the
// unassigned leads whose first reply is overdue. Every seat that may
// take a lead sees those. One statement over the lead table, plus the one that
// snapshots the mail seats the open-task rule reads.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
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
	Source    string
	Origin    *string
	CreatedAt time.Time
	HasEmail  bool
	HasPhone  bool
	// Phone is the lead's number as stored, for the row to show beside the call
	// control. A field mask on the number blanks it with HasPhone.
	Phone string
	// OwesReply says the lead wrote in and nobody has answered. Deadline and
	// SLAState are the reply clock, set only then.
	OwesReply bool
	Deadline  *time.Time
	SLAState  *crmcontracts.LeadSlaState
	// LastInboundAt and LastOutboundAt are the newest message each way.
	SharedEmailAt        *time.Time
	SharedEmailPrecision *crmcontracts.OccurredPrecision
	FirstResponseAt      *time.Time
	LastInboundAt        *time.Time
	LastInboundPrecision *crmcontracts.OccurredPrecision
	InboundIDs           []ids.UUID
	LastOutboundAt       *time.Time
	// NextTaskSubject and NextTaskDueAt describe the earliest open task.
	NextTaskID        *ids.UUID
	NextTaskSubject   *string
	NextTaskDueAt     *time.Time
	NextTaskDueIntent *crmcontracts.IntentTime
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
	return l.LastInboundAt != nil && !l.LastInboundAt.Before(now.Add(-dormantAge))
}

// HomeLeadsTx lists the leads Home shows the reader, under the reader's own
// row scope and field masks. now is the instant the reply clock is judged at.
// onTeam is a SQL predicate on the reader, bound as $1, that holds for a seat on
// the SDR team. Only such a seat is offered the unassigned leads.
func HomeLeadsTx(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time, onTeam string) ([]HomeLead, error) {
	return readHomeLeads(ctx, tx, reader, now, onTeam, true)
}

// PersonalLeadsTx leaves dormant imports to the list's ordinary keyset.
func PersonalLeadsTx(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time) ([]HomeLead, error) {
	return readHomeLeads(ctx, tx, reader, now, "FALSE", false)
}

func readHomeLeads(ctx context.Context, tx pgx.Tx, reader ids.UUID, now time.Time, onTeam string, includeDormant bool) ([]HomeLead, error) {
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
	pool := homeLeadPool{policy: policy, mayTake: auth.Allows(ctx, leadEntity, principal.ActionUpdate), onTeam: onTeam, scope: where}
	if !includeDormant {
		where += " AND NOT (" + dormantLeadSQL(ctx, arg) + ")"
	}
	query := `SELECT id, version,
			COALESCE(NULLIF(btrim(full_name), ''), NULLIF(company_name, ''), email, ''), NULLIF(company_name, ''),
			NULLIF(btrim(title), ''), status, score, evidence.reason, evidence.engaged, score_override_reason, owner_id, source, ` + leadOriginLabelSQL + `, created_at,
			COALESCE(email, '') <> '', COALESCE(phone, '') <> '', COALESCE(phone, ''),
			` + leadOwesAReplySQL + `, routed_at, first_response_at,
			` + leadAssessmentSQL(ctx, true, arg) + `,
			` + leadTaskSummarySQL(work) + `,
			ARRAY(SELECT ce.contact_id FROM contact_email ce
			       WHERE ce.email = lead.email AND ce.archived_at IS NULL)
		FROM lead
        CROSS JOIN LATERAL (
            SELECT ` + leadScoreReasonSQL + ` AS reason,
                COALESCE(bool_or((factor.value->>'factor' IN ('meeting_booked','meeting_held','reply','inbound_message')
                    OR starts_with(factor.value->>'factor','` + buyerFactorPrefix + `'))
                    AND (factor.value->>'points')::numeric >= 1), false) AS engaged
            ` + leadScoreFactorsSQL + `
        ) evidence
        WHERE ` + where + ` AND ` + pool.where(arg) + `
		ORDER BY id`
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read the leads Home lists: %w", err)
	}
	defer rows.Close()
	var out []HomeLead
	for rows.Next() {
		l, err := scanHomeLead(rows, policy, now, systemtext.Locale(ctx))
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
	leadOriginField: func(l *HomeLead) { l.Origin = nil },
	maskFullName:    func(l *HomeLead) { l.Name = "" },
	fieldTitle:      func(l *HomeLead) { l.Title = nil },
	maskCompany:     func(l *HomeLead) { l.Company = nil },
	maskScore: func(l *HomeLead) {
		l.Score, l.ScoreReason, l.ScoreOverrideReason = 0, nil, nil
		l.ScoreHidden = new(true)
		l.HasEngagement = false
	},
	"score_reason": func(l *HomeLead) { l.ScoreReason = nil; l.HasEngagement = false },
	leadScoreOverrideReasonField: func(l *HomeLead) {
		if l.ScoreOverrideReason != nil {
			l.ScoreReason, l.ScoreOverrideReason = nil, nil
		}
	},
	maskSource:      func(l *HomeLead) { l.Source, l.Origin = "", nil },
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
	policy  leadSLAPolicy
	mayTake bool
	// onTeam holds for a reader on the SDR team, scope is the reader's row scope.
	onTeam, scope string
}

// where is the open lead the reader owns. It is also the unassigned lead whose
// reply is overdue, when the reader is on the SDR team and may take it. That arm
// keeps the oldest homeLeadRows deadlines among the leads the reader may see.
func (p homeLeadPool) where(arg func(any) int) string {
	const open = `archived_at IS NULL AND merged_into_id IS NULL AND status IN ('new', 'contacted', 'engaged') AND colleague_test_at IS NULL`
	pool := "FALSE"
	if p.policy.enabled && p.mayTake {
		start := "COALESCE(routed_at, created_at)"
		pool = fmt.Sprintf(`(owner_id IS NULL AND id IN (SELECT id FROM lead WHERE `+open+` AND owner_id IS NULL AND %s
			AND `+start+` + $%d * interval '1 minute' < $%d AND `+p.scope+` AND `+p.onTeam+` ORDER BY `+start+`, id LIMIT %d))`,
			leadOwesAReplySQL, arg(p.policy.targetMinutes()), arg(p.policy.asOf), homeLeadRows)
	}
	return `(` + open + ` AND (owner_id = $1 OR ` + pool + `))`
}

func scanHomeLead(rows pgx.Rows, policy leadSLAPolicy, now time.Time, reader textlang.Lang) (HomeLead, error) {
	var l HomeLead
	var assessment leadAssessment
	var routedAt, firstResponseAt *time.Time
	var openTasks int
	var nextTask []byte
	var dueAt *time.Time
	if err := rows.Scan(&l.ID, &l.Version, &l.Name, &l.Company, &l.Title, &l.Status, &l.Score, &l.ScoreReason, &l.HasEngagement, &l.ScoreOverrideReason, &l.OwnerID, &l.Source, &l.Origin, &l.CreatedAt,
		&l.HasEmail, &l.HasPhone, &l.Phone, &l.OwesReply, &routedAt, &firstResponseAt, assessment.scan(),
		pgtype.CompositeFields{&openTasks, &nextTask, &dueAt}, &l.ContactIDs); err != nil {
		return l, err
	}
	l.AssessmentStatus = string(assessment.status(l.CreatedAt, now))
	l.LastInboundAt, l.LastOutboundAt = assessment.inbound, assessment.outbound
	l.UpcomingMeeting = assessment.upcoming
	l.LastActivityAt, l.ActivityIDs = assessment.last, assessment.activityIDs
	l.LastCaptureAt = assessment.capture
	if at := assessment.sharedEmail; at != nil && assessment.last != nil && !at.Before(now.Add(-dormantAge)) && at.Equal(*assessment.last) {
		l.SharedEmailAt, l.SharedEmailPrecision = at, assessment.sharedPrecision
	}
	l.InboundIDs = assessment.inboundIDs
	l.FirstResponseAt = firstResponseAt
	l.LastInboundPrecision = assessment.inboundPrecision
	if l.OwesReply {
		l.Deadline, l.SLAState = leadSLAFields(now, policy, routedAt, l.CreatedAt, firstResponseAt, nil)
	}
	task, subject, err := decodeNextTask(nextTask, reader)
	if err != nil {
		return l, err
	}
	l.NextTaskSubject, l.NextTaskDueAt = subject, dueAt
	if task != nil {
		l.NextTaskID = task.ID
		l.NextTaskDueIntent = task.DueIntent
		l.NextTaskHasTime = task.DueHasTime && dueAt != nil
	}
	return l, nil
}
