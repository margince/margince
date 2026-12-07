// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database"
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

// A member who leaves while holding a claimed reply task does not block the
// handover of their work. The task stays with them and counts as left.
func TestAHandoverLeavesAClaimedReplyTaskWithItsHolder(t *testing.T) {
	r, task := claimedReplyTask(t)
	from, to := ids.From[ids.UserKind](r.e.Rep1), ids.From[ids.UserKind](r.e.Rep2)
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
	if moved != 0 || left != 1 {
		t.Fatalf("moved = %d, left = %d; want the reply task left with rep1", moved, left)
	}
	if got := replyTaskAssignee(t, r, task); got != r.e.Rep1.String() {
		t.Fatalf("reply task assignee = %s, want rep1", got)
	}
}

// Handing a contact to a new owner leaves its reply task with the member who
// took it. The preview says so before the move.
func TestARecordTransferKeepsAClaimedReplyTask(t *testing.T) {
	r, task := claimedReplyTask(t)
	contact, err := ids.Parse(r.e.WsScalar(t, `SELECT contact_id::text FROM activity_link WHERE activity_id = $1`, task))
	if err != nil {
		t.Fatalf("read the reply task's contact: %v", err)
	}
	record := activities.RecordLink{EntityType: "contact", ID: contact}
	from, to := ids.From[ids.UserKind](r.e.Rep1), ids.From[ids.UserKind](r.e.Rep2)
	var preview, done activities.RecordTasks
	err = database.WithTx(r.e.Admin(), r.e.Pool, func(tx pgx.Tx) error {
		var err error
		if preview, err = r.e.Activities.CountRecordTasksHeldByTx(r.e.Admin(), tx, record, from); err != nil {
			return err
		}
		done, err = r.e.Activities.HandOverRecordTasksTx(r.e.Admin(), tx, record, from, to)
		return err
	})
	if err != nil {
		t.Fatalf("handing over the contact's tasks: %v", err)
	}
	want := activities.RecordTasks{Kept: 1}
	if preview != want || done != want {
		t.Fatalf("preview = %+v, move = %+v; want both %+v", preview, done, want)
	}
	if got := replyTaskAssignee(t, r, task); got != r.e.Rep1.String() {
		t.Fatalf("reply task assignee = %s, want rep1", got)
	}
}
