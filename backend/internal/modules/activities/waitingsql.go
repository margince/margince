// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The eligibility query behind "who is waiting", as ONE statement.
//
// Its own file because it is the thing three callers share and must never fork:
// the Worklist's workspace-wide read, the entity-scoped list filter, and the
// hidden-backlog guardrail. Whether a reply is owed at all is owedSQL in
// answered.go; every queue rule on top of it lives here — the horizon, the
// sales-link requirement, the colleague domains, the live-record predicates —
// and a caller restating any of them would be a second answer to one
// question, wrong the first time either copy was edited.
//
// waiting.go holds what READS it; this holds what it says.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/capturekind"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/relationshipmark"
)

// waitingContactRank orders the contacts one message is filed under so the
// waiting row names who wrote it: the sender's own contact, then a contact that
// is no seat's record, then any other. The contact pick and the owner walk both
// sort by it, so the owner named is the named contact's.
func waitingContactRank(contact string) string {
	return `CASE WHEN ` + contact + ` = sender.contact_id THEN 0
	   WHEN EXISTS (SELECT 1 FROM contact_email seat_mail
	         JOIN app_user seat ON lower(seat.email) = seat_mail.email
	        WHERE seat_mail.contact_id = ` + contact + ` AND seat_mail.archived_at IS NULL) THEN 2
	   ELSE 1 END`
}

// filedUnderALiveContactSQL drops a message once every contact the reader can
// see it filed under is archived; a restore brings it back. The links are
// aliased wl and gated by the visibility clause in slot 3. So a contact the
// reader may not see never decides whether the row shows. It tests one message,
// so it runs before the cap like every other rule. No hidden figure counts it,
// as none counts an archived message.
const filedUnderALiveContactSQL = `(NOT EXISTS (SELECT 1 FROM activity_link wl
	         WHERE wl.activity_id = a.id AND wl.contact_id IS NOT NULL AND (%[3]s) OFFSET 0)
	     OR EXISTS (SELECT 1 FROM (SELECT wl.contact_id FROM activity_link wl
	                                WHERE wl.activity_id = a.id AND wl.contact_id IS NOT NULL AND (%[3]s) OFFSET 0) wl
	         CROSS JOIN LATERAL (SELECT liveContact.archived_at FROM contact liveContact
	                              WHERE liveContact.id = wl.contact_id OFFSET 0) liveContact
	        WHERE liveContact.archived_at IS NULL))`

// withinWaitingHorizonSQL is whether message a is young enough for the queue.
// Age retires every wait unless a human kept the request; old mail stays on the
// timeline. requestOpenSQL, as owedSQL is the one relaxable not-sales gate.
// Written as `(young OR held) AND (young OR open)`, which equals
// `young OR (held AND open)`. The first half has no per-message subquery, so
// Postgres tests it first and old mail never reaches the settlement subqueries.
func withinWaitingHorizonSQL(asOf, days string) string {
	young := waitingYoungSQL(asOf, days)
	return `((` + young + ` OR ` + heldRequestSQL() + `)
	   AND (` + young + ` OR (` + requestOpenSQL + `)))`
}

// waitingYoungSQL is whether message a arrived inside the horizon.
func waitingYoungSQL(asOf, days string) string {
	return occurredday.FromSQL("a", asOf+` - make_interval(days => `+days+`)`)
}

// waitingSelectSQL draws one waiting row per message the caller's clause names.
// Every statement of the queue shares it, so a row reads alike on each.
var waitingSelectSQL = `
	SELECT a.id, a.kind, COALESCE(a.subject, ''),
	       COALESCE((array_agg(sender.address ORDER BY sender.address)
	                 FILTER (WHERE sender.address IS NOT NULL))[1], ''),
	       a.occurred_at,
	       -- One row per message however many records it is filed under, and
	       -- the contact it names is the one who WROTE: a message is filed under
	       -- every participant with a record, the recipient seat included, and
	       -- naming the recipient would open the rep's own record as the buyer.
	       -- waitingContactRank orders the sender first, then contacts that are
	       -- nobody's seat, then the rest; text order breaks ties, so the pick is
	       -- STABLE across reads. A live contact goes before an archived one,
	       -- because a reply from the row would open a record nobody can.
	       COALESCE((array_agg(wl.contact_id ORDER BY ownerContact.archived_at IS NULL DESC,
	                           ` + waitingContactRank("wl.contact_id") + `, wl.contact_id::text)
	                 FILTER (WHERE wl.contact_id IS NOT NULL))[1],
	                '00000000-0000-0000-0000-000000000000'::uuid),
	       COALESCE((array_agg(wl.company_id ORDER BY wl.company_id::text)
	                 FILTER (WHERE wl.company_id IS NOT NULL))[1],
	                '00000000-0000-0000-0000-000000000000'::uuid),
	       COALESCE((array_agg(wl.deal_id ORDER BY wl.deal_id::text)
	                 FILTER (WHERE wl.deal_id IS NOT NULL))[1],
	                '00000000-0000-0000-0000-000000000000'::uuid),
	       -- Whether an open deal this reader can SEE is on this thread, which
	       -- is what lets a long wait with money on it stay in the day.
	       --
	       -- Off the visibility-gated join, like every record id above it. Read
	       -- off an ungated one it would answer "a deal exists" rather than "you
	       -- can see a deal", and a reader would learn the first by watching a
	       -- row they can see decline to go stale.
	       bool_or(openDeal.id IS NOT NULL),
	       -- WHO owes the reply, first owner found down the precedence: deal,
	       -- lead, contact, company.
	       --
	       -- COALESCE over four aggregates rather than four correlated
	       -- subqueries: the links are already joined and grouped here, so this
	       -- costs the group it is already paying for.
	       --
	       -- ORDERED BY THE RECORD's id, not by the owner's, and that is the
	       -- whole correctness of it. A message may be filed under two deals —
	       -- uq_activity_link is keyed on (activity, type, id), so a second deal
	       -- link is a legal row — and ordering by owner_id picks the smallest
	       -- OWNER across both. That owner need not own the deal this same query
	       -- reports: the row would name deal D1 and bill its wait to the contact
	       -- who owns D2. Ordering by the record id makes each arm walk its links
	       -- in the SAME order the record ids above are picked in.
	       --
	       -- The unowned links are skipped rather than ending the walk, so a
	       -- message on an unowned deal and an owned one is answered by the owner
	       -- who exists. That is deliberately not the same pick as DealID, which
	       -- names the first deal owned or not: the two answer different
	       -- questions — what is this about, and who owes the reply — and the
	       -- struct's own comment says they may differ. What they may NOT do is
	       -- name an owner of some third record, which is what ordering by owner
	       -- id allowed.
	       --
	       -- Every arm reads through wl, the VISIBILITY-GATED link join. An
	       -- owner off an ungated join would name who owns a record this reader
	       -- may not open.
	       -- Whether this workspace has ever written on this thread before the
	       -- message arrived. It is REPORTED, never used to exclude: a client
	       -- that strips References gives each message its own thread key, and
	       -- an exclusion would then hard-drop a live customer with nothing on
	       -- screen to say so. The caller demotes what it cannot prove instead,
	       -- so the cost of being wrong is a scroll rather than a lost sale.
	       --
	       -- Ungated on purpose, like the sales-link arm it sits beside:
	       -- eligibility that depended on the reader would make the same message
	       -- engaged for one colleague and cold for another.
	       -- The classifier's answer, or empty when nobody has judged this
	       -- message. Uncertain intent remains reviewable without claiming priority.
	       -- An asks_us that does not stand reads as unjudged.
	       CASE WHEN coalesce(` + storekit.AsksUsClause("a") + `, false) THEN '` + OwedVerdictAsksUs + `'
	            WHEN a.owed_verdict = '` + OwedVerdictInformsUs + `' THEN '` + OwedVerdictInformsUs + `'
	            ELSE '' END, coalesce(` + capturekind.SQL("a.capture_label") + `, ''),
	       -- Whether every header recipient names somebody OTHER than the
	       -- reader — a thread they can see because it reached their mailbox,
	       -- addressed to a colleague.
	       --
	       -- Read against the reader's OWN addresses, and it has to be, because
	       -- neither participant row answers it alone. Capture stamps the
	       -- mailbox owner with a user_id and no address, which says the mail
	       -- arrived here rather than who it was written to; and mailmap's
	       -- otherParties deliberately DROPS the owner's own address from the
	       -- header list, so their name is never among the address-bearing
	       -- rows even when the sender wrote to them directly.
	       --
	       -- So the question is asked the other way round: is there an
	       -- address-bearing recipient, and is NONE of them this reader? That
	       -- is true exactly when the mail was written to somebody else.
	       --
	       -- An EMPTY address list answers false, like the colleague-domain
	       -- rule and for the same reason: a reader whose own addresses cannot
	       -- be resolved must not have every waiting customer quietly demoted.
	       --
	       -- REPORTED, never used to exclude. The caller demotes what it
	       -- cannot prove.
	       (coalesce(array_length(%[16]s::text[], 1), 0) > 0
	        AND EXISTS (
	          SELECT 1 FROM activity_participant anyTo
	           WHERE anyTo.activity_id = a.id AND anyTo.role = 'to'
	             AND coalesce(anyTo.address, '') <> '')
	        AND NOT EXISTS (
	          SELECT 1 FROM activity_participant addressed
	           WHERE addressed.activity_id = a.id AND addressed.role = 'to'
	             AND lower(addressed.address) = ANY(%[16]s::text[]))),
	       EXISTS (
	         SELECT 1 FROM activity ours
	          WHERE ours.thread_key = a.thread_key
	            AND ours.kind = a.kind
	            AND ours.channel_provider IS NOT DISTINCT FROM a.channel_provider
	            AND ours.direction = 'outbound'
	            AND ours.archived_at IS NULL
	            -- Not an answer (occurredday.AnswersSQL): it only ranks the row, so id order may break a tie.
	            AND (ours.occurred_at, ours.id) < (a.occurred_at, a.id)),
	       COALESCE(
	         (array_agg(ownerDeal.owner_id ORDER BY ownerDeal.id::text)
	          FILTER (WHERE ownerDeal.owner_id IS NOT NULL))[1],
	         (array_agg(ownerLead.owner_id ORDER BY ownerLead.id::text)
	          FILTER (WHERE ownerLead.owner_id IS NOT NULL))[1],
	         (array_agg(ownerContact.owner_id ORDER BY ` + waitingContactRank("ownerContact.id") + `, ownerContact.id::text)
	          FILTER (WHERE ownerContact.owner_id IS NOT NULL AND ownerContact.archived_at IS NULL))[1],
	         (array_agg(ownerCompany.owner_id ORDER BY ownerCompany.id::text)
	          FILTER (WHERE ownerCompany.owner_id IS NOT NULL))[1],
	         '00000000-0000-0000-0000-000000000000'::uuid),
	       bool_or(ownerDeal.id IS NOT NULL OR ownerLead.id IS NOT NULL
	         OR (ownerContact.id IS NOT NULL AND ownerContact.archived_at IS NULL)
	         OR ownerCompany.id IS NOT NULL)
	       AND count(DISTINCT wl.id) FILTER (WHERE wl.entity_type IN ('deal','lead','contact','company'))
	         = (SELECT count(*) FROM activity_link allOwnerLinks WHERE allOwnerLinks.activity_id=a.id
	             AND allOwnerLinks.entity_type IN ('deal','lead','contact','company')),
	       -- Whether this message belongs to a conversation at all.
	       --
	       -- Two of the three things a rep may do with a waiting row are keyed
	       -- on the thread: dismissing it workspace-wide judges the THREAD, and
	       -- snoozing until a reply wakes on a later message with the same
	       -- thread_key. A row without one can do neither, so the caller must
	       -- know before it offers them.
	       a.thread_key IS NOT NULL AND a.thread_key <> '',
	       -- Which conversation, so a caller can show one card per
	       -- conversation; '' for a message that belongs to none.
	       coalesce(a.thread_key, ''), coalesce(a.channel_provider, ''),
	       ` + bookedMeetingSQL("$%[1]d", "%[19]s") + `,
	       ` + strangerMailSQL + `,
	       a.sender_is_machine,
	       -- Slot 23 is withheldColumns: whether no model will judge a, and who
	       -- of ours wrote on its thread first.
	       %[23]s
	  FROM activity a
	  -- Fenced as readableLinksJoinSQL fences its links. Not that helper: slot 3's clause also serves filedUnderALiveContactSQL.
	  LEFT JOIN LATERAL (SELECT wl.id, wl.entity_type, wl.contact_id, wl.company_id, wl.deal_id, wl.lead_id
	                       FROM activity_link wl WHERE wl.activity_id = a.id AND (%[3]s) OFFSET 0) wl ON true
	  -- Who wrote. The sender participant is where capture records the address,
	  -- and it is the only evidence at this level that tells a contact apart
	  -- from a notification service.
	  LEFT JOIN activity_participant sender
	         ON sender.activity_id = a.id AND sender.role = 'from'
	  LEFT JOIN deal openDeal ON openDeal.id = wl.deal_id
	                         AND %[8]s
	  -- The ownership walk, all four off the gated link join above. Each is a
	  -- lateral keyed on its link, fenced by OFFSET 0: flattened into joins, the
	  -- planner under-counted the candidates and rescanned whole tables per row.
	  LEFT JOIN LATERAL (SELECT ownerDeal.id, ownerDeal.owner_id FROM deal ownerDeal
	                    WHERE ownerDeal.id = wl.deal_id OFFSET 0) ownerDeal ON true
	  LEFT JOIN LATERAL (SELECT ownerLead.id, ownerLead.owner_id FROM lead ownerLead
	                    WHERE ownerLead.id = wl.lead_id OFFSET 0) ownerLead ON true
	  LEFT JOIN LATERAL (SELECT ownerContact.id, ownerContact.owner_id, ownerContact.archived_at FROM contact ownerContact
	                    WHERE ownerContact.id = wl.contact_id OFFSET 0) ownerContact ON true
	  LEFT JOIN LATERAL (SELECT ownerCompany.id, ownerCompany.owner_id FROM company ownerCompany
	                    WHERE ownerCompany.id = wl.company_id OFFSET 0) ownerCompany ON true`

// waitingEligibleSQL selects the messages the queue admits: owedSQL narrowed by
// the queue's own rules, the horizon, sales link, colleagues and the reader's
// set-asides. Requests survive replies and closed deals until explicit
// resolution, and age only while a human holds them. Every rule that hides a
// row owed a reply has a figure in hiddenbacklog.go. Each rule reads one
// message, so a caller's cap or count runs over what it admits.
var waitingEligibleSQL = `SELECT a.id ` + waitingEligibleFromSQL

const waitingInboundSQL = `a.kind IN ('email', 'message')
	   AND a.direction = 'inbound'
	   AND a.archived_at IS NULL`

const incomingReplySQL = `back.direction = 'inbound'`

// A visible reminder can stand in for the mail even when somebody else
// holds it. The full waiting query has the scope needed to check this.
var otherHolderSQL = `$%[9]d = '00000000-0000-0000-0000-000000000000'::uuid
	OR (` + auth.WorkspaceAudienceSQL("request_task") + ` AND request_task.restricted_at IS NULL AND (%[22]s))
	OR ` + storekit.HumanWroteActivityClause("request_task")

func withoutRequestTaskSQL(reader, otherHolder string) string {
	return `NOT EXISTS (SELECT 1 FROM activity request_task
	     WHERE request_task.source_system = '` + EmailRequestTaskSource + `'
	       AND request_task.source_activity_id = a.id
	       AND (request_task.is_done OR (request_task.archived_at IS NULL
	         AND (request_task.assignee_id = ` + reader + ` OR ` + otherHolder + `))))`
}

// ConfirmedMailCoveredSQL lets Home skip the queue only when no visible
// request could still need a card. Filing on a deal alone proves nothing.
func ConfirmedMailCoveredSQL(ctx context.Context, reader ids.UUID, arg func(any) int) (string, error) {
	if !auth.ReadGranted(ctx, "activity") {
		return "true", nil
	}
	content, err := auth.ActivityMessageContentClause(ctx, "a", arg)
	if err != nil {
		return "", err
	}
	uncovered := withoutRequestTaskSQL(fmt.Sprintf("$%d", arg(reader)), "false")
	return `NOT EXISTS (SELECT FROM activity a WHERE ` + waitingInboundSQL + `
		AND ` + storekit.AsksUsClause("a") + ` AND ` + uncovered + ` AND (` + content + `))`, nil
}

// waitingEligibleFromSQL is waitingEligibleSQL past its select list, so a
// caller can draw other columns of the same messages.
var waitingEligibleFromSQL = `FROM activity a
	 WHERE ` + waitingInboundSQL + `
	   AND ` + occurredday.BegunSQL("a", "$%[1]d::timestamptz") + `
	   AND %[2]s
	   -- Entity narrowing goes HERE, before WaitingScanCap's LIMIT below: a
	   -- record's own wait can sit outside the oldest WaitingScanCap threads
	   -- workspace-wide, and narrowing after the cap would report nothing
	   -- waiting on the very record this asks about. "TRUE" for the
	   -- workspace-wide Worklist read.
	   AND (%[10]s)
	   -- A message with no thread key is judged by the rules below like any
	   -- other, rather than being required to carry request evidence first.
	   --
	   -- The evidence it was asked for is evidence this queue PRODUCES. The
	   -- owed-verdict pass reads its backlog from this query narrowed to
	   -- unjudged rows, so a row excluded here is never judged, never gains a
	   -- verdict, and is excluded again on the next pass — the exclusion fed
	   -- itself. A client wrote "Dienstag 14 Uhr würde bei uns passen", the
	   -- deal card said "Their move. Nobody here is owed an answer.", and no
	   -- pass could ever reach the message to disagree.
	   --
	   -- Nothing is loosened by admitting it. owedSQL compares thread keys
	   -- with plain equality and never NULL-matches them, so a threadless row
	   -- is answered only by a reply to its sender or a call or meeting with
	   -- them; the machine and colleague rules sit above the scan cap and still
	   -- apply.
	   AND ` + withoutRequestTaskSQL("$%[9]d", otherHolderSQL) + `
	   AND ` + withinWaitingHorizonSQL("$%[1]d", "%[5]d") + `
	   -- A SALES link, or it is not this queue's business.
	   --
	   -- The rule that was missing: this read used to answer "somebody wrote and
	   -- nobody replied", which is true of a rep's dentist. Unanswered is a fact
	   -- about a mailbox; waiting is a fact about a customer, and only a link to
	   -- a record the workspace sells to tells the two apart.
	   --
	   -- Its own EXISTS rather than a predicate on the wl join above, because
	   -- that join is filtered by what the reader may SEE. Qualifying through it
	   -- would make eligibility depend on the reader, so the same message would
	   -- be work for one colleague and personal mail for another.
	   AND (%[12]s OR ` + salesLinkSQL("a", `((sales.contact_id IS NOT NULL AND EXISTS (
	                    SELECT 1 FROM contact sc WHERE sc.id = sales.contact_id AND `+relationshipmark.NotMarkedSQL("sc")+`))
	              OR sales.company_id IS NOT NULL
	              OR EXISTS (SELECT 1 FROM deal d
	                          WHERE d.id = sales.deal_id AND ( %[6]s OR (d.archived_at IS NULL AND (`+requestCandidateSQL+`))))
	              OR EXISTS (SELECT 1 FROM lead ld
	                          WHERE ld.id = sales.lead_id AND ( %[7]s OR (ld.archived_at IS NULL AND (`+requestCandidateSQL+`)))))`) + `)
	   -- A COLLEAGUE is not a customer waiting.
	   --
	   -- Our own domains are read through the seam that owns them and passed in
	   -- as a list, so the test runs here rather than over the rows that came
	   -- back: after the cap, two hundred internal threads fill the scan and
	   -- push a real customer past it — the same reason every rule above is
	   -- ordered where it is.
	   --
	   -- An EMPTY list admits everyone. A deployment that cannot say which
	   -- domains are its own must not guess: a queue with colleagues in it is a
	   -- visible annoyance, and a queue that dropped a customer whose domain
	   -- merely resembles ours is the silent failure this file exists to avoid.
	   --
	   -- Matched on the address's domain, and on a subdomain of one of ours, the
	   -- way the seam's own set does — mail from a departmental host is still
	   -- from a colleague.
	   AND (%[13]s OR NOT ` + ownDomainSenderAtSQL("a", "%[14]s") + `)
	   -- Mail a reply already settled stops here, ahead of the dearer rules
	   -- below, unless it still holds a request; that test reads activity and
	   -- audit_log. owedSQL asks the same again.
	   AND ` + settledOrIntendedSQL("$%[1]d") + `
	   -- Owed a reply at all, before the cap like every rule above. The
	   -- obvious machine senders go here: two hundred notification threads
	   -- must not fill the scan and push a real customer past it. The
	   -- not-sales judgement is keyed on the THREAD, so the next issue of a
	   -- newsletter somebody recognised does not arrive as fresh work. Slots 11
	   -- and 17 relax the not-sales and informs_us judgements for their hidden
	   -- figures.
	   AND ` + owedSQL("$%[1]d", "%[11]s", "%[17]s", "%[21]s") + `
	   -- Set aside by THIS reader, and only this reader.
	   --
	   -- Judged against the row's CURRENT state rather than against what it was
	   -- at asOf: there is no set_at comparison here, so a judgement made after
	   -- the instant this page was read at still hides its row. In production
	   -- asOf is now() at the top of the same assembly, so the window is
	   -- milliseconds wide and hiding a message somebody just set aside is the
	   -- answer a reader wants. A caller replaying a HISTORICAL instant would
	   -- get today's judgements over that day's messages, and nothing does.
	   --
	   -- A snooze lifts on whatever it named: its own moment, the counterparty
	   -- writing back, or a meeting being over. not_mine lifts when the linked
	   -- record changes hands, through the re-arm in notmineownership.go, which
	   -- deletes the state row. handled lifts only by undo; the customer's next
	   -- message is a new row with no state.
	   AND (%[20]s OR NOT ` + readerSetAsideSQL("$%[9]d", "%[15]s") + `)
		   AND ` + relationshipmark.SenderMayRaiseWorkSQL("a") + `
           AND ` + filedUnderALiveContactSQL + ` %[18]s`

// waitingGroupSQL folds the joined links back to one row per message.
const waitingGroupSQL = `
	 GROUP BY a.id, a.kind, a.subject, a.occurred_at`

// waitingRepliesSQL is one page of the queue, newest first. The cap is taken
// over the messages before any link is joined, so Postgres stops at the cap.
// An ARRAY, built once, so the primary key fetches the capped set. As a join
// or an IN, the planner joined the whole table first and filtered afterwards.
//
// The horizon's two arms are capped apart and merged (waitingCappedArmsSQL).
var waitingRepliesSQL = waitingSelectSQL + `
	 WHERE a.id = ANY (ARRAY(` + waitingCappedArmsSQL + `))` + waitingGroupSQL + `
	 ORDER BY a.occurred_at DESC, a.id DESC`

// waitingCappedArmsSQL is the newest eligible messages up to the cap. Its arms
// are young mail and held requests past the horizon, which no row is in both.
// Apart, young mail walks the date index newest first and stops at the cap.
// Together, the `OR` with the held ids needs a bitmap that judges every message.
// `NOT MATERIALIZED` inlines the eligibility into each arm, so the statement
// carries its text once.
var waitingCappedArmsSQL = `WITH eligible AS NOT MATERIALIZED (
	 SELECT a.id, a.occurred_at, ` + waitingYoungSQL("$%[1]d::timestamptz", "%[5]d") + ` AS young ` + waitingEligibleFromSQL + `)
	 SELECT capped.id FROM (
	   (SELECT eligible.id, eligible.occurred_at FROM eligible WHERE eligible.young
	     ORDER BY eligible.occurred_at DESC, eligible.id DESC LIMIT %[4]s)
	   UNION ALL
	   (SELECT eligible.id, eligible.occurred_at FROM eligible
	     WHERE eligible.id = ANY (` + heldRequestIDsSQL() + `) AND eligible.young IS NOT TRUE
	     ORDER BY eligible.occurred_at DESC, eligible.id DESC LIMIT %[4]s)
	 ) capped
	 -- NEWEST first, which is the opposite of how the rows are then shown.
	 --
	 -- The cap has to spend its budget on the rows most likely to matter, and
	 -- those are the recent ones: a wait inside a day is urgent, and one past a
	 -- fortnight without an open deal is demoted by the caller the moment it
	 -- arrives. Taking the OLDEST two hundred spent the entire scan on rows
	 -- headed for the bottom of the page and cut the urgent ones before anybody
	 -- saw them — the queue would report nobody waiting on the day it was most
	 -- wrong.
	 --
	 -- The caller sorts oldest-first for display, so what a reader sees is
	 -- unchanged. This decides only WHICH waits survive the bound.
	 --
	 -- Slot 18 is the keyset continuation, empty on the first page. The
	 -- caller folds conversations and drops sending systems after the cap, so
	 -- it asks for another page when too much of one went. The cap bounds ONE
	 -- page; the caller bounds how many it will ask for.
	 ORDER BY capped.occurred_at DESC, capped.id DESC LIMIT %[4]s`

func waitingLimitSQL(arg func(any) int, limit int) string {
	return fmt.Sprintf("$%d", arg(limit))
}

// Outside a generic-plan snapshot, the waiting walk needs its bound values to
// stop at the cap. Within one, the stable named statement keeps its plan.
func planEachBind(ctx context.Context, args []any) []any {
	if database.GenericPlansEnabled(ctx) {
		return args
	}
	return append([]any{pgx.QueryExecModeDescribeExec}, args...)
}

// listPlanArgs keeps no plan for an activity list, unless its reads reuse
// generic plans. The list has many filter shapes, so a connection rarely
// repeats one often enough to reuse its plan. Each kept plan would still hold
// megabytes until the connection closes.
func listPlanArgs(ctx context.Context, in ListActivitiesInput, args []any) []any {
	if in.KeepPlan && in.WaitingReplyAsOf == nil {
		return args
	}
	return planEachBind(ctx, args)
}

// readerSetAsideSQL is whether one reader has set message `a` aside: marked it
// not theirs or handled, or snoozed it and the snooze has not lifted.
//
// Every read that hides set-aside work embeds this, so a new reader state is
// added in one place. TestEveryReaderSetAsideReadIsTheSharedPredicate in
// backend/gates holds that no other statement filters on the table.
//
// reader is the SQL naming the reader, and wake a messageSnoozeLiftedSQL.
func readerSetAsideSQL(reader, wake string) string {
	return `EXISTS (SELECT 1 FROM activity_reader_state mine
	          WHERE mine.activity_id = a.id AND mine.reader_id = ` + reader + `
	            AND (mine.state IN ('` + stateNotMine + `', '` + stateHandled + `')
	              OR (mine.state = '` + stateSnoozed + `' AND NOT ` + wake + `)))`
}

// messageSnoozeLiftedSQL is whether a reader's snooze on one waiting message is
// over, as a boolean expression the waiting query embeds.
//
// The three conditions and the two columns are the same ones the brief's queue
// uses, and the answer is deliberately NOT shared with it: what "they replied"
// means differs. A brief item waits on a DEAL, so any inbound linked to that
// deal answers it. A waiting message waits on a CONVERSATION, so only a newer
// inbound on the same thread does — an unrelated mail from the same customer
// about a different subject is not the reply the rep was waiting for.
//
// asOf is the instant to judge against; it is the caller's own placeholder, and
// every other term here is a fixed column reference.
// The content gate is taken as a fragment the caller renders for the `back`
// alias, exactly as it renders one for `a`. Without it a reply the reader may
// not see would still lift their snooze, and the row reappearing on their day
// is itself the disclosure that it arrived.
func messageSnoozeLiftedSQL(asOf, backContent string) string {
	return fmt.Sprintf(`(CASE mine.reopen_on
		WHEN 'time' THEN %[7]s <= %[1]s
		-- The same thread identity the waiting query matches replies by: key
		-- alone shares a namespace across kinds and providers, so a crafted
		-- References header could otherwise lift a snooze on a conversation
		-- the sender has nothing to do with.
		WHEN 'reply' THEN EXISTS (
			SELECT 1 FROM activity back
			WHERE %[6]s
			  AND %[3]s
			  AND `+incomingReplySQL+`
			  AND back.occurred_at > mine.set_at -- occurred_at raw: since the item was set down, a window's lower edge
			  AND %[5]s)
		-- The rule the brief's queue applies (storekit.MeetingIsOverSQL), and
		-- kind = 'meeting' is what makes reopen_ref mean a meeting rather than
		-- any activity id.
		WHEN 'meeting' THEN EXISTS (
			SELECT 1 FROM activity m
			WHERE m.id = mine.reopen_ref AND m.kind = '%[2]s'
			  AND %[4]s)
		ELSE false
	END)`, asOf, KindMeeting, backContent, storekit.MeetingIsOverSQL("m", asOf), occurredday.BegunSQL("back", asOf),
		correspondence.ThreadSQL("back", "a"), storekit.IntentInstantColumnSQL("mine", "snoozed", "snoozed_until"))
}
