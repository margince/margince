// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

type leadOrderFunc func(context.Context, pgx.Tx, ids.UUID, time.Time) ([]ids.UUID, error)

type leadReviewFunc func(context.Context, pgx.Tx, []commonapi.Lead) error

// WithLeadReview adds personal advice to visible leads within the read transaction.
func (s *Store) WithLeadReview(read leadReviewFunc, order leadOrderFunc) *Store {
	s.leadReview, s.leadOrder = read, order
	return s
}

// WithLeadReview shares the reader’s assessment with tool callers.
func (p *Provider) WithLeadReview(read leadReviewFunc, order leadOrderFunc) *Provider {
	p.store.WithLeadReview(read, order)
	return p
}

// WithLeadReview shares the reader’s assessment with HTTP callers.
func (h Handlers) WithLeadReview(read leadReviewFunc, order leadOrderFunc) Handlers {
	h.store.WithLeadReview(read, order)
	return h
}

func (s *Store) reviewPage(ctx context.Context, tx pgx.Tx, rows []commonapi.Lead) error {
	withholdLeadScoreFields(ctx, rows)
	if s.leadReview == nil || len(rows) == 0 || !auth.ReadGranted(ctx, "activity") {
		return nil
	}
	return s.leadReview(ctx, tx, rows)
}

// A lead can leave the active queue only if its own record and all visible
// activity agree. A pending task counts even when its due date is in the future.
const cleanLead = liveUnansweredLead + ` AND lead.status = 'new' AND lead.merged_into_id IS NULL
    AND lead.status_set_by IS NULL AND lead.routed_at IS NULL
    AND lead.score_override_reason IS NULL AND lead.partner_company_id IS NULL
    AND lead.from_contact_id IS NULL AND lead.qualified_deal_id IS NULL
    AND NOT EXISTS (SELECT 1 FROM lead_manual_signal signal WHERE signal.lead_id = lead.id AND signal.superseded_at IS NULL)`

const (
	importedLead    = `(lead.source = '` + string(provenance.RecordSourceImport) + `' OR starts_with(coalesce(lead.source_system,''), '` + provenance.ReservedSourceSystemPrefix + `'))`
	untouchedImport = cleanLead + " AND " + importedLead
)

var assessmentActivities = ` FROM activity_link l JOIN activity a ON a.id=l.activity_id
   WHERE l.lead_id=lead.id AND a.archived_at IS NULL AND a.restricted_at IS NULL` + auth.AudienceWorkspaceOnly("a")

// Only human mail and form receipts establish who wrote first or last.
var leadExchanges = assessmentActivities + ` AND NOT starts_with(coalesce(a.source_system,''),'` + provenance.ReservedSourceSystemPrefix + `')
 AND (` + auth.WebFormInquirySQL("a") + ` OR (a.kind='email' AND ` + relstrength.WrittenByHumanSQL("a") + `
 AND NOT ` + relstrength.AutomaticReplySQL("a") + ` AND NOT ` + relstrength.DeliveryFailureSQL("a") + `
 AND (` + auth.UnattributedMailSQL("a") + ` OR CASE WHEN ` + relstrength.WeWroteSQL("a") + ` THEN ` + leadAddressedSQL("lead.id") + `
 ELSE ` + correspondence.LeadPartySQL("lead", "a") + ` END)))
`

// Explicit acquisition wins. A reply to our outreach never changes its direction.
func leadFlowSQL(ctx context.Context) string {
	const unknown = "'unclassified'"
	first := unknown
	if auth.ReadGranted(ctx, "activity") {
		first = `COALESCE((SELECT CASE WHEN ` + relstrength.WeWroteSQL("a") + ` THEN 'outbound' ELSE 'inbound' END` + leadExchanges + `
 ORDER BY a.occurred_at, a.id LIMIT 1),` + unknown + `)`
	}
	return `CASE
 WHEN lead.colleague_test_at IS NOT NULL THEN ` + unknown + `
 WHEN lead.source='webform' OR lead.origin IN ('website','referral','partner') THEN 'inbound'
 WHEN lead.origin IN ('cold_outreach','linkedin') THEN 'outbound'
 ELSE ` + first + ` END`
}

// Our outreach can already have stopped the first-response clock. A later
// buyer message needs attention without reopening that deadline. A message
// logged by date alone counts only from the next date on. Its date cannot show
// that it followed a response on that same day. A stamp at the lead's creation
// is a floor for an older reply, so there the mails alone decide the order.
// leadWroteSince is the same rule.
func leadWroteAgainSQL(ctx context.Context, arg func(any) int) string {
	if !auth.ReadGranted(ctx, "activity") {
		return scopeNoRows
	}
	begun := occurredday.BegunSQL("a", storekit.SQLf("$%d::timestamptz", arg(slaNow(ctx))))
	const floored = "lead.first_response_at = lead.created_at"
	// A dated reply is stored at its noon and is over within 26 hours of it.
	recent := "(" + floored + ` OR a.occurred_at >= -- occurred_at raw: a cost bound, wider than any dated reply
 lead.first_response_at - interval '26 hours')`
	return `(CASE WHEN ` + workableLead + ` AND first_response_at IS NOT NULL AND colleague_test_at IS NULL
 THEN COALESCE((SELECT wrote > COALESCE(replied,'-infinity') AND (wrote >= lead.first_response_at OR ` + floored + ` AND replied IS NOT NULL)
 FROM (SELECT max(begins) FILTER (WHERE theirs) AS wrote, max(ends) FILTER (WHERE NOT theirs) AS replied
 FROM (SELECT NOT ` + relstrength.WeWroteSQL("a") + ` OR ` + auth.WebFormInquirySQL("a") + ` AS theirs, ` +
		occurredday.StartSQL("a") + ` AS begins, ` + leadReplyOverSQL("a") + ` AS ends` + leadExchanges + `
 AND ` + recent + ` AND ` + begun + `) said) exchange),FALSE) ELSE FALSE END)`
}

// leadReplyOverSQL is the last instant our message under alias can have been
// sent. A dated one lasts to the end of its date, where the next date begins.
func leadReplyOverSQL(alias string) string {
	return "(" + occurredday.ProvenSQL(alias) + " - CASE WHEN " + alias + ".occurred_precision='day' THEN interval '1 microsecond' ELSE interval '0' END)"
}

// leadWroteSince reports whether a message of the lead is known to follow our
// reply. The message begins at from at the earliest, and our mail is over at
// over at the latest. The stamp is the first response, by mail or another way.
func leadWroteSince(from, over, stamp *time.Time, created time.Time) bool {
	if from == nil || over == nil && stamp == nil || over != nil && !from.After(*over) {
		return false
	}
	floored := over != nil && stamp != nil && stamp.Equal(created)
	return stamp == nil || floored || !from.Before(*stamp)
}

const dormantAge = 60 * 24 * time.Hour

func dormantLeadSQL(ctx context.Context, arg func(any) int) string {
	if !auth.ReadGranted(ctx, "activity") {
		return scopeNoRows
	}
	return untouchedImport + storekit.SQLf(" AND lead.created_at < $%d", arg(slaNow(ctx).Add(-dormantAge))) +
		" AND NOT EXISTS (SELECT 1" + assessmentActivities + ")"
}

type leadAssessment struct {
	clean                                      *bool
	imported                                   bool
	capture                                    *time.Time
	last, inbound, outbound, failed, automatic *time.Time
	activityIDs                                []ids.UUID
	inboundIDs                                 []ids.UUID
	upcoming                                   *ids.UUID
	sharedEmail                                *time.Time
	sharedPrecision, inboundPrecision          *commonapi.OccurredPrecision
	met                                        *time.Time
	// inboundFrom is the latest start of a message, outboundOver the latest end of a reply.
	inboundFrom, outboundOver *time.Time
}

func (v *leadAssessment) scan() pgtype.CompositeFields {
	return pgtype.CompositeFields{&v.clean, &v.imported, &v.capture, &v.last, &v.inbound, &v.outbound, &v.failed, &v.automatic, &v.activityIDs, &v.inboundIDs, &v.upcoming, &v.sharedEmail, &v.sharedPrecision, &v.inboundPrecision, &v.met, &v.inboundFrom, &v.outboundOver}
}

// Home also needs the latest citations. Both reads use the same activity
// scan and exclude copies to a lead from the conversation clocks.
func leadAssessmentSQL(ctx context.Context, home bool, arg func(any) int) string {
	if !auth.ReadGranted(ctx, "activity") {
		return `ROW(NULL::boolean,FALSE,NULL::timestamptz,NULL::timestamptz,NULL::timestamptz,NULL::timestamptz,NULL::timestamptz,NULL::timestamptz,NULL::uuid[],NULL::uuid[],NULL::uuid,NULL::timestamptz,NULL::text,NULL::text,NULL::timestamptz,NULL::timestamptz,NULL::timestamptz)`
	}
	asOf := storekit.SQLf("$%d::timestamptz", arg(slaNow(ctx)))
	begun := occurredday.BegunSQL("a", asOf)
	const inboundIDs = `(array_agg(id ORDER BY occurred_at DESC,occurred_precision DESC,id DESC) FILTER (WHERE mark='inbound'))[1:2]`
	citations := "NULL::uuid[]," + inboundIDs + ",NULL::uuid,NULL::timestamptz,NULL::text"
	shared := "NULL"
	meeting, ahead, upcoming, met := scopeNoRows, scopeNoRows, scopeNoRows, "NULL::timestamptz"
	if home {
		// A human message addressed to the lead may put a thread in view, never start a reply clock.
		shared = `CASE WHEN a.kind='email' AND ` + relstrength.WrittenByHumanSQL("a") + ` AND NOT ` + relstrength.AutomaticReplySQL("a") + ` AND ` + leadAddressedSQL("lead.id") + ` THEN 'shared' END`
		meeting = "CASE WHEN a.kind='meeting' THEN " + leadTookPartSQL("lead.id", "a") + " AND " + meetingProofSQL("a", "lead.id") + " IS NOT NULL ELSE FALSE END"
		ahead = "a.kind='meeting' AND " + relstrength.MeetingAheadSQL("a", asOf)
		upcoming = ahead + " AND " + occurredday.BeforeSQL("a", "("+asOf+" + interval '60 days')")
		met = "max(occurred_at) FILTER (WHERE proven_meeting AND (elapsed OR ahead))"
		citations = `(array_agg(id ORDER BY occurred_at DESC,id DESC) FILTER (WHERE elapsed AND kind IN ('note','email','meeting','call','message')))[1:3],
        ` + inboundIDs + `, (array_agg(id ORDER BY occurred_at,id) FILTER (WHERE upcoming AND proven_meeting))[1],
        max(occurred_at) FILTER (WHERE mark='shared'),` + occurredday.LatestPrecisionSQL("", "mark='shared'")
	}
	return `(SELECT ROW((` + cleanLead + `),` + importedLead + `,max(created_at),max(occurred_at) FILTER (WHERE elapsed),
        max(occurred_at) FILTER (WHERE mark='inbound'), max(occurred_at) FILTER (WHERE mark='outbound'),
        max(occurred_at) FILTER (WHERE mark='failed'),max(occurred_at) FILTER (WHERE mark='automatic'),` + citations + "," + occurredday.LatestPrecisionSQL("", "mark='inbound'") + `,` + met + `,
        max(` + occurredday.StartSQL("touches") + `) FILTER (WHERE mark='inbound'),max(` + leadReplyOverSQL("touches") + `) FILTER (WHERE mark='outbound'))
        FROM (SELECT a.id,a.kind,a.created_at,a.occurred_at,a.occurred_precision,` + begun + ` AS elapsed,` + ahead + ` AS ahead,` + upcoming + ` AS upcoming,` + meeting + ` AS proven_meeting,` + leadTouchMark(begun, shared) + ` AS mark` + assessmentActivities + ` OFFSET 0) touches)`
}

func leadTouchMark(begun, shared string) string {
	return `CASE
        WHEN NOT ` + begun + ` THEN NULL
        WHEN ` + auth.WebFormInquirySQL("a") + ` THEN 'inbound'
        WHEN NOT ` + relstrength.LeadMessageSQL("a") + ` THEN NULL
        WHEN ` + relstrength.DeliveryFailureSQL("a") + ` THEN 'failed'
        WHEN ` + relstrength.InboundMessageSQL("a") + ` AND NOT ` + leadTookPartSQL("lead.id", "a") + ` THEN ` + shared + `
        WHEN ` + relstrength.AutomaticReplySQL("a") + ` THEN 'automatic'
        WHEN NOT (` + relstrength.WrittenByHumanSQL("a") + `) THEN NULL
        WHEN ` + relstrength.InboundMessageSQL("a") + ` THEN 'inbound'
        WHEN ` + relstrength.WeWroteSQL("a") + ` AND ` + leadAddressedSQL("lead.id") + ` THEN
          COALESCE((SELECT CASE WHEN sent.status='parked' OR sent.bounced_at IS NOT NULL THEN 'failed'
                   WHEN sent.status='sent' THEN 'outbound' ELSE 'pending' END
                 FROM comms_outbound sent WHERE sent.activity_id=a.id ORDER BY sent.id DESC LIMIT 1),'outbound')
        END`
}

func inquiryOrder(ctx context.Context, arg func(any) int) (string, error) {
	if !auth.ReadGranted(ctx, "activity") {
		return "lead.created_at", nil
	}
	begun := occurredday.BegunSQL("a", storekit.SQLf("$%d::timestamptz", arg(slaNow(ctx))))
	return "COALESCE((SELECT max(a.occurred_at)" + assessmentActivities + " AND (" + leadTouchMark(begun, "NULL") + ")='inbound'),lead.created_at)", nil
}

func (v leadAssessment) status(created, now time.Time) commonapi.LeadAssessmentStatus {
	if v.clean == nil {
		return ""
	}
	if *v.clean && v.capture == nil {
		if v.imported && created.Before(now.Add(-dormantAge)) {
			return commonapi.LeadAssessmentStatusDormant
		}
		return commonapi.LeadAssessmentStatusProspect
	}
	// An out-of-office notice or failed delivery cannot answer a buyer.
	if v.inbound != nil && (v.outbound == nil || leadWroteSince(v.inboundFrom, v.outboundOver, nil, created)) {
		return commonapi.LeadAssessmentStatusReview
	}
	var latest *time.Time
	status := commonapi.LeadAssessmentStatusReview
	for _, event := range []struct {
		at     *time.Time
		status commonapi.LeadAssessmentStatus
	}{
		{v.outbound, commonapi.LeadAssessmentStatusWaiting},
		{v.automatic, commonapi.LeadAssessmentStatusAutomaticReply},
		{v.failed, commonapi.LeadAssessmentStatusDeliveryFailed},
	} {
		if event.at != nil && (latest == nil || event.at.After(*latest)) {
			latest, status = event.at, event.status
		}
	}
	return status
}

// LeadEvidenceChangedTx catches a late sync even when the message predates the review.
func LeadEvidenceChangedTx(ctx context.Context, tx pgx.Tx, keys []ids.UUID, since time.Time) (map[ids.UUID]bool, error) {
	if len(keys) == 0 || !auth.ReadGranted(ctx, leadEntity) || !auth.ReadGranted(ctx, "activity") {
		return map[ids.UUID]bool{}, nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	scope, err := auth.ScopeClauseFor(ctx, leadEntity, "", arg)
	if err != nil {
		return nil, err
	}
	where := storekit.SQLf("lead.id=ANY($%d::uuid[]) AND EXISTS (SELECT 1%s AND a.created_at>$%d)", arg(keys), assessmentActivities, arg(since))
	if scope != "" {
		where += " AND (" + scope + ")"
	}
	rows, err := tx.Query(ctx, "SELECT id FROM lead WHERE "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	changed := make(map[ids.UUID]bool)
	for rows.Next() {
		var id ids.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		changed[id] = true
	}
	return changed, rows.Err()
}

// LeadNotice keeps a mechanical delivery result separate from buyer intent.
func LeadNotice(status commonapi.LeadAssessmentStatus) bool {
	return status == commonapi.LeadAssessmentStatusAutomaticReply || status == commonapi.LeadAssessmentStatusDeliveryFailed
}

func withholdLeadScoreFields(ctx context.Context, rows []commonapi.Lead) {
	actor, ok := principal.Actor(ctx)
	if !ok || len(actor.Permissions.FieldMasks) == 0 {
		return
	}
	for i := range rows {
		l := &rows[i]
		fields := auth.MaskedFields(actor, leadEntity, l.Writable != nil && *l.Writable)
		if slices.Contains(fields, fieldTitle) {
			l.Title = nil
		}
		if slices.Contains(fields, maskSource) {
			l.Source = ""
		}
		if slices.Contains(fields, leadOriginField) || slices.Contains(fields, maskSource) {
			l.Origin, l.OriginDetail = nil, nil
		}
		l.ScoreReason = visibleScoreReason(l.ScoreReason, fields)
		if slices.Contains(fields, maskScore) {
			l.ScoreHidden, l.ScoreComputed, l.ScoreOverrideReason = new(true), nil, nil
			l.Score = 0
		}
		if l.ScoreOverrideReason != nil && slices.Contains(fields, leadScoreOverrideReasonField) {
			l.ScoreReason, l.ScoreOverrideReason = nil, nil
		}
	}
}

func visibleScoreReason(reason *string, fields []string) *string {
	if reason == nil || slices.Contains(fields, maskScore) || slices.Contains(fields, "score_reason") {
		return nil
	}
	switch *reason {
	case "decision_maker_title", "department_lead_title", "manager_title":
		if slices.Contains(fields, fieldTitle) {
			return nil
		}
	case "high_intent_source", "low_intent_source":
		if slices.Contains(fields, maskSource) || slices.Contains(fields, leadOriginField) {
			return nil
		}
	}
	return reason
}
