// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package connector

// The further parties to a captured message — everyone in the interaction who
// is neither the mailbox owner nor the counterparty (ACT-DDL-3 / ADR-0078).
//
// They sit beside NormalizedRecord rather than inside connector.go because the
// two ends of an exchange and everyone else are different kinds of fact.
// Direction is defined against the two ends, and a connector reports those
// through Counterparty and its own connection; the parties here are present
// without being either end.

// MessageParticipant is one further party to a captured message.
//
// Email is the raw header address; capture lowercases it, because that is how
// contact_email stores one and a case difference would otherwise read as a
// different human. Role is one of the ParticipantRole constants below and is
// closed at the database, so an unknown value is refused rather than stored.
type MessageParticipant struct {
	Email string
	Role  string
	// DisplayName is the name the transport gave this party, or "" when it
	// gave none. A calendar invitation is the case that matters: it names
	// every attendee in full, and a contact minted from a bare address is
	// otherwise stuck with the local part of their own email forever.
	DisplayName string
	// ChannelUserID is the account the transport knows this party by, for a
	// party a chat names and mail cannot: the third human in a group, who has
	// an account id and no address at all. Empty for every mail and calendar
	// party, whose identity is their address.
	//
	// It does not carry the provider, because the record already names the
	// transport that enumerated the party (ActivityFields.ChannelProvider) and
	// an account is only meaningful against it. Two columns for one fact are
	// two that can disagree.
	//
	// It is the WEAKEST identity of the four. Capture resolves it to a contact
	// record through contact_channel_identity and never to a colleague's seat:
	// nothing in this system attests that a channel account belongs to a
	// member, so a roster naming one proves only that the account was in the
	// room.
	ChannelUserID string
	// Response is the party's answer to a calendar invitation, one of the
	// Response constants, or "" when the transport states none.
	Response string
}

// The answers a calendar guest may give. They are closed by the
// activity_participant CHECK, and each calendar maps its own vocabulary onto them.
const (
	ResponseAccepted    = "accepted"
	ResponseDeclined    = "declined"
	ResponseTentative   = "tentative"
	ResponseNeedsAction = "needs_action"
)

// Declined reports that the party answered no. A declined colleague is still
// shown on the meeting, and never bound to their seat.
func (p MessageParticipant) Declined() bool { return p.Response == ResponseDeclined }

// The roles a further participant may hold. The set is closed by the
// activity_participant CHECK, so an unlisted value is a constraint violation
// rather than a stored surprise.
//
// These name a HEADER POSITION, not a direction. The third name on a To line
// is a recipient whether the mailbox owner sent the message or received it —
// only the two ends of the exchange are assigned by direction, and capture
// does that from Counterparty rather than from anything a connector reports.
const (
	ParticipantRoleTo = "to"
	ParticipantRoleCC = "cc"
	// ParticipantRoleBCC appears only on the sender's own copy of a message; a
	// recipient's copy never carries the header. Recording it as `to` would
	// misstate who was openly addressed, which is a fact contacts rely on.
	ParticipantRoleBCC       = "bcc"
	ParticipantRoleAttendee  = "attendee"
	ParticipantRoleOrganizer = "organizer"
)

// MaxParticipants bounds how many further parties one message may contribute.
//
// The cap is a SHAPE guard, not a performance one. A message addressed to two
// hundred contacts is a distribution list, and every name on it is evidence of a
// list membership rather than of a conversation — folding those in would
// report a relationship with everybody who received the same newsletter.
const MaxParticipants = 50

// MaxGuestsPastCap bounds the outside guests a meeting past MaxParticipants
// names, by address alone and credited with nothing. Past it a conference
// invitation costs a row per attendee for a list nobody reads, so the meeting
// counts the rest instead.
const MaxGuestsPastCap = 200

// Parties is what one message named, and how many it named before the cap.
//
// The count travels because withholding the names loses the difference between
// two facts a caller has to act on differently: a message that named nobody, and
// one that named two hundred. Both arrive as no participants, and a caller that
// could not tell them apart recorded "found none" over a meeting whose real
// attendees it had refused — reporting success for work it had not done.
type Parties struct {
	// Participants are the parties to record: what the message named, or
	// nothing at all once it named more than MaxParticipants.
	Participants []MessageParticipant
	// Named is how many further parties the message named, counted BEFORE the
	// cap. It is the number itself rather than a bool so a caller can say how
	// large the list was that it refused.
	Named int
	// Withheld is the list the cap refused, and empty when it refused nothing.
	// It travels so capture, which knows the workspace's seats, can bind its own
	// colleagues from a crowded invitation and name its outside guests by address.
	Withheld []MessageParticipant
}

// Capped reports whether the cap withheld the names.
func (p Parties) Capped() bool { return p.Named > MaxParticipants }

// CapParticipants returns the parties, or nothing at all past the cap, with the
// count either way.
//
// Nothing rather than a truncation: half a distribution list is no more
// meaningful than all of it, and a truncated one would look like a small
// meeting. It lives here so mail and calendar cannot drift apart — the same
// sixty-contact invite must be recorded, or not, whichever parser saw it.
func CapParticipants(parties []MessageParticipant) Parties {
	parties = indexableParties(parties)
	if len(parties) > MaxParticipants {
		return Parties{Named: len(parties), Withheld: parties}
	}
	return Parties{Participants: parties, Named: len(parties)}
}
