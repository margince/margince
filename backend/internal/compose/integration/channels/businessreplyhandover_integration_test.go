// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// claimedReplyTask opens a business reply task and lets rep1 take it. The
// admin joins the account's reader team, so the task is theirs to see.
func claimedReplyTask(t *testing.T) (replyWorkEnv, ids.UUID) {
	t.Helper()
	r := newReplyWorkEnv(t)
	link := replyWorkConnection(t, r, "whatsapp")
	sink := compose.NewCaptureSink(r.e.Pool, compose.CaptureConfig{})
	fileReplyWorkMessage(t, r, sink, "whatsapp", link, 1, r.now.Add(-time.Minute), false)
	row := onlyBusinessReply(t, r.worklist(r.rep1, t).Queue)
	if row == nil || row.Version == nil {
		t.Fatalf("no takeable reply task opened: %+v", row)
	}
	task := ids.MustParse(row.Id)
	if _, err := r.e.Activities.TakeTask(r.rep1, ids.From[ids.ActivityKind](task), *row.Version); err != nil {
		t.Fatalf("rep1 takes the reply task: %v", err)
	}
	r.e.WsExec(t, `INSERT INTO team_membership (team_id, user_id) VALUES (@team, @user)`,
		pgx.StrictNamedArgs{"team": r.e.Team1, "user": r.e.AdminUser})
	return r, task
}

func replyTaskAssignee(t *testing.T, r replyWorkEnv, task ids.UUID) string {
	t.Helper()
	return r.e.WsScalar(t, `SELECT assignee_id::text FROM activity WHERE id = $1`, task)
}

// A handover of a leaving member's work passes their claimed reply task to a
// receiver who reads the account, and leaves it with them otherwise.
func TestAHandoverPassesAClaimedReplyTaskOnlyToAReader(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name                string
		receiver            func(replyWorkEnv) ids.UUID
		wantMoved, wantLeft int
	}{
		{"reader", func(r replyWorkEnv) ids.UUID { return r.e.Rep2 }, 1, 0},
		{"not a reader", func(r replyWorkEnv) ids.UUID { return r.e.Rep3 }, 0, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, task := claimedReplyTask(t)
			receiver := tc.receiver(r)
			from, to := ids.From[ids.UserKind](r.e.Rep1), ids.From[ids.UserKind](receiver)
			var moved, left int
			err := database.WithTx(r.e.Admin(), r.e.Pool, func(tx pgx.Tx) error {
				var err error
				if moved, err = r.e.Activities.HandOverOpenTasksTx(r.e.Admin(), tx, from, to); err != nil {
					return err
				}
				left, err = r.e.Activities.OpenTasksAssignedTo(r.e.Admin(), tx, from)
				return err
			})
			if err != nil {
				t.Fatalf("handing over rep1's open tasks: %v", err)
			}
			if moved != tc.wantMoved || left != tc.wantLeft {
				t.Fatalf("moved = %d, left = %d; want %d and %d", moved, left, tc.wantMoved, tc.wantLeft)
			}
			want := r.e.Rep1
			if tc.wantMoved == 1 {
				want = receiver
			}
			if got := replyTaskAssignee(t, r, task); got != want.String() {
				t.Fatalf("reply task assignee = %s, want %s", got, want)
			}
		})
	}
}

// Handing a contact to a new owner passes its reply task on only when the new
// owner reads the account. The preview says the same before the move.
func TestARecordTransferPassesAReplyTaskOnlyToAReader(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		receiver func(replyWorkEnv) ids.UUID
		want     activities.RecordTasks
	}{
		{"reader", func(r replyWorkEnv) ids.UUID { return r.e.Rep2 }, activities.RecordTasks{Moved: 1}},
		{"not a reader", func(r replyWorkEnv) ids.UUID { return r.e.Rep3 }, activities.RecordTasks{Kept: 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, task := claimedReplyTask(t)
			contact, err := ids.Parse(r.e.WsScalar(t, `SELECT contact_id::text FROM activity_link WHERE activity_id = $1`, task))
			if err != nil {
				t.Fatalf("read the reply task's contact: %v", err)
			}
			record := activities.RecordLink{EntityType: "contact", ID: contact}
			from, to := ids.From[ids.UserKind](r.e.Rep1), ids.From[ids.UserKind](tc.receiver(r))
			var preview, done activities.RecordTasks
			err = database.WithTx(r.e.Admin(), r.e.Pool, func(tx pgx.Tx) error {
				var err error
				if preview, err = r.e.Activities.CountRecordTasksHeldByTx(r.e.Admin(), tx, record, from, to); err != nil {
					return err
				}
				done, err = r.e.Activities.HandOverRecordTasksTx(r.e.Admin(), tx, record, from, to)
				return err
			})
			if err != nil {
				t.Fatalf("handing over the contact's tasks: %v", err)
			}
			if preview != tc.want || done != tc.want {
				t.Fatalf("preview = %+v, move = %+v; want both %+v", preview, done, tc.want)
			}
		})
	}
}

// The holder of a reply task passes it to another reader of the account. A
// non-reader cannot receive it, and a teammate cannot pass on a task they do
// not hold.
func TestTheHolderPassesAReplyTaskToAnotherReader(t *testing.T) {
	t.Parallel()
	r, task := claimedReplyTask(t)
	id := ids.From[ids.ActivityKind](task)
	version := replyTaskVersion(t, r, task)
	to := func(seat ids.UUID) activities.UpdateActivityInput {
		return activities.UpdateActivityInput{AssigneeID: new(ids.From[ids.UserKind](seat)), IfVersion: &version}
	}
	if _, err := r.e.Activities.UpdateActivity(r.rep1, id, to(r.e.Rep3)); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("pass to a non-reader: err = %v, want invalid argument", err)
	}
	if _, err := r.e.Activities.UpdateActivity(r.rep2, id, to(r.e.Rep2)); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("a teammate passes a task they do not hold: err = %v, want conflict", err)
	}
	passed, err := r.e.Activities.UpdateActivity(r.rep1, id, to(r.e.Rep2))
	if err != nil || passed.AssigneeId == nil || ids.UUID(*passed.AssigneeId) != r.e.Rep2 {
		t.Fatalf("pass to a reader: assignee = %v, err = %v", passed.AssigneeId, err)
	}
}

// A reader reopens a reply task completed by mistake. A reopen is refused
// once a newer reply task is open for the same conversation.
func TestAReaderReopensACompletedReplyTask(t *testing.T) {
	t.Parallel()
	r, task := claimedReplyTask(t)
	id := ids.From[ids.ActivityKind](task)
	done := completeReplyTask(t, r, task)
	reopened, err := r.e.Activities.UpdateActivity(r.rep2, id, activities.UpdateActivityInput{IsDone: new(false), IfVersion: done.Version})
	if err != nil || reopened.IsDone == nil || *reopened.IsDone {
		t.Fatalf("a reader reopens the reply task: done = %v, err = %v", reopened.IsDone, err)
	}
	done = completeReplyTask(t, r, task)
	link := ids.MustParse(r.e.WsScalar(t, `SELECT business_chat_link_id::text FROM activity WHERE id = $1`, task))
	sink := compose.NewCaptureSink(r.e.Pool, compose.CaptureConfig{})
	fileReplyWorkMessage(t, r, sink, "whatsapp", link, 2, done.DoneAt.Truncate(time.Second).Add(time.Second), false)
	newer := onlyBusinessReply(t, r.worklist(r.rep1, t).Queue)
	if newer == nil || newer.Id == task.String() {
		t.Fatalf("the next customer message opened no new task: %+v", newer)
	}
	_, err = r.e.Activities.UpdateActivity(r.rep1, id, activities.UpdateActivityInput{IsDone: new(false), IfVersion: done.Version})
	if !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("reopen beside a newer open task: err = %v, want conflict", err)
	}
}

func replyTaskVersion(t *testing.T, r replyWorkEnv, task ids.UUID) int64 {
	t.Helper()
	version, err := strconv.ParseInt(r.e.WsScalar(t, `SELECT version::text FROM activity WHERE id = $1`, task), 10, 64)
	if err != nil {
		t.Fatalf("read the reply task's version: %v", err)
	}
	return version
}

func completeReplyTask(t *testing.T, r replyWorkEnv, task ids.UUID) commonapi.Activity {
	t.Helper()
	version := replyTaskVersion(t, r, task)
	done, err := r.e.Activities.UpdateActivity(r.rep1, ids.From[ids.ActivityKind](task), activities.UpdateActivityInput{IsDone: new(true), IfVersion: &version})
	if err != nil || done.DoneAt == nil {
		t.Fatalf("rep1 completes the reply task: %v", err)
	}
	return done
}
