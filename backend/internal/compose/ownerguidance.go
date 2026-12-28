// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
)

// ownGuidance loads the layers above core for the mailbox owner whose context
// this is. A failed read fails the review so it is retried. Judging the mail
// without the owner's own instructions would store a verdict they did not ask for.
func ownGuidance(ctx context.Context, db *database.DB) (*ai.Guidance, error) {
	layers, err := ai.NewInstructionStore(db).Layers(ctx, ai.TaskMailAssessment)
	if err != nil {
		return nil, err
	}
	// The text reaches the model as evidence, so it passes the same scrub as the mail.
	return ai.NewGuidance(layers...).Scrubbed(ownerHide), nil
}

// presentMailInstructions names the instructions a pass over one mail would be offered now.
// They depend on the mail, because some mail is judged without any.
func presentMailInstructions(db *database.DB) activities.MailInstructions {
	return func(ctx context.Context, tx pgx.Tx, s activities.MailSnapshot) (string, error) {
		guidance, err := ownGuidance(database.WithHeldTx(ctx, tx), db)
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		return applicableGuidance(s, guidance).Fingerprint(), nil
	}
}

// mailReviewKey tells a paid pass under these instructions from a pass under others.
// Mail without instructions keeps its plain digest, so passes already spent stay spent.
func mailReviewKey(digest string, offered *ai.Guidance) string {
	if !offered.Active() {
		return digest
	}
	sum := sha256.Sum256([]byte(digest + " " + offered.Fingerprint()))
	return hex.EncodeToString(sum[:])
}

// guidanceAsked keeps the layers that q puts to the model, and nil for none.
func guidanceAsked(q decision.Request, g *ai.Guidance) *ai.Guidance {
	if g == nil {
		return nil
	}
	_, kinds := q.Questions[preferenceKind]
	var asked []ai.Layer
	for _, layer := range g.Layers {
		_, note := q.Questions[layer.Source]
		if note || kinds && len(layer.CountAsBusiness)+len(layer.CountAsNotBusiness) > 0 {
			asked = append(asked, layer)
		}
	}
	return ai.NewGuidance(asked...)
}

// stampGuidance names the instructions offered for the mail and the layers the model read.
// Not one from the other: mail whose request left guidance out would look outdated forever.
func stampGuidance(a *activities.MailAssessment, offered, read *ai.Guidance) {
	a.Configuration, a.Layers = offered.Fingerprint(), read.Sources()
}
