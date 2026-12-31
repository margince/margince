// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The timeline query's own WHERE: what one list input narrows to, the gate that
// bounds which rows a caller reaches, and the keyset that continues a page.
//
// Split from companyscope.go, which is the account WALK — how an activity
// reaches a company through its links, its deal and its participants' employers.
// The walk is one arm this builder composes; keeping the two in one file made a
// reader of either scroll past the other.

import (
	"context"
	"fmt"
	"strings"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/meetingoutcome"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// entityLinkFilter narrows the timeline to one record, in the SAME vocabulary
// the write uses. A second list here drifted from linkTargets and silently
// dropped two kinds: an activity could be linked to a lead or a project and
// then be unfindable by filtering on the very link that was just written.
// appendEntityLinkClauses narrows the read to one record's activities, when
// the input names one.
func appendEntityLinkClauses(in ListActivitiesInput, arg func(any) int, where []string) ([]string, error) {
	if in.EntityType != nil && in.EntityID != nil {
		entityWhere, err := entityLinkFilter(in, arg)
		if err != nil {
			return nil, err
		}
		where = append(where, entityWhere...)
	}
	if in.LinkedToDeals != nil {
		where = append(where, sprintf(
			"EXISTS (SELECT 1 FROM activity_link on_deal WHERE on_deal.activity_id = a.id AND on_deal.deal_id = ANY ($%d::uuid[]))",
			arg(in.LinkedToDeals)))
	}
	if in.WithinProjectID != nil {
		where = append(where, ActivityWithinProject(arg(*in.WithinProjectID)))
	}
	if in.ConversationAsOf != nil {
		where = append(where, relstrength.HappenedByNowSQL("a", fmt.Sprintf("$%d", arg(*in.ConversationAsOf))))
	}
	return where, nil
}

func entityLinkFilter(in ListActivitiesInput, arg func(any) int) (where []string, err error) {
	target, ok := linkTargetOf(*in.EntityType)
	if !ok {
		return nil, &InvalidLinkTypeError{EntityType: *in.EntityType}
	}
	if *in.EntityType == string(datasource.RecordCompany) {
		// An account's timeline is wider than its direct links: mail is
		// filed against the CONTACT it was with, so a flat company_id
		// match hides every message the company actually exchanged.
		// CompanyLinkedActivityExists is the walk the company view's other
		// readers already use. A membership test rather than a join keeps an
		// activity reached through two links to one row, so the keyset
		// cursor orders a stable set.
		return []string{CompanyLinkedActivityExists(arg(*in.EntityID))}, nil
	}
	// EXISTS rather than a join, for the two reasons the company arm above
	// gives and one more: an activity linked twice to the same record stays one
	// row, and the keyset tuple — which names `created_at` and `id` alone,
	// since every other list it serves reads one table — is ambiguous the
	// moment activity_link, which carries both, is in the FROM list.
	return []string{"EXISTS (SELECT 1 FROM activity_link al WHERE al.activity_id = a.id AND " +
		target.linkedSQL("al", arg(*in.EntityID)) + ")"}, nil
}

// listActivitiesFilter builds the timeline query's join, WHERE terms and
// bind arguments from one list input, plus the per-row audience test the
// SELECT projects as content_state.
func listActivitiesFilter(ctx context.Context, in ListActivitiesInput) (
	where []string, content string, sorted *storekit.ListSort, args []any, err error,
) {
	where = []string{"1=1"}
	args = []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }

	// The sort FIRST: it may bind parameters of its own and the cursor clause
	// below is rendered from it, so both count through one counter.
	// A count has no ORDER BY, so binding the sort's parameters would leave
	// arguments the statement never mentions, which Postgres refuses.
	if !in.countOnly {
		if sorted, err = timelineSort(ctx, in, arg); err != nil {
			return nil, "", nil, nil, err
		}
	}

	// The timeline is DISCOVER-gated: a row reachable through a readable record
	// is listed. Whether its content comes with it is the audience's call, per
	// row (content_state). A limited conversation's body and raw come back NULL
	// from SQL, and the scan blanks its other free text.
	//
	// Composed HERE rather than in a helper of its own, and the reason is a
	// gate rather than taste: restrictedreaders_test.go reads the declaration
	// that builds the statement and the names it calls, so a gate one hop
	// further away is a gate that census cannot see — and a reader it cannot
	// see reads as one that excludes no held row.
	gate := auth.ActivityDiscoverClause
	contentGated := filtersOnContent(in)
	if contentGated {
		// A filter over the subject, the body or the thread key is a READ of
		// them: a withheld row that matched would tell the caller what it says
		// through has_more and the page boundary. Such a list is content-gated,
		// so a limited row is simply not there.
		gate = auth.ActivityContentClause
	}
	// A waiting read lists only ids its waiting set content-gated already, so a
	// gate here would be a second copy for Postgres to plan.
	scope, impliedByWaiting := "", in.WaitingReplyAsOf != nil
	if in.companyAccess.bounded {
		set := in.companyAccess.shown
		if contentGated {
			set = in.companyAccess.readable
		}
		scope = activityMember("a", set, arg)
	} else if !impliedByWaiting && !in.gatedApart {
		if scope, err = gate(ctx, "a", arg); err == nil {
			scope, err = orHiddenMail(ctx, in, scope, arg)
		}
		if err != nil {
			return nil, "", nil, nil, err
		}
	}
	if scope != "" {
		where = append(where, scope)
	}
	// The content gate holds the audience arm, so every row it lets through
	// has its content available. A second copy would only cost planning.
	content = sqlTrue
	if !contentGated && in.companyAccess.bounded {
		content = activityMember("a", in.companyAccess.readable, arg)
	} else if !contentGated && !in.gatedApart {
		if content, err = auth.ActivityAudienceArm(ctx, "a", arg); err != nil {
			return nil, "", nil, nil, err
		}
	}
	reminders, err := dueRemindersArm(ctx, in, scope != "" || impliedByWaiting, arg)
	if err != nil {
		return nil, "", nil, nil, err
	}
	where = append(where, timelineNarrowings(in, reminders, arg)...)
	if where, err = appendOutsidePartyClause(in, arg, where); err != nil {
		return nil, "", nil, nil, err
	}
	if where, err = appendEntityLinkClauses(in, arg, where); err != nil {
		return nil, "", nil, nil, err
	}
	if where, err = appendWaitingReplyClause(ctx, in, arg, where); err != nil {
		return nil, "", nil, nil, err
	}
	if where, err = appendRequestReviewClause(ctx, in, arg, where); err != nil {
		return nil, "", nil, nil, err
	}
	if where, err = appendCustomerMeetingClause(ctx, in, arg, where); err != nil {
		return nil, "", nil, nil, err
	}
	if where, err = appendAwaitingOutcomeClause(ctx, in, arg, where); err != nil {
		return nil, "", nil, nil, err
	}
	where = append(where, activityRowClauses(in, arg)...)
	custom, err := storekit.CustomFilterClauses(in.Columns.cols, in.CustomFilters, arg)
	if err != nil {
		return nil, "", nil, nil, err
	}
	where = append(where, custom...)
	where = append(where, worklistClauses(ctx, in, arg)...)
	keyset, err := timelineKeyset(in, sorted, arg)
	if err != nil {
		return nil, "", nil, nil, err
	}
	if keyset != "" {
		where = append(where, keyset)
	}
	return where, content, sorted, args, nil
}

// timelineNarrowings are the filters that read the activity row itself: its
// lifecycle, its kind and transport, and the four queue shapes a member asks
// for their own work by.
//
// Together rather than inline, because each is one clause with no bearing on
// the next: the builder above composes the row scope, the record narrowing and
// the page, and reading it should not mean reading past nine of these first.
func timelineNarrowings(in ListActivitiesInput, reminders string, arg func(any) int) []string {
	var where []string
	if in.RemindersDue {
		where = append(where, reminders)
	}
	if !in.IncludeArchived {
		where = append(where, activityLive)
	}
	if in.PartyContactID != nil {
		where = append(where, ContactIsPartySQL(sprintf("$%d", arg(*in.PartyContactID))))
	}
	if in.SourceActivityID != nil {
		where = append(where, sprintf("a.source_activity_id = $%d", arg(*in.SourceActivityID)))
		if in.Kind == nil && len(in.Kinds) == 0 {
			where = append(where, "a.kind = 'task'")
		}
	}
	if in.Kind != nil {
		where = append(where, kindPredicate([]string{*in.Kind}, arg))
	}
	if len(in.Kinds) > 0 {
		where = append(where, kindPredicate(in.Kinds, arg))
	}
	if in.CallOutcome != nil {
		// A marker, like the kind: it stays out of filtersOnContent.
		where = append(where, sprintf("a.call_outcome = $%d", arg(*in.CallOutcome)))
	}
	if in.ChatProvider != nil {
		where = append(where, "("+chatSummarySourceSQL()+" AND a.raw IS NOT NULL AND coalesce(a.raw->>'provider','dispact')="+sprintf("$%d", arg(*in.ChatProvider))+")")
	}
	if in.ChannelProvider != nil {
		where = append(where, sprintf("a.channel_provider = $%d", arg(*in.ChannelProvider)))
	}
	if in.WebsiteFormID != nil {
		where = append(where, sprintf("a.kind = 'note' AND a.source_system = $%d AND a.source_id LIKE $%d", arg(provenance.WebFormSource), arg(in.WebsiteFormID.String()+":%")))
	}
	if len(in.SourceIDs) != 0 {
		where = append(where, sprintf("a.source_id = ANY($%d::text[])", arg(in.SourceIDs)))
	}
	if in.SourceSystem != nil {
		where = append(where, sprintf("a.source_system = $%d", arg(*in.SourceSystem)))
	}
	if in.WrittenByHuman {
		where = append(where, relstrength.WrittenByHumanSQL("a"), "NOT "+relstrength.AgentNoteSQL("a"))
	}
	if in.AnswersThem {
		answeredAt := "now()"
		if in.AsOf != nil {
			answeredAt = fmt.Sprintf("$%d", arg(*in.AsOf))
		}
		where = append(where, answersThemSQL(answeredAt))
	}
	if len(in.IDs) != 0 {
		where = append(where, sprintf("a.id = ANY($%d::uuid[])", arg(in.IDs)))
	}
	if in.onlyID != nil {
		where = append(where, sprintf("a.id = $%d", arg(*in.onlyID)))
	}
	if clause := ownQueueClause(in.OwnQueueOf, in.IncludeTeamBusinessReplies, arg); clause != "" {
		where = append(where, clause)
	}
	if in.UnassignedQueue {
		where = append(where, unassignedQueueClause())
	}
	if in.TeamQueueOf != nil {
		where = append(where, teamQueueClause(in.TeamQueueOf, arg))
	}
	if clause := onMeetingOfClause(in.OnMeetingOf, arg); clause != "" {
		where = append(where, clause)
	}
	if in.MeetingHost != nil {
		where = append(where, "a.kind = 'meeting' AND "+storekit.MeetingResponsibilitySQL("a", sprintf("$%d", arg(*in.MeetingHost))))
	}
	if in.UnhostedMeetings {
		where = append(where, "a.kind = 'meeting' AND "+storekit.UnclaimedMeetingSQL("a"))
	}
	if clause := openTaskAssigneeClause(in.AssigneeID, in.AsOf, in.mailIdentities, arg); clause != "" {
		where = append(where, clause)
	}
	return append(where, openTaskWindowClauses(in, reminders, arg)...)
}

// dueRemindersArm is the caller's due reminders as one clause, or empty when
// the read asks for none. The widening arm must not read past the content gate.
//
// gated says whether the outer statement already scopes alias a. A content gate
// there covers the arm whole. A discover gate leaves only its audience half to
// add, since the content gate is discover and audience. Repeating the full gate
// doubled the statement Postgres plans.
func dueRemindersArm(ctx context.Context, in ListActivitiesInput, gated bool, arg func(any) int) (string, error) {
	if !in.RemindersDue && !in.OrRemindersDue && !in.ExceptRemindersDue {
		return "", nil
	}
	reminders := dueReminderClause("a", sprintf("$%d", arg(ReminderReader(ctx))), reminderClockOf(in), arg)
	if !in.OrRemindersDue || (gated && filtersOnContent(in)) {
		return reminders, nil
	}
	gate := auth.ActivityContentClause
	if gated {
		gate = auth.ActivityAudienceArm
	}
	readable, err := gate(ctx, "a", arg)
	if err != nil || readable == "" {
		return reminders, err
	}
	return "(" + reminders + " AND " + readable + ")", nil
}

// timelineKeyset continues a page, or answers empty for a first one.
//
// Through the sort's own keyset, which refuses a token minted under a different
// ordering rather than resuming on an axis this page is not ordered by — the
// guard the open-and-due read used to need a sentinel of its own for. The
// request queue keeps one, because its order is hand-built and mints no token
// to check.
func timelineKeyset(in ListActivitiesInput, sorted *storekit.ListSort, arg func(any) int) (string, error) {
	if in.Cursor == nil || *in.Cursor == "" {
		return "", nil
	}
	if in.RequestReviewAsOf != nil || in.RequestCurrentAsOf != nil {
		return "", errRequestReviewWithCursor
	}
	return sorted.KeysetClause("activities", *in.Cursor, arg)
}

// activityRowClauses narrows on columns of the activity row itself: the
// thread it belongs to, the words in it, when it happened, whether its
// outcome is still open.
//
// None of them consults the caller's scope, so none can fail — which row is
// in reach was already decided by the gate its caller picked, and these only
// shrink that set further.
func activityRowClauses(in ListActivitiesInput, arg func(any) int) []string {
	var where []string
	if in.InteractionsAsOf != nil {
		where = append(where, relstrength.InteractionCountsAtSQL("a", fmt.Sprintf("$%d", arg(*in.InteractionsAsOf))))
	}
	if in.DirectionClockAsOf != nil && in.ClockDirection != "" {
		where = append(where, relstrength.DirectionClockSQL("a", fmt.Sprintf("$%d", arg(*in.DirectionClockAsOf))),
			directionPredicate(in.ClockDirection, arg))
	}
	if in.ThreadKey != nil && *in.ThreadKey != "" {
		where = append(where, sprintf("a.thread_key = $%d", arg(*in.ThreadKey)))
	}
	if in.OnlySentByReader {
		where = append(where, sentByReaderSQL(fmt.Sprintf("$%d::uuid", arg(in.sentReader)), fmt.Sprintf("$%d::text[]", arg(in.readerAddresses))))
	}
	if in.SentBy != nil {
		where = append(where, sprintf(`EXISTS (SELECT 1 FROM activity_participant sent
		          WHERE sent.activity_id = a.id AND sent.role = 'from' AND sent.contact_id = $%d)`, arg(*in.SentBy)))
	}
	if in.ConversationOf != nil {
		where = append(where, sprintf(`EXISTS (SELECT 1 FROM activity conversation_anchor
		          WHERE conversation_anchor.id = $%d AND %s)`,
			arg(*in.ConversationOf), SameCorrespondenceSQL("a", "conversation_anchor", sprintf("$%d::text", arg(in.conversationDomain)), deliveredToSQL(in.ConversationDeliveredTo, arg))))
	}
	if in.Query != nil && *in.Query != "" {
		// Escape wildcards so a typed percent sign searches literally.
		pos := arg("%" + storekit.EscapeLike(*in.Query) + "%")
		where = append(where, sprintf("(a.subject ILIKE $%d ESCAPE '\\' OR a.body ILIKE $%d ESCAPE '\\' OR (%s) ILIKE $%d ESCAPE '\\')", pos, pos, meetingoutcome.ReadNotesSQL("a"), pos))
	}
	where = append(where, occurredWindowClauses(in, arg)...)
	if in.ModelReadable {
		where = append(where, modelReadableSQL("a", in.privateMail))
	}
	if in.OpenStatusOnly {
		where = append(where, OpenMeetingStatusSQL)
	}
	return where
}

// occurredWindowClauses bounds the time a row happened at, a day entry by its
// date (occurredday.WithinSQL). With DayDates set, an instant keeps the window
// and a day entry is held to those dates.
func occurredWindowClauses(in ListActivitiesInput, arg func(any) int) []string {
	var window []string
	if in.OccurredAfter != nil {
		window = append(window, occurredday.FromSQL("a", sprintf("$%d", arg(*in.OccurredAfter))))
	}
	if in.OccurredBefore != nil {
		window = append(window, occurredday.BeforeSQL("a", sprintf("$%d", arg(*in.OccurredBefore))))
	}
	if in.DayDates == nil {
		return window
	}
	instant := strings.Join(append([]string{"a.occurred_precision = 'instant'"}, window...), " AND ")
	day := occurredday.DatesSQL("a", sprintf("$%d", arg(in.DayDates.From)), sprintf("$%d", arg(in.DayDates.Before)))
	return []string{"((" + instant + ") OR " + day + ")"}
}

// filtersOnContent reports whether the list narrows on fields a withheld row
// does not disclose.
//
// A custom-field filter belongs here because its values are content too.
//
// waiting_reply belongs here for the reason waiting.go's own gate comment
// states: who wrote last and that nobody replied are both derived from
// thread membership, not from the safe discover markers, so a withheld
// message must drop out of the candidate set rather than surface as a row
// with the answer blanked.
func filtersOnContent(in ListActivitiesInput) bool {
	return in.ChatProvider != nil || (in.ThreadKey != nil && *in.ThreadKey != "") || (in.Query != nil && *in.Query != "") ||
		in.WaitingReplyAsOf != nil || in.RequestReviewAsOf != nil || in.RequestCurrentAsOf != nil || in.ReadableOnly || in.ModelReadable || in.ConversationAsOf != nil || in.SourceActivityID != nil || in.WebsiteFormID != nil ||
		in.OnlySentByReader || in.SentBy != nil || in.ConversationOf != nil || in.RemindersDue || len(in.SourceIDs) > 0 || len(in.CustomFilters) > 0
}

// directionPredicate spells a known direction as a literal, as kindPredicate
// does a kind, so a generic plan keeps the partial indexes on it.
func directionPredicate(direction string, arg func(any) int) string {
	if known := commonapi.ActivityDirection(direction); known.Valid() {
		return "a.direction = '" + string(known) + "'"
	}
	return sprintf("a.direction = $%d", arg(direction))
}

// kindPredicate spells known kinds as literals, so a generic plan keeps the
// partial indexes keyed on kind. A set holding any other value stays bound.
func kindPredicate(kinds []string, arg func(any) int) string {
	literals := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		known := commonapi.ActivityKind(kind)
		if !known.Valid() {
			return sprintf("a.kind = ANY($%d)", arg(kinds))
		}
		literals = append(literals, "'"+string(known)+"'")
	}
	if len(literals) == 1 {
		return "a.kind = " + literals[0]
	}
	return "a.kind IN (" + strings.Join(literals, ", ") + ")"
}
