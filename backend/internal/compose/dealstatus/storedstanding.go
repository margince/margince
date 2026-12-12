// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

// The stored standing: what standingOf and the move rules decide for a deal,
// computed as the deal owner's seat and written to the deal row. It holds times
// and evidence ids, never "today". StateAt turns the stored row into the state
// shown now.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/owedwork"
)

// StandingVersion is the rule version a stored document was written under. Raise
// it when the document's shape or the rules behind it change, and the backfill
// rewrites every open deal.
const StandingVersion = 1

// SeatContext binds the deal owner's own principal onto ctx, so the reads of one
// standing answer for that seat. It reports false for an owner who is gone or
// may not sign in.
type SeatContext func(ctx context.Context, tx pgx.Tx, owner ids.UUID) (context.Context, bool, error)

// StandingStore is the deals module's part of the stored standing.
type StandingStore interface {
	SetStandingTx(ctx context.Context, tx pgx.Tx, standing deals.StoredStanding) (bool, error)
	ClearStandingTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (int, error)
	StandingTargetsTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) ([]deals.StandingTarget, error)
	ReadStandingsTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (map[ids.UUID]deals.StoredStanding, error)
}

// StoredStandings computes standings and writes them to the deal rows.
type StoredStandings struct {
	svc   *Service
	store StandingStore
	seat  SeatContext
}

// NewStoredStandings binds the service whose rules compute a standing.
func NewStoredStandings(svc *Service, store StandingStore, seat SeatContext) *StoredStandings {
	return &StoredStandings{svc: svc, store: store, seat: seat}
}

// storedRef names the record a standing or a pending date rests on.
type storedRef struct {
	Kind       SourceKind `json:"kind"`
	ActivityID *ids.UUID  `json:"activity_id,omitempty"`
}

// storedReadiness is one piece of readiness evidence, without the buyer's words.
type storedReadiness struct {
	ActivityID ids.UUID  `json:"activity_id"`
	Kind       string    `json:"kind"`
	At         time.Time `json:"at"`
	ContactID  *ids.UUID `json:"contact_id,omitempty"`
}

// storedMove is the move without its sentences, which are written again for the
// reader who sees them. It keeps what names a record.
type storedMove struct {
	Action      string                          `json:"action"`
	Arguments   *map[string]interface{}         `json:"arguments,omitempty"`
	Basis       *crmcontracts.WorkEvidenceBasis `json:"basis,omitempty"`
	Fingerprint *string                         `json:"fingerprint,omitempty"`
	Contacts    []ids.UUID                      `json:"contact_ids,omitempty"`
	// EvidenceIDs are the activities the move cites, so a reader who cannot
	// open one of them does not get the move.
	EvidenceIDs []ids.UUID `json:"evidence_ids,omitempty"`
}

// Pending is the earliest dated item a state ahead of it hides. Suggested and
// Review win over a Scheduled item, so the item must be kept to show Act now on
// its day.
type Pending struct {
	Source     storedRef  `json:"source"`
	Owner      Owner      `json:"owner"`
	DueAt      *time.Time `json:"due_at"`
	DueHasTime bool       `json:"due_has_time"`
	EventAt    *time.Time `json:"event_at,omitempty"`
}

// Stored is the document kept in deal.standing.
type Stored struct {
	Version             int               `json:"v"`
	State               State             `json:"state"`
	Owner               Owner             `json:"owner"`
	Source              storedRef         `json:"source"`
	DueAt               *time.Time        `json:"due_at"`
	DueHasTime          bool              `json:"due_has_time"`
	EventAt             *time.Time        `json:"event_at"`
	MoreRequests        int               `json:"more_requests"`
	MoreRequestsAtLeast bool              `json:"more_requests_at_least"`
	Readiness           []storedReadiness `json:"readiness"`
	Move                *storedMove       `json:"move,omitempty"`
	MoveWithheld        bool              `json:"move_withheld"`
	Pending             *Pending          `json:"pending,omitempty"`
	// RequestIDs are the open requests counted in MoreRequests.
	RequestIDs []ids.UUID `json:"request_ids"`
	// Contacts lists every contact the document names.
	Contacts []ids.UUID `json:"contact_ids"`
	// Evidence lists every activity the document cites, so a reader's access to
	// each can be checked in one statement.
	Evidence []ids.UUID `json:"evidence"`
}

// RecomputeTx computes the standing of each deal as its owner's seat and
// stores it, in the caller's transaction and under the system principal in ctx.
// A deal that is closed, archived or has no owner loses its stored standing. It
// returns how many rows changed.
func (w *StoredStandings) RecomputeTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (int, error) {
	targets, err := w.store.StandingTargetsTx(ctx, tx, dealIDs)
	if err != nil {
		return 0, err
	}
	byOwner := map[ids.UUID][]ids.UUID{}
	var drop []ids.UUID
	for _, target := range targets {
		if !target.Live || target.OwnerID == nil {
			drop = append(drop, target.DealID)
			continue
		}
		byOwner[*target.OwnerID] = append(byOwner[*target.OwnerID], target.DealID)
	}
	changed, err := w.store.ClearStandingTx(ctx, tx, drop)
	if err != nil {
		return 0, err
	}
	for owner, owned := range byOwner {
		n, err := w.recomputeOwned(ctx, tx, owner, owned)
		if err != nil {
			return 0, err
		}
		changed += n
	}
	return changed, nil
}

// recomputeOwned stores the standing of one owner's deals. An owner whose seat
// cannot be resolved, and a deal that owner's seat reads no standing for, lose
// the stored standing: it would otherwise keep showing what an owner who has
// gone or may not sign in last saw.
func (w *StoredStandings) recomputeOwned(ctx context.Context, tx pgx.Tx, owner ids.UUID, owned []ids.UUID) (int, error) {
	seatCtx, ok, err := w.seat(ctx, tx, owner)
	if err != nil {
		return 0, err
	}
	if !ok {
		return w.store.ClearStandingTx(ctx, tx, owned)
	}
	rows, err := w.standingsAs(seatCtx, tx, ids.From[ids.UserKind](owner), owned)
	if err != nil {
		return 0, err
	}
	changed := 0
	stored := map[ids.UUID]bool{}
	for _, row := range rows {
		stored[row.DealID] = true
		wrote, err := w.store.SetStandingTx(ctx, tx, row)
		if err != nil {
			return 0, err
		}
		changed += boolInt(wrote)
	}
	var unread []ids.UUID
	for _, id := range owned {
		if !stored[id] {
			unread = append(unread, id)
		}
	}
	cleared, err := w.store.ClearStandingTx(ctx, tx, unread)
	return changed + cleared, err
}

// standingsAs runs the rules CurrentStandings runs, for one seat, in a
// transaction the caller holds, and returns the rows to store. It follows
// readCurrent step for step, so the stored value equals what that seat reads.
func (w *StoredStandings) standingsAs(ctx context.Context, tx pgx.Tx, user ids.UserID, dealIDs []ids.UUID) ([]deals.StoredStanding, error) {
	s := w.svc
	current, err := s.currentMoveFacts(ctx, tx, dealIDs)
	if err != nil {
		return nil, err
	}
	extras, err := s.standingExtrasOf(ctx, tx, user, current)
	if err != nil {
		return nil, err
	}
	standings := make(map[ids.UUID]Standing, len(current))
	moves := map[ids.UUID]crmcontracts.DealStatusCardMove{}
	for id, f := range current {
		standing := standingOf(f, extras[id])
		focused := focusedFacts(f, extras[id], standing)
		move, err := assessMove(focused, decideMove(focused))
		if err != nil {
			return nil, err
		}
		standing.Move = move
		standings[id] = standing
		if move.Action != ActionNone {
			moves[id] = move
		}
	}
	if err := s.withManagerMoves(ctx, tx, current, moves); err != nil {
		return nil, err
	}
	if err := admitCurrentMoves(ctx, tx, moves); err != nil {
		return nil, err
	}
	computed := s.now().UTC()
	horizon, err := activities.WaitingHorizonDaysTx(ctx, tx, computed)
	if err != nil {
		return nil, err
	}
	rows := make([]deals.StoredStanding, 0, len(standings))
	for id, standing := range standings {
		if move, kept := moves[id]; kept {
			standing.Move = move
		} else if standing.Move.Action != ActionNone {
			standing.Move, standing.MoveWithheld = crmcontracts.DealStatusCardMove{Action: ActionNone}, true
		}
		row, err := storedRow(current[id], extras[id], standing, computed, horizon)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b deals.StoredStanding) int { return slices.Compare(a.DealID[:], b.DealID[:]) })
	return rows, nil
}

func storedRow(f facts, x standingExtras, standing Standing, computed time.Time, horizonDays int) (deals.StoredStanding, error) {
	doc := storedOf(f, x, standing)
	raw, err := json.Marshal(doc)
	if err != nil {
		return deals.StoredStanding{}, fmt.Errorf("serialise a deal's standing: %w", err)
	}
	hasTime := doc.DueHasTime
	return deals.StoredStanding{
		DealID: standing.DealID, Document: raw, State: string(doc.State),
		DueAt: doc.DueAt, DueHasTime: &hasTime, EventAt: doc.EventAt,
		Version: StandingVersion, ComputedAt: computed, BoundaryAt: boundaryOf(f, x, standing, doc, horizonDays),
	}, nil
}

// boundaryOf is the earliest later instant at which a rule that reads the
// clock would change this standing, or nil. StateAt shows the state of the
// stored times, but the move, the pending item and the suggested time were
// chosen at f.now, so each of these instants asks for a new recompute:
//   - a booked meeting starts, or its day ends, and so is no longer next;
//   - a meeting comes within meetingHorizon and so starts to count;
//   - a counted request ages past the waiting horizon;
//   - a suggested time passes, and the next working moment takes its place;
//   - the day an item is due begins, and a later item turns Act now.
func boundaryOf(f facts, x standingExtras, standing Standing, doc Stored, horizonDays int) *time.Time {
	var next *time.Time
	consider := func(at time.Time) {
		if at.After(f.now) && (next == nil || at.Before(*next)) {
			next = &at
		}
	}
	if m := f.nextMeeting; m != nil {
		if m.Precision == activities.PrecisionDay {
			consider(dayEnd(meetingDay(*m, f.loc), f.loc))
		} else {
			consider(m.StartsAt)
		}
		consider(m.StartsAt.Add(-meetingHorizon))
	}
	if standing.State == StateSuggested && standing.DueAt != nil {
		consider(*standing.DueAt)
	}
	for _, request := range x.requests {
		consider(request.OccurredAt.AddDate(0, 0, horizonDays))
	}
	if standing.State == StateScheduled && standing.DueAt != nil {
		consider(dayStart(*standing.DueAt, f.loc))
	}
	if doc.Pending != nil && doc.Pending.DueAt != nil {
		consider(dayStart(*doc.Pending.DueAt, f.loc))
	}
	return utc(next)
}

// dayStart is the first instant of the day t falls on in loc.
func dayStart(t time.Time, loc *time.Location) time.Time {
	return dayEnd(t, loc).AddDate(0, 0, -1)
}

// storedOf builds the document. Times are in UTC, so one instant has one text.
func storedOf(f facts, x standingExtras, standing Standing) Stored {
	doc := Stored{
		Version: StandingVersion, State: standing.State, Owner: standing.Owner,
		Source: refOf(standing.Source), DueAt: utc(standing.DueAt), DueHasTime: standing.DueHasTime,
		EventAt: utc(standing.EventAt), MoreRequests: standing.MoreRequests,
		MoreRequestsAtLeast: standing.MoreRequestsAtLeast, MoveWithheld: standing.MoveWithheld,
		Readiness: []storedReadiness{},
	}
	for _, piece := range standing.Readiness {
		doc.Readiness = append(doc.Readiness, storedReadiness{
			ActivityID: piece.ActivityID, Kind: piece.Kind, At: piece.At.UTC(), ContactID: piece.ContactID,
		})
	}
	if standing.Move.Action != ActionNone {
		doc.Move = storedMoveOf(standing.Move)
	}
	if standing.State == StateSuggested || standing.State == StateReview {
		doc.Pending = pendingOf(f, x)
	}
	doc.RequestIDs = standing.RequestIDs
	doc.Contacts = storedContacts(doc)
	doc.Evidence = storedCitations(doc, standing.Move)
	return doc
}

func storedMoveOf(move crmcontracts.DealStatusCardMove) *storedMove {
	return &storedMove{
		Action: move.Action, Arguments: IDArguments(move), Basis: move.Basis,
		Fingerprint: move.Fingerprint, Contacts: NamedContacts(move), EvidenceIDs: moveEvidenceIDs(move),
	}
}

// moveEvidenceIDs lists the activities a move cites, each once, in id order.
func moveEvidenceIDs(move crmcontracts.DealStatusCardMove) []ids.UUID {
	var out []ids.UUID
	for _, cited := range move.Evidence {
		if cited.ActivityId != nil {
			out = append(out, ids.UUID(*cited.ActivityId))
		}
	}
	slices.SortFunc(out, func(a, b ids.UUID) int { return slices.Compare(a[:], b[:]) })
	return slices.Compact(out)
}

// IDArguments keeps the arguments of a move that name a record by id: the
// activity it works on and the entities it links. Every other argument is
// text somebody or a model wrote, such as a subject or a body, and is left out.
// The reader's side writes the sentences again.
func IDArguments(move crmcontracts.DealStatusCardMove) *map[string]interface{} {
	if move.Arguments == nil {
		return nil
	}
	args := *move.Arguments
	out := map[string]interface{}{}
	for _, key := range []string{argActivityID, argRequestActivityID} {
		if id, ok := owedwork.RecordArgument(args[key]); ok {
			out[key] = id.String()
		}
	}
	var links []map[string]interface{}
	for _, link := range linkMaps(args[argLinks]) {
		kind, isText := link[argEntityType].(string)
		id, isID := linkID(link[argEntityID])
		if isText && isID {
			links = append(links, map[string]interface{}{argEntityType: kind, argEntityID: id.String()})
		}
	}
	if len(links) > 0 {
		out[argLinks] = links
	}
	if len(out) == 0 {
		return nil
	}
	return &out
}

func refOf(source Source) storedRef {
	ref := storedRef{Kind: source.Kind}
	if source.ActivityID != (ids.UUID{}) {
		id := source.ActivityID
		ref.ActivityID = &id
	}
	return ref
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// storedCitations lists the activities the document cites, each once, in id order.
func storedCitations(doc Stored, move crmcontracts.DealStatusCardMove) []ids.UUID {
	set := map[ids.UUID]bool{}
	add := func(id *ids.UUID) {
		if id != nil {
			set[*id] = true
		}
	}
	add(doc.Source.ActivityID)
	if doc.Pending != nil {
		add(doc.Pending.Source.ActivityID)
	}
	for i := range doc.RequestIDs {
		add(&doc.RequestIDs[i])
	}
	for _, piece := range doc.Readiness {
		add(&piece.ActivityID)
	}
	if named, ok := NamedActivity(move); ok {
		add(&named)
	}
	for _, cited := range move.Evidence {
		if cited.ActivityId != nil {
			id := ids.UUID(*cited.ActivityId)
			add(&id)
		}
	}
	out := make([]ids.UUID, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	slices.SortFunc(out, func(a, b ids.UUID) int { return slices.Compare(a[:], b[:]) })
	return out
}

// storedContacts lists the contacts the document names, each once, in id order.
func storedContacts(doc Stored) []ids.UUID {
	var out []ids.UUID
	if doc.Move != nil {
		out = append(out, doc.Move.Contacts...)
	}
	for _, piece := range doc.Readiness {
		if piece.ContactID != nil {
			out = append(out, *piece.ContactID)
		}
	}
	slices.SortFunc(out, func(a, b ids.UUID) int { return slices.Compare(a[:], b[:]) })
	return slices.Compact(out)
}

// pendingOf finds the earliest dated item after today. It uses the split of
// standingOf: an item due by the end of today is Act now, any later one waits.
func pendingOf(f facts, x standingExtras) *Pending {
	obligations, _ := obligationsOf(f, x)
	var later []obligation
	for _, o := range obligations {
		if o.due != nil && !dueByEndOfDay(o.due, f.now, f.loc) {
			later = append(later, o)
		}
	}
	if len(later) == 0 {
		return nil
	}
	sortObligations(later)
	o := later[0]
	return &Pending{
		Source: refOf(Source{Kind: o.kind, ActivityID: o.id}), Owner: o.owner,
		DueAt: utc(o.due), DueHasTime: o.hasTime, EventAt: utc(o.at),
	}
}

// dueByEndOfDay is the rule standingOf applies to put an item in Act now.
// The due time must fall before the first instant after the day that holds now.
func dueByEndOfDay(due *time.Time, now time.Time, loc *time.Location) bool {
	return deadline.Passed(due, dayEnd(now, loc))
}

// Shown is the standing as it reads at one moment.
type Shown struct {
	State      State
	Owner      Owner
	Source     Source
	DueAt      *time.Time
	DueHasTime bool
}

// DecodeStored reads a stored document back.
func DecodeStored(raw json.RawMessage) (Stored, error) {
	var doc Stored
	if err := json.Unmarshal(raw, &doc); err != nil {
		return Stored{}, fmt.Errorf("read a stored standing: %w", err)
	}
	return doc, nil
}

// StateAt is the state a stored standing shows at now, in the reader's zone.
// A Scheduled item turns Act now on its day. So does the item a Suggested or
// Review state hid. Every other state holds until the next recompute.
func StateAt(now time.Time, loc *time.Location, stored Stored) Shown {
	shown := Shown{
		State: stored.State, Owner: stored.Owner, DueAt: stored.DueAt, DueHasTime: stored.DueHasTime,
		Source: sourceOf(stored.Source),
	}
	switch {
	case stored.State == StateScheduled && dueByEndOfDay(stored.DueAt, now, loc):
		shown.State = StateActNow
	case (stored.State == StateSuggested || stored.State == StateReview) && stored.Pending != nil &&
		dueByEndOfDay(stored.Pending.DueAt, now, loc):
		p := stored.Pending
		shown = Shown{State: StateActNow, Owner: p.Owner, Source: sourceOf(p.Source), DueAt: p.DueAt, DueHasTime: p.DueHasTime}
	}
	return shown
}

func sourceOf(ref storedRef) Source {
	source := Source{Kind: ref.Kind}
	if ref.ActivityID != nil {
		source.ActivityID = *ref.ActivityID
	}
	return source
}
