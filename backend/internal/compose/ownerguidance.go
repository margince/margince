// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"time"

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
	return readerGuidance(layers...), nil
}

// readerGuidance is what a reader's layers send. The text reaches the model as
// evidence, so it passes the same scrub as the mail.
func readerGuidance(layers ...ai.Layer) *ai.Guidance {
	return ai.NewGuidance(layers...).Scrubbed(ownerHide)
}

// readerMail is the first stop for one reader's copy of a mail: the rules that
// answer before any model. A local answer cannot see the kinds a reader named,
// so a reader who named some gets the review instead. guidance loads the
// reader's layers only when a local answer would stand; nil means core alone.
func readerMail(s activities.MailSnapshot, now time.Time, guidance func() (*ai.Guidance, error)) (mailResult, error) {
	decision := localMail(s, now)
	if decision.Stop != mailLocal || guidance == nil || !s.Evidence.Delivery.Original {
		return decision, nil
	}
	g, err := guidance()
	if err != nil {
		return decision, err
	}
	if g.HasKinds() {
		decision.Stop = mailDisabled
	}
	return decision, nil
}
