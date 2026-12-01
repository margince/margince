// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package tasktaken_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/tasktaken"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// workPerms is a rep who changes only the contacts they own.
var workPerms = principal.Permissions{
	RoleKeys: []string{"rep"}, RowScope: principal.RowScopeOwn,
	Objects: map[string]principal.ObjectGrant{
		"activity": {Create: true, Read: true, Update: true},
		"contact":  {Read: true, Update: true},
	},
}

func asSeat(e *integration.Env, user ids.UUID) context.Context {
	return integration.OnSeat(e.As(user, nil, workPerms), principal.SeatFull)
}

// workWorld is a contact its owner Rep1 holds, with Rep3 holding a write share
// on it and Rep2 only reading it. Rep1 and Rep3 hold the shipped rep role, which
// lets them update contacts, so their right over the contact is the row's only
// question.
type workWorld struct {
	e       *integration.Env
	contact ids.UUID
}

func newWorkWorld(t *testing.T) workWorld {
	t.Helper()
	e := integration.Setup(t)
	e.Activities.WithTaskWork(tasktaken.WorkHook())
	e.GrantRoleToEach(t, "rep", e.Rep1, e.Rep3)
	w := workWorld{e: e, contact: e.SeedContact(t, "Ada Example", &e.Rep1)}
	e.WsExec(t, `INSERT INTO record_grant (record_type, record_id, subject_type, subject_id, access, granted_by)
		VALUES ('contact', $1, 'user', $2, 'write', $3)`, w.contact, e.Rep3, e.Rep1)
	return w
}

func (w workWorld) fileTask(t *testing.T, by, to ids.UUID, contact ids.UUID) ids.ActivityID {
	t.Helper()
	assignee := ids.From[ids.UserKind](to)
	row, _, err := w.e.Activities.LogActivity(asSeat(w.e, by), activities.LogActivityInput{
		Kind: "task", Subject: new("Call Ada back"), Source: provenance.RecordSourceManual, AssigneeID: &assignee,
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	})
	if err != nil {
		t.Fatalf("filing the task: %v", err)
	}
	return ids.From[ids.ActivityKind](ids.UUID(row.Id))
}

func (w workWorld) patchTask(t *testing.T, by ids.UUID, task ids.ActivityID, in activities.UpdateActivityInput) {
	t.Helper()
	if _, err := w.e.Activities.UpdateActivity(asSeat(w.e, by), task, in); err != nil {
		t.Fatalf("changing the task: %v", err)
	}
}

func (w workWorld) handTo(t *testing.T, by ids.UUID, task ids.ActivityID, to ids.UUID) {
	t.Helper()
	w.patchTask(t, by, task, activities.UpdateActivityInput{AssigneeID: new(ids.From[ids.UserKind](to))})
}

// serverSays is what the server decides for the caller on the contact, and flag
// is the per-row flag every screen reads. They are one rule, so they must agree.
func (w workWorld) serverSays(ctx context.Context, t *testing.T) (server, flag bool) {
	t.Helper()
	err := w.e.DB().Tx(ctx, func(tx pgx.Tx) error {
		err := auth.EnsureWritable(auth.ContentWrite(ctx), tx, "contact", w.contact)
		switch {
		case err == nil:
			server = true
		case !errors.Is(err, apperrors.ErrPermissionDenied):
			return err
		}
		writable, err := auth.WritableSubset(ctx, tx, "contact", []ids.UUID{w.contact})
		flag = writable[w.contact]
		return err
	})
	if err != nil {
		t.Fatalf("asking whether the contact is writable: %v", err)
	}
	return server, flag
}

func (w workWorld) requireWritable(ctx context.Context, t *testing.T, who string, want bool) {
	t.Helper()
	server, flag := w.serverSays(ctx, t)
	if server != want || flag != want {
		t.Errorf("%s: server says writable=%v and the row flag says %v, want both %v", who, server, flag, want)
	}
}

func (w workWorld) rep2Writable(t *testing.T, when string, want bool) {
	t.Helper()
	w.requireWritable(asSeat(w.e, w.e.Rep2), t, when, want)
}

func (w workWorld) writeNote(ctx context.Context, contact ids.UUID) error {
	_, _, err := w.e.Activities.LogActivity(ctx, activities.LogActivityInput{
		Kind: "note", Body: new("Spoke to Ada"), Source: provenance.RecordSourceManual,
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	})
	return err
}

func TestAnOpenTaskGivenByAWriterLetsItsAssigneeChangeTheRecord(t *testing.T) {
	w := newWorkWorld(t)
	e := w.e
	w.rep2Writable(t, "before the task", false)
	if err := w.writeNote(asSeat(e, e.Rep2), w.contact); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a note before the task: %v, want a permission refusal", err)
	}

	task := w.fileTask(t, e.Rep3, e.Rep2, w.contact)

	w.rep2Writable(t, "the assignee", true)
	if err := w.writeNote(asSeat(e, e.Rep2), w.contact); err != nil {
		t.Errorf("the assignee's note on the task's contact: %v", err)
	}
	w.requireWritable(e.AgentFor(t, e.Rep2, nil, workPerms), t, "an agent acting for the assignee", true)
	if got := e.WsCount(t, `SELECT count(*) FROM audit_log WHERE action = 'record_share' AND entity_type = 'contact'
		AND entity_id = $1 AND after->>'subject_id' = $2 AND after->>'granted_by' = $3`, w.contact, e.Rep2, e.Rep3); got != 1 {
		t.Errorf("%d record_share audit rows name the task's assignee and giver, want 1", got)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM event_outbox o JOIN audit_log a ON a.id = (o.envelope->'trace'->>'audit_log_id')::uuid
		WHERE a.action = 'record_share' AND a.entity_type = 'activity' AND a.entity_id = $1
		AND o.envelope->>'type' = 'activity.updated'`, task.String()); got != 1 {
		t.Errorf("%d outbox events are linked to the grant's audit row, want 1", got)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM notice WHERE kind = 'task_work' AND recipient_user_id = $1
		AND target_type = 'contact' AND target_id = $2`, e.Rep1, w.contact); got != 1 {
		t.Errorf("%d notices reached the contact's owner, want 1", got)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM contact WHERE id = $1 AND owner_id = $2`, w.contact, e.Rep1); got != 1 {
		t.Error("the task changed who owns the contact")
	}
}

func TestATaskGivenByAReaderGrantsNothing(t *testing.T) {
	w := newWorkWorld(t)
	e := w.e
	task := w.fileTask(t, e.Rep1, e.Rep3, w.contact)
	e.WsExec(t, `DELETE FROM record_grant WHERE record_id = $1 AND subject_id = $2`, w.contact, e.Rep3)

	w.handTo(t, e.Rep3, task, e.Rep2)

	w.rep2Writable(t, "the assignee of a task given by a reader", false)
	if got := e.WsCount(t, `SELECT count(*) FROM audit_log WHERE action = 'record_share' AND entity_id = $1
		AND after->>'subject_id' = $2`, w.contact, e.Rep2); got != 0 {
		t.Errorf("%d share audit rows for a hand-over that granted nothing", got)
	}
}

func TestATaskGivenByAMemberWhoseRoleCannotUpdateTheRecordTypeGrantsNothing(t *testing.T) {
	w := newWorkWorld(t)
	e := w.e
	task := w.fileTask(t, e.Rep1, e.Rep3, w.contact)
	e.MoveToRole(t, e.Rep3, "read_only")

	w.handTo(t, e.Rep3, task, e.Rep2)

	w.rep2Writable(t, "the assignee of a task given by a member whose role reads contacts only", false)
}

func TestTheRightEndsWhenTheGiverLosesTheirOwn(t *testing.T) {
	losses := map[string]func(w workWorld){
		"the share is revoked": func(w workWorld) {
			w.e.WsExec(t, `DELETE FROM record_grant WHERE record_id = $1 AND subject_id = $2`, w.contact, w.e.Rep3)
		},
		"the record is owned by somebody else": func(w workWorld) {
			w.e.WsExec(t, `UPDATE contact SET owner_id = $2 WHERE id = $1`, w.contact, w.e.AdminUser)
			w.e.WsExec(t, `DELETE FROM record_grant WHERE record_id = $1`, w.contact)
		},
		"the role loses the update right": func(w workWorld) { w.e.MoveToRole(t, w.e.Rep3, "read_only") },
		"the giver is deactivated": func(w workWorld) {
			w.e.WsExec(t, `UPDATE app_user SET status = 'deactivated' WHERE id = $1`, w.e.Rep3)
		},
	}
	for name, lose := range losses {
		t.Run(name, func(t *testing.T) {
			w := newWorkWorld(t)
			w.fileTask(t, w.e.Rep3, w.e.Rep2, w.contact)
			w.rep2Writable(t, "while the giver holds the right", true)
			lose(w)
			w.rep2Writable(t, "after "+name, false)
		})
	}
}

func TestTheRightEndsWhenTheTaskIsDoneOrReassigned(t *testing.T) {
	for name, end := range map[string]func(w workWorld, task ids.ActivityID){
		"done": func(w workWorld, task ids.ActivityID) {
			w.patchTask(t, w.e.Rep2, task, activities.UpdateActivityInput{IsDone: new(true)})
		},
		"reassigned": func(w workWorld, task ids.ActivityID) {
			w.handTo(t, w.e.Rep2, task, w.e.Rep1)
		},
		"archived": func(w workWorld, task ids.ActivityID) {
			if _, err := w.e.Activities.ArchiveActivity(w.e.Admin(), task, nil); err != nil {
				t.Fatalf("archiving the task: %v", err)
			}
		},
		"unlinked": func(w workWorld, task ids.ActivityID) {
			w.e.WsExec(t, `DELETE FROM activity_link WHERE activity_id = $1`, task.UUID)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkWorld(t)
			task := w.fileTask(t, w.e.Rep3, w.e.Rep2, w.contact)
			w.rep2Writable(t, "while the task is open", true)
			end(w, task)
			w.rep2Writable(t, "after the task "+name, false)
		})
	}
}

func TestAReviveTaskGrantsNothingUntilItIsHandedOverAgain(t *testing.T) {
	for name, revive := range map[string]func(w workWorld, task ids.ActivityID){
		"completed and reopened": func(w workWorld, task ids.ActivityID) {
			w.patchTask(t, w.e.Rep2, task, activities.UpdateActivityInput{IsDone: new(true)})
			w.patchTask(t, w.e.Rep2, task, activities.UpdateActivityInput{IsDone: new(false)})
		},
		"archived and restored": func(w workWorld, task ids.ActivityID) {
			w.e.WsExec(t, `UPDATE activity SET archived_at = now() WHERE id = $1`, task.UUID)
			w.e.WsExec(t, `UPDATE activity SET archived_at = NULL WHERE id = $1`, task.UUID)
		},
		"assignee deactivated and reactivated": func(w workWorld, task ids.ActivityID) {
			w.e.WsExec(t, `UPDATE app_user SET status = 'deactivated' WHERE id = $1`, w.e.Rep2)
			w.e.WsExec(t, `UPDATE app_user SET status = 'active' WHERE id = $1`, w.e.Rep2)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkWorld(t)
			task := w.fileTask(t, w.e.Rep3, w.e.Rep2, w.contact)
			w.rep2Writable(t, "before", true)
			revive(w, task)
			w.rep2Writable(t, "after the task was "+name, false)
			w.handTo(t, w.e.Rep3, task, w.e.Rep1)
			w.handTo(t, w.e.Rep3, task, w.e.Rep2)
			w.rep2Writable(t, "after a new hand-over", true)
		})
	}
}

func TestOtherMembersAndOtherRecordsGainNothing(t *testing.T) {
	w := newWorkWorld(t)
	e := w.e
	other := e.SeedContact(t, "Bo Elsewhere", &e.Rep1)
	w.fileTask(t, e.Rep3, e.Rep2, w.contact)

	w.requireWritable(asSeat(e, e.AdminUser), t, "a member who is not the assignee", false)
	if err := w.writeNote(asSeat(e, e.Rep2), other); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a note on a contact the task is not filed under: %v, want a permission refusal", err)
	}
}

func TestAnAssigneeCannotShareOrHandOverTheRecordThroughTheTask(t *testing.T) {
	w := newWorkWorld(t)
	e := w.e
	w.fileTask(t, e.Rep3, e.Rep2, w.contact)
	ctx := asSeat(e, e.Rep2)

	err := e.DB().Tx(ctx, func(tx pgx.Tx) error { return auth.EnsureCanGrant(ctx, tx, "contact", w.contact) })
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("sharing the contact through the task: %v, want a permission refusal", err)
	}
}

func TestEveryRecordOwnerIsToldOncePerRecordWhateverTheTaskAudience(t *testing.T) {
	w := newWorkWorld(t)
	e := w.e
	second := e.SeedContact(t, "Bo Example", &e.Rep1)
	e.WsExec(t, `INSERT INTO record_grant (record_type, record_id, subject_type, subject_id, access, granted_by)
		VALUES ('contact', $1, 'user', $2, 'write', $3)`, second, e.Rep3, e.Rep1)
	task := w.fileTask(t, e.Rep3, e.Rep3, w.contact)
	linkTask(t, e, task, second)
	e.WsExec(t, `UPDATE activity SET audience = 'selected' WHERE id = $1`, task.UUID)
	e.WsExec(t, `INSERT INTO activity_audience_member (activity_id, subject_type, subject_id, created_by) VALUES ($1, 'user', $2, 'test')`, task.UUID, e.Rep2)
	e.WsExec(t, `INSERT INTO activity_audience_member (activity_id, subject_type, subject_id, created_by) VALUES ($1, 'user', $2, 'test')`, task.UUID, e.Rep3)

	w.handTo(t, e.Rep3, task, e.Rep2)

	if got := e.WsCount(t, `SELECT count(*) FROM notice WHERE kind = 'task_work' AND recipient_user_id = $1`, e.Rep1); got != 2 {
		t.Errorf("the owner of two records got %d notices, want one each (2), though the task is outside their audience", got)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM notice WHERE kind = 'task_work' AND (subject LIKE '%Call Ada%' OR body LIKE '%Call Ada%')`); got != 0 {
		t.Errorf("%d notices carry the task's text", got)
	}
}

// fileTaskOn files an open task under one record of any type and gives it to
// to, as by does.
func (w workWorld) fileTaskOn(t *testing.T, by, to ids.UUID, entityType string, record ids.UUID) {
	t.Helper()
	assignee := ids.From[ids.UserKind](to)
	_, _, err := w.e.Activities.LogActivity(asSeat(w.e, by), activities.LogActivityInput{
		Kind: "task", Subject: new("Call Ada back"), Source: provenance.RecordSourceManual, AssigneeID: &assignee,
		Links: []activities.ActivityLinkInput{{EntityType: entityType, EntityID: record}},
	})
	if err != nil {
		t.Fatalf("filing the task on a %s: %v", entityType, err)
	}
}

func (w workWorld) shareWrite(t *testing.T, recordType string, record, to ids.UUID) {
	t.Helper()
	w.e.WsExec(t, `INSERT INTO record_grant (record_type, record_id, subject_type, subject_id, access, granted_by)
		VALUES ($1, $2, 'user', $3, 'write', $4)`, recordType, record, to, w.e.Rep1)
}

// assigneePerms is the assignee's role with the delete right too, which an
// archive asks for.
var assigneePerms = principal.Permissions{
	RoleKeys: []string{"rep"}, RowScope: principal.RowScopeOwn,
	Objects: map[string]principal.ObjectGrant{
		"activity": {Create: true, Read: true, Update: true},
		"contact":  {Read: true, Update: true, Delete: true},
		"deal":     {Read: true, Update: true, Delete: true},
		"project":  {Read: true, Update: true, Delete: true},
	},
}

func TestATaskRightNeverChangesWhoOwnsTheRecordOrRetiresIt(t *testing.T) {
	w := newWorkWorld(t)
	e := w.e
	b := integration.OnSeat(e.As(e.Rep2, nil, assigneePerms), principal.SeatFull)
	pipeline, open, _ := integration.DealFixture(t, e)
	deal := ids.From[ids.DealKind](e.SeedDeal(t, "Harbor renewal", pipeline, open, &e.Rep1))
	w.shareWrite(t, "deal", deal.UUID, e.Rep3)
	project, err := e.Projects.CreateProject(e.Admin(), projects.CreateProjectInput{Name: "Rollout", CompanyID: ids.From[ids.CompanyKind](e.SeedCompany(t, "Acme", &e.Rep1)), Source: provenance.RecordSourceManual, OwnerID: new(ids.From[ids.UserKind](e.Rep1))})
	if err != nil {
		t.Fatalf("creating the project: %v", err)
	}
	projectID := ids.From[ids.ProjectKind](ids.UUID(project.Id))
	w.shareWrite(t, "project", projectID.UUID, e.Rep3)
	contact := ids.From[ids.ContactKind](w.contact)
	w.fileTaskOn(t, e.Rep3, e.Rep2, "contact", contact.UUID)
	w.fileTaskOn(t, e.Rep3, e.Rep2, "deal", deal.UUID)
	w.fileTaskOn(t, e.Rep3, e.Rep2, "project", projectID.UUID)
	me := new(ids.From[ids.UserKind](e.Rep2))

	if _, err := e.Contacts.UpdateContact(b, contact, contacts.UpdateContactInput{Title: new("Head of Sales")}); err != nil {
		t.Errorf("a content edit through the task: %v", err)
	}
	denied := map[string]error{}
	_, denied["contact owner"] = e.Contacts.UpdateContact(b, contact, contacts.UpdateContactInput{OwnerID: me})
	_, denied["deal owner"] = e.Deals.UpdateDeal(b, deal, deals.UpdateDealInput{OwnerID: me})
	_, denied["project owner"] = e.Projects.UpdateProject(b, projectID, projects.UpdateProjectInput{OwnerID: me})
	_, denied["contact archive"] = e.Contacts.ArchiveContact(b, contact, nil)
	_, denied["deal archive"] = e.Deals.ArchiveDeal(b, deal, nil)
	for what, err := range denied {
		if !errors.Is(err, apperrors.ErrPermissionDenied) {
			t.Errorf("%s through a task right: %v, want a permission refusal", what, err)
		}
	}
	if got := e.WsCount(t, `SELECT count(*) FROM contact WHERE id = $1 AND owner_id = $2 AND archived_at IS NULL`, w.contact, e.Rep1); got != 1 {
		t.Error("the contact changed owner or was archived")
	}
}

func TestAHandOverOfThreeRecordsIsOneEvent(t *testing.T) {
	w := newWorkWorld(t)
	e := w.e
	task := w.fileTask(t, e.Rep3, e.Rep3, w.contact)
	for _, name := range []string{"Bo Example", "Cy Example"} {
		contact := e.SeedContact(t, name, &e.Rep1)
		w.shareWrite(t, "contact", contact, e.Rep3)
		linkTask(t, e, task, contact)
	}

	w.handTo(t, e.Rep3, task, e.Rep2)

	if got := e.WsCount(t, `SELECT count(*) FROM audit_log WHERE action = 'record_share' AND entity_type = 'contact' AND after->>'subject_id' = $1`, e.Rep2); got != 3 {
		t.Errorf("%d records carry a share audit row, want 3", got)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM event_outbox o JOIN audit_log a ON a.id = (o.envelope->'trace'->>'audit_log_id')::uuid
		WHERE a.action = 'record_share'`); got != 1 {
		t.Errorf("%d events announce the grants, want 1 for the whole hand-over", got)
	}
}

func TestAnAgentOrALapsedGiverGrantsNothing(t *testing.T) {
	w := newWorkWorld(t)
	e := w.e
	assignee := ids.From[ids.UserKind](e.Rep2)
	agent := e.AgentFor(t, e.Rep3, nil, workPerms)
	if _, _, err := e.Activities.LogActivity(agent, activities.LogActivityInput{
		Kind: "task", Subject: new("Call Ada back"), Source: provenance.RecordSourceManual, AssigneeID: &assignee,
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: w.contact}},
	}); err != nil {
		t.Fatalf("an agent filing the task: %v", err)
	}
	w.rep2Writable(t, "the assignee of a task an agent gave", false)
}

func TestADeactivatedGiversStampsAreClearedByTheDatabase(t *testing.T) {
	w := newWorkWorld(t)
	e := w.e
	w.fileTask(t, e.Rep3, e.Rep2, w.contact)
	if got := e.WsCount(t, `SELECT count(*) FROM activity_link WHERE work_given_by = $1`, e.Rep3); got != 1 {
		t.Fatalf("%d links name the giver, want 1", got)
	}

	e.WsExec(t, `UPDATE app_user SET status = 'deactivated' WHERE id = $1`, e.Rep3)

	if got := e.WsCount(t, `SELECT count(*) FROM activity_link WHERE work_given_by = $1`, e.Rep3); got != 0 {
		t.Errorf("%d links still name a deactivated giver", got)
	}
	e.WsExec(t, `UPDATE app_user SET status = 'active' WHERE id = $1`, e.Rep3)
	w.rep2Writable(t, "after the giver is reactivated", false)
}

func TestMoreGiversThanTheCapDenies(t *testing.T) {
	w := newWorkWorld(t)
	e := w.e
	w.fileTask(t, e.Rep3, e.Rep2, w.contact)
	w.fileTask(t, e.Rep1, e.Rep2, w.contact)
	w.rep2Writable(t, "two valid givers under the cap", true)

	defer auth.LimitWorkGiversForTest(1)()

	w.rep2Writable(t, "two givers past a cap of one", false)
}
