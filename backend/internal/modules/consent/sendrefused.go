// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

// The refusal a sender reads: which review it opened, what they may do, and
// which recipients stopped the send and why.

import (
	"context"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/commsauthzwire"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// SendRefusedError is a refusal that left a review behind.
//
// It wraps the original refusal rather than replacing it. Every reader that
// knows apperrors.ErrConsentNotGranted keeps working: the 409 mapping, the
// job-fault table, the tests. It adds a reference to the record of what was
// refused and for whom.
type SendRefusedError struct {
	ReviewID ids.UUID
	Cause    error
	// Actions is what this caller may do about the refusal. It is decided
	// where the refusal is recorded, because the principal is known there.
	Actions []string
	// Refusals is each recipient that stopped the send, with the engine's
	// reason. The sender learns which address stopped and why. The caller
	// named every one of these addresses.
	Refusals []RefusedRecipient
	// Review is the review as this caller would GET it, nil when they may not
	// read it. A client then needs no second request to show the refusal.
	Review *commonapi.CommunicationReview
	// Unrecorded marks a refusal of a message nothing was accepted for. It has
	// no review by design, and still names the recipients that stopped it.
	Unrecorded bool
}

func (e *SendRefusedError) Error() string {
	if e.ReviewID.IsZero() {
		return e.Cause.Error()
	}
	return e.Cause.Error() + " (review " + e.ReviewID.String() + ")"
}

// Unwrap keeps the refusal's own identity reachable, which is what lets the
// existing 409 mapping and every errors.Is on it go on working.
func (e *SendRefusedError) Unwrap() error { return e.Cause }

// SendRefusedError has no FieldFault, though every other typed refusal in this
// module carries one.
//
// A field fault answers 422 and names an input the caller should change. Here
// the input was fine and the engine refused on consent grounds, which is a 409
// every client recognises. The transport prefers a declared fault over a
// wrapped sentinel, so a FieldFault would turn this 409 into a 422.
//
// The reference travels in the message instead, where a human and the MCP
// surface read it.

// Refused is the refusal a sender reads. It carries the review's reference,
// the actions, the blocking refusals and the review as the sender would GET
// it. A review they may not read is left out; the refusal stands.
func (g *Gate) Refused(ctx context.Context, review Review, set commsauthz.DecisionSet, cause error, actions []string) *SendRefusedError {
	refused := &SendRefusedError{ReviewID: review.ID, Cause: cause, Actions: actions, Refusals: BlockingRefusals(set)}
	if served, err := g.ServedReview(ctx, review.ID); err == nil {
		refused.Review = &served
	}
	return refused
}

// RefusedUnrecorded is the refusal of a message nothing was accepted for, as a
// schedule or a replacement. It names the stopped recipients and leaves no
// review, so no exception can be recorded and nothing waits for a decision.
func RefusedUnrecorded(set commsauthz.DecisionSet, cause error) *SendRefusedError {
	return &SendRefusedError{Cause: cause, Refusals: BlockingRefusals(set), Unrecorded: true}
}

// BlockingRefusals is the refused recipients whose answer actually stopped the
// send. A deny the rollout mode only records did not stop it, so a sender told
// about it would hunt for a cause that changed nothing.
func BlockingRefusals(set commsauthz.DecisionSet) []RefusedRecipient {
	var out []RefusedRecipient
	for _, d := range set.Denied() {
		if d.WouldRefuse(d.Mode) {
			out = append(out, refusedRecipientOf(d))
		}
	}
	return rankRefusals(out)
}

// FaultReference implements apperrors.ReferencedFault: the review this refusal
// opened and what this caller may do, as fields.
// It adds no FieldFault: the refusal stays the 409 every client recognises,
// not a 422 about the caller's input.
func (e *SendRefusedError) FaultReference() map[string]any {
	if e.ReviewID.IsZero() {
		if !e.Unrecorded || len(e.Refusals) == 0 {
			return nil
		}
		return map[string]any{"refusals": refusalReference(e.Refusals)}
	}
	reference := map[string]any{
		fieldReviewID: e.ReviewID.String(),
		// A caller with no move gets an empty list and the reference, which a
		// human reading an agent's transcript can pick up.
		"available_actions": e.Actions,
	}
	if len(e.Refusals) > 0 {
		reference["refusals"] = refusalReference(e.Refusals)
	}
	if e.Review != nil {
		reference["review"] = e.Review
	}
	return reference
}

// refusalReference is what a sender may read of each refused recipient. That
// is the address and the reason, the category resolved and the one asked for,
// whether a reason may lift it, and the law cited.
// The subject id stays off the wire, because the sender may not be able to read
// that record.
func refusalReference(refusals []RefusedRecipient) []map[string]any {
	out := make([]map[string]any, 0, len(refusals))
	for _, r := range refusals {
		entry := map[string]any{
			fieldAddress: r.Address, "reason_code": r.ReasonCode,
			"can_be_overruled": r.CanBeOverruled,
		}
		if r.Category != "" {
			entry["category"] = r.Category
		}
		if r.RequestedCategory != "" {
			entry["requested_category"] = r.RequestedCategory
		}
		if cited := commsauthzwire.Provision(r.Provision); cited != nil {
			entry["provision"] = cited
		}
		if cited := commsauthzwire.Provisions(r.Provisions); cited != nil {
			entry["provisions"] = cited
		}
		out = append(out, entry)
	}
	return out
}

// Unreferenced answers the refusal without the reference, which is what decides
// the status. It is the wrapped cause rather than this value, or classification
// would come straight back here.
func (e *SendRefusedError) Unreferenced() error { return e.Cause }

// fieldAddress is the wire and validation name of a recipient's address.
const fieldAddress = "address"
