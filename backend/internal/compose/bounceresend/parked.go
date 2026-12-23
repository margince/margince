// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package bounceresend

import (
	"context"
	"fmt"
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// SendScheduledAgain sends a scheduled message again, unchanged, after the
// send checks parked its delivery. The repeat names the parked delivery in
// resent_from, so the scheduled message reads the repeat's state from then on.
func (s Service) SendScheduledAgain(ctx context.Context, scheduledID ids.UUID) (activities.ScheduledSend, error) {
	if actor, ok := principal.Actor(ctx); !ok || actor.Type != principal.PrincipalHuman {
		return activities.ScheduledSend{}, apperrors.ErrPermissionDenied
	}
	scheduled, err := s.Sends.GetScheduledSend(ctx, scheduledID)
	if err != nil {
		return activities.ScheduledSend{}, err
	}
	// The row says whether its delivery may be sent again; the source read
	// below asks the delivery itself under the same rule.
	if !scheduled.CanSendAgain {
		return activities.ScheduledSend{}, apperrors.ErrNotFound
	}
	source, err := s.Bounces.ParkedResendSource(ctx, scheduled.DeliveryID)
	if err != nil {
		return activities.ScheduledSend{}, err
	}
	if err := auth.Require(ctx, "activity", principal.ActionCreate); err != nil {
		return activities.ScheduledSend{}, err
	}
	in, err := messageOf(source, func(address string) string { return address })
	if err != nil {
		return activities.ScheduledSend{}, err
	}
	in.Repeats = scheduledID
	origin := activities.FromActivity(ids.From[ids.ActivityKind](source.ActivityID))
	if _, err := s.Sends.SendEmail(ctx, origin, in, s.Gate, s.Delivery); err != nil {
		return activities.ScheduledSend{}, err
	}
	return s.Sends.GetScheduledSend(ctx, scheduledID)
}

// SendScheduledSendAgain sends a scheduled message again after its delivery was parked.
func (h Handlers) SendScheduledSendAgain(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if h.Resend == nil {
		httperr.NotImplemented(w, r, "SendScheduledSendAgain")
		return
	}
	scheduled, err := h.Resend.SendScheduledAgain(r.Context(), ids.UUID(id))
	if err != nil {
		httperr.Write(w, r, fmt.Errorf("sending a scheduled message again: %w", err))
		return
	}
	httperr.WriteJSON(w, http.StatusOK, activities.ScheduledSendResponse(scheduled))
}
