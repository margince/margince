// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contact360

// The sections read from the timeline and its neighbours: recent activity,
// open tasks, the two last-touch directions, who knows this contact, the
// consent guard, the enrichment evidence, and the visit delta.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/network"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/snapshotreads"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// contactReachesActivity is the reachability predicate every contact-360 section
// uses: an activity this contact is ON.
//
// Two arms, because a contact is on a message in two different ways. The LINK is
// how the message is filed — what the entity-scoped activity list walks, so the
// 360's recent rows and the full timeline agree about it. The PARTICIPANT row is
// who was actually in the conversation, and it is the only record of a contact
// who was CC'd or who attended a meeting: capture files a message under its
// counterparty, so a thread a contact was copied on is filed under somebody else
// and their own page never showed it.
//
// No deal arm, deliberately, although the COMPANY walk has one. A company's reach is
// the company's business and a deal belongs to it; a contact's page answers a
// narrower question — what did I have with THIS human — and pulling in every
// message on their employer's deals would put colleagues' threads they were
// never on onto their record.
//
// The one %s expression is used by both arms: a bind ("$3") on the page's own
// reads, a correlated column ("c.id") where a set of contacts is answered in one
// statement. Every call site passes it exactly once.
//
// One IN over both arms, not two ORed EXISTS. Postgres runs the IN as a join
// from the contact's few rows; it tests ORed EXISTS on every activity.
const contactReachesActivity = `(a.id IN (
	SELECT l.activity_id FROM activity_link l WHERE l.contact_id = %[1]s
	UNION ALL
	SELECT ap.activity_id FROM activity_participant ap WHERE ap.contact_id = %[1]s))`

// bind spells one placeholder for the predicates that take the contact as an
// expression.
func bind(pos int) string {
	return fmt.Sprintf("$%d", pos)
}

// activityScope renders the caller's activity CONTENT gate for the timeline
// rows this section hands back, defaulting to the permissive clause when the
// scope adds no predicate of its own.
func activityScope(ctx context.Context, arg func(any) int) (string, error) {
	return activityScopeUnder(ctx, arg, auth.ActivityContentClause)
}

// activityDiscoverScope is the DISCOVER gate for the timeline rows: a limited
// conversation still shows as a row, its content withheld.
func activityDiscoverScope(ctx context.Context, arg func(any) int) (string, error) {
	return activityScopeUnder(ctx, arg, auth.ActivityDiscoverClause)
}

func activityScopeUnder(ctx context.Context, arg func(any) int,
	gate func(context.Context, string, func(any) int) (string, error),
) (string, error) {
	clause, err := gate(ctx, "a", arg)
	if err != nil {
		return "", err
	}
	if clause == "" {
		return "true", nil
	}
	return clause, nil
}

// projectScope renders the body-of-work narrowing as one more WHERE term, or
// nothing when the page is unscoped. Every timeline section of this page goes
// through it, so the recent rows, the open tasks, the last-touch dates and the
// since-last-visit count cannot disagree about which project they describe.
func projectScope(opts AssembleOptions, arg func(any) int) string {
	if opts.ProjectID == nil {
		return ""
	}
	return " AND " + activities.ActivityWithinProject(arg(*opts.ProjectID))
}

// activitiesSection is the recent timeline — a summary, not a paging
// surface: page two comes from GET /activities with its own cursor.
func (s *Service) activitiesSection(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, opts AssembleOptions, out *contactsapi.Contact360) error {
	if err := requireRead(ctx, "activity"); err != nil {
		return err
	}
	extra := ""
	if opts.WrittenByHumanOnly {
		extra = " AND " + relstrength.WrittenByHumanSQL("a")
	}
	rows, hasMore, err := s.readActivities(ctx, tx, contactID, opts, extra, byRecency)
	if err != nil {
		return err
	}
	page, err := sectionPage(ctx, rows, hasMore)
	if err != nil {
		return err
	}
	out.Activities = &struct {
		Data []commonapi.Activity `json:"data"`
		Page commonapi.PageInfo   `json:"page"`
	}{Data: rows, Page: page}
	return nil
}

// nextStepsSection is the open work filed against this contact: tasks not
// yet done. A task with no due date still counts — it is owed either way.
//
// System-minted work stays IN the list: a check-in reminder is real open work
// and a reader looking at their task list wants to see it. What it must not do
// is decide the moment above the list — see byUrgencyHumanFirst for why the
// order carries that difference rather than a second query.
func (s *Service) nextStepsSection(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, opts AssembleOptions, out *contactsapi.Contact360) error {
	if err := requireRead(ctx, "activity"); err != nil {
		return err
	}
	rows, hasMore, err := s.readActivities(ctx, tx, contactID, opts, openTaskFilter, byUrgencyHumanFirst)
	if err != nil {
		return err
	}
	out.NextSteps = &struct {
		Data []commonapi.Activity `json:"data"`
		Page commonapi.PageInfo   `json:"page"`
	}{Data: rows, Page: commonapi.PageInfo{HasMore: hasMore}}
	return nil
}

// openTaskFilter is the open work nextStepsSection lists and a claim's
// task_open asks about.
const openTaskFilter = `AND a.kind = 'task' AND coalesce(a.is_done, false) = false`

// How a section's rows are ordered, and why the two differ.
//
// byRecency is the timeline's order and the one GET /activities pages by, so
// a section using it can hand out a keyset cursor that continues the same
// list. byUrgency is what a TASK list is for: the soonest deadline first,
// undated work after it, and the oldest of those ahead of the newest — the
// order a reader would put their own to-do list in. The undated tail is where
// a transcript's "I'll send it later" lands, and filing order is the only
// thing that separates two of those.
//
// A section ordered by urgency carries NO cursor: the activities list has no
// such order to continue into, so a cursor minted here would be read against
// (occurred_at, id) and page into the middle of a different list. It bounds
// at sectionCap and says has_more instead, which is what every other summary
// section does when it runs out of room.
type sectionOrder string

var (
	byRecency sectionOrder = "a.occurred_at DESC, a.id DESC"
	byUrgency sectionOrder = sectionOrder(storekit.TaskDueOrderSQL("a") + " ASC NULLS LAST, a.occurred_at ASC, a.id ASC")
)

// byUrgencyHumanFirst is byUrgency with work a colleague filed ahead of work
// the product minted for itself.
//
// The order is load-bearing, not cosmetic. The moment above the list asks "has
// anybody agreed a next step with this contact", and it may only read the page
// it was given — one capped page, sectionCap rows. Under plain urgency, a
// contact with a page of check-in reminders due sooner than their one real
// promise hides that promise on page two, and the moment reports a missing next
// step that is not missing. An absence read off a capped page is sound only if
// what it looks for sorts to the front, so the colleague-filed rows sort to the
// front and the reminders keep their urgency order behind them.
//
// The predicate is activities.SystemMintedExpr — the same captured_by namespace
// test principal.SystemMintedID spells in Go, so this order and the filter the
// rung applies stay one answer.
//
// Held by: TestASystemMintedTaskDoesNotCountAsTheNextStep
// (internal/compose/contact360/momentnextstep_test.go)
//
// A var rather than a const only because it is built from that shared
// expression: spelling the namespace inline to keep it constant is exactly the
// second copy the helper exists to prevent.
var byUrgencyHumanFirst = sectionOrder(
	"(CASE WHEN " + activities.SystemMintedExpr("a") + " THEN 1 ELSE 0 END) ASC, " + string(byUrgency),
)

// sectionPage is the section's edge in the activities list's own cursor
// vocabulary, so the record page continues from this page's last row rather
// than fetching page one again and showing every row twice.
//
// Minted by the LIST rather than here. The token carries the order it was
// minted under, and the list refuses one minted under another — which is right,
// and which makes a hand-built token beside this section a page boundary that
// works until the day the list's order is expressed differently. It was: the
// timeline is a sort-aware keyset now, and this is the caller that would
// otherwise have found out through a 422 in front of a reader.
func sectionPage(ctx context.Context, rows []commonapi.Activity, hasMore bool) (commonapi.PageInfo, error) {
	info := commonapi.PageInfo{HasMore: hasMore}
	if hasMore && len(rows) > 0 {
		cursor, err := activities.TimelineCursor(ctx, rows[len(rows)-1])
		if err != nil {
			return commonapi.PageInfo{}, err
		}
		info.NextCursor = &cursor
	}
	return info, nil
}

// readActivities is the shared body of the timeline and next-step reads.
//
// What it selects is the activities module's projection, and what it adds is
// its own: the scopes below — which activities this contact reaches, what a
// project narrowing removes, what the discover gate admits — are this page's
// question, and the column list never was. A row here answers the same fields
// a row off /activities answers, because it is read by the same list and
// folded by the same scan.
func (s *Service) readActivities(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, opts AssembleOptions, extra string, order sectionOrder) ([]commonapi.Activity, bool, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	where, err := s.ungatedActivityCandidates(ctx, tx, contactID, opts, extra, order, arg)
	if err != nil {
		return nil, false, err
	}
	if snapshotreads.Active(ctx, tx) {
		rows, more, incomplete, err := s.readSectionWindows(ctx, tx, contactID, opts, order, where, args)
		if err != nil || !incomplete {
			return rows, more, err
		}
	}
	window, err := inlineWindow(ctx, where, arg, order, draftRead(opts, order))
	if err != nil {
		return nil, false, err
	}
	bounds := []int{0}
	if order == byRecency {
		bounds = connector.FoldBounds(sectionCap + 1)
	}
	for _, bound := range bounds {
		window.fold.Rows = bound
		out, hasMore, incomplete, err := s.projectSection(ctx, tx, contactID, opts, order, window, args)
		if err != nil || !incomplete {
			return out, hasMore, err
		}
	}
	return nil, false, errors.New("a collapsed section read never ran unbounded")
}

func (s *Service) readSectionWindows(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, opts AssembleOptions, order sectionOrder, where string, args []any) ([]commonapi.Activity, bool, bool, error) {
	draft := draftRead(opts, order)
	var visible visibleWindow
	// Keep a short second pass for sparse visibility. For a longer tail
	// Postgres can fold the rest without bringing every id into memory.
	offset := 0
	for _, limit := range []int{initialWindow, initialWindow * 4} {
		batch, more, err := candidateWindow(ctx, tx, where, args, order, limit, offset)
		if err != nil {
			return nil, false, false, err
		}
		if len(batch) == 0 && more {
			break
		}
		complete, err := visible.add(ctx, tx, batch, draft, where, args)
		if err != nil {
			return nil, false, false, err
		}
		if !complete {
			break
		}
		offset += len(batch)
		if more && len(visible.shown) <= sectionCap {
			continue
		}
		var params []any
		window := visible.projection(more, func(v any) int { params = append(params, v); return len(params) })
		out, hasMore, incomplete, err := s.projectSection(ctx, tx, contactID, opts, order, window, params)
		if err != nil || !incomplete {
			return out, hasMore, false, err
		}
	}
	return nil, false, true, nil
}

func (s *Service) projectSection(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, opts AssembleOptions, order sectionOrder, window sectionWindow, args []any) ([]commonapi.Activity, bool, bool, error) {
	arg := func(v any) int { args = append(args, v); return len(args) }
	candidates, contentArm := window.where, window.content
	from, trailing, collapse := "activity a", "", order == byRecency
	if collapse {
		from = activities.SeatCopyFrom(ctx, candidates, contentArm, window.fold, arg)
		contentArm, trailing, candidates = activities.SeatCopyReadable, activities.SeatCopyColumns, "TRUE"
	}
	if !collapse {
		from, candidates = activities.BoundActivityPage(from, candidates, " ORDER BY "+string(order), sectionCap+1)
	}
	from, contentArm = activities.ActivityContentFrom(from, contentArm)
	// The SELECT list and its scan are the activities module's, so there is no
	// list here to fall behind that one.
	columns, err := activities.ActivityProjection(ctx, contentArm, arg)
	if err != nil {
		return nil, false, false, err
	}
	query := window.prefix + fmt.Sprintf(`SELECT %s%s FROM %s WHERE %s ORDER BY %s LIMIT %d`,
		columns, trailing, from, candidates, order, sectionCap+1)
	out, hasMore, incomplete, err := readSection(ctx, tx, sectionQuery{query, args, collapse, window.more, window.fold.Rows > 0}, opts.activityColumns, s.now())
	if err != nil || incomplete {
		return nil, false, incomplete, err
	}
	// A row reaches this page through a Cc or an attendance too, so each row
	// says which part this contact had in it.
	if err := activities.WithContactRole(ctx, tx, out, contactID.UUID); err != nil {
		return nil, false, false, err
	}
	return out, hasMore, false, nil
}

// draftRead reports whether a section feeds a draft, which reads content.
func draftRead(opts AssembleOptions, order sectionOrder) bool {
	return opts.WrittenByHumanOnly && order == byRecency
}

// Both the section and the claim's task check must gate these rows before exposing them.
func (s *Service) ungatedActivityCandidates(
	ctx context.Context, tx pgx.Tx, contactID ids.ContactID, opts AssembleOptions, extra string, order sectionOrder, arg func(any) int,
) (string, error) {
	contactPos := arg(contactID)
	if opts.PartyOnly && order == byRecency {
		extra += " AND " + activities.ContactIsPartySQL(bind(contactPos))
	}
	if order != byRecency {
		identities, err := storekit.MailSeatIdentitiesSQL(ctx, tx, arg)
		if err != nil {
			return "", err
		}
		extra += " AND " + activities.CurrentTaskClause("a", s.now(), identities, arg)
	}
	if draftRead(opts, order) {
		extra += " AND " + relstrength.HappenedByNowSQL("a", bind(arg(s.now().UTC())))
	}
	return fmt.Sprintf("a.archived_at IS NULL AND %s%s %s", fmt.Sprintf(contactReachesActivity, bind(contactPos)), projectScope(opts, arg), extra), nil
}

// networkSection answers "who here knows them", warmest first — the
// ordering IS the answer, so it over-fetches and ranks before capping,
// exactly as GET /contacts/{id}/network does.
func (s *Service) networkSection(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, now time.Time, out *contactsapi.Contact360) error {
	edges, err := search.EdgesForContact(ctx, tx, contactID.UUID, networkFetch)
	if err != nil {
		return err
	}
	search.SortByStrength(edges, now)
	if len(edges) > networkCap {
		edges = edges[:networkCap]
	}
	names, err := network.UserNames(ctx, tx, network.EdgeUsers(edges))
	if err != nil {
		return err
	}
	colleagues := make([]commonapi.ContactNetworkColleague, 0, len(edges))
	for _, e := range edges {
		colleagues = append(colleagues, network.WireColleague(e, names[e.UserID], now))
	}
	out.Network = &struct {
		Colleagues []commonapi.ContactNetworkColleague `json:"colleagues"`
	}{Colleagues: colleagues}
	return nil
}

// networkCap and networkFetch mirror the standalone network endpoint: the
// record page must not name a different strongest colleague than the card.
const (
	networkCap   = 10
	networkFetch = 100
)

// consentSection is the outbound guard, not the ledger: per-purpose state
// only. The append-only proof log stays at GET /contacts/{id}/consent.
func (s *Service) consentSection(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, out *contactsapi.Contact360) error {
	states, _, err := s.consent.ContactConsentTx(ctx, tx, contactID)
	if err != nil {
		return err
	}
	wire := make([]commonapi.ContactConsentState, 0, len(states))
	for _, st := range states {
		s := commonapi.ContactConsentState{
			PurposeId:                openapi_types.UUID(st.PurposeID.UUID),
			State:                    commonapi.ContactConsentStateState(st.State),
			LawfulBasis:              st.LawfulBasis,
			DoubleOptInConfirmedAt:   st.DoubleOptInConfirmedAt,
			ConfirmationPendingUntil: st.ConfirmationPendingUntil,
			UpdatedAt:                st.UpdatedAt,
		}
		if st.PurposeKey != "" {
			key := st.PurposeKey
			s.PurposeKey = &key
		}
		wire = append(wire, s)
	}
	out.Consent = &struct {
		State []commonapi.ContactConsentState `json:"state"`
	}{State: wire}
	return nil
}

// sinceLastVisitSection counts what arrived since the caller's own
// baseline. READ-ONLY: nothing here advances the mark — only view-ack does,
// because a GET that moved it would destroy the answer the caller opened
// the page to read.
func (s *Service) sinceLastVisitSection(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, opts AssembleOptions, out *contactsapi.Contact360) error {
	if err := requireRead(ctx, "activity"); err != nil {
		return err
	}
	var view contactsapi.Contact360SinceLastVisit
	since, visited, err := s.baselineFor(ctx, tx, contactID)
	if err != nil {
		return err
	}
	if visited {
		view.BaselineAt = &since
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	contactPos, sincePos := arg(contactID), arg(since)
	query := fmt.Sprintf(`SELECT a.id FROM activity a
 WHERE a.archived_at IS NULL AND a.created_at > $%d AND %s%s`,
		sincePos, fmt.Sprintf(contactReachesActivity, bind(contactPos)), projectScope(opts, arg))
	view.NewActivities, err = auth.CountReadableActivities(ctx, tx, query, args)
	if err != nil {
		return err
	}
	out.SinceLastVisit = &view
	return nil
}

// actingUser resolves the user a baseline belongs to. It answers for agents
// too — an agent's UserID is the granting human's — so it is a lookup, not
// a gate: Acknowledge's auth.RequireHuman is what keeps an agent from
// writing that human's mark.
func actingUser(ctx context.Context) (ids.UserID, error) {
	p, ok := principal.Actor(ctx)
	if !ok || p.UserID == (ids.UUID{}) {
		return ids.UserID{}, fmt.Errorf(
			"the visit baseline is per-user and this call carries no user: %w",
			apperrors.ErrPermissionDenied,
		)
	}
	return ids.From[ids.UserKind](p.UserID), nil
}

// baselineFor reads the caller's own mark. The user_id predicate is the
// whole scope and has to be written out: without it one rep would read
// another rep's reading history. It is also sufficient, because core 0225
// collapsed user_record_view's unique key to (user_id, entity_type,
// entity_id).
//
// An agent has no mark of its own and does not borrow its granting human's. A
// passport carries that human's UserID, so the predicate alone answers with
// their reading history.
//
// The response would then carry the instant that human last looked at this
// contact. An agent reads the timeline whole instead, which is what a reader
// who has never visited sees.
func (s *Service) baselineFor(ctx context.Context, tx pgx.Tx, contactID ids.ContactID) (at time.Time, visited bool, err error) {
	if err := auth.RequireHuman(ctx); err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return time.Time{}, false, nil
		}
		return time.Time{}, false, err
	}
	userID, err := actingUser(ctx)
	if err != nil {
		return time.Time{}, false, err
	}
	err = tx.QueryRow(ctx, `
		SELECT last_viewed_at FROM user_record_view
		WHERE user_id = $1 AND entity_type = $2 AND entity_id = $3`,
		userID, entityTypeContact, contactID).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return at, true, nil
}
