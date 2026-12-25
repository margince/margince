// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/database"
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

// stampGuidance records the layers a decision really ran under. A mail that
// skips guidance is stored as core alone. The screen then never claims a layer
// the model did not see.
func stampGuidance(a *activities.MailAssessment, applied *ai.Guidance) {
	a.Configuration, a.Layers = applied.Fingerprint(), applied.Sources()
}
