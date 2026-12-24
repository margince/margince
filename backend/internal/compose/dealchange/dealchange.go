// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package dealchange asks a deal's owner to approve an amount or stage change
// that a reviewed deal re-run proposes. It writes the change once they accept.
package dealchange

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

const (
	targetDeal = "deal"
	// maxBasis bounds the reading's reason that the card carries.
	maxBasis = 600
)

// Register puts the accept effect and the edit refusal on the deciding service.
func Register(svc *approvals.Service, store *deals.Store) {
	svc.WithEffect(deals.DealChangeProposalKind, AcceptEffect(svc, store))
	svc.WithPrecheck(deals.DealChangeProposalKind, Precheck)
}

// Stage asks the owner about one change, in the transaction the caller owns and
// as the principal ctx carries. label is the value in words: the amount with its
// currency, or the stage name. It reports false when nothing was asked, because
// the owner refused this exact change before or nobody may decide it.
func Stage(ctx context.Context, tx pgx.Tx, svc *approvals.Service, owner ids.UUID, p deals.DealChangeProposal, label string) (bool, error) {
	p.Basis = textcut.Bytes(p.Basis, maxBasis)
	body, err := json.Marshal(p)
	if err != nil {
		return false, fmt.Errorf("compose: encoding the deal change proposal: %w", err)
	}
	identityJSON, err := json.Marshal(p.Identity())
	if err != nil {
		return false, fmt.Errorf("compose: encoding the deal change identity: %w", err)
	}
	code := "approval.dealAmountAsked"
	if p.Change == deals.DealChangeStage {
		code = "approval.dealStageAsked"
	}
	lang, err := identity.ReadingLanguageTx(ctx, tx, principal.Principal{UserID: owner})
	if err != nil || !textlang.Known(string(lang)) {
		lang = textlang.English
	}
	digest := sha256.Sum256(body)
	_, live, err := svc.StageUnlessDeclinedTx(ctx, tx, approvals.StageInput{
		Kind:           deals.DealChangeProposalKind,
		ProposedChange: body,
		DiffHash:       hex.EncodeToString(digest[:]),
		TargetType:     targetDeal,
		TargetID:       p.DealID,
		Summary:        fmt.Sprintf(systemtext.Copy(code, lang), label),
		SystemText:     &systemtext.Message{Version: 1, Subject: systemtext.Sentence(code, systemtext.Text(label))},
		JoinPending:    true,
		Why:            approvals.HeadlineSaysWhy,
		Identity:       identityJSON,
	})
	if errors.Is(err, approvals.ErrNoDecider) {
		return false, nil
	}
	return live, err
}

// AcceptEffect writes the change as the deciding member. It goes through the
// update and stage move every other writer takes, in the transaction that
// redeems the approval. The redemption refuses a deal edited since the card.
func AcceptEffect(svc *approvals.Service, store *deals.Store) approvals.ApprovedEffect {
	return func(ctx context.Context, approvalID ids.ApprovalID, proposedChange json.RawMessage, diffHash string) error {
		p, err := deals.UnmarshalDealChangeProposal(proposedChange)
		if err != nil {
			return err
		}
		active, err := store.ActiveDealColumns(ctx)
		if err != nil {
			return err
		}
		reason := ""
		err = svc.RedeemAndApplyPinned(ctx, approvalID, deals.DealChangeProposalKind, diffHash,
			func(tx pgx.Tx, version int64, pinned bool) error {
				if p.Change == deals.DealChangeStage {
					var applyErr error
					move := deals.ProposalStageMove{DealID: p.DealID, ToStageID: *p.ToStageID}
					reason, applyErr = store.ApplyProposalStageTx(ctx, tx, move, approvalID, active)
					return applyErr
				}
				update := deals.UpdateDealInput{AmountMinor: p.AmountMinor}
				if p.Currency != "" {
					update.Currency = &p.Currency
				}
				if pinned {
					update.IfVersion = &version
				}
				return store.ApplyDealUpdateTx(ctx, tx, ids.From[ids.DealKind](p.DealID), update, active)
			})
		if err == nil && reason != "" {
			return &approvals.ObsoleteError{Reason: reason}
		}
		return err
	}
}

// Precheck refuses an edited answer: the question is accepted or declined as it stands.
func Precheck(_ context.Context, _, edited json.RawMessage) error {
	if len(edited) > 0 {
		return &approvals.InvalidEditError{Cause: errors.New("a deal change proposal is accepted or declined as it stands")}
	}
	return nil
}
