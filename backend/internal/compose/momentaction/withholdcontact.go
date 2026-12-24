// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package momentaction

import (
	"context"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

// WithholdContact adds the contact's attach rights to the shared action gate.
func WithholdContact(ctx context.Context, language string, moment *commonapi.ContactMoment, attachable bool) {
	Withhold(ctx, language, "contact", moment)
	if attachable {
		return
	}
	reason := langcopy.For(language).Say(blockedWords.ReadOnlyContact)
	block := func(action *commonapi.ContactMomentAction) {
		// Dialing writes nothing, so a read-only contact can still be called.
		if action.Destination == nil || action.Kind == commonapi.ContactMomentActionKindCall {
			return
		}
		switch action.Destination.Surface {
		case commonapi.ContactMomentDestinationSurfaceActivityLog, commonapi.ContactMomentDestinationSurfaceBooking,
			commonapi.ContactMomentDestinationSurfaceComposer:
			blockAction(action, reason)
		}
	}
	block(&moment.RecommendedAction)
	if moment.SecondaryActions != nil {
		for i := range *moment.SecondaryActions {
			block(&(*moment.SecondaryActions)[i])
		}
	}
}
