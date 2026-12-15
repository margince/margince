// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

// The reader's meeting on the account's card.
//
// A meeting the reader attends within the prep horizon leads the card, ahead
// of every promise. A colleague's meeting never leads: the quiet card names it
// instead (momentaction.ColleagueMeeting).

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/momentaction"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// cardMeetings reads the meetings the card names for this reader, through the
// same reach as the page's next_meeting. A caller who may not read meetings
// gets none, as the omitted next-meeting section already says.
func (s *Service) cardMeetings(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, now time.Time, opts AssembleOptions,
) (activities.CardMeetings, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID == (ids.UUID{}) {
		return activities.CardMeetings{}, nil
	}
	meetings, err := activities.CardMeetingsTx(ctx, tx, activities.CardMeetingsInput{
		Reader: actor.UserID,
		After:  now,
		Until:  now.Add(momentaction.MeetingHorizonHours * time.Hour),
		Reach: func(arg func(any) int) string {
			return activities.CompanyLinkedActivityExists(arg(companyID)) + opts.projectScope(arg)
		},
	})
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return activities.CardMeetings{}, nil
	}
	return meetings, err
}

// readerMeetingCard is the lead card for the reader's own meeting, or false
// when there is none or this reader put it away.
func (s *Service) readerMeetingCard(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, said langcopy.Spoken, mine *activities.CardMeeting,
) (crmcontracts.ContactMoment, bool, error) {
	if mine == nil {
		return crmcontracts.ContactMoment{}, false, nil
	}
	card := momentaction.MeetingPrepStep(said, momentRuleVersion, mine.BookedMeeting)
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return card, true, nil
		}
		return card, false, err
	}
	dismissed, err := s.dismissedFingerprints(ctx, tx, companyID, []string{card.EvidenceFingerprint})
	return card, !dismissed[card.EvidenceFingerprint], err
}

// raisesMeetingMoment reports whether this fingerprint is the card the
// reader's meeting would draw, so its "Not now" is stored like a promise's.
func (s *Service) raisesMeetingMoment(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, now time.Time, within *ids.ProjectID, fingerprint string,
) (bool, error) {
	meetings, err := s.cardMeetings(ctx, tx, companyID, now, AssembleOptions{ProjectID: within})
	if err != nil || meetings.Mine == nil {
		return false, err
	}
	card := momentaction.MeetingPrepStep(langcopy.For("en"), momentRuleVersion, meetings.Mine.BookedMeeting)
	return card.EvidenceFingerprint == fingerprint, nil
}
