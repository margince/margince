// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

// The next-step suggestions: what this account looks like it needs, computed
// from its own records.
//
// NO MODEL. Every rule here is a comparison a rep could make themselves, and
// each suggestion carries the rule in the words they read — so they can
// disagree with the REASON rather than with a verdict they cannot inspect.
// A model could phrase these more warmly; it could not make them checkable,
// and checkable is what makes advice actionable.
//
// Each rule runs under the same row-scope predicates as the section it concerns,
// and only when the caller holds the grant that section rides — so a suggestion
// can only ever point at records they can open, and a grant they lack produces
// silence rather than advice inferred from the gap. What the rules read, and why
// they do not read the truncated section pages, is suggestionreads.go.
//
// Nothing is staged and nothing is sent. A suggestion is a sentence and its
// evidence; what to DO about it stays the rep's move through the same endpoints
// they would have used anyway.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/activitywhen"
	"github.com/margince/margince/backend/internal/compose/momentaction"
	"github.com/margince/margince/backend/internal/compose/receiptcopy"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// noReplyDays is how long an unanswered outbound message waits before it is
// worth mentioning. Short enough to still be actionable, long enough that a
// normal reply time does not trigger it.
const noReplyDays = 7

// maxSuggestions is how many rows the card offers.
//
// A product bound, not a performance one: three is what a reader treats as
// advice, and a longer list is one they scroll past — a card nobody reads is
// worth less than a shorter one they act on (AC-company-14). What it drops is
// REPORTED in suggestions_dropped, because a silent cap reads as "that is
// everything".
//
// The cap is applied HERE and not by the client, so the dropped count and the
// rows shown can never describe different lists.
const maxSuggestions = 3

// The suggestion kinds, DERIVED from the contract's enum rather than
// re-spelled, so a rename upstream fails to compile here instead of laundering
// a hand-typed string past the type.
//
// They double as the fingerprint's leading key, which means a rename does
// invalidate the dismissals stored against the old name. That is the right
// outcome: a renamed kind is a different kind, and a rep's judgment of the old
// one is not a judgment of the new.
var (
	suggestNoReply     = companiesapi.Company360SuggestionKindNoReply
	suggestStalledDeal = companiesapi.Company360SuggestionKindStalledDeal
	suggestNoNextStep  = companiesapi.Company360SuggestionKindNoNextStep
	suggestConflict    = companiesapi.Company360SuggestionKindLifecycleConflict
)

// readSuggestions is the section.
//
// It holds no grant of its own. Each rule runs when the caller holds the grant
// its records sit behind, so a reader who can see the pipeline but not the
// timeline gets the advice they can act on and none they cannot. A caller shown
// neither has nothing to be advised from, and the section is omitted and named
// rather than answering empty.
func (a *assembly) readSuggestions() error {
	// Resolved first, and unconditionally: dismissals are per user, so a caller
	// with no user id has no suggestions surface at all. Leaving this to
	// withoutDismissed — which is skipped when no rule fires — made the section
	// present for such a caller on a quiet account and omitted on a busy one.
	if _, err := actingUser(a.ctx); err != nil {
		return err
	}
	// The SAME read the state strip used. Two readings of the newest message
	// could disagree with each other inside one page — the composite read
	// exists to make that impossible.
	in, err := a.suggestionInputsOnce()
	if err != nil {
		return err
	}
	if !in.advisable() {
		return fmt.Errorf(
			"suggestions are read from the timeline and the pipeline, and this caller may read neither: %w",
			apperrors.ErrPermissionDenied)
	}
	found, dropped, err := a.svc.suggestionsFor(a.ctx, a.tx, a.companyID, a.now, in)
	if err != nil {
		return err
	}
	PrepareTasks(a.companyID, found)
	momentaction.MarkRefusedSuggestions(a.ctx, found)
	a.out.Suggestions = &found
	// Set together with the list, so the count is absent exactly when the section
	// is. A zero on a section this read never computed would state "no further
	// suggestions" about an account it did not look at.
	a.out.SuggestionsDropped = &dropped
	return nil
}

// suggestionsFor runs every rule, drops what this caller has already judged,
// and caps what is left — reporting exactly how many of THEIR undismissed
// suggestions the answer does not carry.
//
// The order the rules run in IS the priority the cap applies, so it is a product
// decision rather than a consequence of how the blocks are arranged:
//
//  1. no_reply — a contact is waiting on us. Nothing else on the card is someone
//     else's time. gone_dormant follows it: an account gone quiet as a whole.
//  2. stalled_deal, longest idle first — money that has stopped moving.
//  3. no_next_step — a gap in the plan, which the two above usually imply
//     anyway, so it is the one worth losing when the card is full.
//
// What the cap drops is reported, never shown, so a rep who never scrolls past
// the card still sees the most urgent thing on it.
func (s *Service) suggestionsFor(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, now time.Time, in suggestionInputs,
) ([]companiesapi.Company360Suggestion, int, error) {
	found := candidateSuggestions(companyID, now, in)
	// Dismissals are applied BEFORE the cap, so judging one row reveals the next
	// instead of shrinking the card. Capping first would spend a slot on a
	// suggestion the rep has already dealt with.
	kept, err := s.withoutDismissed(ctx, tx, companyID, found)
	if err != nil {
		return nil, 0, err
	}
	if len(kept) > maxSuggestions {
		return kept[:maxSuggestions], len(kept) - maxSuggestions, nil
	}
	return kept, 0, nil
}

// candidateSuggestions is every suggestion this account raises for this caller,
// before dismissals and before the display cap.
//
// It is the definition of "what the rules produce", and both the card and the
// dismissal endpoint go through it — the card to show them, the dismissal to
// recognize the one it was handed.
func candidateSuggestions(
	companyID ids.CompanyID, now time.Time, in suggestionInputs,
) []companiesapi.Company360Suggestion {
	said := suggestionCopyFor(in.language)
	found := make([]companiesapi.Company360Suggestion, 0, maxSuggestions)
	// First, because a record that contradicts itself outranks any advice about
	// what to do next: acting on a stage that is wrong is worse than not acting.
	found = appendIf(found, lifecycleConflict(companyID, in))
	if in.timeline && in.hasNewest {
		found = appendIf(found, said.staleThread(companyID, now, in.loc, in.newest))
	}
	found = appendIf(found, goneDormantSuggestion(companyID, in))
	if in.pipeline {
		found = append(found, said.stalledDealSuggestions(in.open.Stalled)...)
		if in.timeline {
			// The no-next-step rule reads BOTH: the pipeline says the account is
			// live, and the task grant is what makes "nothing is scheduled" a fact
			// rather than a gap in what this caller may see.
			found = appendIf(found, noNextStepSuggestion(companyID, in))
		}
	}
	return found
}

// withoutDismissed removes the suggestions this caller has already judged.
//
// The database is asked about THESE fingerprints, not for the caller's whole
// dismissal history — so the read is bounded by the suggestions in hand.
func (s *Service) withoutDismissed(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID,
	found []companiesapi.Company360Suggestion,
) ([]companiesapi.Company360Suggestion, error) {
	if len(found) == 0 {
		return found, nil
	}
	candidates := make([]string, 0, len(found))
	for _, suggestion := range found {
		candidates = append(candidates, suggestion.Fingerprint)
	}
	dismissed, err := s.dismissedFingerprints(ctx, tx, companyID, candidates)
	if err != nil {
		return nil, err
	}
	kept := make([]companiesapi.Company360Suggestion, 0, len(found))
	for _, suggestion := range found {
		if dismissed[suggestion.Fingerprint] {
			continue
		}
		kept = append(kept, suggestion)
	}
	return kept, nil
}

func appendIf(
	into []companiesapi.Company360Suggestion, one *companiesapi.Company360Suggestion,
) []companiesapi.Company360Suggestion {
	if one == nil {
		return into
	}
	return append(into, *one)
}

// setDraftReply anchors the composer on the message that went unanswered. The
// rule already holds that activity, so the client is told which one rather than
// left to infer it from the evidence order — an ordering nobody promised.
func setDraftReply(out *companiesapi.Company360Suggestion, activityID ids.UUID) {
	id := openapi_types.UUID(activityID)
	out.Action = NewSuggestionAction(companiesapi.Company360SuggestionActionKindDraftReply)
	out.Action.ActivityId = &id
}

// setOpenDeal points at the deal that stalled.
func setOpenDeal(out *companiesapi.Company360Suggestion, dealID ids.UUID) {
	id := openapi_types.UUID(dealID)
	out.Action = NewSuggestionAction(companiesapi.Company360SuggestionActionKindOpenDeal)
	out.Action.DealId = &id
}

// setAddTask names the step to write and hands over the body that writes it.
// The client posts that body unchanged, so the sentence the reader accepted and
// the task they get are the same sentence.
func setAddTask(out *companiesapi.Company360Suggestion, step nextStep) {
	out.Action = NewSuggestionAction(companiesapi.Company360SuggestionActionKindAddTask)
	body := step.body
	out.Action.Task = &body
	if step.dealID != nil {
		id := openapi_types.UUID(*step.dealID)
		out.Action.DealId = &id
	}
}

// NewSuggestionAction builds the generated anonymous action struct. The shape is
// spelled here and only here: a second literal would drift the moment the
// contract gains a field.
//
//nolint:staticcheck // ST1003: the field names mirror the oapi-codegen type this must assign to
func NewSuggestionAction(kind companiesapi.Company360SuggestionActionKind) *struct {
	ActivityId    *openapi_types.UUID                         `json:"activity_id,omitempty"`
	BlockedReason *string                                     `json:"blocked_reason,omitempty"`
	DealId        *openapi_types.UUID                         `json:"deal_id,omitempty"`
	Kind          companiesapi.Company360SuggestionActionKind `json:"kind"`
	Task          *commonapi.CreateTaskRequest                `json:"task,omitempty"`
} {
	action := new(struct {
		ActivityId    *openapi_types.UUID                         `json:"activity_id,omitempty"`
		BlockedReason *string                                     `json:"blocked_reason,omitempty"`
		DealId        *openapi_types.UUID                         `json:"deal_id,omitempty"`
		Kind          companiesapi.Company360SuggestionActionKind `json:"kind"`
		Task          *commonapi.CreateTaskRequest                `json:"task,omitempty"`
	})
	action.Kind = kind
	return action
}

// staleThread fires when the account's most recent message was OURS and nobody
// answered it.
//
// Direction is the whole rule: an unanswered outbound is a thread waiting on
// them, while an unanswered inbound is a thread waiting on US — a different
// problem with a different action, and conflating the two would tell a rep to
// chase someone who is waiting for their reply.
func (said suggestionCopy) staleThread(
	companyID ids.CompanyID, now time.Time, loc *time.Location, newest lastMessage,
) *companiesapi.Company360Suggestion {
	// A mail waits on them only as its History badge says. Another kind needs
	// a recorded outbound direction: a capture that never said who spoke is
	// not evidence that we did.
	if !newest.awaitsThem() {
		return nil
	}
	waited := now.Sub(newest.At)
	// The THRESHOLD stays a duration — it asks whether enough time has passed,
	// which is a question about elapsed time. The figure PRINTED below is a
	// day count a reader checks against dates on screen. So it counts from the
	// date the message names, as every other day count a reader reads.
	waitedDays := occurredday.DaysSince(occurredday.Moment{At: newest.At, DateOnly: newest.DateOnly}, now, loc)
	if waited < noReplyDays*24*time.Hour {
		return nil
	}
	evidence := []commonapi.CompanyBriefEvidence{{
		EntityType: commonapi.CompanyBriefEvidenceEntityTypeActivity,
		EntityId:   openapi_types.UUID(newest.ID),
		// The message's own subject names the chip and its opening words are
		// the quote — each only where the reader may read them, which is
		// where the read left them empty otherwise. The channel and the date
		// need no such grant: that we spoke, and when, is the rule's own fact.
		Name:   optional.NonEmpty(newest.Subject),
		Quote:  optional.NonEmpty(newest.Excerpt),
		At:     new(newest.At),
		Origin: new(receiptcopy.Origin(said.Spoken, newest.Kind, newest.Direction)),
	}}
	out := &companiesapi.Company360Suggestion{
		Kind: suggestNoReply,
		// Channel-neutral wording: the newest exchange may have been a call or a
		// meeting, and "you wrote" would be a small false statement about it.
		Reason:      fmt.Sprintf(said.Say(suggestionWords.NoReplyReason), waitedDays),
		Fingerprint: fingerprint(string(suggestNoReply), companyID.String(), evidence),
		Evidence:    evidence,
	}
	// The rule's own words, and the date the EVIDENCE carries — when the thread
	// went quiet. Neither reaches the fingerprint above (PO-AC-N-14).
	out.Title = new(fmt.Sprintf(said.Say(suggestionWords.NoReplyTitle), waitedDays))
	out.DueAt = new(newest.At)
	out.DuePrecision = activitywhen.PrecisionOf(occurredday.Moment{At: newest.At, DateOnly: newest.DateOnly})
	setDraftReply(out, newest.ID)
	return out
}

// stalledDealSuggestions raises one per stalled open deal. The stall flag is the
// deals module's own — deals.IsStalled, against its fixed 60-day window
// (StalledThresholdDays); there is no per-pipeline setting — never re-derived
// here from a date.
func (said suggestionCopy) stalledDealSuggestions(stalled []stalledDeal) []companiesapi.Company360Suggestion {
	out := make([]companiesapi.Company360Suggestion, 0, len(stalled))
	for _, deal := range stalled {
		evidence := []commonapi.CompanyBriefEvidence{{
			EntityType: commonapi.CompanyBriefEvidenceEntityTypeDeal,
			EntityId:   openapi_types.UUID(deal.ID),
			Name:       new(deal.Name),
			Origin:     new(said.Say(suggestionWords.OriginStalledDeal)),
		}}
		if !deal.IdleSince.IsZero() {
			evidence[0].At = new(deal.IdleSince)
		}
		subjectType := companiesapi.Company360SuggestionSubjectTypeDeal
		subjectID := openapi_types.UUID(deal.ID)
		out = append(out, companiesapi.Company360Suggestion{
			Kind:   suggestStalledDeal,
			Reason: fmt.Sprintf(said.Say(suggestionWords.StalledReason), deal.Name),
			// The STALL is what the fingerprint identifies, not the deal — see
			// stalledDeal.episode. This stall stays dismissed; the next one is a new
			// fact about the account.
			Fingerprint: fingerprint(string(suggestStalledDeal), deal.episode(), evidence),
			SubjectType: &subjectType,
			SubjectId:   &subjectID,
			Evidence:    evidence,
			Title:       new(fmt.Sprintf(said.Say(suggestionWords.StalledTitle), deal.Name)),
		})
		if !deal.IdleSince.IsZero() {
			out[len(out)-1].DueAt = new(deal.IdleSince)
		}
		setOpenDeal(&out[len(out)-1], deal.ID)
	}
	return out
}

// lifecycleConflict fires when the account's own correspondence contradicts the
// stage it is filed under: a contract_ended signal stands while the record
// still reads as a live customer or an open opportunity.
//
// This is the failure the whole overhaul was named for. One real account held
// an email ending its contract and a page that said "Prospect", and nothing
// anywhere put those two facts next to each other.
//
// It states the conflict and does NOT resolve it. Which of the two is wrong —
// the stage, or the reading of the mail — is a judgment only the reader can
// make, and a rule that picked one would be guessing on a record that matters.
func lifecycleConflict(
	companyID ids.CompanyID, in suggestionInputs,
) *companiesapi.Company360Suggestion {
	said := suggestionCopyFor(in.language)
	if !in.contractEnded || !values.EngagedLifecycle(in.lifecycle) {
		return nil
	}
	// Absent words draw no quote block: an empty one reads as a record that said nothing.
	evidence := []commonapi.CompanyBriefEvidence{{
		EntityType: commonapi.CompanyBriefEvidenceEntityTypeCompany,
		EntityId:   openapi_types.UUID(companyID.UUID),
		Quote:      optional.NonEmpty(in.contractEndedSaid),
		Origin:     new(said.Say(suggestionWords.OriginContractEnded)),
	}}
	if !in.contractEndedSource.IsZero() {
		evidence[0].EntityType = commonapi.CompanyBriefEvidenceEntityTypeActivity
		evidence[0].EntityId = openapi_types.UUID(in.contractEndedSource)
	}
	if !in.contractEndedAt.IsZero() {
		evidence[0].At = new(in.contractEndedAt)
	}
	return &companiesapi.Company360Suggestion{
		Kind: suggestConflict,
		Reason: fmt.Sprintf(
			said.Say(suggestionWords.ConflictReason),
			said.lifecycle(in.lifecycle)),
		// Keyed on the STAGE as well as the account, so correcting the stage
		// retires this rather than leaving a dismissal in force over a record
		// that has since been fixed.
		Fingerprint: fingerprint(string(suggestConflict), in.lifecycle, evidence),
		Evidence:    evidence,
		// The conflict is named, not resolved — which of the two is wrong is the
		// reader's judgment, so the title asks rather than instructs.
		Title: new(suggestionCopyFor(in.language).Say(suggestionWords.ConflictTitle)),
	}
}
