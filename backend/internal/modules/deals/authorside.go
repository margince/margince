// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// Who authored the thing a piece of evidence cites.
//
// This is the rule the whole evidence ledger rests on: a criterion naming
// something the BUYER did is never settled by text our own side wrote. A rep
// writing "they confirmed the budget" is a rep's assertion, not the buyer's
// confirmation, and a stage that advanced on it advanced on nothing.
//
// Deliberately a pure function over facts the caller already read. It takes no
// context and no transaction, so every case it must answer can be written as a
// table — which is what makes the seller-authored case testable at all.

import (
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"

	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/kernel/meetingoutcome"
)

// AuthorSide is the Go spelling of deal_stage_evidence.author_side.
type AuthorSide string

// The author sides, mirroring deal_stage_evidence.author_side. Unknown is a
// real answer rather than a fallback: it settles no buyer milestone.
const (
	AuthorBuyer   AuthorSide = "buyer"
	AuthorSeller  AuthorSide = "seller"
	AuthorUnknown AuthorSide = "unknown"
)

// Participant is one party on an activity, in the shape this rule needs.
type Participant struct {
	// Role is the activity_participant vocabulary: from, to, cc, bcc,
	// attendee, organizer.
	Role string
	// UserID names a SEAT — somebody who works here. A participant carrying
	// one is ours whatever address they used.
	UserID string
	// Address is the raw email address, present when no seat matched.
	Address string
	// ContactLinked reports whether this row names a contact record. The manual
	// logging path writes a colleague that way — contact_id set, user_id NULL —
	// so an unaddressed contact row is NOT evidence of an outside attendee.
	ContactLinked bool
}

// The activity_participant roles this rule reads. counterpartyRoleInbound in
// quietfacts.go is the same "from" for a different question — who the OTHER
// side is — so the two are not one constant.
const (
	roleFrom      = "from"
	roleOrganizer = "organizer"
)

// AuthorSideOf answers who wrote an activity.
//
// The direction is believed FIRST when it is set, because it is the transport's
// own account of which way the message went and does not depend on resolving a
// sender to a seat. Outbound is ours by construction: it left this
// installation.
//
// An inbound message is the interesting case. Inbound means it arrived, which
// usually means a counterparty wrote it — but a colleague can be on an inbound
// thread, and a message from one of OUR OWN domains that came back inbound was
// still written by us. So an inbound message whose sender is a seat, or whose
// sender's domain is one of ours, is SELLER-authored. The rest is buyer.
//
// With NO resolvable author the answer is unknown, never a guess — unknown
// never settles a buyer milestone, so the honest failure is a criterion that
// stays unmet rather than one settled by a message nobody can attribute. A
// meeting is the case that makes this matter: it carries no direction at all,
// and its organizer is the only thing naming who called it.
func AuthorSideOf(direction string, participants []Participant, ownDomains []string) AuthorSide {
	if direction == directionOutbound {
		return AuthorSeller
	}
	author, found := authorOf(participants)
	if !found {
		// An inbound message with no identifiable sender is still known to
		// have ARRIVED, which is a fact about its direction rather than its
		// author. It is not attributable to a contact, so it settles nothing.
		return AuthorUnknown
	}
	if author.UserID != "" {
		return AuthorSeller
	}
	return AddressSide(author.Address, ownDomains)
}

// AddressSide is the side an author's address puts them on, once no seat
// claimed them. An own domain is ours, an unlisted own subdomain is unknown.
func AddressSide(address string, ownDomains []string) AuthorSide {
	switch domainSideOf(address, ownDomains) {
	case ownDomain:
		return AuthorSeller
	case ownSubdomain:
		return AuthorUnknown
	}
	// A named author who holds no seat and writes from no own domain is the
	// counterparty, direction or no direction: a meeting has none.
	return AuthorBuyer
}

// authorOf answers the participant who WROTE the activity — the sender of a
// message, the organizer of a meeting.
//
// A meeting has no sender, so the organizer stands in: they are the party who
// called it, which is the same question "who authored this" asks of a message.
// An attendee is not an author, which is why a buyer merely being IN the room
// never makes the meeting buyer-authored.
// An author carrying NEITHER a seat nor an address identifies nobody. The row
// can exist — activity_participant only requires one of user_id, contact_id or
// address, so a contact_id-only sender is legal — and reading it as an author
// we could not place would attribute the message to the counterparty by
// default, which is the direction this whole rule refuses to guess in.
func authorOf(participants []Participant) (Participant, bool) {
	for _, role := range []string{roleFrom, roleOrganizer} {
		for _, p := range participants {
			if p.Role == role && (p.UserID != "" || p.Address != "") {
				return p, true
			}
		}
	}
	return Participant{}, false
}

// domainSide is which side an address's domain puts its writer on.
type domainSide int

const (
	outsideDomain domainSide = iota
	ownDomain
	ownSubdomain
)

// domainSideOf places an address by its domain, with both sides folded by
// owndomain.Fold. Only an own domain itself proves the writer is ours.
//
// Capture covers subdomains, but authorship settles a contract milestone. A
// workspace may own example.com and delegate customer.example.com to a
// customer, and a subsidiary may write from an own subdomain. Neither side is
// proven, so a subdomain that owndomain.Set.Covers accepts but nobody listed
// is ownSubdomain: it settles nothing as seller and nothing as buyer.
func domainSideOf(address string, ownDomains []string) domainSide {
	domain := owndomain.OfAddress(address)
	own := owndomain.New(ownDomains)
	switch {
	case domain == "":
		return outsideDomain
	case slices.Contains(own.Domains(), domain):
		return ownDomain
	case own.CoversDomain(domain):
		return ownSubdomain
	}
	return outsideDomain
}

// TranscriptSourceSystem is the activity.source_system value that marks a body
// as a recording of a conversation rather than notes about one. The kernel
// spells it once; backend/gates/transcriptmarker_test.go holds every module to it.
const TranscriptSourceSystem = meetingoutcome.TranscriptSourceSystem

// CountsAsBuyerParticipant reports whether one participant is evidence that
// somebody from the OTHER side was on the activity. seatDomains are the folded
// domains of our seats on it (SeatDomains).
//
// The test is a real outside address by owndomain.Parties.IsOutsideAttendee,
// the rule capture used to keep the meeting. The absence of a seat proves
// nothing: a colleague logged by hand is a contact link with no user_id.
func CountsAsBuyerParticipant(p Participant, parties owndomain.Parties, seatDomains []string) bool {
	if p.UserID != "" {
		return false
	}
	return parties.IsOutsideAttendee(p.Address, seatDomains)
}

// BuyerParticipantCount counts the participants CountsAsBuyerParticipant
// accepts, against the seats on the same activity.
func BuyerParticipantCount(participants []Participant, parties owndomain.Parties) int {
	seats := SeatDomains(participants)
	n := 0
	for _, p := range participants {
		if CountsAsBuyerParticipant(p, parties, seats) {
			n++
		}
	}
	return n
}

// SeatDomains are the folded domains of the seats on an activity, which
// CountsAsBuyerParticipant reads.
func SeatDomains(participants []Participant) []string {
	var out []string
	for _, p := range participants {
		if d := owndomain.OfAddress(p.Address); p.UserID != "" && d != "" && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

// MeetingProof is what a meeting offers as evidence that it happened.
type MeetingProof struct {
	// Held reports whether the meeting settles an event_held criterion.
	Held bool
	// FromTranscript reports whether a transcript is what settled it, which is
	// what lets the evidence cite the lines a human can open and check.
	FromTranscript bool
}

// MeetingWasHeld judges whether a meeting is proof that an event took place.
// Authorship does not decide it. Capture stamps our seat as every synced
// meeting's sender, so a rule keyed on the author rejects real meetings.
//
// Only a recorded held outcome counts (meetingoutcome.IsHeld). A transcript
// may be of another conversation, so it is not that report. A held meeting
// proves the event with a transcript, or with an outside party on it.
func MeetingWasHeld(status string, hasTranscript bool, buyerParticipants int) MeetingProof {
	if !meetingoutcome.IsHeld(status) {
		return MeetingProof{}
	}
	if hasTranscript {
		return MeetingProof{Held: true, FromTranscript: true}
	}
	return MeetingProof{Held: buyerParticipants > 0}
}

// transcriptLineCount counts a transcript's lines the way ADR-0058's canonical
// form addresses them: split on newlines, 1-indexed, with trailing newlines
// treated as punctuation rather than final empty turns.
//
// ALL trailing newlines, not one. A stored transcript has had them trimmed by
// activities.normalizeTranscript, so the two spellings agree on every body the
// product actually writes — but the SQL in ReadActivityAuthorship uses rtrim,
// which strips the whole run, and a body that reached the column another way
// must not make the two disagree.
//
// TestTheTranscriptLineCountAgreesBetweenSQLAndGo is what holds them together;
// it caught exactly this difference.
func transcriptLineCount(body string) int {
	trimmed := strings.TrimRight(body, "\n")
	if trimmed == "" {
		return 0
	}
	return strings.Count(trimmed, "\n") + 1
}

// SettlesBuyerMilestone reports whether evidence of this author side may
// satisfy a criterion of this kind.
//
// The one place the rule is spelled, so a new criterion kind cannot quietly
// acquire a weaker bar than its siblings: the kinds naming something the buyer
// did take buyer-authored evidence and nothing else.
func SettlesBuyerMilestone(kind CriterionKind, side AuthorSide) bool {
	if !kind.BuyerMilestone() {
		return true
	}
	return side == AuthorBuyer
}

// allCriterionKinds lists the criterion kinds. ParseCriterionKind admits these
// and no other, and SettlingEvidenceSQL reads its buyer kinds from them.
var allCriterionKinds = []CriterionKind{
	CriterionBuyerConfirmed, CriterionEventHeld, CriterionDocumentSigned,
	CriterionRoleIdentified, CriterionTermsAccepted, CriterionCustom, CriterionLegalReviewed,
}

// MeetingEvidenceStandsSQL holds unless the evidence alias rests a held-event
// claim on a meeting that no longer shows its deal moving. Every reader of
// standing evidence asks it, so a meeting that loses its scope settles nothing.
func MeetingEvidenceStandsSQL(evidence string) string {
	return "NOT EXISTS (SELECT 1 FROM stage_exit_criterion held_kind JOIN activity held_meeting ON held_meeting.id = " +
		evidence + ".source_id AND held_meeting.kind = 'meeting' WHERE held_kind.id = " + evidence + ".criterion_id AND held_kind.kind = '" +
		string(CriterionEventHeld) + "' AND " + evidence + ".source_type = '" + SourceActivity + "' AND NOT " +
		relstrength.DealProgressSQL("held_meeting", evidence+".deal_id") + ")"
}

// SettlingEvidenceSQL is SettlesBuyerMilestone as a condition over a criterion
// alias and an evidence alias, for a reader that counts settled criteria in
// SQL. It is built from BuyerMilestone, so the two cannot name different kinds.
func SettlingEvidenceSQL(criterion, evidence string) string {
	var buyerKinds []string
	for _, kind := range allCriterionKinds {
		if kind.BuyerMilestone() {
			buyerKinds = append(buyerKinds, "'"+string(kind)+"'")
		}
	}
	return "(" + criterion + ".kind NOT IN (" + strings.Join(buyerKinds, ", ") + ") OR " +
		evidence + ".author_side = '" + string(AuthorBuyer) + "')"
}
