// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package tasktaken

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/recordowner"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// WorkHook tells the owner of each record a handed-over task lets its assignee
// change, once per record. It names who may change the record and who handed the
// task over. It never carries the task's text, so an owner outside the task's
// audience learns nothing of it. The giver and the assignee are not told.
// An owner who has left has nobody to tell.
func WorkHook() activities.TaskWorkHook {
	store := notices.NewStore(nil)
	return func(ctx context.Context, tx pgx.Tx, work activities.TaskWork) error {
		if work.Task.Version == nil {
			return nil
		}
		giver, err := recordowner.ColleagueNameTx(ctx, tx, work.Giver.UUID)
		if err != nil {
			return err
		}
		assignee, err := recordowner.ColleagueNameTx(ctx, tx, work.Assignee.UUID)
		if err != nil {
			return err
		}
		for _, record := range work.Records {
			owner, name, err := recordowner.ReadTx(ctx, tx, record.EntityType, record.ID)
			if errors.Is(err, apperrors.ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			if owner == nil || *owner == work.Giver.UUID || *owner == work.Assignee.UUID {
				continue
			}
			live, err := liveMember(ctx, tx, *owner)
			if err != nil {
				return err
			}
			if !live {
				continue
			}
			subject := systemtext.Sentence("notice.task_work.subject", systemtext.Text(assignee), systemtext.Text(name))
			body := systemtext.Sentence("notice.task_work.body", systemtext.Text(giver))
			if _, err := store.CreateTx(ctx, tx, notices.NewNotice{
				Recipient: ids.From[ids.UserKind](*owner), Kind: notices.KindTaskWork,
				Subject: systemtext.Canonical(subject, textlang.English), Body: systemtext.Canonical(body, textlang.English),
				SystemText: &systemtext.Message{Version: 1, Subject: subject, Body: body},
				DedupeKey:  fmt.Sprintf("task-work:%s:%d:%s", work.Task.Id, *work.Task.Version, record.ID),
				Target:     notices.Target{Type: record.EntityType, ID: record.ID},
			}); err != nil {
				return fmt.Errorf("telling the owner of a %s that a task lets a colleague work on it: %w", record.EntityType, err)
			}
		}
		return nil
	}
}

func liveMember(ctx context.Context, tx pgx.Tx, member ids.UUID) (bool, error) {
	live, err := identity.MemberPrincipalsTx(ctx, tx, []ids.UUID{member})
	_, ok := live[member]
	return ok, err
}
