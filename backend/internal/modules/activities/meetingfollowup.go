// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The other follow-up reminder: a meeting the reader held with a customer,
// with nothing sent to them once the follow-up window has passed. It shares
// the window, the lookback and the customer test with awaitingreply.go.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/meetingoutcome"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// MeetingsAwaitingFollowUp answers which of the reader's meetings with a
// customer had nothing from the reader since. Each ended at least the
// follow-up window before asOf, inside the lookback. SentAt is when it started.
func (s *Store) MeetingsAwaitingFollowUp(ctx context.Context, asOf time.Time) ([]AwaitingReply, error) {
	return s.readMeetingFollowUps(ctx, asOf, everyMeetingFollowUp)
}

// meetingNarrowing limits which meetings the follow-up read considers.
// candidates runs before any per-meeting work, so it names only the meeting
// under alias a. reported is checked on the reported row and may name its
// recipient_set.
type meetingNarrowing struct {
	candidates, reported string
}

// narrowMeetings renders a meetingNarrowing, binding its values through arg.
type narrowMeetings func(arg func(any) int) (meetingNarrowing, error)

func everyMeetingFollowUp(func(any) int) (meetingNarrowing, error) {
	return meetingNarrowing{candidates: scopeUnbounded, reported: scopeUnbounded}, nil
}

// readMeetingFollowUps runs the one follow-up query, narrowed by narrow.
func (s *Store) readMeetingFollowUps(
	ctx context.Context, asOf time.Time, narrow narrowMeetings,
) ([]AwaitingReply, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	var out []AwaitingReply
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		days, err := followUpAfterDays(ctx, tx)
		if err != nil {
			return err
		}
		out, err = s.queryMeetingFollowUps(ctx, tx, asOf, days, narrow)
		return err
	})
	return out, err
}

func (s *Store) queryMeetingFollowUps(
	ctx context.Context, tx pgx.Tx, asOf time.Time, windowDays int, narrow narrowMeetings,
) ([]AwaitingReply, error) {
	meetings, err := queryCountingHandedTasks(ctx, tx, func(ctx context.Context) (string, []any, error) {
		return meetingFollowUpsStatement(ctx, asOf, windowDays, narrow, AwaitingReplyScanCap)
	})
	if err != nil {
		return nil, fmt.Errorf("activities: reading meetings the reader owes a follow-up: %w", err)
	}
	return meetings, nil
}

// queryCountingHandedTasks runs a follow-up statement with the reader's own
// attach right. It loads the task givers and runs again only when the statement
// found a handed-over task on a contact, so most readers pay one statement.
func queryCountingHandedTasks(
	ctx context.Context, tx pgx.Tx, build func(context.Context) (string, []any, error),
) ([]AwaitingReply, error) {
	meetings, handed, err := queryOwedMeetings(ctx, tx, build)
	if err != nil || !handed {
		return meetings, err
	}
	withTasks, err := auth.WithAttachTaskWork(ctx, tx, "contact", nil)
	if err != nil {
		return nil, err
	}
	meetings, _, err = queryOwedMeetings(withTasks, tx, build)
	return meetings, err
}

// queryOwedMeetings reads the statement build renders, and whether the reader
// holds a handed-over task on a contact. The left join keeps that answer when
// no meeting is owed.
func queryOwedMeetings(
	ctx context.Context, tx pgx.Tx, build func(context.Context) (string, []any, error),
) ([]AwaitingReply, bool, error) {
	query, args, err := build(ctx)
	if err != nil {
		return nil, false, err
	}
	arg := func(v any) int { args = append(args, v); return len(args) }
	handed, err := auth.HandedTaskSQL(ctx, "contact", arg)
	if err != nil {
		return nil, false, err
	}
	rows, err := tx.Query(ctx, `WITH owed_meeting(id, subject, occurred_at, recipients, company_id, deal_id, precision) AS MATERIALIZED (`+query+`)
  SELECT handed.held, owed.id, owed.subject, owed.occurred_at, owed.recipients, owed.company_id, owed.deal_id, owed.precision
    FROM (SELECT `+handed+`) handed(held) LEFT JOIN owed_meeting owed ON TRUE
   ORDER BY owed.occurred_at DESC, owed.id DESC`, args...)
	if err != nil {
		return nil, false, err
	}
	return collectMeetingFollowUps(rows)
}

// addressableContactClause is which contacts under alias rc this reader may
// write a follow-up to. It is the attach rule a send files under. So a contact
// the reader may see but not change is never offered a draft the send refuses.
func addressableContactClause(ctx context.Context, arg func(any) int) (string, error) {
	if !auth.ReadGranted(ctx, "contact") {
		return scopeNothing, nil
	}
	clause, err := auth.AttachClauseFor(ctx, "contact", "rc", arg)
	if err != nil || clause == "" {
		return scopeUnbounded, err
	}
	return clause, nil
}

// meetingEndSQL is when the meeting under alias a ended.
var meetingEndSQL = occurredday.EndSQL("a")

// followUpFromSQL is where a follow-up to the meeting under alias a may start:
// its end for an hour, its date's start for a day. A later touch is placed by
// its own date too (occurredday.FromSQL).
var followUpFromSQL = `(CASE WHEN a.occurred_precision = 'day' THEN ` + occurredday.StartSQL("a") +
	` ELSE ` + meetingEndSQL + ` END)`

// The recipient set is materialized before link fan-out, so each meeting is
// resolved once. Every refusal and scope filter sits before the page cap.
var meetingFollowUpsSQL = `
	SELECT a.id, COALESCE(a.subject, ''), a.occurred_at,
	       (recipient_set.recipients)[1:%[13]d],
	       COALESCE((array_agg(wl.company_id ORDER BY wl.company_id::text)
	                 FILTER (WHERE wl.company_id IS NOT NULL))[1],
	                '00000000-0000-0000-0000-000000000000'::uuid),
	       COALESCE((array_agg(wl.deal_id ORDER BY wl.deal_id::text)
	                 FILTER (WHERE wl.deal_id IS NOT NULL))[1],
	                '00000000-0000-0000-0000-000000000000'::uuid),
	       a.occurred_precision
	  FROM activity a
	  JOIN ` + meetingAttendeeSet + ` recipient_set ON recipient_set.activity_id = a.id
	  %[3]s
	 WHERE a.kind = 'meeting'
	   AND a.archived_at IS NULL
	   AND NOT ` + ImportedHistorySQL + `
	   AND %[12]s
	   AND %[14]s
	   -- Measured from when it ENDED: the window, the lookback and what came
	   -- after all start there.
	   AND ` + meetingEndSQL + ` <= $%[1]d::timestamptz - make_interval(days => $%[4]d::int)
	   AND ` + meetingEndSQL + ` >= $%[1]d::timestamptz - make_interval(days => $%[4]d::int + %[5]d)
	   AND %[2]s
	   -- The reader took part in it, by the one meeting-responsibility rule.
	   -- Importing a copy or being copied on its mail is not taking part.
	   AND ` + storekit.MeetingResponsibilitySQL("a", "$%[8]d") + `
	   -- Nothing from our side since to anyone it was with, filed under them
	   -- or addressed to them: a message, a call or a later meeting is a
	   -- follow-up already made. Only the recipients count, uncapped: a
	   -- contact the reader cannot see must not make a row vanish. Their own
	   -- mail after it is the waiting queue's business, not this reminder's.
	   -- The recipient set must not be scanned once per later activity, and a
	   -- later activity is read by its key alone. The LIMIT keeps the tests
	   -- below out of that read, so no planner can walk everything logged
	   -- since the meeting instead, whatever its statistics say. The columns
	   -- are the ones those tests read; a test that needs another fails loudly.
	   AND NOT EXISTS (WITH touched AS MATERIALIZED (SELECT heard.activity_id FROM activity_link heard
	                                   WHERE heard.contact_id = ANY(recipient_set.recipients)
	                                  UNION ALL
	                                  SELECT reached.activity_id FROM activity_participant reached
	                                   WHERE reached.contact_id = ANY(recipient_set.recipients))
	                   SELECT 1 FROM touched CROSS JOIN LATERAL ` + laterActivityFromLinkSQL + ` later
	                    WHERE later.id <> a.id
	                      AND later.archived_at IS NULL
	                      AND later.direction IS DISTINCT FROM 'inbound'
	                      AND %[6]s
	                      AND %[7]s
	                      AND %[15]s
	                      AND ` + occurredday.BegunSQL("later", "$%[1]d::timestamptz") + `)
	   AND ` + salesLinkSQL("a", "%[10]s") + `
	   AND NOT ` + readerSetAsideSQL("$%[8]d", "%[9]s") + `
	 GROUP BY a.id, a.subject, a.occurred_at, a.occurred_precision, recipient_set.recipients
	 ORDER BY a.occurred_at DESC, a.id DESC
	 %[11]s`

const meetingAttendeeSet = "follow_up_meeting_attendees"

// Link and deal joins must not repeat a meeting's recipient resolution when
// the planner changes its join order. The set keys on the candidate's id and
// never joins activity, which stale statistics can turn into a scan per meeting.
func meetingAttendeesSQL(addressable string) string {
	return meetingAttendeeSet + " AS MATERIALIZED (" + `
 SELECT candidate.id AS activity_id, attendees.recipients
 FROM ` + followUpCandidates + ` candidate
` + fmt.Sprintf(`	  CROSS JOIN LATERAL (
	       SELECT COALESCE(array_agg(met.contact_id ORDER BY met.rank, met.contact_id)
	                         FILTER (WHERE met.addressable), '{}') AS recipients
	         FROM (SELECT rc.id AS contact_id, min(src.rank) AS rank, bool_or(rc.addressable) AS addressable
	                 FROM (SELECT l.contact_id, 0 AS rank FROM activity_link l
	                        WHERE l.activity_id = candidate.id AND l.contact_id IS NOT NULL
	                       UNION ALL
	                       SELECT p.contact_id, 1 FROM activity_participant p
	                        WHERE p.activity_id = candidate.id AND p.contact_id IS NOT NULL AND p.user_id IS NULL
	                          AND p.role IN ('organizer', 'attendee', 'to', 'cc')) src
	                 CROSS JOIN LATERAL (SELECT rc.id, rc.archived_at, %s AS addressable FROM contact rc
	                        WHERE rc.id = (`+contactSurvivorSQL("src.contact_id")+`) LIMIT 1) rc
	                WHERE rc.archived_at IS NULL
	                GROUP BY rc.id) met) attendees`, addressable) + ")"
}

// contactSurvivorSQL reads the contact a merge kept for ref by its key. A contact table
// analyzed while empty then cannot turn into a scan of every contact per meeting.
func contactSurvivorSQL(ref string) string {
	// Not COALESCE projected alone: the row-scope census reads merged_into_id as a reference handed back.
	return `SELECT kept.id FROM contact kept
	 WHERE kept.id = (SELECT COALESCE(named.merged_into_id, named.id) FROM contact named WHERE named.id = ` + ref + `) LIMIT 1`
}

// laterActivityColumns are the columns the "nothing sent since" tests read from
// a later activity.
const laterActivityColumns = `keyed.id, keyed.kind, keyed.direction, keyed.origin, keyed.occurred_at,
	keyed.occurred_precision, keyed.archived_at, keyed.restricted_at, keyed.meeting_status, keyed.call_outcome,
	keyed.calendar_method, keyed.sender_is_machine, keyed.bulk_mail_attested, keyed.internal_mail_authorization,
	keyed.forwarded_to_self`

// The limit keeps the keyed lookup ahead of predicates on the later activity,
// even when stale statistics favor scanning the whole activity table.
const laterActivityFromLinkSQL = `(SELECT ` + laterActivityColumns + ` FROM activity keyed
 WHERE keyed.id = touched.activity_id LIMIT 1)`

// meetingHeldSQL is a meeting somebody said took place: its outcome was saved
// as held, and it has started (occurredday.BegunSQL). A booked or unmarked
// past meeting owes an outcome, which the outcome lane asks for once; it owes
// no follow-up yet.
func meetingHeldSQL(alias, now string) string {
	return "(" + meetingoutcome.HeldSQL(alias) + " AND " + occurredday.BegunSQL(alias, now) + ")"
}

// meetingFollowUpsStatement is the follow-up read, newest first, holding at
// most limit meetings; a limit of 0 holds none.
func meetingFollowUpsStatement(ctx context.Context, asOf time.Time, windowDays int, narrow narrowMeetings, limit int) (string, []any, error) {
	if limit < 0 {
		return "", nil, fmt.Errorf("activities: a meeting follow-up page of %d meetings", limit)
	}
	return meetingFollowUpsPage(ctx, asOf, windowDays, narrow, fmt.Sprintf("LIMIT %d", limit))
}

// unpagedMeetingFollowUpsStatement is the same read without a page, for a
// caller whose own narrowing bounds it.
func unpagedMeetingFollowUpsStatement(ctx context.Context, asOf time.Time, windowDays int, narrow narrowMeetings) (string, []any, error) {
	return meetingFollowUpsPage(ctx, asOf, windowDays, narrow, "")
}

func meetingFollowUpsPage(ctx context.Context, asOf time.Time, windowDays int, narrow narrowMeetings, page string) (string, []any, error) {
	args := []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }
	instant, reader, window := arg(asOf), arg(readerOrNobody(ctx)), arg(windowDays)
	g, err := followUpGatesFor(ctx, arg, meetingNeedSQL())
	if err != nil {
		return "", nil, err
	}
	addressable, err := addressableContactClause(ctx, arg)
	if err != nil {
		return "", nil, err
	}
	narrowed, err := narrow(arg)
	if err != nil {
		return "", nil, err
	}
	at := fmt.Sprintf("$%d", instant)
	held := meetingHeldSQL("a", at)
	candidates := meetingCandidatesSQL(at, fmt.Sprintf("$%d", window), fmt.Sprintf("$%d", reader), held, narrowed.candidates)
	return followUpStatement(candidates, g, fmt.Sprintf(meetingFollowUpsSQL,
		instant, g.content, g.links, window, AwaitingReplyLookbackDays,
		g.later, relstrength.InteractionCountsSQL("later", at), reader,
		messageSnoozeLiftedSQL(at, g.back), g.customer, page,
		held, maxActivityLinks, narrowed.reported, occurredday.FromSQL("later", followUpFromSQL),
	), meetingAttendeesSQL(addressable)), args, nil
}

// meetingCandidatesSQL is the meetings the lane may report: held, inside the
// window, the reader took part, and the caller's candidates narrowing holds.
// follow_from is where a later contact starts to count.
func meetingCandidatesSQL(asOf, window, reader, held, narrowed string) string {
	return `SELECT a.id, a.thread_key, a.kind, a.channel_provider, ` + followUpFromSQL + ` AS follow_from
	  FROM activity a
	 WHERE a.kind = 'meeting' AND a.archived_at IS NULL AND NOT ` + ImportedHistorySQL + `
	   AND ` + held + `
	   AND ` + meetingEndSQL + ` <= ` + asOf + `::timestamptz - make_interval(days => ` + window + `::int)
	   AND ` + meetingEndSQL + fmt.Sprintf(` >= %s::timestamptz - make_interval(days => %s::int + %d)`, asOf, window, AwaitingReplyLookbackDays) + `
	   AND ` + storekit.MeetingResponsibilitySQL("a", reader) + `
	   AND ` + narrowed
}

// meetingNeedSQL names the activities the meeting statement reads: each
// candidate, its thread, and what reached a contact it was with after it. A
// contact merged away counts as its survivor, as the statement's recipients do.
// Each arm keeps only terms the statement's own test also holds. A contact's
// history is read once, from its earliest candidate, not once per meeting.
// Each meeting's attendees are looked up by its id, never by a scan of every
// link and participant.
func meetingNeedSQL() string {
	return threadNeedSQL(followUpCandidates) + `
	 UNION SELECT later.id FROM (
	        SELECT survivor.id AS contact_id, min(c.follow_from) AS since
	          FROM ` + followUpCandidates + ` c
	          CROSS JOIN LATERAL (SELECT l.contact_id FROM activity_link l WHERE l.activity_id = c.id AND l.contact_id IS NOT NULL
	                UNION ALL SELECT p.contact_id FROM activity_participant p
	                 WHERE p.activity_id = c.id AND p.contact_id IS NOT NULL AND p.user_id IS NULL) met
	          CROSS JOIN LATERAL (` + contactSurvivorSQL("met.contact_id") + `) survivor
	         GROUP BY 1) recipient
	   JOIN (SELECT heard.activity_id, heard.contact_id FROM activity_link heard WHERE heard.contact_id IS NOT NULL
	         UNION ALL SELECT reached.activity_id, reached.contact_id FROM activity_participant reached
	          WHERE reached.contact_id IS NOT NULL) touched ON touched.contact_id = recipient.contact_id
	   CROSS JOIN LATERAL ` + laterActivityFromLinkSQL + ` later
	  WHERE later.restricted_at IS NULL
	    AND later.occurred_at >= recipient.since -- occurred_at raw: FromSQL implies it, so the set is never narrower
`
}

func collectMeetingFollowUps(rows pgx.Rows) ([]AwaitingReply, bool, error) {
	defer rows.Close()
	var out []AwaitingReply
	var handed bool
	for rows.Next() {
		var id, company, deal *ids.UUID
		var subject, precision *string
		var sentAt *time.Time
		var r AwaitingReply
		if err := rows.Scan(&handed, &id, &subject, &sentAt, &r.Recipients, &company, &deal, &precision); err != nil {
			return nil, false, fmt.Errorf("activities: reading a meeting the reader owes a follow-up: %w", err)
		}
		if id == nil {
			continue
		}
		r.ActivityID, r.Subject, r.SentAt, r.CompanyID, r.DealID, r.Precision = *id, *subject, *sentAt, *company, *deal, *precision
		if len(r.Recipients) > 0 {
			r.ContactID = r.Recipients[0]
		}
		out = append(out, r)
	}
	return out, handed, rows.Err()
}
