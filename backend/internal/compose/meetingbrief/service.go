// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// The read. There is nothing else in this package that touches storage, because
// the brief is never stored — see doc.go for why this one has no cache when its
// contactbrief sibling does.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/briefevidence"
	"github.com/margince/margince/backend/internal/compose/claims"
	"github.com/margince/margince/backend/internal/compose/contact360"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/datenotation"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The brief shares the account brief's claim vocabulary, so a grounding rule
// proved on that side holds here unchanged.
type (
	// Sentence is one written line with the records it was written from.
	Sentence = claims.Sentence
	// Evidence is one record a sentence cites.
	Evidence = claims.Evidence
)

// Assembler reads a contact exactly as their reader would see them. Injected
// rather than imported so this package composes one seam instead of
// re-deriving a dozen gated reads that could disagree with the page's own.
type Assembler interface {
	AssembleScoped(ctx context.Context, contactID ids.ContactID, opts contact360.AssembleOptions) (crmcontracts.Contact360, error)
}

// ClaimReader reads one contact's live conversation claims inside a caller's
// transaction. It is the contacts store's own read, injected because a module is
// never imported across a compose seam by another module.
type ClaimReader interface {
	ClaimsForContact(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, within *ids.ProjectID, limit int) ([]crmcontracts.ConversationClaim, error)
}

// briefClaims bounds the commitments the brief reads per attendee. The contact
// page's commitments card renders them all; this is prep, and past a handful the
// reader stops reading before the deal sections they came for.
const briefClaims = 8

// Service assembles one pre-meeting brief.
type Service struct {
	pool   *pgxpool.Pool
	view   Assembler
	claims ClaimReader
	now    func() time.Time
	// lane rewrites the deterministic floor in Margince's voice when a
	// deployment binds one. Nil is the floor, which is not an error state.
	lane Completer
	// teammates answers whether the reader shares a live team with somebody in
	// the room, which is half the coaching rule. Nil is a composition that
	// wired no coaching, and projects none.
	teammates Teammates
	// emailRows opens the messages the brief cites. Nothing here is stored, so
	// this is only the one read — but it is injected all the same, because the
	// service holds no transaction to lend.
	emailRows briefevidence.Reader
}

// WithEmailSummaries binds the reader that opens a cited message.
func (s *Service) WithEmailSummaries(reader briefevidence.Reader) *Service {
	s.emailRows = reader
	return s
}

// NewService binds the brief to the reads it is written from.
func NewService(pool *pgxpool.Pool, view Assembler, claimReader ClaimReader, now func() time.Time) *Service {
	return &Service{pool: pool, view: view, claims: claimReader, now: now}
}

// WithLane binds the summarize lane that REWRITES the deterministic sections
// in Margince's own voice. Without it the service serves the floor and says so
// in generated_by, which is the deployment running no model rather than an
// error. Returns the service so a caller can bind it where it is built.
func (s *Service) WithLane(lane Completer) *Service {
	s.lane = lane
	return s
}

// Get assembles the brief for one meeting, fresh.
//
// The gates run in two places and both are load-bearing. The activity probe
// here decides whether this caller may know the meeting exists at all;
// everything the brief then says about the relationship arrives through the
// caller's own composite read, which carries its own row scope. A brief can
// therefore only describe records this caller could open themselves.
func (s *Service) Get(ctx context.Context, activityID ids.UUID) (crmcontracts.MeetingBrief, error) {
	brief, _, err := s.GetFiled(ctx, activityID)
	return brief, err
}

// GetScoped is Get with the project the caller wants to prepare for.
//
// The meeting's own filing wins. A meeting filed under a project is about
// that project, and the brief scopes itself by it with or without a request;
// asking for the same project is agreement, asking for a different one is a
// brief this meeting cannot honestly be, and it answers not-found — the same
// existence-hiding answer the tool surface gives a scope naming a project
// the caller may not see. Only a meeting filed under NO project takes the
// requested scope as its own.
func (s *Service) GetScoped(ctx context.Context, activityID ids.UUID, requested *ids.ProjectID) (crmcontracts.MeetingBrief, error) {
	brief, _, err := s.assembleFiled(ctx, activityID, requested)
	return brief, err
}

// GetFiled is Get plus the project the meeting is filed under, nil when it
// is filed under none. The brief scopes itself by that project without
// saying so on the wire; a surface that lets a caller ask for a project
// needs it to tell an agreeing request from a disagreeing one.
func (s *Service) GetFiled(ctx context.Context, activityID ids.UUID) (crmcontracts.MeetingBrief, *ids.UUID, error) {
	return s.assembleFiled(ctx, activityID, nil)
}

func (s *Service) assembleFiled(ctx context.Context, activityID ids.UUID, requested *ids.ProjectID) (crmcontracts.MeetingBrief, *ids.UUID, error) {
	// NO human gate. It used to read "an agent reading records through a
	// passport has the records themselves", and that argument is what produced
	// two answers to one question: agents could not reach this, so a second
	// prep tool grew beside it with different grounding rules, and the two
	// disagreed about the same meeting. Having the records is not having the
	// brief — the eight sections, the first-time flags, the cited claims.
	//
	// Nothing is widened by admitting an agent. Every gate below is the
	// caller's own: the object grants, the activity probe, and the composite
	// read's row scope. A passport is already capped by the granting human's
	// live seat, so an agent reads exactly the brief that human would.
	// The OBJECT grant, before any row is read. Row scope decides WHICH
	// meetings a caller may see; it does not decide whether they may see
	// meetings at all, and a reader with no activity grant would otherwise
	// reach the brief through a path every sibling read refuses.
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return crmcontracts.MeetingBrief{}, nil, err
	}
	// The brief names the contacts in the room and what they promised, so it is
	// also a contact read — and the caller must hold that grant for the same
	// reason the contact page does.
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return crmcontracts.MeetingBrief{}, nil, err
	}
	in, scope, err := s.assembleInput(ctx, activityID, requested)
	if err != nil {
		return crmcontracts.MeetingBrief{}, nil, err
	}
	// The lane rewrites the same facts in Margince's voice, or answers the
	// floor: Write decides, and writtenBy tells the reader which they got.
	// The installation's language, not the reader's. This product has ONE answer
	// to "what language is AI writing in" — the admin's setting — and a brief
	// that asked the browser instead would be the single surface disagreeing
	// with every other one.
	// The meeting is NAMED to the rail here, so both writers below — the
	// sections and the plan share one occurrence under this request — say
	// which meeting they are preparing.
	written := s.write(ai.WithSubject(ctx, ids.From[ids.ActivityKind](activityID).Ref(), in.RailLabel()), in)
	plan := wirePlan(written.plan, in)
	plan.GeneratedBy = written.planBy
	// Coaching is attached OVER the finished plan, never generated beside it.
	// The plan above was built blind to who is reading it, so a lead and their
	// rep are looking at the same meeting and the lead is looking at one more
	// thing — which is the property the "same facts" test holds.
	coached, err := s.coachingProjected(ctx, in.Seats)
	if err != nil {
		return crmcontracts.MeetingBrief{}, nil, err
	}
	if coached {
		plan.ManagerCoaching = wireCoaching(in.words().coachingFor(written.plan))
	}
	var filed *ids.UUID
	if in.Project != nil {
		id, err := ids.Parse(in.Project.ID)
		if err != nil {
			// The id is the string the header line prints, parsed back here.
			return crmcontracts.MeetingBrief{}, nil, fmt.Errorf("meeting brief: project id %q read off the meeting is not an id: %w", in.Project.ID, err)
		}
		filed = &id
	}
	out := crmcontracts.MeetingBrief{
		ActivityId: openapi_types.UUID(activityID),
		// Always the instant of the read. Nothing is stored, so there is no
		// older instant this could honestly report.
		GeneratedAt:     s.now().UTC(),
		GeneratedBy:     written.sectionsBy,
		Scope:           scope,
		Sections:        wireSections(written.sections),
		Omitted:         omissions(in),
		Plan:            &plan,
		StartsAt:        &in.StartsAt,
		StartsPrecision: in.startsPrecision(),
		DurationSeconds: in.bookedSeconds(),
	}
	citations := meetingCitations(&out)
	nameCitations(citations, in)
	if err := briefevidence.Attach(ctx, s.emailRows, emailTargets(citations)); err != nil {
		return crmcontracts.MeetingBrief{}, nil, err
	}
	return out, filed, nil
}

// omissions names what this reader's own grants kept out of the brief.
//
// Nil rather than an empty slice when the reader could see everything: the
// contract's field is optional, and an empty array on the wire invites a client
// to render an empty "what you cannot see" heading.
func omissions(in Input) *[]crmcontracts.MeetingBriefOmission {
	words := in.words()
	var out []crmcontracts.MeetingBriefOmission
	if in.RoomHidden {
		out = append(out, crmcontracts.MeetingBriefOmission{
			Source: "deal_room",
			Reason: words.Say(omissionWords.Room),
		})
	}
	// A history this caller may not read is the difference between a quiet
	// account and one whose conversations are somebody else's. The arc is built
	// from what is left, so without this line a thin arc reads as a thin
	// relationship — which is exactly the wrong thing to walk into a room
	// believing.
	if withheld := withheldCount(in.History) + in.CompanyWithheld; withheld > 0 {
		out = append(out, crmcontracts.MeetingBriefOmission{
			Source: "activity_history",
			Reason: words.withheldHistory(withheld),
		})
	}
	if len(out) == 0 {
		return nil
	}
	return &out
}

// foldRoom turns what the transaction read into the shape the writers take.
//
// Its own step because it is its own concept: the read above decides what this
// caller may SEE, and this decides what the brief is written FROM. Keeping them
// in one function meant eleven locals threaded through a closure, which is more
// than a reader can hold while also following the gating.
func (s *Service) foldRoom(
	room meeting,
	perAttendee map[ids.UUID][]crmcontracts.ConversationClaim,
	earlier []priorMeeting,
	lastSpoke *Occurred,
	moves []DealMoveIn,
	roomHidden bool,
	history []HistoryIn,
	excerpts []ExcerptIn,
	seats []ids.UUID,
) Input {
	in := FromMeeting(room, perAttendee, s.now().UTC())
	in.PriorMeetings = foldPriorMeetings(earlier)
	in.LastSpokeAt = lastSpoke
	in.DealMoves = moves
	in.RoomHidden = roomHidden
	in.History = history
	in.Excerpts = excerpts
	in.Seats = seats
	return in
}

// assembleInput gathers everything the brief is written from.
//
// The meeting and its room come from ONE transaction, because they are one
// consistent answer to "who is in this room". The lead attendee's 360 is
// assembled after it, in its own transaction, on purpose: it is the contact
// page's own read and reusing it whole is what keeps the brief and the page
// from disagreeing about what this caller may see.
//
// It answers the scope report beside the input: the lead attendee's page,
// read under the scope, counts what the narrowing kept of their history.
// Nil when the read ran unscoped, and nil too for a scoped room nobody in
// may be seen — there is no attendee whose history the count would be of.
func (s *Service) assembleInput(ctx context.Context, activityID ids.UUID, requested *ids.ProjectID) (Input, *crmcontracts.ProjectScope, error) {
	var room meeting
	language := identity.BaseLanguageForPrompt(ctx, s.pool)
	var scope *ids.ProjectID
	var perAttendee map[ids.UUID][]crmcontracts.ConversationClaim
	var earlier []priorMeeting
	var lastSpoke *Occurred
	var moves []DealMoveIn
	var roomHidden bool
	var history []HistoryIn
	var excerpts []ExcerptIn
	var companyTopics []CompanyTopicIn
	var companyWithheld int
	var seats []ids.UUID
	var statedBy map[string]string
	var zone *time.Location
	var dates datenotation.Notation
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		// The requested project is gated BEFORE the meeting is read, because
		// the meeting read already narrows by it (the attendees' last-touch
		// dates): a scope nobody checked must not shape a single row.
		if requested != nil {
			if err := activities.RequireProjectScope(ctx, tx, *requested); err != nil {
				return err
			}
		}
		loaded, err := s.readMeeting(ctx, tx, activityID, requested, s.now().UTC(), language)
		if err != nil {
			return err
		}
		if dates, err = identity.DateNotationTx(ctx, tx, langcopy.For(language).Lang()); err != nil {
			return err
		}
		zone = dates.Zone
		loaded.Opens = opensAt(loaded, zone)
		room = loaded
		chosen, err := resolveScope(loaded, requested)
		if err != nil {
			return err
		}
		scope = chosen.project
		perAttendee, err = s.claimsPerAttendee(ctx, tx, loaded, scope)
		if err != nil {
			return err
		}
		speaks, err := s.buyerSide(ctx, tx, loaded)
		if err != nil {
			return err
		}
		if statedBy, err = s.claimAuthors(ctx, tx, perAttendee, speaks); err != nil {
			return err
		}
		earlier, err = s.readPriorMeetings(ctx, tx, loaded, scope, s.now().UTC())
		if err != nil {
			return err
		}
		// Both evidence passes run before the first-contact return below. A room
		// new to this reader still has company history, and the arc needs it.
		history, err = s.readHistory(ctx, tx, loaded, scope, s.now().UTC())
		if err != nil {
			return err
		}
		seats, err = s.readSeats(ctx, tx, activityID)
		if err != nil {
			return err
		}
		excerpts, companyTopics, companyWithheld, err = s.readBodiesAndCompany(ctx, tx, loaded, scope, zone, history, speaks)
		if err != nil {
			return err
		}
		lastSpoke, moves, roomHidden, err = s.readSinceLastSpoke(ctx, tx, loaded, scope, language)
		return err
	})
	if err != nil {
		return Input{}, nil, err
	}

	in := s.foldRoom(room, perAttendee, earlier, lastSpoke, moves, roomHidden, history, excerpts, seats)
	markStatedBy(in.Commitments, statedBy)
	in.Language, in.Zone, in.Dates = language, zone, dates
	in.CompanyHistory, in.CompanyWithheld = companyTopics, companyWithheld
	var viewScope *crmcontracts.ProjectScope
	// With nobody in the room this caller may see, there is no 360 to read.
	// The header still stands.
	if lead, ok := room.lead(); ok {
		// Scoped like the claims above. A meeting on one engagement must not
		// take the account's other engagement as this room's recent history.
		view, err := s.view.AssembleScoped(ctx, ids.From[ids.ContactKind](lead.ContactID),
			contact360.AssembleOptions{ProjectID: scope})
		if err != nil {
			return Input{}, nil, err
		}
		WithCounterpart(&in, view)
		viewScope = view.Scope
	}
	fileUnderDeal(&in)
	return in, viewScope, nil
}

// readBodiesAndCompany is the second evidence pass: the bodies of the threads
// the arc picked, with the buyer's side named, and what the company's other
// contacts already received.
func (s *Service) readBodiesAndCompany(
	ctx context.Context, tx pgx.Tx, room meeting, scope *ids.ProjectID, zone *time.Location, history []HistoryIn,
	speaks map[ids.UUID]bool,
) ([]ExcerptIn, []CompanyTopicIn, int, error) {
	excerpts, err := s.readExcerpts(ctx, tx, excerptTargets(clusterThreads(threadsOf(history), zone)), speaks)
	if err != nil {
		return nil, nil, 0, err
	}
	topics, withheld, err := s.companyHistory(ctx, tx, room, scope, s.now().UTC(), history)
	return excerpts, topics, withheld, err
}

// resolveScope resolves the project the brief's reads are narrowed by.
//
// The meeting's own filing comes first and needs no gate beyond the
// meeting's: a caller who may read the meeting may read which project it is
// filed under. A request that names the same project agrees; one that names
// another is refused as not-found, because the brief for a meeting about one
// engagement is not available as a brief about another and the refusal must
// not confirm which project the meeting IS filed under.
//
// A meeting filed under none takes the request as its scope. The request was
// already gated as a read of the project (activities.RequireProjectScope in
// assembleInput) before the meeting itself was read.
//
// The answer is an option rather than a pointer: "narrows nothing" is one of
// its three honest outcomes, not an absence.
func resolveScope(room meeting, requested *ids.ProjectID) (scopeChoice, error) {
	if room.Project != nil {
		filed := ids.From[ids.ProjectKind](room.Project.ID)
		if requested != nil && requested.UUID != filed.UUID {
			return scopeChoice{}, apperrors.ErrNotFound
		}
		return scopeChoice{project: &filed}, nil
	}
	return scopeChoice{project: requested}, nil
}

// scopeChoice is the resolved narrowing: the project the brief's reads are
// scoped by, or none.
type scopeChoice struct {
	project *ids.ProjectID
}

// claimsPerAttendee reads what each contact in the room has promised, asked and
// decided. It runs inside the meeting's own transaction so the commitments a
// reader is shown are the ones that were true when the room was read.
func (s *Service) claimsPerAttendee(ctx context.Context, tx pgx.Tx, room meeting, scope *ids.ProjectID) (map[ids.UUID][]crmcontracts.ConversationClaim, error) {
	out := make(map[ids.UUID][]crmcontracts.ConversationClaim, len(room.Attendees))
	for _, attendee := range room.Attendees {
		found, err := s.claims.ClaimsForContact(ctx, tx, ids.From[ids.ContactKind](attendee.ContactID), scope, briefClaims)
		if err != nil {
			return nil, err
		}
		out[attendee.ContactID] = found
	}
	return out, nil
}

// wireSections renders the assembled sections, dropping every sentence whose
// citations are not resolvable ids and then dropping any section that has
// nothing left.
//
// A sentence is dropped WHOLE rather than trimmed: one citing a real record and
// one malformed id is a sentence whose claim may rest on the malformed half, so
// keeping it with the good citation attached would present it as checked when
// it is not. A section reduced to nothing is omitted rather than emitted empty,
// which is what the contract's minItems promises a renderer.
func wireSections(in []Section) []crmcontracts.MeetingBriefSection {
	out := make([]crmcontracts.MeetingBriefSection, 0, len(in))
	for _, section := range in {
		sentences := wireSentences(section.Sentences)
		if len(sentences) == 0 {
			continue
		}
		out = append(out, crmcontracts.MeetingBriefSection{
			Kind:      section.Kind,
			Sentences: sentences,
		})
	}
	return out
}

func wireSentences(in []Sentence) []crmcontracts.CompanyBriefSentence {
	out := make([]crmcontracts.CompanyBriefSentence, 0, len(in))
	for _, sentence := range in {
		evidence, ok := wireEvidence(sentence.Evidence)
		if !ok {
			continue
		}
		wired := crmcontracts.CompanyBriefSentence{Text: sentence.Text, Evidence: evidence}
		if sentence.Nature != "" {
			nature := crmcontracts.CompanyBriefSentenceNature(sentence.Nature)
			wired.Nature = &nature
		}
		out = append(out, wired)
	}
	return out
}

// wireEvidence parses one sentence's citations, refusing the whole set when any
// of them is not an id. An uncited sentence is refused for the same reason: it
// is a claim with nothing behind it.
func wireEvidence(cited []Evidence) ([]crmcontracts.CompanyBriefEvidence, bool) {
	if len(cited) == 0 {
		return nil, false
	}
	out := make([]crmcontracts.CompanyBriefEvidence, 0, len(cited))
	for _, one := range cited {
		parsed, err := ids.Parse(one.EntityID)
		if err != nil {
			return nil, false
		}
		out = append(out, crmcontracts.CompanyBriefEvidence{
			EntityId:   openapi_types.UUID(parsed),
			EntityType: crmcontracts.CompanyBriefEvidenceEntityType(one.EntityType),
		})
	}
	return out, true
}
