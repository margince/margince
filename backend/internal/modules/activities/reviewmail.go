// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type reviewEvidence struct {
	answered        bool
	kind, direction string
	recipient       *string
	at              time.Time
	precision       crmcontracts.OccurredPrecision
	version         int64
}

func reviewMove(task *crmcontracts.Activity, reader ids.UUID) *crmcontracts.WorklistMove {
	if reader.IsZero() || task.AssigneeId == nil || ids.UUID(*task.AssigneeId) != reader || task.IsDone != nil && *task.IsDone || task.Version == nil ||
		task.ContentState == nil || *task.ContentState != crmcontracts.ActivityContentStateAvailable {
		return nil
	}
	return &crmcontracts.WorklistMove{
		WorkId: new("task:" + task.Id.String()), TaskId: &task.Id, TaskVersion: task.Version,
		Action: crmcontracts.WorklistMoveActionNone, Blocker: new("source_unavailable"), Alternatives: new([]string{"snooze", "complete"}),
	}
}

func (e reviewEvidence) attach(move *crmcontracts.WorklistMove, id ids.UUID, asOf time.Time) {
	move.Basis = &crmcontracts.WorkEvidenceBasis{
		Kind: kindEmail, Scope: linkEntityDeal, SourceActivityId: openapi_types.UUID(id),
		SourceAt: e.at, SourcePrecision: e.precision, SourceVersion: &e.version, EvaluatedAt: asOf, PolicyVersion: "1",
	}
	switch e.direction {
	case directionOutbound, directionInbound:
		if e.answered {
			move.Blocker = new("no_longer_waiting")
			return
		}
		if e.recipient == nil {
			move.Blocker = new("ambiguous_recipient")
			return
		}
		move.Direction = new(crmcontracts.WorklistMoveDirection(e.direction))
	default:
		move.Blocker = new("unknown_direction")
	}
}

// The anchor must itself be actionable. A newer message never substitutes
// for the one the task cites, even when both belong to the same deal.
func resolveReviewMail(ctx context.Context, tx pgx.Tx, page []crmcontracts.Activity, mails []ids.UUID, asOf time.Time) error {
	if len(mails) == 0 {
		return nil
	}
	moves, err := MailMovesFor(ctx, tx, mails, asOf)
	if err != nil {
		return err
	}
	actor, ok := principal.Actor(ctx)
	allowed := ok && actor.SeatType.CanMutate() && auth.Allows(ctx, "activity", principal.ActionCreate) && auth.Allows(ctx, "contact", principal.ActionRead)
	for i := range page {
		move := page[i].FollowUpMove
		if move == nil || move.Basis == nil || move.Direction == nil {
			continue
		}
		if !allowed {
			move.Blocker = new("cannot_send")
			continue
		}
		id := move.Basis.SourceActivityId
		switch moves[ids.UUID(id)] {
		case crmcontracts.EmailSummaryMoveWaitingForThem:
			move.Intent = new(crmcontracts.WorklistMoveIntentFollowUp)
		case crmcontracts.EmailSummaryMoveNeedsReply:
			move.Intent = new(crmcontracts.WorklistMoveIntentReply)
		default:
			move.Blocker = new("no_longer_waiting")
			continue
		}
		move.ActivityId = &id
		move.Action = crmcontracts.WorklistMoveActionDraftReply
		move.Blocker = nil
	}
	return nil
}

func (s *Store) checkFollowUp(ctx context.Context, anchor ids.UUID, guard *crmcontracts.FollowUpGuard, address string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		return s.checkFollowUpTx(ctx, tx, anchor, guard, address)
	})
}

func verifyFollowUpRecipient(ctx context.Context, tx pgx.Tx, anchor ids.UUID, address string) error {
	args := []any{}
	candidate, err := reviewRecipientSQL(ctx, func(v any) int { args = append(args, v); return len(args) })
	if err != nil {
		return err
	}
	args = append(args, anchor)
	var verified *string
	if err := tx.QueryRow(ctx, "SELECT "+candidate+fmt.Sprintf(" FROM activity m WHERE m.restricted_at IS NULL AND m.archived_at IS NULL AND m.id=$%d", len(args)), args...).Scan(&verified); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &changedFollowUp{}
		}
		return err
	}
	if verified == nil || !strings.EqualFold(*verified, strings.TrimSpace(address)) {
		return &changedFollowUp{}
	}
	return nil
}

func (s *Store) checkFollowUpTx(ctx context.Context, tx pgx.Tx, anchor ids.UUID, guard *crmcontracts.FollowUpGuard, address string) error {
	if guard == nil {
		return nil
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return err
	}
	task, err := readActivityAt(ctx, tx, ids.From[ids.ActivityKind](ids.UUID(guard.TaskId)), storekit.LiveOnly, s.now())
	if err != nil {
		return err
	}
	move := task.FollowUpMove
	if move == nil || move.ActivityId == nil || ids.UUID(*move.ActivityId) != anchor ||
		move.TaskVersion == nil || guard.TaskVersion == nil || *move.TaskVersion != *guard.TaskVersion || move.Basis == nil ||
		move.Basis.SourceVersion == nil || guard.SourceVersion == nil || *move.Basis.SourceVersion != *guard.SourceVersion {
		return &changedFollowUp{}
	}
	return verifyFollowUpRecipient(ctx, tx, anchor, address)
}

// Serialize sends from two tabs before reading the live mail state. A
// message without a provider thread still shares its task lock.
func (s *Store) lockFollowUpTx(ctx context.Context, tx pgx.Tx, anchor ids.UUID, in SendEmailInput) error {
	guard := in.FollowUpGuard
	if guard == nil {
		return nil
	}
	if _, err := storekit.LockActivityThreadTx(ctx, tx, anchor); err != nil {
		return err
	}
	task := ids.UUID(guard.TaskId)
	if err := auth.EnsureActivityVisible(ctx, tx, task); err != nil {
		return err
	}
	var current int64
	if err := tx.QueryRow(ctx, `SELECT version FROM activity WHERE id=@reviewID AND restricted_at IS NULL AND archived_at IS NULL FOR UPDATE`, pgx.NamedArgs{"reviewID": task}).Scan(&current); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &changedFollowUp{}
		}
		return err
	}
	if guard.TaskVersion == nil || current != *guard.TaskVersion {
		return &changedFollowUp{}
	}
	if in.changedAudience() {
		return &changedFollowUp{}
	}
	return s.checkFollowUpTx(ctx, tx, anchor, guard, in.Recipients[0])
}

// HomeReviewMovesTx checks a stored standing. Only the visible task can
// authorize a reply, even when the standing still names yesterday's task.
func HomeReviewMovesTx(ctx context.Context, tx pgx.Tx, sources map[ids.UUID]HomeSource, asOf time.Time) error {
	var tasks []OpenTask
	for _, s := range sources {
		if s.Kind == string(crmcontracts.ActivityKindTask) && !s.TaskDone {
			tasks = append(tasks, OpenTask{ID: s.ID, Version: s.version, SourceSystem: s.taskSource, sourceKey: s.taskKey, AssigneeID: s.TaskAssignee})
		}
	}
	if err := attachOpenTaskEvidence(ctx, tx, asOf, tasks); err != nil {
		return err
	}
	for _, task := range tasks {
		s := sources[task.ID]
		s.FollowUpMove = task.FollowUpMove
		sources[task.ID] = s
	}
	return nil
}

// ReviewVersion excludes the time of the check. Only a change in
// the obligation, message or permission should retire a valid explanation.
func ReviewVersion(move *crmcontracts.WorklistMove) string {
	if move == nil || move.TaskVersion == nil {
		return ""
	}
	if move.Blocker != nil {
		return fmt.Sprintf("%d/%s", *move.TaskVersion, *move.Blocker)
	}
	if move.Basis == nil || move.Basis.SourceVersion == nil {
		return ""
	}
	return fmt.Sprintf("%d/%s/%d", *move.TaskVersion, move.Basis.SourceActivityId, *move.Basis.SourceVersion)
}

type changedFollowUp struct{ topic bool }

func (e *changedFollowUp) Unwrap() error { return apperrors.ErrConflict }

func (e *changedFollowUp) Error() string {
	if e.topic {
		return "Keep the original subject for this follow-up or start a new email."
	}
	return "This follow-up changed. Check the task and the latest email before sending."
}

func (e *changedFollowUp) FieldFault() (string, string, string) {
	if e.topic {
		return fieldSubject, "follow_up_subject_changed", e.Error()
	}
	return "follow_up_guard", "follow_up_changed", e.Error()
}

func (in SendEmailInput) changedAudience() bool {
	return in.FollowUpGuard != nil && (len(in.Recipients) != 1 || len(in.Cc) != 0 || len(in.Bcc) != 0)
}
