// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/carddoer"
	"github.com/margince/margince/backend/internal/compose/promiseband"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/approvalsubject"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (r approvalPreviewReader) commitmentPreview(ctx context.Context, approval commonapi.Approval) (*commonapi.ApprovalPreview, error) {
	out := &commonapi.ApprovalPreview{Version: 1, State: previewIncompleteState, Changes: []commonapi.ApprovalPreviewChange{}, ReviewerReason: previewReviewer(ctx, approval)}
	out.Evidence = &[]commonapi.ApprovalEvidence{}
	raw, err := json.Marshal(approval.ProposedChange)
	if err != nil {
		return nil, err
	}
	var proposal CommitmentTaskProposal
	if err := json.Unmarshal(raw, &proposal); err != nil {
		return out, nil //nolint:nilerr // A malformed stored proposal is shown as incomplete.
	}
	if !commitmentPreviewIdentityMatches(approval, proposal) {
		return out, nil
	}
	open, err := r.promisesStillOpen(ctx, proposal)
	if previewUnavailable(err) {
		out.State = previewUnavailableState
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if !open {
		out.State = previewStaleState
		return out, nil
	}
	sourceType := commonapi.ApprovalEvidenceSourceType(string(recordTypeActivity))
	citation := commonapi.ApprovalEvidence{SourceType: &sourceType, SourceId: new(openapi_types.UUID(proposal.SourceActivityID)), EvidenceSnippet: proposal.Quote}
	citation, err = r.currentCitation(ctx, citation)
	if state := evidenceFailureState(err); state != "" {
		out.State = state
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	recipients, err := r.commitmentRecipientNames(ctx, raw, proposal)
	if state := evidenceFailureState(err); state != "" {
		out.State = state
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	return r.commitmentChangePreview(ctx, raw, proposal, out, recipients, citation)
}

// commitmentChangePreview previews the task a still-open, cited promise would
// gain recipients on, or else the task it would create.
func (r approvalPreviewReader) commitmentChangePreview(ctx context.Context, raw []byte, proposal CommitmentTaskProposal, out *commonapi.ApprovalPreview, recipients []string, citation commonapi.ApprovalEvidence) (*commonapi.ApprovalPreview, error) {
	if proposal.ExistingTaskID != nil {
		attached, err := r.commitmentRecipientAttachment(ctx, proposal, out, recipients)
		if err != nil {
			return nil, err
		}
		if attached.State == previewReadyState {
			attached.Evidence = &[]commonapi.ApprovalEvidence{citation}
		}
		return attached, nil
	}
	asked, named := approvalsubject.CommitmentAskedOf(raw)
	if !named {
		// A proposal for nobody is withheld from every reader; one reached
		// anyway names no owner rather than the reader.
		return out, nil
	}
	assignee, err := carddoer.ForPromise(proposal.DoerID, false, asked)
	if err != nil {
		out.State = previewUnavailableState
		return out, nil //nolint:nilerr // A malformed chosen doer is shown as incomplete.
	}
	return r.commitmentCreationPreview(ctx, proposal, assignee, out, recipients, citation)
}

// commitmentCreationPreview names who keeps the promise, for every reader: the
// colleague the accepter chose, else the promiser.
func (r approvalPreviewReader) commitmentCreationPreview(ctx context.Context, proposal CommitmentTaskProposal, assignee ids.UUID, out *commonapi.ApprovalPreview, recipients []string, citation commonapi.ApprovalEvidence) (*commonapi.ApprovalPreview, error) {
	changes := []commonapi.ApprovalPreviewChange{commitmentCreateValue("summary", previewValueText, proposal.Summary)}
	owner, err := r.referenceValue(ctx, bulkParamOwner, assignee.String())
	if previewUnavailable(err) {
		out.State = previewUnavailableState
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	changes = append(changes, commonapi.ApprovalPreviewChange{Field: bulkParamOwner, Before: commonapi.ApprovalPreviewValue{Kind: previewValueEmpty}, After: owner})

	if proposal.DueDate != "" {
		changes = append(changes, commitmentCreateValue("due_date", previewValueDate, proposal.DueDate))
	}
	if len(recipients) > 0 {
		changes = append(changes, commitmentCreateValue("recipients", previewValueText, strings.Join(recipients, ", ")))
	}
	out.Changes, out.Evidence, out.State = changes, &[]commonapi.ApprovalEvidence{citation}, previewReadyState
	var details []commonapi.ApprovalPreviewDetail
	if proposal.Tentative {
		details = append(details, previewDetail(promiseStrengthField, string(promiseband.Tentative)))
	}
	if proposal.OddDueDate != "" {
		details = append(details, previewDetail(oddDueDateField, proposal.OddDueDate))
	}
	if details != nil {
		out.Details = &details
	}
	return out, nil
}

// oddDueDateField carries the stated day outside the due window, so the card
// can ask about it.
const oddDueDateField = "odd_due_date"

// promiseStrengthField says on the card how firmly the promise was made.
const promiseStrengthField = "promise_strength"

func commitmentCreateValue(field, kind, text string) commonapi.ApprovalPreviewChange {
	return commonapi.ApprovalPreviewChange{Field: field, Before: commonapi.ApprovalPreviewValue{Kind: previewValueEmpty}, After: commonapi.ApprovalPreviewValue{Kind: kind, Text: approvals.SanitizeSummary(text)}}
}

// commitmentRecipientNames names who the promise was made to, once its claims
// are still open. A colleague holding a promise from another member's private
// mail reads no name. Those claims are on that member's private records, so
// the reader that filed them checks them, and they stay unnamed.
func (r approvalPreviewReader) commitmentRecipientNames(ctx context.Context, raw []byte, proposal CommitmentTaskProposal) ([]string, error) {
	named := commitmentClaimIDs(proposal.ClaimID, proposal.ClaimIDs)
	reader := ctx
	asked, _ := approvalsubject.CommitmentAskedOf(raw)
	unnamed := heldByAnotherThanOwner(proposal.PrivateTo, asked)
	if unnamed {
		reader = principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalSystem, ID: signalScanActor})
	}
	claims, err := contacts.NewStore(r.db).ClaimsByIDs(reader, named)
	if err != nil {
		return nil, err
	}
	if len(claims) != len(named) {
		return nil, apperrors.ErrNotFound
	}
	names := make([]string, 0, len(claims))
	open := len(claims) == 0
	for _, claim := range claims {
		if claim.Source != proposal.SourceActivityID || claim.Locator != proposal.Locator {
			return nil, apperrors.ErrVersionSkew
		}
		names = append(names, claim.DisplayName)
		open = open || claim.Status == commitmentStateOpen
	}
	if !open {
		return nil, apperrors.ErrVersionSkew
	}
	if unnamed {
		return nil, nil
	}
	return names, nil
}

func (r approvalPreviewReader) commitmentRecipientAttachment(ctx context.Context, proposal CommitmentTaskProposal, out *commonapi.ApprovalPreview, recipients []string) (*commonapi.ApprovalPreview, error) {
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		_, err := commitmentRecipientTarget(ctx, tx, r.activities, proposal)
		return err
	})
	if state := evidenceFailureState(err); state != "" {
		out.State = state
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if len(recipients) == 0 {
		return out, nil
	}
	task, err := r.referenceValue(ctx, "activity_id", proposal.ExistingTaskID.String())
	if state := evidenceFailureState(err); state != "" {
		out.State = state
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	out.Changes = []commonapi.ApprovalPreviewChange{
		{Field: "existing_task_id", Before: task, After: task},
		commitmentCreateValue("recipients", previewValueText, strings.Join(recipients, ", ")),
	}
	out.Effects = &[]string{"attach_task_recipients"}
	out.State = previewReadyState
	return out, nil
}

func commitmentPreviewIdentityMatches(approval commonapi.Approval, proposal CommitmentTaskProposal) bool {
	return !proposal.SourceActivityID.IsZero() && proposal.Locator != "" && strings.TrimSpace(proposal.Summary) != "" && proposal.Quote != "" &&
		approval.TargetEntityType != nil && *approval.TargetEntityType == string(recordTypeActivity) &&
		approval.TargetEntityId != nil && ids.UUID(*approval.TargetEntityId) == proposal.SourceActivityID
}

// promisesStillOpen is whether the promises the proposal names are all still
// open; one settled or dismissed since staging makes the proposal stale. A
// proposal naming no claim rests on its recorded commitment decision.
func (r approvalPreviewReader) promisesStillOpen(ctx context.Context, proposal CommitmentTaskProposal) (bool, error) {
	var open bool
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		open, err = commitmentStillOpenTx(ctx, tx, contacts.NewStore(r.db), proposal)
		return err
	})
	return open, err
}
