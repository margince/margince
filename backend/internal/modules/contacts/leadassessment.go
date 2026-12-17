// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

type leadReviewFunc func(context.Context, pgx.Tx, []crmcontracts.Lead) error

func (s *Store) WithLeadReview(read leadReviewFunc) *Store {
	s.leadReview = read
	return s
}

func (p *Provider) WithLeadReview(read leadReviewFunc) *Provider {
	p.store.WithLeadReview(read)
	return p
}

func (h Handlers) WithLeadReview(read leadReviewFunc) Handlers {
	h.store.WithLeadReview(read)
	return h
}

func (s *Store) reviewPage(ctx context.Context, tx pgx.Tx, rows []crmcontracts.Lead) error {
	if s.leadReview == nil || len(rows) == 0 || !auth.ReadGranted(ctx, "activity") {
		return nil
	}
	return s.leadReview(ctx, tx, rows)
}

// A lead can leave the active queue only if its own record and all visible
// activity agree. A pending task counts even when its due date is in the future.
const untouchedImport = `lead.status = 'new' AND lead.archived_at IS NULL AND lead.merged_into_id IS NULL
    AND (lead.source = '` + string(provenance.RecordSourceImport) + `' OR starts_with(coalesce(lead.source_system,''), '` + provenance.ReservedSourceSystemPrefix + `'))
    AND lead.first_response_at IS NULL AND lead.status_set_by IS NULL AND lead.routed_at IS NULL
    AND lead.score_override_reason IS NULL AND lead.partner_company_id IS NULL
    AND lead.from_contact_id IS NULL AND lead.qualified_deal_id IS NULL
    AND NOT EXISTS (SELECT 1 FROM lead_manual_signal signal WHERE signal.lead_id = lead.id AND signal.superseded_at IS NULL)`

var assessmentActivities = ` FROM activity_link l JOIN activity a ON a.id=l.activity_id
   WHERE l.lead_id=lead.id AND a.archived_at IS NULL AND a.restricted_at IS NULL` + auth.AudienceWorkspaceOnly("a")

const dormantAge = 60 * 24 * time.Hour

func dormantLeadSQL(ctx context.Context, arg func(any) int) string {
	if !auth.ReadGranted(ctx, "activity") {
		return "FALSE"
	}
	return untouchedImport + storekit.SQLf(" AND lead.created_at < $%d", arg(slaNow(ctx).Add(-dormantAge))) +
		" AND NOT EXISTS (SELECT 1" + assessmentActivities + ")"
}

type leadAssessment struct {
	imported                                   *bool
	last, inbound, outbound, failed, automatic *time.Time
	activityIDs                                []ids.UUID
}

func (v *leadAssessment) scan() pgtype.CompositeFields {
	return pgtype.CompositeFields{&v.imported, &v.last, &v.inbound, &v.outbound, &v.failed, &v.automatic, &v.activityIDs}
}

// Home also needs the latest citations. Both reads use the same activity
// scan and exclude copies to a lead from the conversation clocks.
func leadAssessmentSQL(ctx context.Context, home bool) string {
	if !auth.ReadGranted(ctx, "activity") {
		return `ROW(NULL::boolean,NULL::timestamptz,NULL::timestamptz,NULL::timestamptz,NULL::timestamptz,NULL::timestamptz,NULL::uuid[])`
	}
	citations := "NULL::uuid[]"
	if home {
		citations = `(array_agg(id ORDER BY occurred_at DESC,id DESC) FILTER (WHERE kind IN ('note','email','meeting','call','message')))[1:3]`
	}
	return `(SELECT ROW((` + untouchedImport + `),max(occurred_at),
        max(occurred_at) FILTER (WHERE mark='inbound'), max(occurred_at) FILTER (WHERE mark='outbound'),
        max(occurred_at) FILTER (WHERE mark='failed'),max(occurred_at) FILTER (WHERE mark='automatic'),` + citations + `)
        FROM (SELECT a.id,a.kind,a.occurred_at,CASE
        WHEN ` + auth.WebFormInquirySQL("a") + ` THEN 'inbound'
        WHEN NOT ` + relstrength.LeadMessageSQL("a") + ` THEN NULL
        WHEN ` + relstrength.DeliveryFailureSQL("a") + ` THEN 'failed'
        WHEN a.direction='inbound' AND NOT ` + leadTookPartSQL("lead.id") + ` THEN NULL
        WHEN ` + relstrength.AutomaticReplySQL("a") + ` THEN 'automatic'
        WHEN NOT (` + relstrength.WrittenByHumanSQL("a") + `) THEN NULL
        WHEN a.direction='inbound' THEN 'inbound'
        WHEN a.direction='outbound' AND ` + leadAddressedSQL("lead.id") + ` THEN
          COALESCE((SELECT CASE WHEN sent.status='parked' OR sent.bounced_at IS NOT NULL THEN 'failed'
                   WHEN sent.status='sent' THEN 'outbound' ELSE 'pending' END
                 FROM comms_outbound sent WHERE sent.activity_id=a.id ORDER BY sent.id DESC LIMIT 1),'outbound')
        END AS mark` + assessmentActivities + ` OFFSET 0) touches)`
}

func (v leadAssessment) status(created, now time.Time) crmcontracts.LeadAssessmentStatus {
	if v.imported == nil {
		return ""
	}
	if *v.imported && v.last == nil {
		if created.Before(now.Add(-dormantAge)) {
			return crmcontracts.LeadAssessmentStatusDormant
		}
		return crmcontracts.LeadAssessmentStatusProspect
	}
	// An out-of-office notice or failed delivery cannot answer a buyer.
	if v.inbound != nil && (v.outbound == nil || !v.inbound.Before(*v.outbound)) {
		return crmcontracts.LeadAssessmentStatusReview
	}
	var latest *time.Time
	status := crmcontracts.LeadAssessmentStatusReview
	for _, event := range []struct {
		at     *time.Time
		status crmcontracts.LeadAssessmentStatus
	}{
		{v.outbound, crmcontracts.LeadAssessmentStatusWaiting},
		{v.automatic, crmcontracts.LeadAssessmentStatusAutomaticReply},
		{v.failed, crmcontracts.LeadAssessmentStatusDeliveryFailed},
	} {
		if event.at != nil && (latest == nil || event.at.After(*latest)) {
			latest, status = event.at, event.status
		}
	}
	return status
}
