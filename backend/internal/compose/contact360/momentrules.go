// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contact360

// The lower rungs of the moment ladder and the machinery every rung shares.
//
// They live beside moments.go rather than inside it because the ladder's ORDER
// is the decision worth reading in one screen, and the individual conditions
// are detail. A reader asking "what does this page open on" should not have to
// scroll through seven rule bodies to find out.

import (
	"context"
	"fmt"
	"slices"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/dealrole"
	"github.com/margince/margince/backend/internal/shared/kernel/nextstep"
	"github.com/margince/margince/backend/internal/shared/kernel/owedwork"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// withheld reports whether any of these sections was kept from this reader.
//
// A section the caller may not read comes back NIL, exactly like a section that
// is genuinely empty, and assemble.go records the difference in SectionsOmitted
// instead. A rule that reads nil as "there is nothing here" therefore tells a
// reader without the grant that nothing is scheduled, that nothing has been
// captured, that nobody is waiting — three confident statements about data the
// page was not allowed to look at.
//
// So every rule whose FINDING IS AN ABSENCE asks this first. A rule that fires
// on something present (a meeting exists, a promise is overdue) does not need
// it: what it saw, it saw.
func withheld(page *contactsapi.Contact360, sections ...contactsapi.Contact360SectionsOmitted) bool {
	for _, omitted := range page.SectionsOmitted {
		if slices.Contains(sections, omitted) {
			return true
		}
	}
	return false
}

// missingNextStepMoment: there is an open deal and nothing scheduled with the
// contact who sits on it. The gap is the finding.
func (said momentCopy) missingNextStepMoment(_ context.Context, _ time.Time, page *contactsapi.Contact360) (commonapi.ContactMoment, bool) {
	// "Nothing is scheduled" is only true if this reader could see the schedule.
	if withheld(page, contactsapi.Contact360SectionsOmittedContact360SectionsOmittedNextMeeting,
		contactsapi.Contact360SectionsOmittedContact360SectionsOmittedNextSteps,
		contactsapi.Contact360SectionsOmittedContact360SectionsOmittedCommercial) {
		return commonapi.ContactMoment{}, false
	}
	// kernel/nextstep is the one predicate, asked here and by the deal card's
	// own rules. The two surfaces gather different facts on purpose — this page
	// counts work THIS CONTACT reaches, the deal card counts work linked to the
	// deal — and share the verdict those facts imply. Before they shared it,
	// the two pages told a reader opposite things about the same deal on the
	// same morning.
	if !nextstep.Missing(nextstep.Facts{
		DealOpen:       page.Commercial != nil && page.Commercial.Deal != nil,
		MeetingBooked:  page.NextMeeting != nil,
		OpenHumanTasks: humanFiledTasks(page),
	}) {
		return commonapi.ContactMoment{}, false
	}
	deal := *page.Commercial.Deal
	evidence := []commonapi.ContactMomentEvidence{{
		Type:  commonapi.ContactMomentEvidenceTypeRelationshipChange,
		Label: fmt.Sprintf(said.Say(momentWords.MissingEvidence), deal.Title),
	}}
	return commonapi.ContactMoment{
		ClaimKey:            "moment:missing_next_step",
		Rule:                commonapi.ContactMomentRuleMissingNextStep,
		RuleVersion:         new(ruleVersion),
		EvidenceFingerprint: fingerprintOf(evidence),
		Headline:            said.Say(momentWords.MissingHeadline),
		// The seat this contact actually holds, named — not "the contact whose
		// seat decides it", which the record does not say. The rung fires on
		// ANY recorded stakeholder role, and the vocabulary distinguishes the
		// ones that decide (economic_buyer, decision_maker) from the ones that
		// do not (champion, influencer, user). Telling a rep the deal turns on
		// somebody who is recorded as an influencer is a claim the row refuses.
		//
		// The rung is not narrowed to the deciding roles instead, because a
		// deal with no next step is worth saying whoever the seat belongs to —
		// what was wrong was the sentence, not the trigger.
		WhyNow: fmt.Sprintf(said.Say(momentWords.MissingWhy),
			said.recordedSeat(page.Commercial.Role)),
		Confidence:        commonapi.ContactMomentConfidenceObservedFact,
		Evidence:          evidence,
		RecommendedAction: said.bookMeeting(),
		SecondaryActions: &[]commonapi.ContactMomentAction{{
			Kind:        commonapi.ContactMomentActionKindOpenRecord,
			Label:       said.Say(momentWords.OpenDeal),
			State:       commonapi.ContactMomentActionStateAvailable,
			Destination: dealRecord(deal.DealId),
		}},
	}, true
}

// humanFiledTasks counts the open work on this page that a colleague filed.
//
// The product's own reminders are excluded because the question above is
// whether anybody agreed a next step, and the product agreeing with itself is
// not an answer. It is the same exclusion owedPromises makes one file over,
// through the same principal.SystemMintedID, and for the same reason.
//
// Reading the page is sound HERE because nextStepsSection orders colleague-filed
// work first (byUrgencyHumanFirst): if such a task exists at all, it is on the
// page this reads, whatever else is open. Under plain urgency it would not be,
// and a contact buried under check-in reminders would be reported as having no
// next step while their one real promise sat on page two.
func humanFiledTasks(page *contactsapi.Contact360) int {
	if page.NextSteps == nil {
		return 0
	}
	count := 0
	for _, task := range page.NextSteps.Data {
		if task.CapturedBy != nil && principal.SystemMintedID(*task.CapturedBy) {
			continue
		}
		count++
	}
	return count
}

// thinRelationshipMoment: nothing has been captured and nobody here knows them.
//
// It is second to last because it is the least urgent thing that can be true,
// and because saying it too eagerly on a record whose activity section was
// simply withheld would be a lie. Both inputs must be READ and empty, not
// absent.
func (said momentCopy) thinRelationshipMoment(_ context.Context, _ time.Time, page *contactsapi.Contact360) (commonapi.ContactMoment, bool) {
	if page.Activities == nil || page.Network == nil {
		// A section the caller may not read contributes no moment. Absent is
		// not the same as empty, and only one of them is a fact about the
		// relationship.
		return commonapi.ContactMoment{}, false
	}
	if len(page.Activities.Data) > 0 || len(page.Network.Colleagues) > 0 {
		return commonapi.ContactMoment{}, false
	}
	evidence := []commonapi.ContactMomentEvidence{}
	return commonapi.ContactMoment{
		ClaimKey:            "moment:thin_relationship",
		Rule:                commonapi.ContactMomentRuleThinRelationship,
		RuleVersion:         new(ruleVersion),
		EvidenceFingerprint: fingerprintOf(evidence),
		Headline:            said.Say(momentWords.Thin),
		WhyNow:              said.Say(momentWords.ThinWhy),
		Confidence:          commonapi.ContactMomentConfidenceObservedFact,
		Evidence:            evidence,
		RecommendedAction:   said.logInteraction(),
	}, true
}

// dealRecord points an action at one deal's page.
//
// The entity id is the whole content of this destination: the frontend
// dispatcher navigates only when it has one, so a record surface without an id
// is a button that looks live and goes nowhere - which is the same defect as an
// action with no destination at all, wearing a destination.
func dealRecord(dealID openapi_types.UUID) *commonapi.ContactMomentDestination {
	entity := commonapi.ContactMomentDestinationEntityTypeDeal
	return &commonapi.ContactMomentDestination{
		Surface:    commonapi.ContactMomentDestinationSurfaceRecord,
		EntityType: &entity,
		EntityId:   &dealID,
	}
}

func (said momentCopy) bookMeeting() commonapi.ContactMomentAction {
	return commonapi.ContactMomentAction{
		Kind:  commonapi.ContactMomentActionKindScheduleMeeting,
		Label: said.Say(momentWords.Book), State: commonapi.ContactMomentActionStateAvailable, Destination: &commonapi.ContactMomentDestination{Surface: "booking"},
	}
}

// inboundEvidence cites the row the last-touch query picked, by id. A time
// match against the capped timeline could pick a twin or miss the row.
func (said momentCopy) inboundEvidence(page *contactsapi.Contact360, inbound time.Time, precision *commonapi.OccurredPrecision) commonapi.ContactMomentEvidence {
	return directionEvidence(page, inbound, precision, page.LastLiveInboundActivityId, said.Say(momentWords.TheirMessage))
}

// outboundEvidence is the same citation for the message WE sent.
func (said momentCopy) outboundEvidence(page *contactsapi.Contact360, outbound time.Time, precision *commonapi.OccurredPrecision) []commonapi.ContactMomentEvidence {
	return []commonapi.ContactMomentEvidence{
		directionEvidence(page, outbound, precision, page.LastOutboundActivityId, said.Say(momentWords.LastSentMessage)),
	}
}

// directionEvidence names the cited row. Its subject comes from the timeline
// page when the row is there; the id opens it either way.
func directionEvidence(page *contactsapi.Contact360, at time.Time, precision *commonapi.OccurredPrecision, id *openapi_types.UUID, fallback string) commonapi.ContactMomentEvidence {
	evidence := commonapi.ContactMomentEvidence{
		Type:              commonapi.ContactMomentEvidenceTypeActivity,
		Label:             fallback,
		ObservedAt:        &at,
		ObservedPrecision: precision,
	}
	if id == nil {
		return evidence
	}
	cited := *id
	evidence.Id = &cited
	if activity, ok := activityOnPage(page, cited); ok && activity.Subject != nil && *activity.Subject != "" {
		evidence.Label = *activity.Subject
	}
	return evidence
}

// activityOnPage finds a cited row on the timeline page, by id.
func activityOnPage(page *contactsapi.Contact360, id openapi_types.UUID) (commonapi.Activity, bool) {
	if page.Activities == nil {
		return commonapi.Activity{}, false
	}
	for _, a := range page.Activities.Data {
		if a.Id == id {
			return a, true
		}
	}
	return commonapi.Activity{}, false
}

// fingerprintOf digests what a moment fired on, so a dismissal can be held
// against the evidence rather than against the moment's name.
//
// The digest itself is kernel/owedwork's, shared with the company page's card:
// two spellings of one hash do not fail loudly when they drift, they silently
// stop matching, and every dismissal a reader ever made stops working at once.
// This maps the contract's evidence into the marks that hash reads.
func fingerprintOf(evidence []commonapi.ContactMomentEvidence) string {
	marks := make([]owedwork.Mark, 0, len(evidence))
	for _, e := range evidence {
		mark := owedwork.Mark{Kind: string(e.Type), At: e.ObservedAt}
		if e.Id != nil {
			mark.ID = e.Id.String()
		}
		marks = append(marks, mark)
	}
	return owedwork.Fingerprint(marks)
}

// recordedSeat names this contact's seat on the deal in the reader's words,
// falling back to what is true when no built-in role was recorded.
//
// A stakeholder edge may carry no role or a typed one. A sentence that named
// it anyway would print a word with no meaning in any language.
func (said momentCopy) recordedSeat(role *string) string {
	if role == nil {
		return said.Say(momentWords.Stakeholder)
	}
	label := dealrole.Label(*role, string(said.Lang()))
	if label == "" {
		return said.Say(momentWords.Stakeholder)
	}
	return fmt.Sprintf(said.Say(momentWords.RecordedRole), label)
}

func (said momentCopy) replyAction(label, intent string, activityID *openapi_types.UUID) commonapi.ContactMomentAction {
	action := commonapi.ContactMomentAction{
		Kind:  commonapi.ContactMomentActionKindDraftReply,
		Label: label,
		State: commonapi.ContactMomentActionStateWillConfirm,
		Destination: &commonapi.ContactMomentDestination{
			Surface:    commonapi.ContactMomentDestinationSurfaceComposer,
			EntityType: new(commonapi.ContactMomentDestinationEntityTypeActivity),
			EntityId:   activityID,
			Prefill:    new(map[string]string{prefillIntent: intent}),
		},
	}
	if activityID == nil {
		action.State = commonapi.ContactMomentActionStateBlocked
		action.BlockedReason = new(said.Say(momentWords.ReplyUnavailable))
	}
	return action
}
