// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package network

// The HTTP surface: who knows this contact, and how is this deal covered.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/activitywhen"
	"github.com/margince/margince/backend/internal/compose/draftvoice"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// Reads serves the network HTTP surface.
//
// Named Reads rather than Handlers because compose embeds it alongside the
// briefs handlers, and two embedded types called Handlers collide.
type Reads struct {
	pool *pgxpool.Pool
	// contacts names the stakeholders a coverage payload seats. Injected rather
	// than re-implemented here: ContactNames carries the contact object gate as
	// well as the row scope, and a second copy of that read is a second place
	// for one of the two halves to go missing.
	contacts *contacts.Store
	// now is injected so the decayed scores are testable against a fixed
	// clock. A score that reads time.Now() inside the handler cannot be
	// asserted on without sleeping.
	now func() time.Time
	// introNoteLane phrases the forwardable introduction note. Nil is an
	// ordinary configuration, not a failure: the note is then written from the
	// template, which is a note a colleague can actually paste.
	introNoteLane Completer
	// introNoteRules reads the team rules the note follows; a model draft is
	// refused when it cannot.
	introNoteRules draftvoice.RulesReader
	// askedRoutes knows which routes to a contact are already spoken for, so a
	// route the server would refuse with a 409 is not offered as though it
	// were free. Nil leaves every route available, which is what the tab
	// showed before this seam existed.
	askedRoutes AskedRoutes
	// seatGaps answers which colleagues are on the contact's threads without a
	// connected mailbox. Nil leaves capture_gaps empty.
	seatGaps SeatGaps
}

// SeatGaps reads the colleagues on a contact's threads who have no connected
// mailbox. It runs in the caller's transaction, after the contact read gates.
type SeatGaps func(ctx context.Context, tx pgx.Tx, contactID ids.UUID) (capture.UncapturedSeats, error)

// WithSeatGaps binds the reader behind the capture_gaps notice.
func (h Reads) WithSeatGaps(gaps SeatGaps) Reads {
	h.seatGaps = gaps
	return h
}

// NewReads builds the network surface over the pool.
func NewReads(pool *pgxpool.Pool, ppl *contacts.Store) Reads {
	return Reads{pool: pool, contacts: ppl, now: func() time.Time { return time.Now().UTC() }}
}

// GetContactNetwork implements GET /contacts/{id}/network.
func (h Reads) GetContactNetwork(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	contactID := ids.From[ids.ContactKind](ids.UUID(id))
	now := h.now()
	var out contactsapi.ContactNetwork
	out.ContactId = id
	out.Colleagues = []commonapi.ContactNetworkColleague{}
	out.CaptureGaps = []contactsapi.ContactCaptureGap{}

	ctx := r.Context()
	err := database.WithTx(ctx, h.pool, func(tx pgx.Tx) error {
		// EdgesForContact carries both gates: the contact grant, and the row
		// probe that 404s a contact this caller cannot read. Capture privacy
		// rides that probe, so an unpromoted contact discloses neither its
		// existence nor who talks to it.
		// Over-fetch, rank by warmth, THEN cap. Capping in SQL would cap by
		// last contact, and the answer this endpoint promises is who is
		// warmest — a recent one-line reply would evict the colleague who has
		// worked the account for a year.
		edges, err := search.EdgesForContact(ctx, tx, contactID.UUID, contactNetworkFetch)
		if err != nil {
			return err
		}
		search.SortByStrength(edges, now)
		if len(edges) > contactNetworkCap {
			edges = edges[:contactNetworkCap]
		}
		names, err := UserNames(ctx, tx, EdgeUsers(edges))
		if err != nil {
			return err
		}
		for _, e := range edges {
			out.Colleagues = append(out.Colleagues, WireColleague(e, names[e.UserID], now))
		}
		if h.seatGaps == nil {
			return nil
		}
		gaps, err := h.seatGaps(ctx, tx, contactID.UUID)
		if err != nil {
			return err
		}
		out.CaptureGapsTotal = gaps.Total
		for _, g := range gaps.Seats {
			out.CaptureGaps = append(out.CaptureGaps, contactsapi.ContactCaptureGap{
				UserId: openapi_types.UUID(g.UserID), DisplayName: g.DisplayName,
				Invited: g.Invited, LastOnThreadAt: g.LastOnThread,
				LastOnThreadPrecision: activitywhen.Stated(g.LastOnThreadPrecision),
			})
		}
		return nil
	})
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// contactNetworkCap bounds the answer. The question is "who should I ask", and
// nobody reads past the tenth name; an uncapped list would also make the
// payload grow with a contact's history rather than with its relevance.
const contactNetworkCap = 10

// contactNetworkFetch is how many edges are read before ranking. Generous
// relative to the cap because the ranking is the point: too tight a fetch
// reintroduces the eviction it exists to prevent.
const contactNetworkFetch = 100

// GetDealCoverage implements GET /deals/{id}/coverage.
func (h Reads) GetDealCoverage(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	dealID := ids.From[ids.DealKind](ids.UUID(id))
	now := h.now()
	var out dealsapi.DealCoverage
	out.DealId = id

	ctx := r.Context()
	err := database.WithTx(ctx, h.pool, func(tx pgx.Tx) error {
		// The deal gate first: a coverage payload names the deal's contacts, so
		// a caller who cannot read the deal must not learn who sits on it.
		if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
			return err
		}
		// EnsureVisibleLive, not EnsureVisible: the latter returns early for an
		// unbounded caller without probing, so an unknown or archived deal id
		// answered 200 with an empty coverage payload instead of 404. Existence
		// is not disclosed — and neither is non-existence confirmed.
		if err := auth.EnsureVisibleLive(ctx, tx, "deal", dealID.UUID); err != nil {
			return err
		}
		coverage, err := CoverageFor(ctx, tx, dealID, now)
		if err != nil {
			return err
		}
		// Only this page shows when a seat last wrote. So the status card, the
		// assistant and the intro paths neither pay for that read nor fail on it.
		if coverage.SeatsInbound, err = readSeatsInbound(ctx, tx, coverage.Stakeholders, now); err != nil {
			return err
		}
		seated, err := h.seatNames(ctx, tx, coverage)
		if err != nil {
			return err
		}
		if coverage.Pairs, err = readSeatPairs(ctx, tx, coverage, seated); err != nil {
			return err
		}
		names, err := UserNames(ctx, tx, coverageUsers(coverage))
		if err != nil {
			return err
		}
		out = wireCoverage(coverage, names, seated)
		return nil
	})
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// WireColleague renders one edge. A `none` band carries NO number: "we have
// never spoken" and "we spoke and it went cold" are different facts, and a
// zero renders them identically.
//
// Exported so the contact composite read renders a colleague exactly as this
// endpoint does — two spellings of the same row would let the network card and
// the record page disagree about who is warmest.
func WireColleague(e search.InteractionEdge, name string, now time.Time) commonapi.ContactNetworkColleague {
	score := e.StrengthOf(now)
	out := commonapi.ContactNetworkColleague{
		UserId:          openapi_types.UUID(e.UserID),
		DisplayName:     name,
		StrengthBucket:  commonapi.ContactNetworkColleagueStrengthBucket(score.Bucket),
		Interactions90d: e.Count90d,
		TwoWay:          new(twoWayExchange(e.InCount90d, e.SentCount90d, e.OutCount90d)),
		// The direction split, from the same projection the score reads.
		// Without it a surface can say "6 exchanges" but not "6 two-way
		// exchanges" or "replied 2 days ago", and cannot tell a live
		// correspondence from six unanswered sends — which is the
		// distinction that decides whether this colleague is a route in.
		Inbound90d:  &e.InCount90d,
		Outbound90d: &e.OutCount90d,
		Sent90d:     e.SentCount90d,
	}
	if score.Bucket != relstrength.BucketNone {
		strength := score.Strength
		out.Strength = &strength
	}
	last := e.LastAt
	out.LastAt = &last
	out.LastPrecision = occurredday.ClockPrecision[commonapi.OccurredPrecision](&last, e.LastAtDateOnly)
	// Null means it never happened in that direction, which is not the same
	// as "long ago" — the projection keeps them distinct and so does the wire.
	out.LastInboundAt = e.LastInboundAt
	out.LastOutboundAt = e.LastOutbound
	return out
}

// wireLines names each current colleague and readable seat who exchanged mail
// or met. Nil when the reader may not say, so absence never reads as silence.
func wireLines(c DealCoverage, names map[ids.UUID]string) *[]dealsapi.DealCoverageLine {
	if c.Pairs == nil {
		return nil
	}
	lines := []dealsapi.DealCoverageLine{}
	for _, p := range c.Pairs.Pairs {
		lines = append(lines, dealsapi.DealCoverageLine{
			UserId: openapi_types.UUID(p.UserID), ContactId: openapi_types.UUID(p.ContactID),
			ColleagueName: names[p.UserID],
			LastInboundAt: p.LastInboundAt, LastInboundPrecision: activitywhen.Stated(p.InboundPrecision),
			LastOutboundAt: p.LastOutboundAt, LastOutboundPrecision: activitywhen.Stated(p.OutboundPrecision),
			LastMetAt: p.LastMetAt, LastMetPrecision: activitywhen.Stated(p.MetPrecision),
		})
	}
	return &lines
}

func wireCoverage(
	c DealCoverage, names map[ids.UUID]string, contacts map[ids.UUID]string,
) dealsapi.DealCoverage {
	out := dealsapi.DealCoverage{
		DealId:       openapi_types.UUID(c.DealID),
		Stakeholders: []dealsapi.DealCoverageSeat{},
		OurSide:      []commonapi.ContactNetworkColleague{},
		Risks:        []dealsapi.DealCoverageRisk{},
		// Present and empty on every read, never absent: the contract requires
		// it, and a client that had to tell "no sections were withheld" from
		// "the server did not say" would be guessing at exactly the question
		// this array exists to answer.
		SectionsOmitted: []dealsapi.DealCoverageSectionsOmitted{},
	}
	for _, section := range c.SectionsOmitted {
		out.SectionsOmitted = append(out.SectionsOmitted,
			dealsapi.DealCoverageSectionsOmitted(section))
	}
	if len(c.SectionsOmitted) == 0 {
		threshold := c.MaxEngagedSeats
		out.MaxEngagedSeats = &threshold
	}
	for _, s := range c.Stakeholders {
		seat := dealsapi.DealCoverageSeat{
			ContactId: openapi_types.UUID(s.ContactID), Role: s.Role, Engaged: s.Engaged,
		}
		// Absent rather than empty when the caller may not read the contact:
		// the seat still counts toward coverage, and a "" would render as a
		// nameless row that looks like a data fault rather than a boundary.
		if name, ok := contacts[s.ContactID]; ok {
			seat.ContactName = &name
		}
		if c.Pairs != nil {
			if reach, ok := c.Pairs.Reach[s.ContactID]; ok {
				seat.Reach = (*dealsapi.DealCoverageSeatReach)(&reach)
			}
		}
		if inbound, ok := c.SeatsInbound[s.ContactID]; ok {
			seat.LastInboundAt = &inbound.At
			seat.LastInboundPrecision = activitywhen.Stated(inbound.Precision)
		}
		out.Stakeholders = append(out.Stakeholders, seat)
	}
	for _, e := range OurColleagues(c.OurSide) {
		colleague := commonapi.ContactNetworkColleague{
			UserId:          openapi_types.UUID(e.UserID),
			DisplayName:     names[e.UserID],
			StrengthBucket:  commonapi.ContactNetworkColleagueStrengthBucket(e.Strength.Bucket),
			Interactions90d: e.Count90d,
		}
		if e.Strength.Bucket != relstrength.BucketNone {
			strength := e.Strength.Strength
			colleague.Strength = &strength
		}
		out.OurSide = append(out.OurSide, colleague)
	}
	out.Lines = wireLines(c, names)
	for _, r := range c.Risks {
		risk := dealsapi.DealCoverageRisk{
			Kind:       dealsapi.DealCoverageRiskKind(r.Kind),
			Summary:    r.Summary,
			ContactIds: wireIDs(r.ContactIDs),
			UserIds:    wireIDs(r.UserIDs),
		}
		// Only going-cold carries a day count. Sending a zero on the others
		// would read as "touched today", which is the opposite of the truth on
		// a departure finding that says nothing about recency at all.
		if r.Kind == RiskGoingCold {
			days := r.DaysSinceTouch
			risk.DaysSinceTouch = &days
		}
		out.Risks = append(out.Risks, risk)
	}
	return out
}

func wireIDs(in []ids.UUID) *[]openapi_types.UUID {
	if len(in) == 0 {
		return nil
	}
	out := make([]openapi_types.UUID, 0, len(in))
	for _, id := range in {
		out = append(out, openapi_types.UUID(id))
	}
	return &out
}

// EdgeUsers lists the users an edge set names, for UserNames.
func EdgeUsers(edges []search.InteractionEdge) []ids.UUID {
	out := make([]ids.UUID, 0, len(edges))
	for _, e := range edges {
		out = append(out, e.UserID)
	}
	return out
}

func coverageUsers(c DealCoverage) []ids.UUID {
	out := make([]ids.UUID, 0, len(c.OurSide))
	for _, e := range c.OurSide {
		out = append(out, e.UserID)
	}
	if c.Pairs != nil {
		for _, p := range c.Pairs.Pairs {
			out = append(out, p.UserID)
		}
	}
	return out
}

// seatNames names the stakeholders on a coverage payload.
//
// It delegates to contacts.ContactNames rather than reading `contact` here, and
// that is the whole point of the function: ContactNames carries BOTH halves of
// the gate — the contact object check and the row-scope clause — and a copy of
// that read in this package would be a second place for one half to go
// missing. It went missing here once already: this started life as a local
// query with the row scope and no object gate, so a caller holding deal:read
// without contact:read was named the deal's contacts.
//
// A contact the caller may not read is simply absent from the map, and their
// seat ships unnamed: how many contacts carry a deal is not the secret, only who
// they are.
func (h Reads) seatNames(ctx context.Context, tx pgx.Tx, c DealCoverage) (map[ids.UUID]string, error) {
	if len(c.Stakeholders) == 0 {
		return map[ids.UUID]string{}, nil
	}
	seated := make([]ids.ContactID, 0, len(c.Stakeholders))
	for _, s := range c.Stakeholders {
		seated = append(seated, ids.From[ids.ContactKind](s.ContactID))
	}
	names, err := h.contacts.ContactNamesTx(ctx, tx, seated)
	if err != nil {
		// A caller who may read the deal but not contacts still gets their
		// coverage — the seats simply arrive unnamed, which is what the
		// contract's contact_name already describes. Refusing the whole payload
		// would take the findings away too, and those are about the deal.
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return map[ids.UUID]string{}, nil
		}
		return nil, err
	}
	return names, nil
}

// userNames resolves the colleagues' display names in one read. The roster is
// readable by any authenticated member, so naming a colleague on a record the
// caller can already open discloses nothing new.
// UserNames resolves display names for the users an edge set names.
func UserNames(ctx context.Context, tx pgx.Tx, users []ids.UUID) (map[ids.UUID]string, error) {
	out := map[ids.UUID]string{}
	if len(users) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx,
		`SELECT id, display_name FROM app_user WHERE id = ANY($1)`, users)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}
