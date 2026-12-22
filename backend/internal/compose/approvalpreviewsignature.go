// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (r approvalPreviewReader) appendMailSignature(ctx context.Context, approval crmcontracts.Approval, in activities.SendEmailInput, out *crmcontracts.ApprovalPreview) (activities.SignOff, error) {
	human, humanSend := strings.CutPrefix(approval.ProposedBy, "human:")
	if !humanSend {
		if strings.HasPrefix(approval.ProposedBy, "agent:") || strings.HasPrefix(approval.ProposedBy, "system:") || strings.HasPrefix(approval.ProposedBy, "connector:") {
			*out.Effects = append(*out.Effects, "send_without_human_signature")
			return activities.SignOff{}, nil
		}
		return activities.SignOff{}, apperrors.ErrInvalidArgument
	}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalHuman || actor.UserID.String() != human {
		return activities.SignOff{}, r.privateSignatureConflict(ctx, out)
	}
	var language string
	if err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		language, err = identity.BaseLanguageOf(ctx, tx)
		return err
	}); err != nil {
		return activities.SignOff{}, err
	}
	store := r.activities.WithSignature(signatureReader{store: contacts.NewStore(r.db)}).
		WithSenderName(identityServiceFor(r.db)).
		WithBaseLanguage(activities.BaseLanguageFunc(func(context.Context) string { return language }))
	sign, err := store.PreviewMailSignOff(ctx, in.Body, in.Subject, in.SendingEntity)
	if err != nil {
		return activities.SignOff{}, err
	}
	if sign.Text != "" {
		*out.Details = append(*out.Details, previewDetail("signature_text", sign.Text))
	}
	if sign.HTML != "" {
		*out.Details = append(*out.Details, previewDetail("signature_html", r.signatureMarkup(ctx, sign.HTML)))
	}
	return sign, nil
}

// signatureMarkup draws the sign-off's https images only for one approval's
// own read. A list builds every row's preview at once, so it shows each image
// as its box and fetches nothing. Built on every read and never stored.
func (r approvalPreviewReader) signatureMarkup(ctx context.Context, markup string) string {
	if r.signatureImages == nil || !approvals.ReadsOneApproval(ctx) {
		return activities.RemoteImagePlaceholders(markup)
	}
	return r.signatureImages.Inline(ctx, markup)
}

func (r approvalPreviewReader) appendMailPresentation(ctx context.Context, approval crmcontracts.Approval, origin activities.SendOrigin, links []activities.ActivityLinkInput, in activities.SendEmailInput, out *crmcontracts.ApprovalPreview) error {
	sign, err := r.appendMailSignature(ctx, approval, in, out)
	if err != nil {
		return err
	}
	return r.appendMailFooter(ctx, origin, links, in, sign, out)
}

func (r approvalPreviewReader) privateSignatureConflict(ctx context.Context, out *crmcontracts.ApprovalPreview) error {
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		said := approvalSummaryCopyIn(ctx, tx)
		out.Conflicts = &[]crmcontracts.ApprovalPreviewConflict{{Kind: "sender_signature_private", Summary: said.signaturePrivate, BlocksApproval: true}}
		return nil
	})
	if err != nil {
		return err
	}
	return apperrors.ErrPermissionDenied
}
