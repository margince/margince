// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The timeline read's query vocabulary: every dial a caller can narrow a list
// with, and what each one MEANS.
//
// Apart from the readers that execute it because it is the surface callers
// write against — a reader adding a filter needs this file and not the SQL, and
// the SQL's own file stays about how a page is fetched. What each dial renders
// to lives in companyscope.go, beside the other scope clauses.

import (
	"context"
	"time"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ListActivitiesInput narrows a timeline read: the page, the kind, the
// transport, and the record the activities hang off.
type ListActivitiesInput struct {
	// KeepPlan says the caller's transaction reuses generic plans, so the
	// connection keeps the list's statement. listPlanArgs reads it.
	KeepPlan         bool
	InteractionsAsOf *time.Time
	// ClockDirection with DirectionClockAsOf keeps the rows that move the
	// "they last wrote" or "we last wrote" clock in that direction.
	// relstrength.DirectionClockSQL is the rule, as on the account.
	ClockDirection     string
	DirectionClockAsOf *time.Time
	mailIdentities     map[string][]string
	// countOnly builds the filter for a count: no sort, so no sort arguments.
	countOnly bool
	// foldBounds replaces the collapsed fold's bounds; a test reads the
	// unbounded fold with []int{0} to compare it with the bounded one.
	foldBounds []int
	// onlyID narrows a read to one row, so a caller can ask whether this list
	// returns it without a second spelling of the list's clauses.
	onlyID *ids.ActivityID
	IDs    []ids.ActivityID
	Cursor *string
	Limit  *int
	// Sort is the caller's order, validated against activitySortFields. Nil
	// means the order the rest of this narrowing implies: newest-first for a
	// timeline, nearest-deadline-first for the task queue.
	Sort *string
	Kind *string
	// Kinds narrows to any of several kinds, as a repeated `kind` asks. It ANDs
	// with Kind, so the two never widen each other.
	Kinds []string
	// ChannelProvider narrows to messages carried by ONE transport. Since the
	// kind stopped naming the transport (ADR-0107/A158) this is the only way to
	// ask the question `kind=telegram` used to answer, and it is a separate dial
	// from Kind rather than a second spelling of it: the two compose, so "every
	// message on telegram" and "every message" are both askable.
	ChannelProvider *string
	ChatProvider    *string
	// CallOutcome narrows to calls that ended this way.
	CallOutcome *string
	// SourceSystem narrows to rows one connector wrote, such as website forms.
	SourceIDs     []string
	SourceSystem  *string
	WebsiteFormID *ids.UUID
	// AnswersThem keeps only rows that answer the other side (answersThemSQL).
	AnswersThem bool
	EntityType  *string
	// note: EntityType+EntityID is the polymorphic activity_link filter —
	// the target is ANY entity kind, so the id stays untyped (rule 6).
	EntityID *ids.UUID
	// LinkedToDeals keeps the rows filed under any of these deals.
	LinkedToDeals []ids.UUID
	// Query is the contract's `q`: a substring match over the subject and
	// body a human would recognize the item by.
	Query *string
	// ThreadKey narrows to ONE provider conversation. The company timeline
	// groups client-side over the page it holds; a group the page cut off
	// completes itself through this rather than by widening the page for every
	// account that has no long thread.
	SourceActivityID *ids.ActivityID
	ThreadKey        *string
	// SentBy narrows to messages this contact is the From participant of, so a
	// reply can read the addressee's mail a long thread's page cut off.
	SentBy           *ids.UUID
	OnlySentByReader bool
	sentReader       ids.UUID
	// ConversationOf keeps only the rows of this message's correspondence
	// (SameCorrespondenceSQL), before the limit.
	ConversationOf *ids.UUID
	// ConversationDeliveredTo is the address a reply to ConversationOf goes to.
	// An unproven message joins its thread only for a reply to its own counterparty.
	ConversationDeliveredTo *string
	// conversationDomain is ConversationOf's company domain, set by the
	// store in the read's own transaction (correspondenceDomainTx).
	conversationDomain string
	IncludeArchived    bool
	// AssigneeID is the work queue's narrowing: the OPEN tasks one contact
	// holds, which is what the contract declares the parameter to mean and
	// what the partial index behind it is built on. Done-ness is part of
	// that question rather than a second dial — see openTaskAssigneeClause.
	AssigneeID *ids.UserID
	// AsOf is the page's instant: open tasks, reminders and each row's
	// awaiting_outcome are judged at it. Store reads supply their clock; a
	// transaction read filtered by assignee must set it.
	AsOf *time.Time

	// OwnQueueOf narrows to the open work one contact is answerable for.
	// Distinct from AssigneeID, which means exact assignment on any kind and is
	// what the task screen filters by; this one is the day's queue and carries
	// open-ness with it.
	OwnQueueOf                 *ids.UserID
	IncludeTeamBusinessReplies bool
	// UnassignedQueue narrows to the open tasks nobody answers for.
	//
	// A scope of its own rather than an arm of OwnQueueOf: unowned work is
	// somebody's to pick up, and a reader chooses to look at it. Folded into a
	// personal queue it arrives as though already theirs, which is how one
	// automation's follow-up came to sit on every colleague's page.
	UnassignedQueue bool
	// TeamQueueOf narrows to the open tasks one of these seats holds, or nobody
	// holds: the rows a team view keeps. Nil leaves the read unnarrowed.
	TeamQueueOf []ids.UUID
	// WorklistAsOf marks the read as the Worklist's, judged at this instant. It
	// drops automatic response escalations unsupported by an inquiry, and open
	// tasks aged out of the Worklist (worklistageout.go) the reader did not pin.
	WorklistAsOf *time.Time

	// The three meeting narrowings the brief lanes ask with.
	//
	// They are worklist OWNERSHIP filters, not authorization. What a reader may
	// see is decided by the row-scope gate and the audience arm, which read
	// capture provenance, imports and participants — never host_user_id. These
	// only choose which of the rows a reader already passes the lane is about.
	//
	// OnMeetingOf is "mine" and MeetingHost is one named seat's day. Both ask
	// storekit.MeetingResponsibilitySQL, so a rep's own day and a manager's
	// view of it hold the same meetings. A seat that only imported a copy, or
	// was copied on mail about it, does not answer for the meeting.
	OnMeetingOf *ids.UserID
	MyMeetings  bool
	MeetingHost *ids.UserID
	// UnhostedMeetings is the meetings no seat answers for by that rule. It is
	// its own scope, like UnassignedQueue: somebody picks unowned work up by
	// choice, and it does not arrive in everybody's day.
	UnhostedMeetings bool
	// WithOutsideParty keeps the meetings with somebody from outside on them
	// (outsidePartySQL), in SQL before the page is cut.
	WithOutsideParty bool
	outsideParty     func(arg func(any) int) (string, error)

	// ReadableOnly drops the rows this caller may discover but not read, in SQL,
	// BEFORE the page is cut.
	//
	// For a timeline that is wrong: a withheld row is a real event, and showing
	// it with its content blanked is how a reader learns something happened
	// without learning what. For a WORKLIST it is the only correct answer. A lane
	// offers rows to act on, and a row whose subject the reader cannot read is
	// not one — worse, dropping it after the fetch spends the page on rows the
	// caller then discards, so a full page of a colleague's held meetings hides
	// the reader's own meeting sitting behind them.
	ReadableOnly bool
	// ModelReadable keeps the rows a background pass may send to a model
	// (modelReadableSQL). privateMail is the setting it is judged under.
	ModelReadable bool
	privateMail   bool
	// CollapseSeatCopies shows one row per email that several colleagues'
	// mailboxes each hold a copy of (seatcopies.go), before the page is cut.
	CollapseSeatCopies bool
	// IncludeHidden adds the hidden mail threads the caller may restore to the
	// list (hiddenMailArm). Other hidden mail stays out.
	IncludeHidden bool
	// FactsOnly reads the rows as facts for a reader that draws none of them.
	// Each row keeps its mail facts and summary. Its links, creators, write
	// affordances, commitment admissions, offered email and custom values are
	// not read.
	FactsOnly bool
	// AuthorsOnly identifies speakers and creators without loading delivery,
	// attachments or reply state for a display of who spoke last.
	AuthorsOnly bool
	// LinkedFactsOnly is FactsOnly with each row's links, for a reader that
	// draws a row from its own columns and the records it is filed under.
	LinkedFactsOnly bool
	// WithoutCopiesOf leaves out, on a collapsed page, the row that stands for
	// this activity or any mailbox copy of it, whatever filter the copy passes.
	WithoutCopiesOf *ids.UUID
	// WithinProjectID narrows to one body of work, EXCLUDING what belongs to
	// another project and keeping what belongs to none.
	//
	// It is not a second spelling of EntityType="project"+EntityID, and the
	// difference is the whole point. That pair asks "what is filed under this
	// project"; this asks "what is on this account, minus the other
	// engagement" — the anchor stays the contact or company, and the general
	// correspondence that carries no project at all stays with it. A reader
	// preparing for an ERP meeting still wants the relationship's history;
	// they do not want the datacentre migration.
	WithinProjectID *ids.ProjectID
	// ConversationAsOf keeps only the rows a drafting prompt can read at that
	// instant, before the limit. The caller must be able to open the content.
	// Rows dated later, and canceled or no-show meetings, are dropped
	// (relstrength.HappenedByNowSQL). Rows cut after the fetch would
	// spend the page and push real correspondence out of it.
	ConversationAsOf *time.Time
	// WrittenByHuman keeps only rows a human wrote (relstrength.WrittenByHumanSQL),
	// before the limit, for a reader of correspondence such as a brief.
	WrittenByHuman bool
	// PartyContactID keeps only the rows this contact is a party to
	// (ContactIsPartySQL), before the limit, for a draft written to them.
	// Nil leaves the read unnarrowed.
	PartyContactID *ids.ContactID
	// OccurredAfter / OccurredBefore bound the timeline to a range: the
	// lower end inclusive, the upper end exclusive, so a calendar day is
	// [day 00:00, next day 00:00) with no double-counting at midnight.
	OccurredAfter  *time.Time
	OccurredBefore *time.Time
	// DayDates holds a day entry to a range of dates instead, as anchors: a day
	// has no hour to fall inside the range above. Nil leaves days to that range.
	DayDates *DayDates
	// OpenStatusOnly keeps meetings whose status is still open: booked, or NULL
	// because capture writes calendar events with no status. It says nothing of
	// the start; AwaitingOutcomeAsOf does. The filter runs before the limit, so
	// held or canceled rows cannot fill a page and hide the next open one.
	OpenStatusOnly bool
	// CustomerMeetingsOnly keeps meetings linked to a customer record, by the
	// rule reporting counts customer meetings with (CustomerMeetingSQL). An
	// internal stand-up owes no customer follow-up.
	CustomerMeetingsOnly bool
	// AwaitingOutcomeAsOf keeps the meetings that owe an outcome at that instant
	// (awaitingOutcomeClause), the rule each Activity read stamps as awaiting_outcome.
	AwaitingOutcomeAsOf *time.Time
	// WaitingReplyAsOf narrows the list to the SAME thread walk WaitingReplies
	// answers for the Worklist: the newest inbound message per thread that
	// nobody has answered, as of this instant. Nil means the filter is off.
	//
	// An instant rather than a plain bool, for the reason OpenAndDueBy is one:
	// the caller resolves it (the store's own clock for an HTTP read, a fixed
	// moment for a test), so the whole read stays one snapshot rather than
	// this filter and the rest of the page judging against two different
	// clock reads.
	WaitingReplyAsOf *time.Time
	// WaitingReply asks for the same narrowing judged now. The store reads its
	// own clock, so the wait and its page judge one snapshot.
	WaitingReply bool
	// RequestCurrentAsOf admits confirmed current requests before the page limit.
	RequestCurrentAsOf *time.Time
	// RequestUnansweredAnyAge, with RequestCurrentAsOf, drops the waiting horizon
	// and keeps only the requests nobody has replied to.
	RequestUnansweredAnyAge bool
	// RequestOwedToBuyer, in a per-deal RequestCurrentAsOf read, asks what the
	// customer still awaits: whoever should work it, over mail still about the deal.
	RequestOwedToBuyer bool
	// RequestReviewAsOf reads request evidence independently of current-work admission.
	RequestReviewAsOf *time.Time
	// InactiveDealOwners, in a per-deal RequestCurrentAsOf read, are deal owners
	// who are suspended, deactivated or archived. Mail to one of them counts as
	// owed on that owner's own deals. Only the batched deal read honours it.
	InactiveDealOwners []ids.UUID
	// ownerMailIdentities is the addresses of InactiveDealOwners, keyed by owner.
	ownerMailIdentities map[string][]string
	// positions, set by ListActivitiesPositioned, receives the cursor that
	// resumes the list after each row it returns.
	positions *[]string
	// gatedApart leaves the access gate out of the statement, for a read that
	// asks auth.ActivityAccessOf about the ids the statement answers.
	gatedApart    bool
	companyAccess activitySet
	waitingAccess activitySet
	// ownDomains is the colleague-domain snapshot the waiting walk tests senders
	// against. Unexported and set by the store beside the transaction it reads
	// in, never by a caller: it is one read's snapshot, not a request parameter,
	// and a caller supplying it could widen or narrow who counts as a colleague.
	ownDomains []string
	// readerAddresses is the reader's own address snapshot, measured beside
	// ownDomains and in the same transaction, for the same reason: the
	// addressing test must judge every row of one scan against one answer.
	readerAddresses []string
	// horizonDays is how far back a wait reaches and still counts, derived from
	// this installation's own response spread (waitinghorizon.go). Unexported
	// and set beside the transaction it was measured in, for ownDomains' exact
	// reason: it is one read's snapshot rather than a request parameter, and a
	// caller supplying it could widen or narrow what the queue calls work.
	//
	// Zero means unmeasured, which the clause reads as the compiled default —
	// so a caller with no seam to measure through gets today's behaviour rather
	// than a horizon of nothing.
	horizonDays int
	// OpenAndDueBy narrows to tasks still open and already due at an instant:
	// the day's work, asked as one question.
	//
	// It exists because the caller that wants this cannot express it any other
	// way. Reading a page by recency and dropping the finished rows afterwards
	// puts the bound on the WRONG set — a pile of completed tasks fills the
	// page, the one overdue promise never reaches the reader, and the day
	// renders clear while the work is still there. A limit is only honest over
	// the rows that qualify, which means the test belongs here.
	//
	// A task with no due date is excluded: it is agreed work, but it is not
	// work for a given instant. Paired with OpenAndDueAfter, the later window
	// carries that undated backlog instead.
	OpenAndDueBy *time.Time
	// DayZone is the IANA zone a chosen due date is judged in. Empty is the
	// installation's zone. Only a member's own list sets it (dayrule).
	DayZone string
	// IncludeEmailRequests adds undated captured requests and undated commitments
	// to the execution queue, not overdue counts.
	IncludeEmailRequests    bool
	IncludeWebsiteInquiries bool
	// OpenAndDueAfter narrows the same read to work due LATER than an instant,
	// and is paired with OpenAndDueBy to ask for one window.
	//
	// It exists so "what is coming" can be a separate bounded read from "what
	// is due today", rather than one wider read split afterwards in Go. Split
	// afterwards, a full day's backlog fills the limit before a single upcoming
	// row is reached, and the reader who most needs to see next week's deadline
	// is exactly the reader who never does.
	OpenAndDueAfter *time.Time
	// RemindersDue narrows to the caller's own due reminders (taskreminder.go),
	// newest reminder first. OrRemindersDue instead widens OpenAndDueBy with
	// them, so the Worklist counts both in one statement. Both are
	// content-gated, because a reminder offers the task to act on.
	RemindersDue   bool
	OrRemindersDue bool
	// ExceptRemindersDue drops the caller's due reminders from the window. A
	// reminded task is today's work, so the upcoming count leaves it out.
	ExceptRemindersDue bool
	// CustomFilters are the request's cf_ equality filters. They read content, so
	// a row whose content the caller may not read drops out.
	CustomFilters map[string]string
	// Columns are the active custom fields the filters are checked against and
	// the page is filled from. The store sets them; a composite page reads them
	// with ActiveActivityColumns before its transaction opens. Zero fills nothing.
	Columns CustomColumns
}

// DayDates is a range of dates as day-entry anchors, From inclusive and Before
// exclusive (occurredday.AnchorIn).
type DayDates struct {
	From, Before time.Time
}

// scopeToMyMeetings turns MyMeetings into the signed-in reader's own meeting
// day, readable rows only. A caller with no user behind it has no day.
func (in *ListActivitiesInput) scopeToMyMeetings(ctx context.Context) error {
	if !in.MyMeetings {
		return nil
	}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return apperrors.ErrPermissionDenied
	}
	reader := ids.From[ids.UserKind](actor.UserID)
	in.OnMeetingOf, in.ReadableOnly = &reader, true
	return nil
}
