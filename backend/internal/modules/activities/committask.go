// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// CommitmentTaskSource marks a task written for a commitment one of our users
// made in a captured conversation.
const CommitmentTaskSource = provenance.CommitmentTaskSource

// CommitmentTaskWritten reports whether a commitment's task was ever written,
// archived and completed ones included. An archived task is how a rep says
// "not mine to do", so the answer must outlive the archive or the next reading
// of the same conversation would write it again.
func (s *Store) CommitmentTaskWritten(ctx context.Context, tx pgx.Tx, locators ...string) (bool, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return false, err
	}
	var written bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM activity
		                WHERE source_system = $1 AND source_id = ANY($2::text[]))`,
		CommitmentTaskSource, locators).Scan(&written); err != nil {
		return false, fmt.Errorf("activities: reading whether the commitment's task exists: %w", err)
	}
	return written, nil
}

// VisibleOnlyTo narrows a new activity's audience to the named members. A task
// read out of private mail must not be readable by anybody else through the
// records it is filed against.
func (in *LogActivityInput) VisibleOnlyTo(users ...ids.UUID) {
	in.audienceMembers = make([]AudienceMember, 0, len(users))
	for _, user := range users {
		in.audienceMembers = append(in.audienceMembers, AudienceMember{
			SubjectType: string(activitiesapi.AudienceMemberSubjectTypeUser), SubjectID: user,
		})
	}
}

// AdmitInvitedAssignee lets the task go to an invited colleague, as creating a
// task by hand does. The commitment writer calls it for the promiser's own task.
func (in *LogActivityInput) AdmitInvitedAssignee() {
	in.invitedAssignee = true
}

// ContinueFiling marks the message a task is made from, so the task may be
// filed wherever that message already is (mayCarry). The commitment writer
// calls it: the links are the extractor's, read off the message.
func (in *LogActivityInput) ContinueFiling(message ids.UUID) {
	in.continues = &message
}

// FilingLinksTx answers which links a task made from message is filed under.
// Each link is asked what the insert will ask, carried or attached. A company
// link the caller may not change, and the message does not hold, is left out.
// The extractor guessed it from the thread's domain, and the task stands
// without it. Any other refusal refuses the task.
func (s *Store) FilingLinksTx(ctx context.Context, tx pgx.Tx, message ids.UUID, links []ActivityLinkInput) ([]ActivityLinkInput, error) {
	if len(links) > maxActivityLinks {
		return nil, &TooManyLinksError{Count: len(links)}
	}
	carried, err := carriedLinks(ctx, tx, &message)
	if err != nil {
		return nil, err
	}
	kept := make([]ActivityLinkInput, 0, len(links))
	for _, link := range links {
		err := gateFor(carried, false, link)(ctx, tx, link)
		if link.EntityType == linkEntityCompany && errors.Is(err, apperrors.ErrPermissionDenied) {
			continue
		}
		if err != nil {
			return nil, err
		}
		kept = append(kept, link)
	}
	return kept, nil
}

// FilingLinks is FilingLinksTx in a transaction of its own, for the check an
// acceptance makes before the write asks again.
func (s *Store) FilingLinks(ctx context.Context, message ids.UUID, links []ActivityLinkInput) ([]ActivityLinkInput, error) {
	var kept []ActivityLinkInput
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		kept, err = s.FilingLinksTx(ctx, tx, message, links)
		return err
	})
	return kept, err
}

// AdmitConfirmedDue lets the task keep a due date outside the window. Only a
// writer acting for the human who was shown that date and kept it may call it.
func (in *LogActivityInput) AdmitConfirmedDue() {
	in.confirmedDue = true
}

// MessageParties is who wrote one message and who it went to, as capture
// recorded them.
type MessageParties struct {
	From, To, Cc          []commonapi.EmailParty
	Organizers, Attendees []commonapi.EmailParty
}

// PartiesOf reads who wrote one message and who it went to.
func (s *Store) PartiesOf(ctx context.Context, tx pgx.Tx, message ids.UUID) (MessageParties, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return MessageParties{}, err
	}
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return MessageParties{}, err
	}
	// The parties of a message are part of what the message says: a caller who
	// may not open it, or a message since archived, names nobody.
	if err := auth.EnsureActivityContentVisibleLive(ctx, tx, message); err != nil {
		return MessageParties{}, err
	}
	parties, err := readEmailParties(ctx, tx, ids.From[ids.ActivityKind](message))
	if err != nil {
		return MessageParties{}, err
	}
	return MessageParties{
		From: parties.from, To: parties.to, Cc: parties.cc,
		Organizers: parties.organizers, Attendees: parties.attendees,
	}, nil
}
