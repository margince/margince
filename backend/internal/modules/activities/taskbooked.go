// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

const taskReopenedBy = "task_reopened_by"

// writableBookedRecords are the leads and contacts the booking was filed on
// that the host may still write. A task on any other record is not the host's
// to settle for an anonymous booker.
func (s *Store) writableBookedRecords(ctx context.Context, tx pgx.Tx, links []ActivityLinkInput, host ids.UserID) (leads, contacts []ids.UUID, err error) {
	for _, link := range links {
		if link.EntityType != linkEntityLead && link.EntityType != linkEntityContact {
			continue
		}
		ok, err := s.calendar.HostMayWrite(ctx, tx, host, link.EntityType, link.EntityID)
		if err != nil {
			return nil, nil, err
		}
		switch {
		case !ok:
		case link.EntityType == linkEntityLead:
			leads = append(leads, link.EntityID)
		default:
			contacts = append(contacts, link.EntityID)
		}
	}
	return leads, contacts, nil
}

// CloseTasksAnsweredByBookingTx runs the meeting rule for a public booking, in
// the booking's own transaction, for one holder of the slot. The booking is
// for a time still ahead, so it answers the tasks made before it was booked.
func (s *Store) CloseTasksAnsweredByBookingTx(ctx context.Context, tx pgx.Tx, meeting ids.ActivityID, host ids.UserID, links []ActivityLinkInput) (int, error) {
	return s.closeTasksAnsweredByMeetingTx(ctx, tx, meeting, host, links, "booked.created_at", nil)
}

// closeTasksAnsweredByMeetingTx is the one rule for a meeting that answers a
// task, whatever door the meeting came in by. It completes the holder's open
// tasks a user made on the meeting's lead or contact, when the meeting is not
// called off. madeBefore is the meeting's instant the task must predate.
// A task whose contact declined stays open, and so does one a user reopened.
// Only a record the holder may write counts, because a booker is anonymous.
// only narrows the rule to one task.
func (s *Store) closeTasksAnsweredByMeetingTx(ctx context.Context, tx pgx.Tx, meeting ids.ActivityID, holder ids.UserID, links []ActivityLinkInput, madeBefore string, only *ids.UUID) (int, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	leads, contacts, err := s.writableBookedRecords(ctx, tx, links, holder)
	if err != nil || len(leads)+len(contacts) == 0 {
		return 0, err
	}
	task, err := meetingAnswerTx(ctx, tx, meeting, holder, leads, contacts, madeBefore, nil)
	if err != nil || (only != nil && task != *only) {
		return 0, err
	}
	return s.completeAnswerTx(ctx, tx, meeting, task, UpdateActivityInput{})
}

func meetingAnswerTx(ctx context.Context, tx pgx.Tx, meeting ids.ActivityID, holder ids.UserID, leads, contacts []ids.UUID, madeBefore string, recheck *ids.UUID) (ids.UUID, error) {
	args := schedulingArgs{}
	query := `JOIN activity booked ON booked.id=` + args.add(meeting) + ` AND ` + meetingStandsSQL("booked") + `
 WHERE ` + meetingTaskSQL("task") + ` AND ` + answerableTaskSQL(&args, madeBefore, args.add(holder), writableRecordSQL(&args, leads, contacts))
	return uniqueAnswerTx(ctx, tx, "booked", query, "FALSE", args, recheck)
}

// writableRecordSQL admits link alias t when it names one of the holder's
// writable leads or contacts that has not declined the meeting at alias booked.
func writableRecordSQL(args *schedulingArgs, leads, contacts []ids.UUID) string {
	return `(t.lead_id=ANY(` + args.add(leads) + `) AND NOT ` + leadGuestDeclinedSQL("booked", "t.lead_id") + `) OR (t.contact_id=ANY(` + args.add(contacts) + `) AND NOT ` + guestDeclinedSQL("booked", "t.contact_id") + `)`
}

// meetingMadeAfterSQL is the instant a task must predate for the meeting to
// answer it. A booking is judged by when it was made, as the public page
// judges it. A landed or logged meeting is judged by its start, because it may
// have been on the books long before the task.
func meetingMadeAfterSQL(meeting string) string {
	return `(CASE WHEN EXISTS (SELECT 1 FROM meeting_invitation inv WHERE inv.activity_id=` + meeting + `.id)
 THEN ` + meeting + `.created_at ELSE ` + meeting + `.occurred_at END)`
}

// meetingStandsSQL is a live meeting that is not called off.
func meetingStandsSQL(booked string) string {
	return booked + `.kind='meeting' AND ` + booked + `.archived_at IS NULL AND ` + booked + `.restricted_at IS NULL AND ` + relstrength.MeetingNotCalledOffSQL(booked)
}

// leadGuestDeclinedSQL is true when the lead turned the meeting down. A lead
// is a guest by the address its attendee row names.
func leadGuestDeclinedSQL(booked, lead string) string {
	return `EXISTS (SELECT 1 FROM lead decliner JOIN activity_participant answer ON answer.activity_id=` + booked + `.id
 WHERE decliner.id=` + lead + ` AND answer.response='declined' AND ` + storekit.LeadEmailMatchClause("decliner", "answer.address") + `)`
}

// guestDeclinedSQL is true when the contact turned the meeting down.
func guestDeclinedSQL(booked, contact string) string {
	return `EXISTS (SELECT 1 FROM activity_participant declined WHERE declined.activity_id=` + booked + `.id
 AND declined.contact_id=` + contact + ` AND declined.response='declined')`
}

// ReconcileTasksAnsweredByMeeting brings the tasks a landed meeting answers in
// line with the meeting as it is now. It closes the holders' open tasks the
// meeting answers and reopens the ones it answered and no longer does. A call
// again with nothing changed in between changes nothing, so every event that
// can move one of the rule's inputs may run it.
func (s *Store) ReconcileTasksAnsweredByMeeting(ctx context.Context, meeting ids.ActivityID) (int, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	changed := 0
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var isMeeting bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM activity WHERE id=$1 AND kind='meeting' AND restricted_at IS NULL)`, meeting).Scan(&isMeeting); err != nil || !isMeeting {
			return err
		}
		var err error
		if changed, err = s.reopenTasksTx(ctx, tx, meeting, answeredByLapsedMeetingSQL); err != nil {
			return err
		}
		closed, err := s.closeForHoldersTx(ctx, tx, meeting, nil)
		changed += closed
		return err
	})
	return changed, err
}

// CloseTaskAnsweredByMeetings runs the rule from the task's side, for a task
// made after a meeting with its contact was already on the books.
func (s *Store) CloseTaskAnsweredByMeetings(ctx context.Context, task ids.ActivityID) (int, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	closed := 0
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT DISTINCT booked.id FROM activity task
 JOIN activity_link tl ON tl.activity_id=task.id
 JOIN activity_link ml ON ml.contact_id=tl.contact_id OR ml.lead_id=tl.lead_id
 JOIN activity booked ON booked.id=ml.activity_id AND `+meetingStandsSQL("booked")+` AND task.created_at < `+meetingMadeAfterSQL("booked")+`
 WHERE task.id=$1 AND task.kind='task' AND NOT task.is_done AND task.archived_at IS NULL AND task.restricted_at IS NULL ORDER BY booked.id`, task)
		if err != nil {
			return err
		}
		meetings, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		if err != nil {
			return err
		}
		only := task.UUID
		for _, meeting := range meetings {
			done, err := s.closeForHoldersTx(ctx, tx, ids.From[ids.ActivityKind](meeting), &only)
			if err != nil {
				return err
			}
			if closed += done; closed > 0 {
				return nil
			}
		}
		return nil
	})
	return closed, err
}

// closeForHoldersTx runs the rule once for each seat that holds the meeting.
func (s *Store) closeForHoldersTx(ctx context.Context, tx pgx.Tx, meeting ids.ActivityID, only *ids.UUID) (int, error) {
	holders, err := meetingHolders(ctx, tx, meeting)
	if err != nil || len(holders) == 0 {
		return 0, err
	}
	links, err := meetingRecordLinks(ctx, tx, meeting)
	if err != nil {
		return 0, err
	}
	closed := 0
	for _, holder := range holders {
		done, err := s.closeTasksAnsweredByMeetingTx(ctx, tx, meeting, holder, links, meetingMadeAfterSQL("booked"), only)
		if err != nil {
			return 0, err
		}
		closed += done
	}
	return closed, nil
}

// meetingRecordLinks are the leads and contacts a live meeting is filed on, as
// the activity reader shows them to the acting principal. The rule runs as the
// system, and writableBookedRecords then asks what each holder may write.
func meetingRecordLinks(ctx context.Context, tx pgx.Tx, meeting ids.ActivityID) ([]ActivityLinkInput, error) {
	row, err := readActivity(ctx, tx, meeting, storekit.LiveOnly)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if row.Links == nil {
		return nil, nil
	}
	var links []ActivityLinkInput
	for _, link := range *row.Links {
		if entity := string(link.EntityType); entity == linkEntityContact || entity == linkEntityLead {
			links = append(links, ActivityLinkInput{EntityType: entity, EntityID: ids.UUID(link.EntityId)})
		}
	}
	return links, nil
}

func meetingTaskSQL(task string) string {
	return taskAcceptsAnswerSQL(task, crmcontracts.TaskTypeMeet, crmcontracts.TaskTypeReachOut)
}

// meetingAnswersTaskSQL is true when the live meeting at alias booked answers
// the task at alias task. The meeting stands, its holder is the task's
// assignee, and the task predates it. A record the task is on is also one the
// meeting is filed on, and that record has not declined.
func meetingAnswersTaskSQL(booked, task string) string {
	return meetingTaskSQL(task) + ` AND ` + meetingStandsSQL(booked) + ` AND ` + meetingHeldBySQL(booked, task+".assignee_id") + ` AND ` + task + `.created_at < ` + meetingMadeAfterSQL(booked) + `
   AND EXISTS (SELECT 1 FROM activity_link t JOIN activity_link filed ON filed.activity_id=` + booked + `.id AND (filed.contact_id=t.contact_id OR filed.lead_id=t.lead_id)
     WHERE t.activity_id=` + task + `.id AND NOT (` + guestDeclinedSQL(booked, "t.contact_id") + ` OR ` + leadGuestDeclinedSQL(booked, "t.lead_id") + `))`
}

// stillAnsweredTx says whether a meeting still answers the task on a
// record its assignee may write, as closeTasksAnsweredByMeetingTx requires to
// close it. The close and the reopen then agree on what answers a task.
func (s *Store) stillAnsweredTx(ctx context.Context, tx pgx.Tx, task ids.UUID) (bool, error) {
	rows, err := tx.Query(ctx, `SELECT booked.id, task.assignee_id FROM activity task JOIN activity booked ON `+meetingAnswersTaskSQL("booked", "task")+`
 WHERE task.id=$1 AND task.restricted_at IS NULL ORDER BY booked.id`, task)
	if err != nil {
		return false, err
	}
	type answer struct{ Meeting, Holder ids.UUID }
	answers, err := pgx.CollectRows(rows, pgx.RowToStructByPos[answer])
	if err != nil {
		return false, err
	}
	for _, answer := range answers {
		meeting := ids.From[ids.ActivityKind](answer.Meeting)
		links, err := meetingRecordLinks(ctx, tx, meeting)
		if err != nil {
			return false, err
		}
		leads, contacts, err := s.writableBookedRecords(ctx, tx, links, ids.From[ids.UserKind](answer.Holder))
		if err != nil {
			return false, err
		}
		if len(leads)+len(contacts) == 0 {
			continue
		}
		winner, err := meetingAnswerTx(ctx, tx, meeting, ids.From[ids.UserKind](answer.Holder), leads, contacts, meetingMadeAfterSQL("booked"), &task)
		if err != nil || winner == task {
			return winner == task, err
		}
	}
	var holder *ids.UUID
	if err := tx.QueryRow(ctx, `SELECT assignee_id FROM activity WHERE id=@bookedTask AND restricted_at IS NULL`, pgx.NamedArgs{"bookedTask": task}).Scan(&holder); err != nil || holder == nil {
		return false, err
	}
	_, found, err := newestAnswerTx(ctx, tx, task, holder.String(), &task)
	return found, err
}

// answeredByLapsedMeetingSQL admits a done task that a meeting answered last
// and no user wrote to since. A reply of ours under the mail rule keeps it
// done. This meeting is the one that changed, or shares a record with the
// task. reopenTasksTx then asks whether another meeting still answers it.
func answeredByLapsedMeetingSQL(args *schedulingArgs, meeting ids.ActivityID) string {
	changed := args.add(meeting)
	return answeredLastSQL(`said.kind='meeting' AND said.restricted_at IS NULL AND (said.id=` + changed + ` OR EXISTS (SELECT 1 FROM activity_link t JOIN activity_link filed ON filed.activity_id=` + changed + ` AND (filed.contact_id=t.contact_id OR filed.lead_id=t.lead_id)
       WHERE t.activity_id=task.id))`)
}

func answeredLastSQL(condition string) string {
	return `SELECT task.id FROM activity task WHERE task.kind='task' AND task.is_done AND task.archived_at IS NULL AND task.restricted_at IS NULL
 AND EXISTS (SELECT 1 FROM audit_log closed JOIN activity said ON said.id=(closed.evidence->>'` + taskAnsweredBy + `')::uuid AND ` + condition + `
   WHERE closed.entity_type='activity' AND closed.entity_id=task.id
     AND NOT EXISTS (SELECT 1 FROM audit_log later WHERE later.entity_type='activity' AND later.entity_id=task.id
       AND (later.occurred_at,later.id)>(closed.occurred_at,closed.id)
       AND (later.actor_type<>'system' OR later.evidence ? '` + taskAnsweredBy + `' OR later.evidence ? '` + taskReopenedBy + `')))`
}

// ReopenTasksAnsweredByMeeting reopens the tasks a meeting closed and no
// longer answers. A task that a user or a later answer wrote to since stays as
// it is.
func (s *Store) ReopenTasksAnsweredByMeeting(ctx context.Context, meeting ids.ActivityID) (int, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	reopened := 0
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		reopened, err = s.reopenTasksTx(ctx, tx, meeting, answeredByLapsedMeetingSQL)
		return err
	})
	return reopened, err
}

// reopenTasksTx checks again under the lock. A statement that waited on a row
// lock keeps its old snapshot and misses the audit row of the edit it waited
// for. The reopen carries its own evidence, so a later mail or the same
// meeting may answer the task again.
func (s *Store) reopenTasksTx(ctx context.Context, tx pgx.Tx, proof ids.ActivityID, selectTasks func(*schedulingArgs, ids.ActivityID) string) (int, error) {
	lockArgs := schedulingArgs{}
	locked, err := collectTaskIDs(ctx, tx, selectTasks(&lockArgs, proof)+` ORDER BY task.id FOR UPDATE OF task`, lockArgs)
	if err != nil || len(locked) == 0 {
		return 0, err
	}
	args := schedulingArgs{}
	query := selectTasks(&args, proof)
	tasks, err := collectTaskIDs(ctx, tx, query+` AND task.id=ANY(`+args.add(locked)+`) ORDER BY task.id`, args)
	if err != nil {
		return 0, err
	}
	reopened := 0
	for _, id := range tasks {
		answered, err := s.stillAnsweredTx(ctx, tx, id)
		if err != nil {
			return 0, err
		}
		if answered {
			continue
		}
		_, err = updateActivityInTx(ctx, tx, ids.From[ids.ActivityKind](id), UpdateActivityInput{
			IsDone: new(false), Trail: storekit.AuditTrail{Evidence: map[string]any{taskReopenedBy: proof.String()}},
		})
		if err != nil {
			return 0, err
		}
		reopened++
	}
	return reopened, nil
}

func collectTaskIDs(ctx context.Context, tx pgx.Tx, query string, args schedulingArgs) ([]ids.UUID, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}
