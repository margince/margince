// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactbrief

// The brief without a model.
//
// Every sentence cites the record it came from, exactly as a model-written one
// would, so the card renders and behaves identically whichever wrote it. That
// is the point of the floor: a workspace with no model lane gets a plainer
// brief, not a blank card where the brief should be, and `generated_by` says
// which it is rather than passing one off as the other.

import (
	"fmt"
	"strings"

	"github.com/margince/margince/backend/internal/compose/claims"
	"github.com/margince/margince/backend/internal/compose/contactcontext"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/dealrole"
)

// The citable record types. A brief may only point at things the reader can
// open, and these are the ones the contact page can open in place.
//
// DERIVED from the contract's own enum rather than re-spelled, because the wire
// converts a citation's type straight to that enum: a hand-typed copy would let
// a rename upstream leave the grounding filter matching a type the wire no
// longer carries — a citation that silently stops grounding, on a card whose
// whole promise is that a reader can check it.
const (
	citeContact  = string(commonapi.CompanyBriefEvidenceEntityTypeContact)
	citeActivity = string(commonapi.CompanyBriefEvidenceEntityTypeActivity)
	citeDeal     = string(commonapi.CompanyBriefEvidenceEntityTypeDeal)
)

// Deterministic writes the brief from the assembled input alone.
//
// The order answers the questions a reader asks in the order they ask them:
// who is this contact commercially, what is due about them now, what have they
// said they care about, and what was last said.
func Deterministic(contactID string, in Input, lang string) []Sentence {
	say := phrasesFor(lang)
	self := []Evidence{{EntityType: citeContact, EntityID: contactID}}
	sentences := make([]Sentence, 0, maxSentences)

	sentences = append(sentences, Sentence{Text: identityLine(in, say), Evidence: self})

	if line, evidence, ok := dueNowLine(in, self, say); ok {
		sentences = append(sentences, Sentence{Text: line, Evidence: evidence})
	}
	if in.OpenDeal != nil {
		sentences = append(sentences, Sentence{
			Text:     dealLine(in, say),
			Evidence: []Evidence{{EntityType: citeDeal, EntityID: in.OpenDeal.ID}},
		})
	}
	if line, evidence, ok := caresAboutLine(in, say); ok {
		sentences = append(sentences, Sentence{Text: line, Evidence: evidence})
	}
	if len(in.Recent) > 0 {
		last := in.Recent[0]
		sentences = append(sentences, Sentence{
			Text:     lastTouchLine(last, say),
			Evidence: []Evidence{{EntityType: citeActivity, EntityID: last.ID}},
		})
	}
	return claims.Dedupe(sentences)
}

// dueNowLine states what the page's own ladder decided is due about this
// contact, or — with no moment — what most recently moved.
//
// The moment's headline is carried VERBATIM. It is already written from the
// evidence by the ladder that selected it, and a floor that reworded it would
// be a second spelling of the same finding, free to disagree with the one the
// page prints beside this card.
func dueNowLine(in Input, self []Evidence, say spoken) (string, []Evidence, bool) {
	if in.Moment != nil && in.Moment.Headline != "" {
		return claims.TerminateSentence(in.Moment.Headline), momentEvidence(in, self), true
	}
	if len(in.Changes) == 0 {
		return "", nil, false
	}
	return changeLine(in.Changes[0], say), self, true
}

// momentEvidence cites the records the moment fired on, and the contact when it
// fired on derived facts alone. A sentence citing nothing is dropped whole, so
// the fallback is what keeps a moment with no rows behind it on the card.
func momentEvidence(in Input, self []Evidence) []Evidence {
	if len(in.Moment.Sources) == 0 {
		return self
	}
	evidence := make([]Evidence, 0, len(in.Moment.Sources))
	for _, source := range in.Moment.Sources {
		evidence = append(evidence, Evidence{EntityType: citeActivity, EntityID: source})
	}
	return evidence
}

// changeLine says what moved. The span and the bands come from the record; a
// kind this build does not know renders as the stored key rather than as an
// invented sentence about it.
func changeLine(change ChangeIn, say spoken) string {
	switch change.Kind {
	case string(contactsapi.ContactRelationshipChangeKindRepliedAfterGap):
		switch {
		case change.Days == 1:
			return say.Say(floor.AnsweredAfterADay)
		case change.Days > 1:
			return fmt.Sprintf(say.Say(floor.AnsweredAfterDays), change.Days)
		}
		return say.Say(floor.AnsweredAfterLong)
	case string(contactsapi.ContactRelationshipChangeKindWentQuiet):
		switch {
		case change.Days == 1:
			return say.Say(floor.QuietForADay)
		case change.Days > 1:
			return fmt.Sprintf(say.Say(floor.QuietForDays), change.Days)
		}
		return say.Say(floor.GoneQuiet)
	case string(contactsapi.ContactRelationshipChangeKindWarmed), string(contactsapi.ContactRelationshipChangeKindCooled):
		return fmt.Sprintf(say.Say(floor.BandMoved),
			readableBand(change.From, say), readableBand(change.To, say))
	default:
		return fmt.Sprintf(say.Say(floor.RelationshipMoved), readableKey(change.Kind))
	}
}

// readableBand names a strength band, or shows the stored key for a band this
// build does not know. readableKey follows the same rule: a label for a value
// nobody defined would be a claim.
func readableBand(band string, say spoken) string {
	if band == "" {
		return say.Say(floor.UnrecordedBand)
	}
	return readableKey(band)
}

// identityLine says who this contact is in the current commercial context —
// the first thing a reader needs and the one sentence that is always true.
func identityLine(in Input, say spoken) string {
	switch {
	case in.Title != "" && in.Employer != "":
		return fmt.Sprintf(say.Say(floor.IdentityTitleEmployer), in.Name, in.Title, in.Employer)
	case in.Employer != "":
		return fmt.Sprintf(say.Say(floor.IdentityEmployer), in.Name, in.Employer)
	case in.Title != "":
		return fmt.Sprintf(say.Say(floor.IdentityTitle), in.Name, in.Title)
	default:
		return fmt.Sprintf(say.Say(floor.IdentityBare), in.Name)
	}
}

// dealLine states the commercial stake, with the seat this contact holds on it.
// The role is stored relationship data, never inferred from a title, and only a
// built-in one is named.
func dealLine(in Input, say spoken) string {
	deal := in.OpenDeal
	parts := []string{deal.Name}
	if spoken := contactcontext.SpokenAmount(deal.AmountMinor, deal.Currency); spoken != "" {
		parts = append(parts, spoken)
	}
	if deal.Stage != "" {
		parts = append(parts, deal.Stage)
	}
	line := strings.Join(parts, " · ")
	if role := dealrole.Label(in.BuyingRole, string(say.Lang())); role != "" {
		return fmt.Sprintf(say.Say(floor.RecordedRoleOnDeal), role, line)
	}
	return fmt.Sprintf(say.Say(floor.OnDealNoRole), line)
}

// readableKey turns a stored change or activity kind into words. An unknown
// kind keeps its stored spelling, since inventing a label would be a claim.
func readableKey(key string) string {
	return strings.ReplaceAll(key, "_", " ")
}

// caresAboutLine names what matters to this contact and what they still
// object to. It cites the conversation each was read from, not the claim row,
// so the reader can check it against what was written. The claim is filed for
// this contact, so each part names them. A part says they said it only when
// they wrote that conversation, and names another contact who wrote it as the
// one who reported it.
func caresAboutLine(in Input, say spoken) (string, []Evidence, bool) {
	var parts []string
	var evidence []Evidence
	for _, kind := range []struct {
		claim                   contactsapi.ConversationClaimKind
		spoken, reported, noted phrase
	}{
		{contactsapi.ConversationClaimKindPriority, floor.CaresPriority, floor.CaresPriorityReported, floor.CaresPriorityNoted},
		{contactsapi.ConversationClaimKindObjection, floor.CaresObjection, floor.CaresObjectionReported, floor.CaresObjectionNoted},
	} {
		found := claimsOfKind(in, string(kind.claim))
		if len(found) == 0 {
			continue
		}
		claim := found[0]
		line := fmt.Sprintf(say.Say(kind.noted), in.Name, claim.Body)
		switch {
		case claim.StatedBy == "":
		case claim.StatedByID == in.ID:
			line = fmt.Sprintf(say.Say(kind.spoken), in.Name, claim.Body)
		default:
			line = fmt.Sprintf(say.Say(kind.reported), claim.StatedBy, in.Name, claim.Body)
		}
		parts = append(parts, line)
		evidence = append(evidence, Evidence{EntityType: citeActivity, EntityID: claim.SourceID})
	}
	return strings.Join(parts, " "), evidence, len(parts) > 0
}

func claimsOfKind(in Input, kind string) []ClaimIn {
	var out []ClaimIn
	for _, claim := range in.Claims {
		if claim.Kind == kind {
			out = append(out, claim)
		}
	}
	return out
}

// lastTouchLine says who wrote the newest message and what it said. Who wrote
// it is that message's own speaker, so a mail this contact was only copied on
// is never told as theirs.
func lastTouchLine(last ActIn, say spoken) string {
	switch {
	case last.Withheld:
		// The date is the reader's even though the words are not, and saying so
		// is the honest sentence: silence here reads as nobody having written.
		return say.Say(floor.WithheldMessage)
	case speakerKind(last) == SpeakerThem:
		if outstanding(last) {
			return fmt.Sprintf(say.Say(floor.TheyWroteLastOpen), aboutClause(last, say))
		}
		return fmt.Sprintf(say.Say(floor.TheyWroteLastClosed), aboutClause(last, say))
	case speakerKind(last) == SpeakerYou:
		if outstanding(last) {
			return fmt.Sprintf(say.Say(floor.YouWroteLastOpen), aboutClause(last, say))
		}
		return fmt.Sprintf(say.Say(floor.YouWroteLastClosed), aboutClause(last, say))
	default:
		return fmt.Sprintf(say.Say(floor.LastCaptured), aboutClause(last, say))
	}
}

// speakerKind is the kind of a row's speaker, empty when it names none.
func speakerKind(act ActIn) string {
	if act.Speaker == nil {
		return ""
	}
	return act.Speaker.Kind
}

// The two moves that mean somebody still owes something. DERIVED from the
// contract's own enum rather than re-spelled. A rename upstream fails to
// compile here instead of silently making every message read as settled.
const (
	moveNeedsReply     = string(commonapi.EmailSummaryMoveNeedsReply)
	moveWaitingForThem = string(commonapi.EmailSummaryMoveWaitingForThem)
)

// answerStateClause decides whether the floor may say a message is outstanding.
//
// The DIRECTION alone cannot answer it, which is what this exists to stop the
// floor claiming. "They wrote last" is true of a scheduling note that settled
// the thing it was about, and the floor reported exactly that as unanswered on
// a contact whose meeting was agreed — the words said settled and the frame
// said owed, in one sentence.
//
// Move is the server's own reading of whose turn it is, and it is EMPTY where
// the question cannot be answered honestly: on a row that is not mail, on one
// with no summary, and on `none` — which the fold leaves empty rather than
// spelling out. Empty therefore says nothing rather than guessing, and the
// sentence simply ends after what the message was about.
func outstanding(last ActIn) bool {
	return last.Move == moveNeedsReply || last.Move == moveWaitingForThem
}

// aboutClause names what a message was about, preferring the sender's own line
// to the subject. A row that carries neither is named by its kind, which says
// only that something happened — the honest reading of a row that recorded
// nothing else.
func aboutClause(last ActIn, say spoken) string {
	if last.Preview != "" {
		return fmt.Sprintf(say.Say(floor.AboutSaying), trimmedPreview(last.Preview))
	}
	if last.Subject != "" {
		return fmt.Sprintf(say.Say(floor.AboutSubject), last.Subject)
	}
	return fmt.Sprintf(say.Say(floor.AboutKind), readableKey(last.Kind))
}

// previewWords bounds the quoted line. A preview is one line by construction,
// but "one line" is the projection's promise about newlines and not about
// length, and a card is four sentences wide.
const previewWords = 18

// trimmedPreview cuts a long preview at a word boundary and marks the cut, so a
// reader can tell a quotation that ended from one that was shortened.
func trimmedPreview(preview string) string {
	words := strings.Fields(preview)
	if len(words) <= previewWords {
		return strings.Join(words, " ")
	}
	return strings.Join(words[:previewWords], " ") + "…"
}
