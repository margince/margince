// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// The meeting the brief is about, read under the caller's own scope.
//
// One query, not four. The deal and the attendees come back beside the meeting
// row from sub-selects that each carry their own row-scope predicate, because a
// section that reads the row and then walks its children is how a composite
// read starts costing per attendee.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/labeltranslation"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/dealseat"
	"github.com/margince/margince/backend/internal/shared/kernel/employment"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// attendeeCap bounds who is named. This is "who is in the room" for prep, not
// the invite list — past a handful the reader is scanning names instead of
// noticing who they have never met.
const attendeeCap = 8

// scopeAll is the predicate an unbounded caller gets. The clause helpers return
// empty for "narrows nothing", and an empty string is not a legal SQL fragment.
const scopeAll = "TRUE"

// scopeNone matches no row, for an object the caller holds no read grant on.
const scopeNone = "FALSE"

// meeting is the room, as the brief reads it.
type meeting struct {
	ID       ids.UUID
	Subject  string
	StartsAt time.Time
	DateOnly bool
	// DurationSeconds is the booked length; nil when the meeting has none.
	DurationSeconds *int32
	// Opens is when the room opens (opensAt), the ceiling on what came before.
	Opens     time.Time
	Deal      *dealRow
	Project   *projectRow
	Attendees []attendeeRow
	// Room is every attendee this caller may see, uncapped. Attendees above is
	// the DISPLAY list and stops at attendeeCap, so a reader is not scanning
	// names — but "who was in this room" is a different question from "who do
	// we name", and history shared only with the ninth contact is still this
	// room's history.
	Room []ids.UUID
}

// dealRow is the deal this meeting is linked to, if the caller may read it.
// Absent means either no linked deal or no deal grant, and the brief says
// neither: it simply has no deal line, because guessing which it was would be a
// claim about the caller's own permissions.
type dealRow struct {
	ID          ids.UUID
	Name        string
	Stage       string
	AmountMinor *int64
	Currency    string
	CloseDate   *time.Time
	// CompanyID is the buyer's company the deal is with; nil when it names none.
	CompanyID *ids.UUID
}

// projectRow is the body of work this meeting belongs to, if the meeting is
// filed under one and the caller may read it. Absent is the ordinary case:
// most meetings carry no project, and the brief simply says nothing about one.
type projectRow struct {
	ID            ids.UUID
	Name          string
	Key           string
	Phase         string
	TargetEndDate *time.Time
}

// attendeeRow is one contact in the room, with what a reader needs to open a
// conversation with them: what they do, what seat they hold on the deal, and
// when we last spoke.
type attendeeRow struct {
	ContactID ids.UUID `json:"contact_id"`
	FullName  string   `json:"full_name"`
	Title     string   `json:"title"`
	DealRole  string   `json:"deal_role"`
	// Organizer and AtDealCompany are what leadFirst picks the lead by.
	Organizer     bool `json:"organizer"`
	AtDealCompany bool `json:"at_deal_company"`
	// LastTouch is the newest conversation with this attendee BEFORE this
	// meeting. Null is the first-time flag: it means nothing was ever captured
	// with them, which is exactly "you have not met".
	LastTouch *touchRow `json:"last_touch"`
}

// touchRow is the newest conversation the meeting query names for an attendee,
// with the precision read off that same row.
type touchRow struct {
	At       time.Time `json:"at"`
	DateOnly bool      `json:"date_only"`
}

// occurred is the touch as the brief reads it; nil is no touch at all.
func (r *touchRow) occurred() *Occurred {
	if r == nil {
		return nil
	}
	return &Occurred{At: r.At, DateOnly: r.DateOnly}
}

// firstTime reports whether the reader is meeting this contact for the first
// time. It is derived rather than stored so it cannot disagree with the
// timestamp printed beside it.
func (a attendeeRow) firstTime() bool { return a.LastTouch == nil }

// readMeeting loads the meeting and its room.
//
// It refuses anything that is not a meeting. The route is reached from a
// meeting moment on the contact page, and a "pre-meeting brief" over an email
// would be a brief about a conversation that has already happened — the reader
// would prepare for a room nobody booked.
//
// requested is the project the caller asked to prepare for, already gated.
// It narrows the attendees' last-touch dates only when the meeting itself is
// filed under no project: a filed meeting's own project wins, and a request
// that disagrees with it is refused by resolveScope after this read.
func (s *Service) readMeeting(ctx context.Context, tx pgx.Tx, activityID ids.UUID, requested *ids.ProjectID, now time.Time, language string) (meeting, error) {
	if err := auth.EnsureActivityContentVisibleLive(ctx, tx, activityID); err != nil {
		return meeting{}, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	idPos := arg(activityID)
	requestedPos := arg(nullableProject(requested))
	// A last touch is an exchange as the contact page counts it, so the arc and
	// the attendee line read one rule (relstrength.InteractionCountsAtSQL).
	nowAt := fmt.Sprintf("$%d", arg(now))
	happened := relstrength.InteractionCountsAtSQL("pa", nowAt)
	clauses, err := roomClauses(ctx, tx, arg)
	if err != nil {
		return meeting{}, err
	}

	var out meeting
	var subject *string
	var deal dealRow
	var dealID *ids.UUID
	var stage, currency *string
	var attendees []byte
	var project projectRow
	var projectID *ids.UUID
	// The brief's own language, as the sentences around the stage are.
	stageName := labeltranslation.SQLIn(language, "s.name", "s.name_translations", arg)
	err = tx.QueryRow(ctx, fmt.Sprintf(meetingQuery, clauses.deal, clauses.contact, idPos, clauses.touch, clauses.seat, clauses.project, requestedPos,
		clauses.amount, happened, stageName, clauses.employer, clauses.currency), args...).
		Scan(&out.ID, &out.StartsAt, &out.DateOnly, &out.DurationSeconds, &subject,
			&dealID, &deal.Name, &stage, &deal.AmountMinor, &currency, &deal.CloseDate, &deal.CompanyID,
			&projectID, &project.Name, &project.Key, &project.Phase, &project.TargetEndDate,
			&attendees)
	if errors.Is(err, pgx.ErrNoRows) {
		// The visibility probe passed, so the row exists and the caller may
		// read it; failing HERE means it is not a booked meeting. Not-found is
		// the honest answer for a brief that has no meeting to be about.
		return meeting{}, apperrors.ErrNotFound
	}
	if err != nil {
		return meeting{}, fmt.Errorf("read the meeting: %w", err)
	}

	if subject != nil {
		out.Subject = *subject
	}
	if projectID != nil {
		project.ID = *projectID
		out.Project = &project
	}
	if dealID != nil {
		deal.ID = *dealID
		deal.Stage = deref(stage)
		deal.Currency = deref(currency)
		out.Deal = &deal
	}
	full, err := decodeAttendees(attendees)
	if err != nil {
		return meeting{}, err
	}
	full = leadFirst(full)
	for _, attendee := range full {
		out.Room = append(out.Room, attendee.ContactID)
	}
	out.Attendees = full
	if len(out.Attendees) > attendeeCap {
		out.Attendees = out.Attendees[:attendeeCap]
	}
	return out, nil
}

// meetingQuery reads the room in one statement. The %s are the deal, contact and
// last-touch row-scope clauses. They decide what the caller may be told rather
// than filter it afterwards. Two more are the edge admissions on the seat join
// and on the employment check that orders the lead first.
//
// last_touch is the newest conversation with that attendee that has happened
// by now. The first-time flag reads it: null means we have never exchanged
// anything with them, which is "you have not met".
var meetingQuery = `
	SELECT a.id, a.occurred_at, a.occurred_precision = 'day', a.duration_seconds, a.subject,
	       d.id, COALESCE(d.name, ''), d.stage_name, d.amount_minor, d.currency, d.expected_close_date, d.company_id,
	       pr.id, COALESCE(pr.name, ''), COALESCE(pr.key, ''), COALESCE(pr.phase, ''), pr.target_end_date,
	       COALESCE((
	         SELECT json_agg(json_build_object(
	                  'contact_id', p.id,
	                  'full_name', p.full_name,
	                  'title', COALESCE(p.title, ''),
	                  'deal_role', COALESCE(r.role, ''),
	                  'organizer', parts.organizer,
	                  'at_deal_company', EXISTS (
	                    SELECT 1 FROM relationship e
	                    WHERE e.contact_id = p.id AND e.company_id = d.company_id AND e.kind = 'employment'
	                      AND ` + employment.IsCurrentSQL("e.ended_at") + ` AND e.archived_at IS NULL
	                      AND %[11]s),
	                  'last_touch', (
	                    SELECT json_build_object('at', pa.occurred_at, 'date_only', pa.occurred_precision = 'day')
	                    FROM activity pa
	                    JOIN activity_participant pp ON pp.activity_id = pa.id
	                    WHERE pp.contact_id = p.id AND pa.archived_at IS NULL
	                      AND pa.id <> a.id AND pa.occurred_at <= a.occurred_at -- occurred_at raw: a touch before this meeting, an ordering of rows
	                      AND %[9]s
	                      AND ` + auth.WorkspaceAudienceSQL("pa") + `
	                      AND %[4]s
	                      -- Workspace-visible messages only. A brief is read by
	                      -- colleagues who were not on the mail, and a last-touch
	                      -- that moved when a held message arrived would tell
	                      -- them it arrived — the timestamp is the disclosure,
	                      -- without a word of the message.
	                      --
	                      -- Spelled here rather than through auth.AudienceWorkspaceOnly
	                      -- because this statement is assembled with positional
	                      -- format verbs and a concatenated fragment would land
	                      -- inside one; the rule is the same and
	                      -- TestEveryAggregateAsksTheAudience holds the pair.
	                      --
	                      -- Scoped with the rest of the brief. This is the number
	                      -- a reader trusts most, and it is the one that leaks:
	                      -- narrow the deal and leave this alone and the brief
	                      -- says "last spoke 3 days ago" counting a conversation
	                      -- about the other engagement entirely. The meeting's
	                      -- own filing wins; a requested project narrows only a
	                      -- meeting filed under none.
	                      AND (COALESCE(pr.id, $%[7]d::uuid) IS NULL OR EXISTS (
	                            SELECT 1 FROM activity_link tl
	                            WHERE tl.activity_id = pa.id AND tl.project_id = COALESCE(pr.id, $%[7]d::uuid))
	                          OR NOT EXISTS (
	                            SELECT 1 FROM activity_link tf
	                            WHERE tf.activity_id = pa.id AND tf.project_id IS NOT NULL))
	                    ORDER BY pa.occurred_at DESC, pa.id DESC LIMIT 1
	                  ))
	                ORDER BY p.full_name, p.id)
	         FROM (SELECT ap.contact_id, bool_or(ap.role = 'organizer') AS organizer FROM activity_participant ap
	                WHERE ap.activity_id = a.id AND ap.contact_id IS NOT NULL GROUP BY ap.contact_id) parts
	         JOIN contact p ON p.id = parts.contact_id AND p.archived_at IS NULL
	         LEFT JOIN relationship r ON r.contact_id = p.id AND r.deal_id = d.id
	              AND ` + dealseat.CurrentSQL("r") + `
	              AND %[5]s
	         WHERE %[2]s
	       ), '[]'::json)
	FROM activity a
	LEFT JOIN LATERAL (
	  SELECT prj.id, prj.name, prj.key, prj.phase, prj.target_end_date
	  FROM activity_link pl
	  JOIN project prj ON prj.id = pl.project_id AND prj.archived_at IS NULL
	  WHERE pl.activity_id = a.id AND pl.project_id IS NOT NULL AND %[6]s
	  LIMIT 1
	) pr ON TRUE
	LEFT JOIN LATERAL (
	  -- ALIASED, because %[8]s is a CASE when a mask applies and Postgres names
	  -- an unaliased expression as a placeholder name. The outer select reads the
	  -- amount from this derived table, so without the alias a masked caller gets a
	  -- column-not-found error rather than a withheld figure.
	  SELECT dd.id, dd.name, %[10]s AS stage_name, %[8]s AS amount_minor, %[12]s AS currency, dd.expected_close_date, dd.company_id
	  FROM activity_link dl
	  JOIN deal dd ON dd.id = dl.deal_id AND dd.archived_at IS NULL
	  LEFT JOIN stage s ON s.id = dd.stage_id
	  WHERE dl.activity_id = a.id AND dl.deal_id IS NOT NULL AND %[1]s
	  -- The meeting's own project decides WHICH deal this brief is about. An
	  -- account running two engagements carries two open deals, and picking by
	  -- close date alone named whichever happened to land first — a header
	  -- confidently about the other body of work. Nulls sort last, so an
	  -- unattributed meeting keeps the old ordering exactly. After the project,
	  -- an open deal wins over a closed one: a meeting is prepared for the
	  -- deal still in play, whatever the closed one's close date was.
	  ORDER BY (pr.id IS NOT NULL AND dd.project_id = pr.id) DESC,
	           (dd.status = 'open') DESC,
	           dd.expected_close_date NULLS LAST, dd.id
	  LIMIT 1
	) d ON TRUE
	WHERE a.id = $%[3]d AND a.kind = 'meeting' AND a.archived_at IS NULL`

// roomScopes is every row-scope clause the meeting statement composes, each
// deciding what the caller may be TOLD rather than filtering afterwards.
type roomScopes struct {
	deal, contact, project, touch, seat, employer string
	// amount is the deal's money rendered under the caller's field masks — a
	// projection rather than a clause, because a masked figure withholds the
	// NUMBER and keeps the deal. The brief is grounding for generated prose, so
	// a figure that reaches it reaches the letter.
	amount string
	// currency answers to its own mask as well as the amount's, as the deal
	// read does.
	currency string
}

// roomClauses renders the row-scope clauses, the two edge admissions and the
// masked amount and currency.
//
// The last-touch sub-select reads ACTIVITIES, so it takes the activity row
// scope like every other activity read on this page. Without it the brief
// reports when an attendee last spoke to us using a conversation this
// caller may not open — the timing, and the fact that any correspondence
// exists at all, are both disclosures the scope exists to prevent.
//
// The seat's ROLE is the only thing the edge contributes, so a caller
// refused the edge gets the join matched away rather than the room emptied:
// `deal_role` reads as the empty string, exactly as it does for an attendee
// who holds no seat. Nothing is filtered, so the attendee list and its cap
// are untouched — which is what keeps this a withheld FIELD and not a
// withheld section, on a response that carries no channel to name one.
func roomClauses(ctx context.Context, tx pgx.Tx, arg func(any) int) (roomScopes, error) {
	var out roomScopes
	var err error
	if out.deal, err = scopeFor(ctx, "deal", "dd", arg); err != nil {
		return roomScopes{}, err
	}
	if out.contact, err = scopeFor(ctx, "contact", "p", arg); err != nil {
		return roomScopes{}, err
	}
	if out.project, err = projectJoinPredicate(ctx, "prj", arg); err != nil {
		return roomScopes{}, err
	}
	if out.touch, err = auth.ActivityDiscoverClause(ctx, "pa", arg); err != nil {
		return roomScopes{}, err
	}
	if out.touch == "" {
		out.touch = scopeAll
	}
	if out.seat, err = edgeJoinPredicate(ctx, "r", arg); err != nil {
		return roomScopes{}, err
	}
	// leadFirst puts an attendee who works at the deal's company first, so the
	// order alone would tell a caller refused the edge who works there.
	if out.employer, err = edgeJoinPredicate(ctx, "e", arg); err != nil {
		return roomScopes{}, err
	}
	// The INNER alias, because the outer select reads this sub-select's column
	// rather than the deal's: masking it at the source means the pass-through
	// above cannot be the way around it.
	if out.amount, err = auth.MaskedColumnSQL(ctx, tx, "deal", "amount_minor", "dd", "amount_minor", arg); err != nil {
		return roomScopes{}, err
	}
	if out.currency, err = auth.MaskedColumnSQL(ctx, tx, "deal", "currency", "dd", "currency", arg); err != nil {
		return roomScopes{}, err
	}
	return out, nil
}

// nullableProject binds a requested project as a nullable uuid, so the
// meeting statement has one shape whether or not a project was requested.
func nullableProject(requested *ids.ProjectID) *ids.UUID {
	if requested == nil {
		return nil
	}
	return &requested.UUID
}

// edgeJoinPredicate renders the edge's admission as a JOIN predicate. A caller
// who holds the edge grant gets the endpoint conjunction. One who does not gets
// the never-matches predicate.
//
// A refusal becomes `false` rather than an error because this edge decorates a
// row it does not select. The alternative shapes are both worse: failing the
// read would deny a meeting brief the caller may otherwise see in full, and
// dropping the attendee would make a withheld ROLE look like an absent CONTACT.
func edgeJoinPredicate(ctx context.Context, alias string, arg func(any) int) (string, error) {
	clause, err := auth.EdgeReadScope(ctx, alias, arg)
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return "FALSE", nil
	}
	if err != nil {
		return "", err
	}
	if clause == "" {
		return scopeAll, nil
	}
	return clause, nil
}

// scopeFor renders one object's row-scope clause, substituting the
// narrows-nothing predicate for the helper's empty string. An empty clause
// means the caller is unbounded for that object, never that the gate is skipped.
// projectJoinPredicate admits the meeting's engagement, or matches it away.
//
// TWO GATES, not one, and conflating them is what this function exists to
// prevent. Row scope (scopeFor below) decides WHICH projects a caller may see;
// the OBJECT grant decides whether they may see projects at all. Since projects
// became workspace-readable, row scope returns an unrestricted clause to
// everyone — so a caller holding no project grant would have read the
// engagement's name, key, phase and target date straight off a meeting they
// could otherwise open.
//
// A refusal becomes a never-match rather than an error, the way the seat edge
// beside it does: the project decorates a brief it does not select, so a caller
// without the grant gets the brief with no project line — the same shape as a
// meeting filed under nothing — rather than losing a brief they may read.
func projectJoinPredicate(ctx context.Context, alias string, arg func(any) int) (string, error) {
	if err := auth.Require(ctx, "project", principal.ActionRead); err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return "FALSE", nil
		}
		return "", err
	}
	return scopeFor(ctx, "project", alias, arg)
}

func scopeFor(ctx context.Context, object, alias string, arg func(any) int) (string, error) {
	// The object half first. ScopeClauseFor answers WHICH rows and never
	// whether this caller may read the kind at all — under row_scope=all it
	// answers `scopeAll`, so a seat holding activity and contact and no DEAL
	// grant would be handed the deal's name, stage, amount and close date in
	// the brief. The brief's own entry asks the activity and contact grants and
	// has never asked this one.
	//
	// A false clause rather than a refusal, which is the shape this file
	// already chose one comment above: the join matches nothing, the band is
	// simply absent, and the rest of the brief stands. Emptying the room over
	// a band the caller was never entitled to would be the worse answer.
	if !auth.ReadGranted(ctx, object) {
		return scopeNone, nil
	}
	clause, err := auth.ScopeClauseFor(ctx, object, alias, arg)
	if err != nil {
		return "", err
	}
	if clause == "" {
		return scopeAll, nil
	}
	return clause, nil
}

// decodeAttendees reads the sub-select's JSON into the room, UNCAPPED.
//
// The display cap is applied by the caller, which also keeps the full set: a
// list bounded here would make "who was in this room" unanswerable, and the
// prior-meeting history is matched on the room rather than on the names the
// brief prints. The sub-select already carries the row-scope predicate that
// decides which names may appear at all.
func decodeAttendees(raw []byte) ([]attendeeRow, error) {
	var decoded []attendeeRow
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, fmt.Errorf("decode the meeting attendees: %w", err)
	}
	return decoded, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// opensAt is when a meeting opens: its start. A day meeting opens when its date
// begins in the installation zone, since its stored noon is no hour.
func opensAt(room meeting, zone *time.Location) time.Time {
	if !room.DateOnly {
		return room.StartsAt
	}
	return occurredday.Begins(room.StartsAt, zone)
}
