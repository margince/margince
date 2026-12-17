// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/employment"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// AwaitingReplyLookbackDays is how long past its follow-up window a sent
// message is still followed up on. Past it the conversation belongs to the
// record's timeline, the same fortnight the worklist's other reminders keep.
const AwaitingReplyLookbackDays = 14

// ImportedHistorySQL is the test that an activity on alias a came from an
// import. A reminder to follow up is about what happened lately. An import
// brings history that may fall inside the lookback though nobody acted on it
// in this CRM. The importer's namespace is reserved, so no live write carries it.
const ImportedHistorySQL = "starts_with(COALESCE(a.source_system, ''), '" + provenance.ReservedSourceSystemPrefix + "')"

// AwaitingReplyScanCap bounds one read. Newest first, so the cap drops the
// oldest reminders, which are the closest to aging out anyway.
const AwaitingReplyScanCap = 200

// AwaitingReply is one message the reader sent that nobody has answered.
type AwaitingReply struct {
	DirectCommitment bool
	CalendarReminder bool
	ActivityID       ids.UUID
	Subject          string
	ThreadKey        string
	SentAt           time.Time
	ContactID        ids.UUID
	CompanyID        ids.UUID
	DealID           ids.UUID
	// Recipients is who a meeting follow-up goes to, best first; ContactID is
	// the first of them. Empty on a sent message.
	Recipients []ids.UUID
	// Precision is how to read SentAt: a logged day email or a meeting dated
	// only by day names its date, not a moment.
	Precision string
}

// AwaitingReplies answers which messages the reader sent that are still the
// last word with their customer. Each was sent at least the follow-up window
// before asOf, inside the lookback. It also returns the window it applied.
func (s *Store) AwaitingReplies(ctx context.Context, asOf time.Time) ([]AwaitingReply, int, error) {
	return s.readAwaitingReplies(ctx, asOf, false)
}

// ReviewFollowUps includes a seller's sent commitments before a contact
// has an account or a deal. The reviewer decides which warrant a reminder.
func (s *Store) ReviewFollowUps(ctx context.Context, asOf time.Time) ([]AwaitingReply, int, error) {
	return s.readAwaitingReplies(ctx, asOf, true)
}

func (s *Store) readAwaitingReplies(ctx context.Context, asOf time.Time, includeCommitments bool) ([]AwaitingReply, int, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, 0, err
	}
	var out []AwaitingReply
	var windowDays int
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		days, err := followUpAfterDays(ctx, tx)
		if err != nil {
			return err
		}
		windowDays = days
		readerAddresses, err := s.readerAddressList(ctx, tx, readerOrNobody(ctx))
		if err != nil {
			return err
		}
		rows, err := s.queryAwaitingReplies(ctx, tx, asOf, days, readerAddresses, includeCommitments)
		if err != nil {
			return err
		}
		out = rows
		return nil
	})
	return out, windowDays, err
}

// customerArms renders the "is this a customer" test, one arm per kind of
// record. An arm over a kind the reader may not read is FALSE. Whether a deal
// is open is the deal's business, and a reminder must not disclose it.
func customerArms(ctx context.Context, openDeal, workingLead string) (string, error) {
	// A literal list, because this read reuses generic plans, which cannot see a
	// bound value.
	engaged := values.EngagedLifecycleSQLList()
	arms := []struct {
		objects []string
		sql     func() string
	}{
		{[]string{"company"}, func() string {
			return `EXISTS (SELECT 1 FROM company co
		    WHERE co.id = sales.company_id AND co.archived_at IS NULL
		      AND co.status IN (` + engaged + `))`
		}},
		{[]string{"company", "relationship"}, func() string {
			return `EXISTS (SELECT 1 FROM relationship job
		    JOIN company co ON co.id = job.company_id
		    WHERE job.contact_id = sales.contact_id AND job.kind = 'employment'
		      AND ` + employment.IsCurrentSQL("job.ended_at") + ` AND co.archived_at IS NULL
		      AND co.status IN (` + engaged + `))`
		}},
		{[]string{"lead"}, func() string {
			return `EXISTS (SELECT 1 FROM lead ld
		    WHERE (ld.id = sales.lead_id OR ld.from_contact_id = sales.contact_id
		           OR ld.promoted_contact_id = sales.contact_id) AND ` + workingLead + `)`
		}},
		{[]string{"deal"}, func() string {
			return `EXISTS (SELECT 1 FROM deal d WHERE d.id = sales.deal_id AND ` + openDeal + `)`
		}},
	}
	rendered := make([]string, 0, len(arms))
	for _, arm := range arms {
		readable, err := mayReadAll(ctx, arm.objects...)
		if err != nil {
			return "", err
		}
		if readable {
			rendered = append(rendered, arm.sql())
		}
	}
	if len(rendered) == 0 {
		return scopeNothing, nil
	}
	return "(" + strings.Join(rendered, " OR ") + ")", nil
}

func mayReadAll(ctx context.Context, objects ...string) (bool, error) {
	for _, object := range objects {
		err := auth.Require(ctx, object, principal.ActionRead)
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
	return true, nil
}

// A follow-up statement first names its candidates, then gates every activity
// it reads once, as followUpReadable. Postgres plans each copy of the content
// gate, and a pooled connection keeps that memory, so each alias tests
// membership instead of carrying a copy.
const (
	followUpCandidates = "follow_up_candidates"
	followUpReadable   = "follow_up_readable"
	followUpHeardSince = "follow_up_heard_since"
)

// followUpGates are the gate fragments both follow-up reads compose, under
// the aliases both statements use.
type followUpGates struct {
	readable, content, later, back, links, customer string
}

// followUpGatesFor gates need: the statement's candidates and every activity
// its later and back aliases may read.
func followUpGatesFor(ctx context.Context, arg func(any) int, need string) (followUpGates, error) {
	var g followUpGates
	var err error
	if g.readable, err = auth.ContentReadableActivitiesSQL(ctx, need, arg); err != nil {
		return g, err
	}
	// The row publishes a message's subject and that nobody answered, both
	// derived from the thread, so it takes the content gate. A later message
	// the reader may not see must not decide anything.
	g.content, g.later, g.back = followUpReadableSQL("a"), followUpReadableSQL("later"), followUpReadableSQL("back")
	if g.links, err = readableLinksJoinSQL(ctx, arg); err != nil {
		return g, err
	}
	g.customer, err = customerArms(ctx, liveRecord(openDealPredicate, "d"), liveRecord(workingLeadPredicate, "ld"))
	return g, err
}

func followUpReadableSQL(alias string) string { return InGatedSetSQL(followUpReadable, alias) }

// InGatedSetSQL tests the activity under alias against set, a statement's one
// gated set of readable ids. Postgres plans each copy of the content gate, and
// a pooled connection keeps that memory, so an alias tests membership instead.
// `IS TRUE` keeps the test a hashed lookup, since Postgres turns only a bare IN
// into a join. As a join it priced the set at a few rows and read all of it
// once per row of the alias. An id is never NULL, so `IS TRUE` changes no answer.
func InGatedSetSQL(set, alias string) string {
	return "(" + alias + ".id IN (SELECT id FROM " + set + ")) IS TRUE"
}

// followUpStatement puts the candidates and the one gated set before body.
func followUpStatement(candidates string, g followUpGates, body string, sets ...string) string {
	with := append([]string{
		followUpCandidates + " AS MATERIALIZED (" + candidates + ")",
		followUpReadable + " AS MATERIALIZED (" + g.readable + ")",
	}, sets...)
	return "WITH " + strings.Join(with, ",\n") + "\n" + body
}

func scanFollowUps(rows pgx.Rows, what string) ([]AwaitingReply, error) {
	defer rows.Close()
	var out []AwaitingReply
	for rows.Next() {
		var r AwaitingReply
		var reminder string
		if err := rows.Scan(&r.ActivityID, &r.Subject, &r.SentAt, &r.ContactID, &r.CompanyID, &r.DealID, &r.Precision, &r.ThreadKey, &r.DirectCommitment, &reminder); err != nil {
			return nil, fmt.Errorf("activities: reading %s: %w", what, err)
		}
		r.CalendarReminder = reminder != "" && CalendarNotice("", r.Subject, reminder)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) queryAwaitingReplies(
	ctx context.Context, tx pgx.Tx, asOf time.Time, windowDays int, readerAddresses []string, includeCommitments bool,
) ([]AwaitingReply, error) {
	query, args, err := awaitingRepliesStatement(ctx, asOf, windowDays, readerAddresses, includeCommitments)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("activities: reading replies the reader is waiting for: %w", err)
	}
	return scanFollowUps(rows, "a reply the reader is waiting for")
}

// awaitingRepliesStatement is the follow-up read of sent mail, newest first,
// holding at most AwaitingReplyScanCap messages.
func awaitingRepliesStatement(
	ctx context.Context, asOf time.Time, windowDays int, readerAddresses []string, includeCommitments bool,
) (string, []any, error) {
	args := []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }
	instant, reader, addresses, window := arg(asOf), arg(readerOrNobody(ctx)), arg(readerAddresses), arg(windowDays)
	g, err := followUpGatesFor(ctx, arg, awaitingNeedSQL())
	if err != nil {
		return "", nil, err
	}
	at := fmt.Sprintf("$%d", instant)
	sentBy := sentByReaderSQL(fmt.Sprintf("$%d", reader), fmt.Sprintf("$%d", addresses))
	customer := salesLinkSQL("a", g.customer)
	direct := scopeNothing
	if includeCommitments {
		direct = "(a.capture_label = 'commitment' AND " + auth.WorkspaceAudienceSQL("a") +
			" AND wl.contact_id IS NOT NULL AND " + recipientAddressedSQL("a", "wl.contact_id", "'to'") + ")"
		customer = "(" + customer + " OR " + direct + ")"
	}
	parts := []any{
		instant, g.content, g.links, addresses, window,
		AwaitingReplyLookbackDays, g.later, relstrength.InteractionCountsSQL("later", at),
		reader, messageSnoozeLiftedSQL(at, g.back),
		customer, AwaitingReplyScanCap, direct,
	}
	return followUpStatement(awaitingCandidatesSQL(at, sentBy, fmt.Sprintf("$%d", window)), g,
		fmt.Sprintf(awaitingRepliesSQL, parts...), fmt.Sprintf(awaitingHeardSinceSQL, parts...)), args, nil
}

// The kinds awaitingTheirAnswerSQL judges. The follow-up lane asks after mail;
// the History badge asks after chat messages too.
const (
	mailKinds         = `'email'`
	conversationKinds = `'email', 'message'`
)

// awaitingTheirAnswerSQL is a mail on alias a the reader sent that still waits
// on the other side, for the badge and the follow-up lane. sentByReader is
// sentByReaderSQL. laterContent gates the later message, so a reply the reader
// may not read decides nothing. A calendar copy asks nobody a question. A
// thread key is chosen by the sender, so a later message counts only when filed
// under the same contact, company or lead. Mail among colleagues never counts.
// Id order picks which of two mails waits. Undelivered mail waits and settles nothing.
func awaitingTheirAnswerSQL(asOf, sentByReader, laterContent, kinds string) string {
	// A chat message statement gates its later rows inline, so a second use of
	// that gate would plan it twice. A meeting answers mail, not a chat.
	answeredByMeeting := ""
	if kinds == mailKinds {
		answeredByMeeting = `
	   AND NOT ` + acceptedMeetingAnswerSQL(laterContent)
	}
	return `(a.kind IN (` + kinds + `)
	   AND a.direction = 'outbound'
	   AND a.archived_at IS NULL
	   AND NOT ` + ImportedHistorySQL + `
	   AND ` + relstrength.WrittenByHumanSQL("a") + `
	   AND NOT ` + calendarCopySQL + `
	   AND ` + sentByReader + `
	   AND NOT ` + undeliveredSQL("a") + `
	   AND NOT EXISTS (SELECT 1 FROM activity later
	                    WHERE later.archived_at IS NULL
	                      AND ` + laterContent + `
	                      AND ` + relstrength.WrittenByHumanSQL("later") + ` AND NOT ` + membersOnlyMailSQL("later") + `
	                      AND a.thread_key IS NOT NULL AND a.thread_key <> ''
	                      AND later.thread_key = a.thread_key
	                      AND later.kind = a.kind
	                      AND later.channel_provider IS NOT DISTINCT FROM a.channel_provider
	                      AND (later.direction = 'inbound' AND NOT ` + occurredday.AnswersSQL("a", "later") + `
	                        OR later.direction IS DISTINCT FROM 'inbound' AND NOT ` + undeliveredSQL("later") + ` AND (later.occurred_at, later.id) > (a.occurred_at, a.id))
	                      AND ` + occurredday.BegunSQL("later", asOf) + `
	                      AND EXISTS (SELECT 1 FROM (SELECT heard.contact_id, heard.company_id, heard.lead_id FROM activity_link heard
	                                                  WHERE heard.activity_id = later.id OFFSET 0) heard
	                                    JOIN (SELECT sent.contact_id, sent.company_id, sent.lead_id FROM activity_link sent
	                                           WHERE sent.activity_id = a.id OFFSET 0) sent
	                                      ON heard.contact_id = sent.contact_id
	                                      OR heard.company_id = sent.company_id OR heard.lead_id = sent.lead_id))` + answeredByMeeting + `)`
}

// acceptedMeetingAnswerSQL is true when every contact the mail on alias a was
// addressed to has accepted a later meeting that is not called off. Accepting
// answers the mail as a reply does, so the mail badge and the Worklist clear
// together. A chat message's move does not take this test. An addressee is a
// contact the To line or counterparty names. Captured mail is linked under
// every participant, so a contact only copied in answers nothing. The mail
// keeps waiting while any addressee has not accepted.
func acceptedMeetingAnswerSQL(laterContent string) string {
	return `(EXISTS (SELECT 1 FROM activity_link sent
	    WHERE sent.activity_id = a.id AND sent.contact_id IS NOT NULL
	      AND ` + recipientAddressedSQL("a", "sent.contact_id", "'to'") + ` OFFSET 0)
	  AND NOT EXISTS (SELECT 1 FROM activity_link sent
	    WHERE sent.activity_id = a.id AND sent.contact_id IS NOT NULL
	      AND ` + recipientAddressedSQL("a", "sent.contact_id", "'to'") + `
	      AND NOT ` + contactAcceptedMeetingSQL("sent.contact_id", laterContent) + ` OFFSET 0))`
}

// contactAcceptedMeetingSQL is true when the contact accepted a meeting that
// is not called off and comes after the mail on alias a. laterContent gates the
// meeting's content.
func contactAcceptedMeetingSQL(contact, laterContent string) string {
	return `EXISTS (SELECT 1 FROM activity_participant guest
	    JOIN activity later ON later.id = guest.activity_id
	   WHERE guest.contact_id = ` + contact + ` AND guest.role = 'attendee' AND guest.response = 'accepted'
	     AND later.kind = 'meeting' AND later.archived_at IS NULL
	     AND ` + relstrength.MeetingNotCalledOffSQL("later") + `
	     AND ` + auth.ParticipantStandsSQL("guest", "later") + `
	     AND (later.occurred_at, later.id) > (a.occurred_at, a.id)
	     AND ` + laterContent + `)`
}

// answerNeedSQL names the activities a waiting-for-them statement reads: the
// candidates, their threads and the meetings their contacts accepted. A
// contact's meetings are read once, from its earliest candidate, as in
// awaitingNeedSQL.
func answerNeedSQL(candidates string) string {
	return threadNeedSQL(candidates) + `
	 UNION SELECT later.id FROM (
	        SELECT sent.contact_id, min(mail.occurred_at) AS since
	          FROM ` + candidates + ` c
	          JOIN activity mail ON mail.id = c.id
	          CROSS JOIN LATERAL (SELECT sent.contact_id FROM activity_link sent
	                WHERE sent.activity_id = c.id AND sent.contact_id IS NOT NULL OFFSET 0) sent
	         GROUP BY 1) addressee
	   JOIN activity_participant guest ON guest.contact_id = addressee.contact_id
	    AND guest.role = 'attendee' AND guest.response = 'accepted'
	   JOIN activity later ON later.id = guest.activity_id AND later.kind = 'meeting'
	    AND later.occurred_at >= addressee.since -- occurred_at raw: contactAcceptedMeetingSQL's own after-the-mail order, which this set may not narrow
`
}

// sentByReaderSQL is true when the reader sent the mail on alias a. Sent and
// captured mail stamp the sender as the seat. Mail logged by hand names one of
// the reader's addresses. A seat row the legacy backfill guessed for bare
// mail does not stand (auth.ParticipantStandsSQL), so its seat owes no reply.
func sentByReaderSQL(reader, addresses string) string {
	return sentByReaderOn("a", reader, addresses)
}

// sentByReaderOn is sentByReaderSQL for the mail under alias.
func sentByReaderOn(alias, reader, addresses string) string {
	return `EXISTS (SELECT 1 FROM activity_participant me
	   WHERE me.activity_id = ` + alias + `.id AND me.role = 'from'
	     AND (me.user_id = ` + reader + ` OR lower(me.address) = ANY(` + addresses + `::text[]))
	     AND ` + auth.ParticipantStandsSQL("me", alias) + `)`
}

// awaitingCandidatesSQL is the mail the follow-up lane may report: what the
// reader sent inside the window and its lookback. Its terms are ones
// awaitingRepliesSQL also tests, so it never drops a row the lane reports.
func awaitingCandidatesSQL(asOf, sentByReader, window string) string {
	return `SELECT a.id, a.thread_key, a.kind, a.channel_provider, a.occurred_at, a.occurred_precision FROM activity a
	 WHERE a.kind IN (` + mailKinds + `) AND a.direction = 'outbound' AND a.archived_at IS NULL
	   AND ` + sentByReader + `
	   ` + fmt.Sprintf("AND a.occurred_at <= %s::timestamptz - make_interval(days => %s::int) -- occurred_at raw: an age of whole days\n", asOf, window) + `
	   AND ` + occurredday.FromSQL("a", fmt.Sprintf("%s::timestamptz - make_interval(days => %s::int + %d)", asOf, window, AwaitingReplyLookbackDays))
}

// awaitingNeedSQL names the activities the follow-up statement reads: each
// candidate, its thread, and what came after it with a contact or lead it went
// to. Each arm keeps only terms the statement's own test also holds. The history
// of each is read once, from its earliest candidate, not once per mail.
func awaitingNeedSQL() string {
	// The sent fence repeats in answerNeedSQL and awaitingHeardSinceSQL. Not a shared fragment:
	// the row-scope census counts a fragment's columns as returned to its caller.
	return answerNeedSQL(followUpCandidates) + `
	 UNION SELECT later.id FROM (
	        SELECT sent.contact_id, sent.lead_id, min(c.occurred_at) AS since
	          FROM ` + followUpCandidates + ` c CROSS JOIN LATERAL (SELECT sent.contact_id, sent.lead_id FROM activity_link sent
	                WHERE sent.activity_id = c.id AND ` + counterpartLinkSQL("sent") + ` OFFSET 0) sent
	         GROUP BY 1, 2) recipient
	   CROSS JOIN LATERAL ` + counterpartLinksSQL("recipient", "heard") + `
	   JOIN activity later ON later.id = heard.activity_id AND later.restricted_at IS NULL
	    AND later.occurred_at >= recipient.since -- occurred_at raw: the statement's own after-the-mail order, which this set may not narrow
`
}

// awaitingHeardSinceSQL is the candidates whose recipients were in touch since. A call, a meeting, a message
// our mail does not answer and a send that reached them each count. It reads awaitingRepliesSQL's slots.
var awaitingHeardSinceSQL = followUpHeardSince + ` AS MATERIALIZED (
	SELECT DISTINCT c.id FROM ` + followUpCandidates + ` c
	  CROSS JOIN LATERAL (SELECT sent.contact_id, sent.lead_id FROM activity_link sent
	        WHERE sent.activity_id = c.id AND ` + counterpartLinkSQL("sent") + ` OFFSET 0) sent
	  CROSS JOIN LATERAL ` + counterpartLinksSQL("sent", "heard") + `
	  JOIN activity later ON later.id = heard.activity_id
	 WHERE later.id <> c.id
	   AND later.archived_at IS NULL
	   AND %[7]s
	   AND %[8]s AND NOT ` + membersOnlyMailSQL("later") + `
	   AND (later.direction = 'inbound' AND NOT ` + occurredday.AnswersSQL("c", "later") + `
	     OR later.direction IS DISTINCT FROM 'inbound' AND NOT ` + undeliveredSQL("later") + `
	       AND later.occurred_at > c.occurred_at) -- occurred_at raw: a touch of ours counts only once our mail was out, an ordering of rows
	   AND ` + occurredday.BegunSQL("later", "$%[1]d") + `)`

// awaitingRepliesSQL: every rule sits before the cap.
//
//  1. as of, 2. content gate on a, 3. the join to a's visible links, 4. the reader's
//     addresses, 5. the follow-up window in days, 6. the lookback in days past
//     it, 7. content gate on later, 8. what counts as contact for later, 9. the
//     reader, 10. a snooze lifted, 11. the customer arms the reader may read,
//  12. the cap, 13. a direct commitment.
var awaitingRepliesSQL = `
	SELECT a.id, COALESCE(a.subject, ''), a.occurred_at,
	       COALESCE((array_agg(wl.contact_id ORDER BY wl.contact_id::text)
	                 FILTER (WHERE wl.contact_id IS NOT NULL))[1],
	                '00000000-0000-0000-0000-000000000000'::uuid),
	       COALESCE((array_agg(wl.company_id ORDER BY wl.company_id::text)
	                 FILTER (WHERE wl.company_id IS NOT NULL))[1],
	                '00000000-0000-0000-0000-000000000000'::uuid),
	       COALESCE((array_agg(wl.deal_id ORDER BY wl.deal_id::text)
	                 FILTER (WHERE wl.deal_id IS NOT NULL))[1],
	                '00000000-0000-0000-0000-000000000000'::uuid),
	       a.occurred_precision, COALESCE(a.thread_key, ''), bool_or(%[13]s) IS TRUE,
	       CASE WHEN a.subject LIKE '%% · %%' THEN left(coalesce(a.body,''),2048) ELSE '' END
      FROM activity a
	  %[3]s
	 WHERE ` + awaitingTheirAnswerSQL("$%[1]d", sentByReaderSQL("$%[9]d", "$%[4]d"), "%[7]s", mailKinds) + `
	   AND a.occurred_at <= $%[1]d::timestamptz - make_interval(days => $%[5]d::int) -- occurred_at raw: an age of whole days
	   AND ` + occurredday.FromSQL("a", "$%[1]d::timestamptz - make_interval(days => $%[5]d::int + %[6]d)") + `
	   AND %[2]s
	   -- Nor any contact since with someone it went to: awaitingHeardSinceSQL.
	   AND a.id NOT IN (SELECT id FROM ` + followUpHeardSince + `)
	   AND %[11]s
	   AND NOT EXISTS (SELECT 1 FROM activity_commitment_admission adm
	                   WHERE adm.source_activity_id=a.id AND adm.outcome='calendar_notice')
	   AND NOT ` + readerSetAsideSQL("$%[9]d", "%[10]s") + `
	   AND NOT ` + promiseKeptSQL("$%[9]d") + `
	 GROUP BY a.id, a.subject, a.occurred_at
	 ORDER BY a.occurred_at DESC, a.id DESC
	 LIMIT %[12]d`

// promiseKeptSQL is true when the reader completed a task derived from the
// mail on alias a and has none of them open. The task stood for the follow-up
// on the worklist, so completing it completes the reminder too.
func promiseKeptSQL(reader string) string {
	derived := `SELECT 1 FROM activity promise
	    WHERE promise.source_activity_id = a.id AND promise.kind = 'task' AND ` + readersPromiseSQL("promise", reader)
	return `(EXISTS (` + derived + ` AND promise.is_done) AND NOT EXISTS (` + derived + ` AND NOT promise.is_done))`
}

// readersPromiseSQL is a live row the reader holds. A task matched to a mail
// by its source_activity_id is then that mail's promise. The Worklist fold
// (attention.ownPromise) takes a task by the same terms.
func readersPromiseSQL(alias, reader string) string {
	return alias + `.archived_at IS NULL AND ` + alias + `.assignee_id = ` + reader
}

// threadNeedSQL names each of candidates and the live rows on its thread. A
// statement gates that set once when its later-message and snooze-lift tests
// read the same thread; both match by correspondence.ThreadSQL. candidates
// names a relation with an activity's id, thread_key, kind and channel_provider.
func threadNeedSQL(candidates string) string {
	return `SELECT c.id FROM ` + candidates + ` c
	 UNION SELECT t.id FROM ` + candidates + ` c JOIN activity t ON ` + correspondence.ThreadSQL("t", "c") + ` AND t.restricted_at IS NULL`
}
