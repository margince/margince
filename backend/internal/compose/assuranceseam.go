// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The deals a nightly input check examines, and what it could reach.
//
// assurance owns the questions and owns nothing about deals, offers or
// mailboxes, so the subjects arrive here rather than the module reaching for
// them. That keeps its rules pure — a rule is arithmetic over a struct, with no
// database to stand up — and keeps the reads where the authority lives.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/assurance"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/dealrole"
	"github.com/margince/margince/backend/internal/shared/kernel/dealseat"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/meetingoutcome"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// assuranceSubjectsSQL is AssuranceSubjects' one read, held at package
// level so the function stays within the length a reader holds at once.
var assuranceSubjectsSQL = `
		SELECT d.id, d.owner_id, d.amount_minor, d.currency,
		       d.expected_close_date, d.close_date_provisional,
		       ` + deals.WinProbabilitySQL("d") + `, s.name, d.stage_id,
		       COALESCE((SELECT max(h.changed_at) FROM deal_stage_history h
		                  WHERE h.deal_id = d.id AND h.to_stage_id = d.stage_id), d.created_at),
		       d.created_at, ` + deals.PauseEndsSQL("d") + `,
		       progress.at AS last_customer_progress_at,
		       progress.precision AS last_customer_progress_precision,
		       (SELECT max(a.occurred_at)
		          FROM activity a
		          JOIN activity_link al ON al.activity_id = a.id
		         WHERE al.deal_id = d.id
		           AND a.archived_at IS NULL
		           AND %[5]s) AS last_customer_refusal_at,
		       (SELECT min(a.occurred_at)
		          FROM activity a
		          JOIN activity_link al ON al.activity_id = a.id
		         WHERE al.deal_id = d.id
		           AND a.archived_at IS NULL
		           AND a.kind = 'meeting'
		           AND %[3]s
		           AND %[6]s
		           AND EXISTS (SELECT 1 FROM activity_participant p
		                        WHERE p.activity_id = a.id AND p.contact_id IS NOT NULL
		                          AND p.response = 'accepted')) AS confirmed_meeting_at,
		       %[7]s AS earlier_answer_until,
		       EXISTS (SELECT 1 FROM assurance_exception x
		                WHERE x.subject_kind = 'deal' AND x.subject_id = d.id
		                  AND x.type = $4 AND x.status = 'open') AS open_review,
		       %[4]s AS viability_fingerprint,
		       (SELECT o.net_minor
		          FROM offer o
		         WHERE o.deal_id = d.id
		           AND o.archived_at IS NULL
		           AND o.status IN ('sent', 'accepted')
		           AND o.currency = d.currency
		         ORDER BY o.updated_at DESC
		         LIMIT 1) AS offer_net_minor,
		       (SELECT c.value_minor
		          FROM contract c
		         WHERE c.deal_id = d.id
                   AND ` + auth.ContractDealMatchesSQL("c", "d") + `
		           AND c.archived_at IS NULL
		           AND c.status = 'active'
		           AND c.currency = d.currency
		         ORDER BY c.signed_on DESC NULLS LAST, c.created_at DESC
		         LIMIT 1) AS contract_total_minor,
		       (SELECT count(*)
		          FROM audit_log au
		         WHERE au.entity_type = 'deal'
		           AND au.entity_id = d.id
		           AND au.action = 'update'
		           AND au.occurred_at >= $1
		           AND (au.before ->> 'expected_close_date') IS NOT NULL
		           AND (au.after ->> 'expected_close_date') IS NOT NULL
		           AND (au.after ->> 'expected_close_date')::date
		               > (au.before ->> 'expected_close_date')::date
		           AND %[9]s) AS close_date_pushes,
		       EXISTS (SELECT 1
		          FROM activity a
		          JOIN activity_link al ON al.activity_id = a.id
		         WHERE al.deal_id = d.id
		           AND a.archived_at IS NULL
		           AND ((a.kind = 'task' AND a.is_done = false AND %[1]s)
		                -- MeetingAheadSQL admits NULL, a meeting nothing has said
		                -- is off. An imported one carries no status, and the strict form raised a
		                -- "no next step" finding against a deal whose next step
		                -- was in the rep's calendar.
		                OR (a.kind = 'meeting' AND %[3]s))) AS has_next_step,
		       EXISTS (SELECT 1
		          FROM relationship r
		         WHERE %[11]s
		           AND r.deal_id = d.id
		           AND %[12]s = $3) AS has_economic_buyer,
		       %[10]s AS mail_boxes
		FROM deal d
		LEFT JOIN stage s ON s.id = d.stage_id
		CROSS JOIN LATERAL (
		       SELECT max(a.occurred_at) AS at, ` + occurredday.LatestPrecisionSQL("a", "") + ` AS precision
		          FROM activity a
		          JOIN activity_link al ON al.activity_id = a.id
		         WHERE al.deal_id = d.id
		           AND a.archived_at IS NULL
		           AND %[2]s) progress
		WHERE d.archived_at IS NULL AND d.status = 'open'%[8]s
		ORDER BY d.id`

// closePushWindow bounds how far back the close-date-push count looks. One
// quarter: the closePushed rule asks whether the date keeps moving NOW, and a
// push from a year ago is history, not a pattern anybody should be paged about.
const closePushWindow = 90 * 24 * time.Hour

// AssuranceSubjects reads every live open deal the run should examine.
//
// Deliberately UNSCOPED, and that is a decision rather than an oversight. The
// pass runs as the system so it covers the whole pipeline: a duplicate-detection
// rule that saw only one rep's deals would report no duplicates, and a coverage
// count taken from a narrowed read would say the installation was checked when
// most of it was not.
//
// What that costs is paid on the way out, not here. An exception stores the
// subject's owner, and EVERY reader of the exception list passes through the
// caller's own row scope before rendering — the list endpoint, the headline
// counts, the brief candidate, the worklist row and the task subject line. A
// finding about a deal the reader cannot open is a finding they never see.
//
// Every field a rule reads is assembled here, and the two sides are held equal
// by TestEveryRuleInputHasAnAssembledSource: this seam once populated nine of
// fourteen fields, so a scheduled pass would have raised "no next step" and
// "no economic buyer" against every deal in the installation — the unpopulated
// zero value is exactly the shape those rules fire on.
//
// The two money comparisons only carry a total in the DEAL's own currency. An
// offer or contract in a different currency is not comparable minor-for-minor,
// and handing the rule such a number would report a "discrepancy" that is
// entirely exchange rate.
func AssuranceSubjects(
	ctx context.Context, tx pgx.Tx, asOf time.Time, coverage []assurance.SourceCoverage,
) ([]assurance.Subject, error) {
	subjects, err := assuranceSubjects(ctx, tx, asOf, coverage, nil)
	if err != nil {
		return nil, err
	}
	return withUndecided(ctx, tx, asOf, coverage, subjects)
}

// assuranceSubjects is AssuranceSubjects, narrowed to the deals in only when it
// is not nil. Each open deal carries its one win chance, and Likely is read
// from it.
func assuranceSubjects(
	ctx context.Context, tx pgx.Tx, asOf time.Time, coverage []assurance.SourceCoverage, only []ids.UUID,
) ([]assurance.Subject, error) {
	subjects, err := assuranceEvidenceSubjects(ctx, tx, asOf, coverage, only)
	if err != nil {
		return nil, err
	}
	dealIDs := make([]ids.UUID, 0, len(subjects))
	for _, s := range subjects {
		id, err := ids.Parse(s.DealID)
		if err != nil {
			return nil, fmt.Errorf("compose: a subject deal id %q does not parse: %w", s.DealID, err)
		}
		dealIDs = append(dealIDs, id)
	}
	if len(dealIDs) == 0 {
		return subjects, nil
	}
	chances, err := chances.WinChances(ctx, tx, asOf, dealIDs)
	if err != nil {
		return nil, err
	}
	threshold, err := identity.ForecastLikelyThresholdTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range subjects {
		if chance, ok := chances[dealIDs[i]]; ok {
			subjects[i].WinProbability = chance.Percent
			subjects[i].Likely = chance.Percent >= threshold
		}
	}
	return subjects, nil
}

// assuranceEvidenceSubjects reads the evidence the nightly pass reads, with the
// stored probability. The risk signals that feed the win chance read this and
// never the chance, which keeps the chance from depending on itself. No signal
// reads WinProbability or Likely.
func assuranceEvidenceSubjects(
	ctx context.Context, tx pgx.Tx, asOf time.Time, coverage []assurance.SourceCoverage, only []ids.UUID,
) ([]assurance.Subject, error) {
	now := asOf.UTC()
	zone, err := installationZoneTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	args := []any{now.Add(-closePushWindow), now, dealrole.EconomicBuyer, assurance.TypeDealViability}
	arg := func(v any) int { args = append(args, v); return len(args) }
	identities, err := storekit.MailSeatIdentitiesSQL(ctx, tx, arg)
	if err != nil {
		return nil, err
	}
	byOwner, err := mailCoverageByOwner(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	byConnection, err := mailCoverageByConnection(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	mailCovered := dealMailCovered(sourceChecked(coverage, sourceMail), byOwner, byConnection)
	query := assuranceSubjectsQuery(now, identities, only, arg)
	var subjects []assurance.Subject
	// Every deal read asks this for its win chance. Its row scope takes longer
	// to plan than one deal takes to read, so it keeps its generic plan.
	err = database.ReuseGenericPlansTx(ctx, tx, func() error {
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("compose: reading the deals to check: %w", err)
		}
		subjects, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (assurance.Subject, error) {
			return scanAssuranceSubject(row, now, zone, mailCovered)
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	threshold, err := identity.ForecastLikelyThresholdTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := countUnmetCriteria(ctx, tx, subjects); err != nil {
		return nil, err
	}
	for i := range subjects {
		subjects[i].Likely = subjects[i].WinProbability >= threshold
	}
	return subjects, nil
}

// countUnmetCriteria asks the deals module, so assurance and the deal's
// checklist answer alike.
func countUnmetCriteria(ctx context.Context, tx pgx.Tx, subjects []assurance.Subject) error {
	dealIDs := make([]ids.UUID, len(subjects))
	for i, subject := range subjects {
		id, err := ids.Parse(subject.DealID)
		if err != nil {
			return fmt.Errorf("compose: a subject deal id %q does not parse: %w", subject.DealID, err)
		}
		dealIDs[i] = id
	}
	unmet, err := deals.UnmetRequiredCriteria(ctx, tx, dealIDs)
	if err != nil {
		return err
	}
	for i := range subjects {
		subjects[i].UnmetExitCriteria = unmet[dealIDs[i]]
	}
	return nil
}

func scanAssuranceSubject(
	row pgx.CollectableRow, asOf time.Time, zone *time.Location, mailCovered func(owner *ids.UUID, mailboxes []string) bool,
) (assurance.Subject, error) {
	var out assurance.Subject
	var dealID ids.UUID
	var owner *ids.UUID
	var currency, stage *string
	var stageID *ids.UUID
	var evidence deals.ViabilityInput
	var fingerprint string
	var mailboxes []string
	var progressPrecision *string
	err := row.Scan(&dealID, &owner, &out.AmountMinor, &currency,
		&out.ExpectedClose, &out.CloseProvisional, &out.WinProbability, &stage, &stageID, &out.StageEnteredAt,
		&evidence.CreatedAt, &evidence.CustomerWaitUntil, &evidence.LastCustomerProgressAt, &progressPrecision,
		&evidence.LastCustomerRefusalAt,
		&evidence.ConfirmedMeetingAt, &evidence.EarlierAnswerUntil, &evidence.OpenReview, &fingerprint,
		&out.OfferNetMinor, &out.ContractTotalMinor, &out.CloseDatePushes,
		&out.HasNextStep, &out.HasEconomicBuyer, &mailboxes)
	if err != nil {
		return out, err
	}
	evidence.LastCustomerProgressDateOnly = occurredday.IsStatedDay(progressPrecision)
	out.DealID = dealID.String()
	out.Zone = zone
	if owner != nil {
		out.Owner = owner.String()
	}
	if currency != nil {
		out.Currency = *currency
	}
	if stage != nil {
		out.StageName = *stage
	}
	if stageID != nil {
		out.StageID = stageID.String()
	}
	evidence.ExpectedClose, evidence.CloseProvisional = out.ExpectedClose, out.CloseProvisional
	evidence.HasNextStep, evidence.MailCovered = out.HasNextStep, mailCovered(owner, mailboxes)
	assessed := deals.AssessViability(evidence, asOf, zone)
	out.Viability = &assurance.SubjectViability{
		Outcome: assessed.Outcome, Reasons: assessed.Reasons, SilentDays: assessed.SilentDays,
		Fingerprint: fingerprint, AnsweredUntil: evidence.EarlierAnswerUntil,
	}
	return out, nil
}

// customerProgressSQL admits a row that is the CUSTOMER moving the deal. That is
// a message a contact on it wrote, or a call or meeting with them that kept us
// in touch (relstrength.HadContactSQL). A past meeting counts with no outcome.
// Our own mail, a task, a field edit and a machine's mail never count. Nor do a
// refusal and a hidden or restricted message. An unjudged message counts, because
// every message from before the verdict existed is unjudged. Mail only its
// participants may read counts too, so only the date may leave this read.
func customerProgressSQL(alias, deal, asOf string) string {
	return "(" + auth.ActivityReadableClause(alias) + " AND " + customerProgressAnyAudienceSQL(alias, relstrength.DealProgressSQL(alias, deal), asOf) + ")"
}

// customerProgressAnyAudienceSQL is customerProgressSQL under the evidence clause
// given, hidden messages included: a close errs towards keeping the deal. Only its date may be used.
func customerProgressAnyAudienceSQL(alias, evidence, asOf string) string {
	return "(" + evidence + " AND " + relstrength.DirectionClockSQL(alias, asOf) +
		" AND ((" + customerWroteSQL(alias) + " AND " +
		alias + ".reply_verdict IS DISTINCT FROM '" + activities.ReplyVerdictNegative + "' AND " +
		occurredday.BegunSQL(alias, asOf) + ") OR (" + alias + ".kind IN ('meeting', 'call') AND " +
		relstrength.HadContactSQL(alias, asOf) + " AND " +
		customerOrDealMeetingSQL(alias) + " AND " + occurredday.MeetingTookPlaceSQL(alias, asOf) + ")))"
}

// buyerProgressReader answers the deals module's BuyerProgressReader with the
// forecast check's own reading of the customer moving a deal. A later refusal
// cancels what came before it.
type buyerProgressReader struct{}

func (buyerProgressReader) CustomerMovedSince(ctx context.Context, tx pgx.Tx, dealID ids.DealID, since, now time.Time) (bool, error) {
	var moved bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM activity a JOIN activity_link al ON al.activity_id = a.id
		                WHERE al.deal_id = $1 AND a.archived_at IS NULL
		                  AND `+occurredday.FromSQL("a", "$2::timestamptz")+`
		                  AND `+customerProgressSQL("a", "al.deal_id", "$3")+`
		                  AND NOT EXISTS (SELECT 1 FROM activity refusal
		                                    JOIN activity_link rl ON rl.activity_id = refusal.id
		                                   WHERE rl.deal_id = al.deal_id AND refusal.archived_at IS NULL
		                                     AND `+occurredday.AnswersSQL("refusal", "a")+`
		                                     AND `+customerRefusalSQL("refusal", "rl.deal_id", "$3")+`))`,
		dealID, since, now).Scan(&moved)
	if err != nil {
		return false, fmt.Errorf("compose: reading whether the customer moved the deal: %w", err)
	}
	return moved, nil
}

// customerOrDealMeetingSQL is a meeting or call with a customer, or a meeting
// recorded as held that names no customer. A meeting only colleagues attended is
// neither, whatever record it is filed on. The caller has read it off the deal.
func customerOrDealMeetingSQL(alias string) string {
	return "((" + activities.CustomerMeetingSQL(alias) + " OR (" + alias + ".kind = 'meeting' AND " + meetingoutcome.HeldSQL(alias) + "))" +
		" AND (" + alias + ".kind <> 'meeting' OR NOT " + activities.ColleaguesOnlyMeetingSQL(alias) + "))"
}

// dealMeetingAheadSQL is a meeting still to come that may defer or carry the
// deal, under the evidence clause given. A personal meeting is neither. The
// close passes relstrength.DealKeptOpenSQL, so a meeting nobody judged still
// holds back an automatic loss.
func dealMeetingAheadSQL(alias, evidence, asOf string) string {
	return "(" + relstrength.MeetingAheadSQL(alias, asOf) + " AND " + evidence + ")"
}

// customerRefusalSQL admits a message a contact on the deal wrote that was
// judged a refusal.
func customerRefusalSQL(alias, deal, asOf string) string {
	return "(" + visibleToAllSQL(alias) + " AND " + customerRefusalAnyAudienceSQL(alias, deal, asOf) + ")"
}

// customerRefusalAnyAudienceSQL is customerRefusalSQL over every message.
func customerRefusalAnyAudienceSQL(alias, deal, asOf string) string {
	return "(" + relstrength.DealEvidenceSQL(alias, deal) + " AND " + relstrength.DirectionClockSQL(alias, asOf) + " AND " + customerWroteSQL(alias) + " AND " +
		alias + ".reply_verdict = '" + activities.ReplyVerdictNegative + "' AND " + occurredday.BegunSQL(alias, asOf) + ")"
}

// earlierAnswerSQL is when the newest answer to the retired buyer-silent check
// on the deal runs out, if it has not yet. Its findings close on the first
// night the mail is read, but the answers stay. A deal somebody answered is not
// asked again before its answer ends. The answer was about one silence:
// once the customer moved the deal after it, a later silence is a new one. A
// reminder holds at most as long as any answer may hide a finding. The outcomes
// are literals: a bound outcome reads as a partial-index predicate to the plan
// reuse check.
func earlierAnswerSQL(deal, asOf string, arg func(any) int) string {
	capped := assurance.LiveRemindAtSQL("r", fmt.Sprintf("$%d", arg(assurance.MaxSuppressionDays())))
	return fmt.Sprintf(`(SELECT CASE
		    WHEN EXISTS (SELECT 1 FROM activity pa JOIN activity_link pl ON pl.activity_id = pa.id
		                  WHERE pl.deal_id = %[1]s.id AND pa.archived_at IS NULL
		                    AND NOT %[8]s AND %[7]s) THEN NULL
		    WHEN r.outcome = '%[3]s' AND `+capped+` > %[2]s THEN `+capped+`
		    WHEN r.outcome IN ('%[4]s', '%[5]s') AND r.expires_at > %[2]s THEN r.expires_at END
		  FROM assurance_resolution r
		  JOIN assurance_exception x ON x.id = r.exception_id
		 WHERE x.subject_kind = 'deal' AND x.subject_id = %[1]s.id AND x.type = $%[6]d
		 ORDER BY r.created_at DESC, r.id DESC
		 LIMIT 1)`,
		deal, asOf, assurance.OutcomeRemindLater, assurance.OutcomeValueCorrect,
		assurance.OutcomeNotRelevant, arg(assurance.TypeBuyerSilent), customerProgressSQL("pa", "pl.deal_id", asOf),
		occurredday.BegunSQL("pa", "r.created_at"))
}

// assuranceSubjectsQuery is the statement assuranceSubjects runs. Rendered
// apart so a test can read which tables the check reads.
func assuranceSubjectsQuery(now time.Time, identities string, only []ids.UUID, arg func(any) int) string {
	// A task the product filed itself asks for a next step; it is not one.
	humanTask := activities.CurrentTaskClauseToLineOnly("a", now, identities, arg) +
		" AND a.origin <> '" + activities.OriginSystemRemediation + "'"
	return fmt.Sprintf(assuranceSubjectsSQL, humanTask,
		customerProgressSQL("a", "al.deal_id", "$2"), dealMeetingAheadSQL("a", relstrength.DealProgressSQL("a", "al.deal_id"), "$2"),
		viabilityFingerprintSQL("d"), customerRefusalSQL("a", "al.deal_id", "$2"), visibleToAllSQL("a"),
		earlierAnswerSQL("d", "$2", arg), onlyDealSQL(only, arg),
		// A date an import moved is the source system's history, not a push.
		storekit.AuditNotFromAnImport("au"), dealMailboxesSQL("d"), dealseat.CurrentSQL("r"),
		dealrole.RecordedSQL("r.role"))
}

// onlyDealSQL narrows the read to the deals in only, or not at all when only is
// nil. An empty, non-nil list reads no deal.
func onlyDealSQL(only []ids.UUID, arg func(any) int) string {
	if only == nil {
		return ""
	}
	return fmt.Sprintf(" AND d.id = ANY($%d)", arg(only))
}

func visibleToAllSQL(alias string) string { return relstrength.VisibleToAllSQL(alias) }

// customerWroteSQL is a message one of the deal's contacts wrote.
func customerWroteSQL(alias string) string {
	return "EXISTS (SELECT 1 FROM (SELECT cp.contact_id FROM activity_participant cp WHERE cp.activity_id = " +
		alias + ".id UNION SELECT cl.contact_id FROM activity_link cl WHERE cl.activity_id = " + alias +
		".id) who WHERE who.contact_id IS NOT NULL AND " + relstrength.TheyWroteSQL("who.contact_id", alias) + ")"
}

// sourceChecked reports whether the run read one source on time.
func sourceChecked(coverage []assurance.SourceCoverage, source string) bool {
	for _, c := range coverage {
		if c.Source == source {
			return c.State == assurance.CoverageChecked
		}
	}
	return false
}

// AssuranceCoverage answers which sources the run could reach.
//
// A source it cannot read is reported as unreachable rather than skipped: a run
// that silently omitted the mailbox would look identical to one that read it
// and found nothing, and the readiness rule reads absence as "we do not know"
// precisely so this cannot happen quietly.
func AssuranceCoverage(ctx context.Context, tx pgx.Tx, now time.Time) []assurance.SourceCoverage {
	return []assurance.SourceCoverage{
		mailCoverage(ctx, tx, now),
		offerCoverage(now),
	}
}

// offerCoverage reports the native offers table.
//
// Always checked: the table lives in the same database as the run, so if this
// code executes at all the source was readable. It used to grade the table by
// its newest row's age, which reported "checked and found no offer" — an
// ordinary fact about most installations — as the source being unavailable.
func offerCoverage(now time.Time) assurance.SourceCoverage {
	return assurance.SourceCoverage{
		Source: "offers", State: assurance.CoverageChecked, CheckedThrough: &now,
	}
}

// staleAfter is how far behind a source may fall before a run should stop
// claiming to have checked it.
//
// Two days rather than one: a connector that ran yesterday evening and has not
// run today is normal, and a threshold that called that stale would report
// checks_incomplete every morning until somebody stopped reading the word.
const staleAfter = 48 * time.Hour
