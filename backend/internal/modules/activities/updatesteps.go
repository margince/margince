// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"reflect"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// admitWithAttendees takes the locks and admits the patch. It answers the row as it stood
// and the attendee change the patch asks for.
func (in *UpdateActivityInput) admitWithAttendees(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID,
) (crmcontracts.Activity, bool, *participantEdit, error) {
	if err := in.lockParticipantEdit(ctx, tx, id); err != nil {
		return crmcontracts.Activity{}, false, nil, err
	}
	current, held, err := admitActivityPatch(ctx, tx, id, in)
	if err == nil {
		err = refuseUnansweredHolderReview(current, *in)
	}
	if err == nil {
		err = checkActivityPatchValues(current, *in)
	}
	if err == nil {
		err = withCustomValuesOf(ctx, tx, in.customColumns, &current)
	}
	if err != nil {
		return crmcontracts.Activity{}, held, nil, err
	}
	attendees, err := in.planParticipantEdit(ctx, tx, id, current, held)
	return current, held, attendees, err
}

// applyPatchAndAttendees writes the row's own fields, then the attendees named beside them.
func applyPatchAndAttendees(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID, in UpdateActivityInput, current crmcontracts.Activity, attendees *participantEdit,
) error {
	if err := applyActivityPatch(ctx, tx, id, in, current); err != nil {
		return err
	}
	if err := attendees.write(ctx, tx, id); err != nil {
		return err
	}
	if attendees == nil {
		return nil
	}
	// A recording's readers are the meeting's guests, so they move with the edit.
	return followRecordedMeetingTx(ctx, tx, id)
}

// auditSystemTextChange adds the system text to the audit images when the write changed it.
func auditSystemTextChange(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID, original *systemtext.Message, before, after map[string]any,
) error {
	updated, err := readSystemTextForMutation(ctx, tx, id)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(original, updated) {
		before["system_text"] = original
		after["system_text"] = updated
	}
	return nil
}
