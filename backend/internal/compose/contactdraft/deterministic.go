// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactdraft

// The no-model floor.
//
// It is not an error path. A deployment that runs no model lane, or a workspace
// whose budget is spent, still has a rep who pressed "Write email" — and a
// short honest opener they edit is a better answer than a spinner that ends in
// a refusal.
//
// What it will not do is imitate the model. It states only what the input gave
// it, in plain sentences, and asks one question. No figure it was not handed,
// no claim about what the recipient thinks, no invented urgency.

import (
	"github.com/margince/margince/backend/internal/compose/contactcontext"
	"github.com/margince/margince/backend/internal/compose/draftcore"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/mailsubject"
)

// Draft is the written message plus what it was written from, before the wire
// shape. Shared by both writers so the floor cannot drift into a different
// answer than the lane's.
// Draft and Reason are draftcore's. They were declared here and in accountdraft
// and were identical field for field, so they were one type written twice — and
// a field added to one would have been silently missing from the other's
// contract mapping.
type Draft = draftcore.Draft

// Reason is one input the draft used, as the composer's "Based on" chip
// renders it. Shared with the other grounded surface for the same reason Draft
// is: the two were identical, so they were one type written twice.
type Reason = draftcore.Reason

// Deterministic writes the floor draft.
func Deterministic(in Input) Draft {
	return Draft{
		Subject:   deterministicSubject(in),
		Body:      deterministicBody(in),
		To:        in.Addresses(),
		Reasoning: deterministicReasons(in),
	}
}

// The subject, from the best topic the input has, in the correspondence's own
// language. Only a real thread subject earns a reply prefix: a deal name or an
// employer is a topic this side chose, and "Re:" on one claims a thread that
// does not exist.
func deterministicSubject(in Input) string {
	lang, band := in.Envelope.Lang(), in.Envelope.Band()
	topic := in.Recipient.Employer
	if in.Deal != nil {
		topic = in.Deal.Name
	}
	if subject := in.RequestedSubject(); subject != "" {
		return subject
	}
	return draftfloor.Subject(lang, band, topic, false)
}

// The body: a greeting, where the conversation stands, the one thing there is
// to say, a question. Each part is skipped rather than padded when the input
// has nothing for it.
//
// No sign-off: the composer knows who is signed in and adds their name, and a
// server that guessed would sometimes sign with the wrong one.
func deterministicBody(in Input) string {
	if in.Booked() {
		lang := in.Envelope.Lang()
		return draftfloor.Body(lang, greeting(in), "", meetingWords.Agenda.In(lang), meetingWords.Ask.In(lang))
	}
	phrases := draftfloor.For(in.Envelope.Lang(), in.Envelope.Band())

	return draftfloor.Body(in.Envelope.Lang(), greeting(in), phrases.Opener, deterministicOpener(in), phrases.Ask)
}

// greeting names the recipient, or greets the group when the message goes to
// further contacts as well.
func greeting(in Input) string {
	return in.Envelope.GreetingTo(in.Recipient.FirstName, in.Recipient.LastName, len(in.AlsoTo))
}

// The one sentence of substance, from the highest-ranked input that has
// something to say: what this contact SAID outranks the deal it was said about,
// which outranks the last message anyone happened to send.
func deterministicOpener(in Input) string {
	// A floor cannot tell which history an explicit intent bears on, so it
	// leaves all of it out rather than open on an unrelated topic.
	if in.Intent != "" {
		return ""
	}
	lines := draftfloor.SubstanceFor(in.Envelope.Lang())
	if claim, ok := leadClaim(in); ok {
		return claimOpener(claim, lines)
	}
	if in.Deal != nil {
		return draftfloor.Fill(lines.Deal, dealLine(in.Deal))
	}
	if mail, ok := in.recentMail(); ok {
		return draftfloor.Fill(lines.Thread, mailsubject.WithoutReplyPrefix(mail.Subject))
	}
	return ""
}

// The claim kinds a message can honestly open on, most actionable first.
//
// An OVERDUE commitment leads, and it leads for a reason worth stating: it is
// the one thing on this list the recipient is owed rather than merely
// interested in. We said we would do something by a date, the date has passed,
// and a message that opens on anything else while that is outstanding reads as
// having forgotten. It is also the archetype the whole grounding effort is for
// — the email a rep knows they should send and does not.
//
// A commitment with no due date, or one not yet due, stays out. "We said we
// would look into it" is not a reason to write today, and leading on it invents
// an urgency nobody agreed to.
//
// Below it the order is unchanged: an open question and an objection are both
// things the reader is waiting on US for, and a priority is what they told us
// matters.
var openingClaimKinds = []string{"open_question", "objection", "priority"}

// ourCommitment is the claim kind recording something WE said we would do.
//
// Derived from the contract enum rather than spelled as a literal, which is not
// a style point here: this rule first shipped keyed on "commitment", a kind the
// contract never emits, so the branch could not fire on any real record and the
// test that "proved" it fabricated the same missing kind.
//
// Their commitments are deliberately excluded. "You said you would send the
// signed order" is a real fact and a different message from "we owe you the
// scope document" - chasing them is not what this rule is for, and the prompt
// beside it says the overdue item is ours.
var ourCommitment = string(contactsapi.ConversationClaimKindCommitmentOurs)

// leadClaim picks the claim the opener refers to: the first one of the
// highest-ranked kind present. The 360 hands claims over newest-first, so
// within a kind the first is the most recent.
func leadClaim(in Input) (ClaimIn, bool) {
	// An overdue promise outranks every kind below: it is the only one the
	// recipient is owed, and the newest is the one most likely to still matter.
	for _, claim := range in.Claims {
		if claim.Kind == ourCommitment && claim.Overdue {
			return claim, true
		}
	}
	for _, kind := range openingClaimKinds {
		for _, claim := range in.Claims {
			if claim.Kind == kind {
				return claim, true
			}
		}
	}
	return ClaimIn{}, false
}

// claimOpener writes the sentence in the register the claim's kind calls for.
// An objection is something we owe them an answer on; a question is something
// they asked; a priority is something they said matters. Rendering all three
// the same way would put "you objected to" in a message about a preference.
func claimOpener(claim ClaimIn, lines draftfloor.Substance) string {
	switch claim.Kind {
	case ourCommitment:
		return draftfloor.Fill(lines.Commitment, claim.Body)
	case "open_question":
		return draftfloor.Fill(lines.OpenQuestion, claim.Body)
	case "objection":
		return draftfloor.Fill(lines.Objection, claim.Body)
	default:
		return draftfloor.Fill(lines.Priority, claim.Body)
	}
}

// dealLine names the deal the way a sentence would, with the money only when
// the record carries a currency for it.
func dealLine(deal *DealIn) string {
	spoken := contactcontext.SpokenAmount(deal.AmountMinor, deal.Currency)
	if spoken == "" {
		return deal.Name
	}
	return deal.Name + " (" + spoken + ")"
}

// The floor cites what it actually used, so a reader gets the same "Based on"
// line either writer produced. It cannot cite what it did not read.
//
// A claim is cited by its SOURCE activity, not by its own id: the claim row has
// no page, and a chip has to open something.
func deterministicReasons(in Input) []Reason {
	recipient := Reason{Kind: commonapi.AccountDraftReasonKindRecipient, Label: in.Recipient.Name}
	if cited := in.Recipient.citedAs(); cited != "" {
		recipient.EntityType, recipient.EntityID = cited, in.Recipient.ID
	}
	reasons := []Reason{recipient}
	claim, hasClaim := leadClaim(in)
	if hasClaim {
		reasons = append(reasons, Reason{
			Kind:       commonapi.AccountDraftReasonKindCommitment,
			Label:      claim.Body,
			EntityType: citeActivity,
			EntityID:   claim.SourceID,
		})
	}
	if in.Deal != nil {
		reasons = append(reasons, Reason{
			Kind:       commonapi.AccountDraftReasonKindDeal,
			Label:      in.Deal.Name,
			EntityType: citeDeal,
			EntityID:   in.Deal.ID,
		})
	}
	if mail, ok := in.recentMail(); ok && !hasClaim && in.Deal == nil {
		reasons = append(reasons, Reason{
			Kind:       commonapi.AccountDraftReasonKindConversation,
			Label:      mail.Subject,
			EntityType: citeActivity,
			EntityID:   mail.ID,
		})
	}
	return reasons
}

var meetingWords = struct{ Agenda, Ask langcopy.Phrase }{
	Agenda: langcopy.Phrase{En: "Suggested meeting agenda: review open questions, agree on priorities and decide who will take each next step.", De: "Für unseren Termin schlage ich vor, dass wir offene Fragen klären, Prioritäten setzen und die nächsten Schritte verteilen.", Vi: "Nội dung đề xuất cho cuộc họp sắp tới gồm giải đáp các câu hỏi còn lại, thống nhất thứ tự ưu tiên và phân công các bước tiếp theo."},
	Ask:    langcopy.Phrase{En: "What would you like to add?", De: "Welche Punkte fehlen noch?", Vi: "Có nội dung nào cần bổ sung không?"},
}
