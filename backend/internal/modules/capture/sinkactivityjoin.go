// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// joinedCapture names the two answers a joining capture carries, so neither
// reads as a bare true at the call.
type joinedCapture struct {
	memberBound  bool
	alreadyFiled bool
}

// A visible natural-key collision cannot authorize a take-over. That requires
// a vetted identity, and every other collision still needs replay proof.
func (s *Sink) captureExistingActivity(ctx context.Context, tx pgx.Tx, id ids.ActivityID,
	rec connector.NormalizedRecord, fields ActivityFields, birth birthDecision, joined joinedCapture,
) (datasource.EntityRef, bool, counterpartyDecision, error) {
	ref := datasource.EntityRef{Type: datasource.EntityActivity, ID: id.UUID}
	wasCapturedBy, asserted, err := replayIncumbent(ctx, tx, id, fields)
	if err != nil {
		return datasource.EntityRef{}, false, counterpartyDecision{}, err
	}
	if asserted && joined.alreadyFiled && s.takeOverAsserted != nil {
		err := s.takeOverAsserted(
			ctx, tx, id, fields.Subject, fields.Body, wasCapturedBy, capturedByFor(ctx, rec), senderIsMachine(rec, fields),
		)
		// Skip an erasure racing this capture so the mailbox can advance its cursor.
		if errors.Is(err, apperrors.ErrNotFound) {
			return datasource.EntityRef{}, false, counterpartyDecision{}, skipInvisibleIncumbent(rec, "activity")
		}
		if err != nil {
			return datasource.EntityRef{}, false, counterpartyDecision{}, err
		}
		if err := s.finishTakeOver(ctx, tx, id, rec, fields, birth, joined.memberBound); err != nil {
			return datasource.EntityRef{}, false, counterpartyDecision{}, err
		}
		return ref, false, counterpartyDecision{}, nil
	}
	// A business reply's copy differs from what was typed where the network
	// trimmed it; the provider's own message id already proved it the same.
	same, err := arrivalIsProvenTx(ctx, tx, id, fields, rec.Parts, joined.alreadyFiled || adoptedBusinessReply(ctx) == id)
	if err != nil {
		return datasource.EntityRef{}, false, counterpartyDecision{}, err
	}
	if !same {
		// A sender can choose the Message-ID. Keep this message under its own key
		// so the cursor can advance without losing it or granting access to another message.
		return s.fileUnderOwnReplayKey(ctx, tx, rec, fields, birth, joined.memberBound)
	}
	if joined.alreadyFiled {
		if err := s.repairTakeOverParts(ctx, tx, id, rec, fields, wasCapturedBy); err != nil {
			return datasource.EntityRef{}, false, counterpartyDecision{}, err
		}
	}
	if err := s.joinActivityTx(ctx, tx, id, rec, fields, birth, joined); err != nil {
		return datasource.EntityRef{}, false, counterpartyDecision{}, err
	}
	return ref, false, counterpartyDecision{}, nil
}

// finishJoinedActivity completes a capture that landed on an activity already
// filed. Another mailbox, this seat's own earlier sync and a replay of the same
// message all reach it.
//
// The counterpart of finishNewActivity. With both, captureActivity reads as the
// three answers a capture can have: the row was already here, the row is new,
// or the capture failed.
func (s *Sink) finishJoinedActivity(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID,
	rec connector.NormalizedRecord, fields ActivityFields, birth birthDecision,
	joined joinedCapture,
) error {
	// Before this seat's own import and participant rows. The claim asks who
	// the stored row names as sender, and this capture is about to add itself.
	if err := s.claimOwnSentMailTx(ctx, tx, id, rec, fields); err != nil {
		return err
	}
	if err := s.recordThisImport(ctx, tx, id, rec, fields, birth, joined.memberBound); err != nil {
		return err
	}
	if err := s.joinThread(ctx, tx, id, rec, false); err != nil {
		return err
	}
	if err := s.settleMeetingReplay(ctx, tx, id, rec, joined.alreadyFiled); err != nil {
		return err
	}
	return s.adoptWithheldParts(ctx, tx, id, rec, fields)
}
