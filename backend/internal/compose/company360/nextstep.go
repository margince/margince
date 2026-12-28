// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

// The no-next-step rule, and the step it prepares.
//
// It is the only rule here that answers with WORK rather than with a reading.
// The others point at something that already happened — a mail nobody answered,
// a deal that stopped moving, a stage the correspondence contradicts — and the
// reader decides what to do about it. This one fires on an ABSENCE, so pointing
// is not available to it: "nothing is scheduled here" restates the empty list
// the reader is looking at.
//
// So it names the step, in the words the button writes, and hands over the body
// that writes it. Still no model and still nothing staged: what to name is
// decided from the same open pipeline the reason sentence is read off, and
// nothing exists until a rep presses the button.

import (
	"fmt"
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// noNextStepSuggestion fires on an account that is live — it has an open
// deal — and has nobody's next action written down.
//
// It is deliberately NOT raised for a quiet account with no open deal: there
// is nothing to advance, and "you have no task on this dormant account" is
// noise the rep would learn to scroll past, which costs the whole surface its
// credibility.
//
// WHY THIS DOES NOT USE kernel/nextstep, which the deal card and the contact
// page share. That predicate answers the question for ONE deal: has a step been
// agreed on it. An account is a SET of deals, and the two questions come apart
// in both directions — an account with four deals and a meeting booked on one
// of them is not covered, while the per-deal answer would call the other three
// missing on a card that is about the account. What this shares with those two
// is the vocabulary rather than the verdict: `scheduled` here means anything
// booked anywhere on the account, and OpenCount counts deals, not tasks.
//
// An account-level rule that later wants the per-deal verdict should call
// nextstep.Missing once per deal and decide what an account makes of the set,
// rather than widening the kernel predicate until it knows about accounts.
func noNextStepSuggestion(
	companyID ids.CompanyID, in suggestionInputs,
) *companiesapi.Company360Suggestion {
	if in.scheduled || in.open.OpenCount == 0 {
		return nil
	}
	open := in.open
	said := suggestionCopyFor(in.language)
	evidence := said.openDealEvidence(companyID, open.Open)
	step := recommendedNextStep(companyID, in)
	// The digest over EVERY open deal rides the fingerprint, so closing one or
	// opening another re-raises this rather than leaving a dismissal in force
	// over a pipeline the account no longer has — including a change to a deal
	// no card listed, which a fingerprint built from a fetched page would miss.
	out := &companiesapi.Company360Suggestion{
		Kind:        suggestNoNextStep,
		Reason:      said.noNextStepReason(open),
		Fingerprint: fingerprint(string(suggestNoNextStep), open.OpenDigest, evidence),
		Evidence:    evidence,
		// The ask IS the step, in the words the button will write. It used to
		// read "Set the next step", which hands the reader back their own
		// problem: a card that has already worked out there is nothing
		// scheduled, and which deals that is true of, can say what to schedule.
		Title: new(step.body.Subject),
	}
	// No date: this rule fires on the ABSENCE of a task, and an absence has no
	// date of its own. Inventing one would make a reading into a deadline — the
	// prepared body leaves due_at unset for the same reason.
	setAddTask(out, step)
	return out
}

// nextStep is the step this advice asks for: the body that writes it, and the
// deal it hangs on where there is exactly one to hang it on.
type nextStep struct {
	body   commonapi.CreateTaskRequest
	dealID *ids.UUID
}

// recommendedNextStep prepares that step, as the body POST /tasks takes.
//
// What it names is the step the RECORDS support and no more: agree what happens
// next, on the deal or with the account. Naming the work itself — "prep the
// expansion workshop", the row the mockups drew — would be the system inventing
// a commitment nobody made, and a rep who accepted it would be carrying a task
// their account never generated.
//
// It hangs on the DEAL when exactly one is open, because then there is nothing
// to choose. With several it hangs on the ACCOUNT, for the same reason the
// reason sentence names them all rather than picking one: a task filed against
// the wrong deal is worse than one filed against the account, which is where a
// rep would have put it themselves.
func recommendedNextStep(companyID ids.CompanyID, in suggestionInputs) nextStep {
	open := in.open
	if len(open.Open) == 1 && open.OpenCount == 1 {
		deal := open.Open[0]
		return nextStep{
			body:   TaskBody(fmt.Sprintf(suggestionCopyFor(in.language).Say(suggestionWords.NextDeal), deal.Name), "deal", deal.ID),
			dealID: &deal.ID,
		}
	}
	subject := suggestionCopyFor(in.language).Say(suggestionWords.NextAccount)
	if in.companyName != "" {
		subject = fmt.Sprintf(suggestionCopyFor(in.language).Say(suggestionWords.NextNamedAccount), in.companyName)
	}
	return nextStep{body: TaskBody(subject, "company", companyID.UUID)}
}

// TaskBody is a step as POST /tasks takes it. `source` is manual because a
// rep pressing the button on this card is the origin of the task, whichever
// screen the button sits on, and recording anything else would put an actor
// in the audit trail who did not decide it. Exported because the account
// scan's findings ask for a step the same way, and the page writes both from
// the body they carry.
//
//nolint:staticcheck // ST1003: the field names mirror the oapi-codegen type this must assign to
func TaskBody(
	subject string, entityType commonapi.CreateTaskRequestLinksEntityType, entityID ids.UUID,
) commonapi.CreateTaskRequest {
	links := []struct {
		EntityId   openapi_types.UUID                         `json:"entity_id"`
		EntityType commonapi.CreateTaskRequestLinksEntityType `json:"entity_type"`
	}{{EntityId: openapi_types.UUID(entityID), EntityType: entityType}}
	return commonapi.CreateTaskRequest{Subject: subject, Source: provenance.RecordSourceManual, Links: &links}
}

// How many deals the advice names before it stops naming them. Past three the
// list stops being a reason and becomes an inventory, and the deals section
// above it is already the inventory.
const namedDeals = 3

// The reason, with the deals in it.
//
// A count alone is a claim a reader cannot check without leaving the card, and
// on an account with one open deal it is also worse writing than the deal's own
// name. Past the cap it stays a count: the reader is being told there is no
// next step, not being handed the pipeline.
func (said suggestionCopy) noNextStepReason(open pipeline) string {
	names := make([]string, 0, namedDeals)
	for _, deal := range open.Open {
		if len(names) == namedDeals {
			break
		}
		names = append(names, said.Quote(deal.Name))
	}
	switch {
	case len(names) == 0 && open.OpenCount == 1:
		return said.Say(suggestionWords.NextSingle)
	case len(names) == 0:
		// The count survived a read the names did not. Rare, and the advice is
		// still true: something is open and nothing says what happens next.
		return fmt.Sprintf(said.Say(suggestionWords.NextCount), open.OpenCount)
	case open.OpenCount == 1:
		return fmt.Sprintf(said.Say(suggestionWords.NextOne), names[0])
	case open.OpenCount > len(names):
		return fmt.Sprintf(
			said.Say(suggestionWords.NextSome),
			open.OpenCount, strings.Join(names, ", "),
		)
	default:
		return fmt.Sprintf(
			said.Say(suggestionWords.NextAll), strings.Join(names, ", "),
		)
	}
}

// What the advice was read from: the open deals themselves, so the receipt
// opens the records the claim is about.
//
// The company stands in when the deals did not survive the read. The
// suggestion is dismissible and its dismissal is keyed on this list, so an
// empty one would key every account's dismissal alike.
func (said suggestionCopy) openDealEvidence(
	companyID ids.CompanyID, deals []openDeal,
) []commonapi.CompanyBriefEvidence {
	if len(deals) == 0 {
		return []commonapi.CompanyBriefEvidence{{
			EntityType: commonapi.CompanyBriefEvidenceEntityTypeCompany,
			EntityId:   openapi_types.UUID(companyID.UUID),
		}}
	}
	out := make([]commonapi.CompanyBriefEvidence, 0, min(len(deals), namedDeals))
	for _, deal := range deals {
		if len(out) == namedDeals {
			break
		}
		out = append(out, commonapi.CompanyBriefEvidence{
			EntityType: commonapi.CompanyBriefEvidenceEntityTypeDeal,
			EntityId:   openapi_types.UUID(deal.ID),
			Name:       new(deal.Name),
			Origin:     new(said.Say(suggestionWords.OriginOpenDeal)),
		})
	}
	return out
}
