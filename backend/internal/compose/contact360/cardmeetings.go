// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contact360

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/momentaction"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// cardMeetings reads the meetings the card names for this reader, through the
// same reach as the page's next_meeting. A caller who may not read meetings
// gets none, as the omitted next-meeting section already says.
func (s *Service) cardMeetings(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, now time.Time, opts AssembleOptions) (activities.CardMeetings, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID == (ids.UUID{}) {
		return activities.CardMeetings{}, nil
	}
	meetings, err := activities.CardMeetingsTx(ctx, tx, activities.CardMeetingsInput{
		Reader: actor.UserID,
		After:  now,
		Until:  now.Add(momentaction.MeetingHorizonHours * time.Hour),
		Reach: func(arg func(any) int) string {
			return fmt.Sprintf(contactReachesActivity, bind(arg(contactID))) + projectScope(opts, arg)
		},
	})
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return activities.CardMeetings{}, nil
	}
	return meetings, err
}
