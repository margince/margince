// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package tasktaken_test

import (
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/compose/tasktaken"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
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

func asSeat(e *recordfixture.Env, user ids.UUID) context.Context {
	return testworkspace.OnSeat(e.As(user, nil, workPerms), principal.SeatFull)
}

// workWorld is a contact its owner Rep1 holds, with Rep3 holding a write share
// on it and Rep2 only reading it. Rep1 and Rep3 hold the shipped rep role, which
// lets them update contacts, so their right over the contact is the row's only
// question.
type workWorld struct {
	e       *recordfixture.Env
	contact ids.UUID
}

func newWorkWorld(t *testing.T) workWorld {
	t.Helper()
	e := recordfixture.Setup(t)
	e.Contacts.WithLeadReview(sellerday.LeadReviewTx, sellerday.LeadOrderTx)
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
		edit := auth.ContentEdit(ctx, false, nil)
		err := auth.EnsureWritable(edit, tx, "contact", w.contact)
		switch {
		case err == nil:
			server = true
		case !errors.Is(err, apperrors.ErrPermissionDenied):
			return err
		}
		writable, err := auth.WritableSubset(edit, tx, "contact", []ids.UUID{w.contact})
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	w := newWorkWorld(t)
	e := w.e
	task := w.fileTask(t, e.Rep1, e.Rep3, w.contact)
	e.MoveToRole(t, e.Rep3, "read_only")

	w.handTo(t, e.Rep3, task, e.Rep2)

	w.rep2Writable(t, "the assignee of a task given by a member whose role reads contacts only", false)
}

func TestTheRightEndsWhenTheGiverLosesTheirOwn(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
// to, as by does. By's session may update every type the task can name, so the
// stamp depends on by's right over the record alone.
func (w workWorld) fileTaskOn(t *testing.T, by, to ids.UUID, entityType string, record ids.UUID) {
	t.Helper()
	assignee := ids.From[ids.UserKind](to)
	giver := testworkspace.OnSeat(w.e.As(by, nil, assigneePerms), principal.SeatFull)
	_, _, err := w.e.Activities.LogActivity(giver, activities.LogActivityInput{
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
		"company":  {Read: true, Update: true},
		"lead":     {Read: true, Update: true},
		"deal":     {Read: true, Update: true, Delete: true},
		"project":  {Read: true, Update: true, Delete: true},
	},
}

func TestATaskRightNeverChangesWhoOwnsTheRecordOrRetiresIt(t *testing.T) {
	t.Parallel()
	w := newWorkWorld(t)
	e := w.e
	b := testworkspace.OnSeat(e.As(e.Rep2, nil, assigneePerms), principal.SeatFull)
	pipeline, open, _ := recordfixture.DealFixture(t, e)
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

// ownerCleared is how a PATCH that sends owner_id: null reaches every store.
var ownerCleared = []string{"owner_id"}

// taskedRecords gives Rep2 an open task from Rep3 on one record of each type a
// task can be filed under. Rep1 owns each record and shares it to Rep3 to edit.
func (w workWorld) taskedRecords(t *testing.T) map[string]ids.UUID {
	t.Helper()
	e := w.e
	pipeline, open, _ := recordfixture.DealFixture(t, e)
	owner := new(ids.From[ids.UserKind](e.Rep1))
	company := e.SeedCompany(t, "Acme", &e.Rep1)
	lead, _, err := e.Contacts.CreateLead(e.Admin(), contacts.CreateLeadInput{FullName: new("Bo Example"), Source: "manual", OwnerID: owner})
	if err != nil {
		t.Fatalf("creating the lead: %v", err)
	}
	project, err := e.Projects.CreateProject(e.Admin(), projects.CreateProjectInput{Name: "Rollout", CompanyID: ids.From[ids.CompanyKind](company), Source: provenance.RecordSourceManual, OwnerID: owner})
	if err != nil {
		t.Fatalf("creating the project: %v", err)
	}
	records := map[string]ids.UUID{
		"contact": w.contact, "company": company, "lead": ids.UUID(lead.Id), "project": ids.UUID(project.Id),
		"deal": e.SeedDeal(t, "Harbor renewal", pipeline, open, &e.Rep1),
	}
	for kind, id := range records {
		if kind != "contact" {
			w.shareWrite(t, kind, id, e.Rep3)
		}
		w.fileTaskOn(t, e.Rep3, e.Rep2, kind, id)
	}
	return records
}

func TestATaskRightEditsEveryRecordTypeButNeverClearsItsOwner(t *testing.T) {
	t.Parallel()
	w := newWorkWorld(t)
	e := w.e
	b := testworkspace.OnSeat(e.As(e.Rep2, nil, assigneePerms), principal.SeatFull)
	r := w.taskedRecords(t)
	note := new("Spoke on Monday")

	edited := map[string]error{}
	_, edited["contact"] = e.Contacts.UpdateContact(b, ids.From[ids.ContactKind](r["contact"]), contacts.UpdateContactInput{Title: note})
	_, edited["company"] = e.Contacts.UpdateCompany(b, ids.From[ids.CompanyKind](r["company"]), contacts.UpdateCompanyInput{Description: note})
	_, edited["lead"] = e.Contacts.UpdateLead(b, ids.From[ids.LeadKind](r["lead"]), contacts.UpdateLeadInput{Title: note})
	_, edited["deal"] = e.Deals.UpdateDeal(b, ids.From[ids.DealKind](r["deal"]), deals.UpdateDealInput{Description: note})
	_, edited["project"] = e.Projects.UpdateProject(b, ids.From[ids.ProjectKind](r["project"]), projects.UpdateProjectInput{Description: note})
	cleared := map[string]error{}
	_, cleared["contact"] = e.Contacts.UpdateContact(b, ids.From[ids.ContactKind](r["contact"]), contacts.UpdateContactInput{Clear: ownerCleared})
	_, cleared["company"] = e.Contacts.UpdateCompany(b, ids.From[ids.CompanyKind](r["company"]), contacts.UpdateCompanyInput{Clear: ownerCleared})
	_, cleared["lead"] = e.Contacts.UpdateLead(b, ids.From[ids.LeadKind](r["lead"]), contacts.UpdateLeadInput{Clear: ownerCleared})
	_, cleared["deal"] = e.Deals.UpdateDeal(b, ids.From[ids.DealKind](r["deal"]), deals.UpdateDealInput{Clear: ownerCleared})
	_, cleared["project"] = e.Projects.UpdateProject(b, ids.From[ids.ProjectKind](r["project"]), projects.UpdateProjectInput{Clear: ownerCleared})

	for kind, id := range r {
		if edited[kind] != nil {
			t.Errorf("a %s content edit through the task: %v", kind, edited[kind])
		}
		if !errors.Is(cleared[kind], apperrors.ErrPermissionDenied) {
			t.Errorf("a %s owner cleared through the task: %v, want a permission refusal", kind, cleared[kind])
		}
		if got := e.WsCount(t, `SELECT count(*) FROM `+kind+` WHERE id = $1 AND owner_id = $2`, id, e.Rep1); got != 1 {
			t.Errorf("the %s lost its owner", kind)
		}
	}
}

func TestATaskRightChangesAContactsAddresses(t *testing.T) {
	t.Parallel()
	w := newWorkWorld(t)
	e := w.e
	w.fileTask(t, e.Rep3, e.Rep2, w.contact)
	contact := ids.From[ids.ContactKind](w.contact)

	// Each address kind is its own write, so each path proves its own admission.
	for _, edit := range []struct {
		kind   string
		input  contacts.UpdateContactInput
		stored string
	}{
		{
			"email",
			contacts.UpdateContactInput{Emails: []contacts.ContactEmailInput{{Email: "ada@example.com", EmailType: "work", IsPrimary: true}}},
			`SELECT count(*) FROM contact_email WHERE contact_id = $1 AND email = 'ada@example.com' AND archived_at IS NULL`,
		},
		{
			"phone",
			contacts.UpdateContactInput{Phones: []contacts.ContactPhoneInput{{Phone: "+493012345678", PhoneType: "work", IsPrimary: true}}},
			`SELECT count(*) FROM contact_phone WHERE contact_id = $1 AND phone = '+493012345678' AND archived_at IS NULL`,
		},
		{
			"social",
			contacts.UpdateContactInput{Social: map[string]any{"github": "ada-example"}},
			`SELECT count(*) FROM contact_social WHERE contact_id = $1 AND platform = 'github' AND handle = 'ada-example'`,
		},
	} {
		if _, err := e.Contacts.UpdateContact(asSeat(e, e.Rep2), contact, edit.input); err != nil {
			t.Errorf("a %s edit through the task: %v", edit.kind, err)
			continue
		}
		if got := e.WsCount(t, edit.stored, w.contact); got != 1 {
			t.Errorf("%d live rows hold the new %s, want 1", got, edit.kind)
		}
	}
}

func TestAHandOverOfThreeRecordsIsOneEvent(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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

func TestAGiverMovedToAReadSeatLosesTheirStampsForGood(t *testing.T) {
	t.Parallel()
	w := newWorkWorld(t)
	e := w.e
	w.fileTask(t, e.Rep3, e.Rep2, w.contact)

	e.WsExec(t, `UPDATE app_user SET seat_type = 'read' WHERE id = $1`, e.Rep3)

	if got := e.WsCount(t, `SELECT count(*) FROM activity_link WHERE work_given_by = $1`, e.Rep3); got != 0 {
		t.Errorf("%d links still name a giver on a read seat", got)
	}
	e.WsExec(t, `UPDATE app_user SET seat_type = 'full' WHERE id = $1`, e.Rep3)
	w.rep2Writable(t, "after the giver's full seat comes back", false)
}

func TestALinkMovedToAnotherRecordDropsItsGiverWhateverTheStatementSets(t *testing.T) {
	t.Parallel()
	w := newWorkWorld(t)
	e := w.e
	w.fileTask(t, e.Rep3, e.Rep2, w.contact)
	other := e.SeedContact(t, "Bo Example", &e.Rep1)

	e.WsExec(t, `UPDATE activity_link SET contact_id = $1, work_given_by = $2 WHERE contact_id = $3`, other, e.Rep1, w.contact)

	if got := e.WsCount(t, `SELECT count(*) FROM activity_link WHERE contact_id = $1 AND work_given_by IS NOT NULL`, other); got != 0 {
		t.Errorf("%d moved links keep a giver no one checked against the new record", got)
	}
}

func TestAnAgentSeatOwningTheRecordIsNotTold(t *testing.T) {
	t.Parallel()
	w := newWorkWorld(t)
	e := w.e
	e.WsExec(t, `UPDATE app_user SET is_agent = true WHERE id = $1`, e.Rep1)

	w.fileTask(t, e.Rep3, e.Rep2, w.contact)

	w.rep2Writable(t, "the assignee", true)
	if got := e.WsCount(t, `SELECT count(*) FROM notice WHERE kind = 'task_work' AND recipient_user_id = $1`, e.Rep1); got != 0 {
		t.Errorf("an agent seat got %d notices of the task's work, want none", got)
	}
}

func TestMoreGiversThanTheCapDenies(t *testing.T) {
	t.Parallel()
	w := newWorkWorld(t)
	e := w.e
	w.fileTask(t, e.Rep3, e.Rep2, w.contact)
	w.fileTask(t, e.Rep1, e.Rep2, w.contact)
	w.rep2Writable(t, "two valid givers under the cap", true)

	defer auth.LimitWorkGiversForTest(1)()

	w.rep2Writable(t, "two givers past a cap of one", false)
}

func TestAMergeCardAsksStandingAuthorityNotTheTask(t *testing.T) {
	t.Parallel()
	w := newWorkWorld(t)
	e := w.e
	w.fileTask(t, e.Rep3, e.Rep2, w.contact)
	w.rep2Writable(t, "the assignee", true)

	decidable, err := e.Contacts.DecidableForMerge(asSeat(e, e.Rep2), "contact", []ids.UUID{w.contact})
	if err != nil {
		t.Fatalf("asking which contacts the assignee may merge: %v", err)
	}
	if decidable[w.contact] {
		t.Error("the merge card offers the assignee a merge, which the merge write refuses through a task")
	}
}

func TestAnAssigneeReadsAnOwnerlessRecordTheTaskReaches(t *testing.T) {
	t.Parallel()
	w := newWorkWorld(t)
	e := w.e
	lead, _, err := e.Contacts.CreateLead(e.Admin(), contacts.CreateLeadInput{FullName: new("Bo Example"), Source: "manual"})
	if err != nil {
		t.Fatalf("creating the lead: %v", err)
	}
	assignee := ids.From[ids.UserKind](e.Rep2)
	admin := testworkspace.OnSeat(e.As(e.AdminUser, nil, testworkspace.AdminPerms), principal.SeatFull)
	if _, _, err := e.Activities.LogActivity(admin, activities.LogActivityInput{
		Kind: "task", Subject: new("Qualify Bo"), Source: provenance.RecordSourceManual, AssigneeID: &assignee,
		Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: ids.UUID(lead.Id)}},
	}); err != nil {
		t.Fatalf("an administrator filing the task: %v", err)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM activity_link WHERE lead_id = $1 AND work_given_by IS NOT NULL`, ids.UUID(lead.Id)); got != 1 {
		t.Fatalf("%d links carry the giver, want 1", got)
	}
	b := testworkspace.OnSeat(e.As(e.Rep2, nil, assigneePerms), principal.SeatFull)

	if _, err := e.Contacts.GetLead(b, ids.From[ids.LeadKind](ids.UUID(lead.Id)), storekit.LiveOnly); err != nil {
		t.Fatalf("the assignee reading the lead: %v", err)
	}
}

// A check that does not admit task work never reads the task givers. So it
// costs no giver query, and no giver read can fail it.
func TestAStandingCheckNeverAsksTheTaskGivers(t *testing.T) {
	t.Parallel()
	w := newWorkWorld(t)
	e := w.e
	w.fileTask(t, e.Rep3, e.Rep2, w.contact)
	asked := 0
	auth.UseWorkGivers(func(context.Context, pgx.Tx, []ids.UUID) (map[ids.UUID]principal.Principal, error) {
		asked++
		return nil, errors.New("the giver read failed")
	})
	t.Cleanup(func() { auth.UseWorkGivers(identity.WorkGivers) })
	ctx := asSeat(e, e.Rep2)

	var standing map[ids.UUID]bool
	var admittedErr error
	err := e.DB().Tx(ctx, func(tx pgx.Tx) error {
		var err error
		if standing, err = auth.WritableSubset(ctx, tx, "contact", []ids.UUID{w.contact}); err != nil {
			return err
		}
		_, admittedErr = auth.WritableSubset(auth.ContentEdit(ctx, false, nil), tx, "contact", []ids.UUID{w.contact})
		return nil
	})
	if err != nil || standing[w.contact] || asked != 1 {
		t.Errorf("a standing check: err %v, writable %v, givers read %d times, want no error, not writable and only the admitted check reading them", err, standing[w.contact], asked)
	}
	if admittedErr == nil {
		t.Error("the admitted check did not reach the giver read this test replaced")
	}
}

// A mask on write authority lifts where a task lets the assignee edit the deal,
// on its figures as on the deal record itself.
func TestAnAssigneeReadsTheFiguresOfADealTheTaskLetsThemEdit(t *testing.T) {
	t.Parallel()
	w := newWorkWorld(t)
	e := w.e
	pipeline, open, _ := recordfixture.DealFixture(t, e)
	deal := e.SeedDeal(t, "Harbor renewal", pipeline, open, &e.Rep1)
	e.WsExec(t, `UPDATE deal SET amount_minor = 250000, currency = 'EUR' WHERE id = $1`, deal)
	w.shareWrite(t, "deal", deal, e.Rep3)
	w.fileTaskOn(t, e.Rep3, e.Rep2, "deal", deal)
	perms := assigneePerms
	perms.Objects = maps.Clone(assigneePerms.Objects)
	perms.Objects["pipeline"] = principal.ObjectGrant{Read: true}
	perms.Objects["installation_settings"] = principal.ObjectGrant{Read: true}
	perms.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "amount_minor", Condition: principal.MaskOutsideWriteAuthority}}
	b := testworkspace.OnSeat(e.As(e.Rep2, nil, perms), principal.SeatFull)

	figures, err := e.Deals.Figures(b, []ids.UUID{deal})
	if err != nil {
		t.Fatalf("the assignee reading the deal's figures: %v", err)
	}
	if got := figures[deal]; got.AmountMinor == nil || *got.AmountMinor != 250000 || got.Currency != "EUR" {
		t.Errorf("the figures say %v %q, want 250000 EUR", got.AmountMinor, got.Currency)
	}
}

// roomPerms is the assignee's role with the deal room verbs a seller presents with.
var roomPerms = principal.Permissions{
	RoleKeys: []string{"rep"}, RowScope: principal.RowScopeOwn,
	Objects: map[string]principal.ObjectGrant{
		"activity":  {Create: true, Read: true, Update: true},
		"deal":      {Read: true, Update: true},
		"deal_room": {Create: true, Read: true, Update: true},
	},
}

// A deal room write is not work on the deal's content, so an open task admits
// none. The room its assignee reads offers neither an edit nor a preview.
func TestATaskRightOffersNoDealRoomWriteOrPreview(t *testing.T) {
	t.Parallel()
	w := newWorkWorld(t)
	e := w.e
	pipeline, open, _ := recordfixture.DealFixture(t, e)
	deal := ids.From[ids.DealKind](e.SeedDeal(t, "Harbor renewal", pipeline, open, &e.Rep1))
	w.shareWrite(t, "deal", deal.UUID, e.Rep3)
	w.fileTaskOn(t, e.Rep3, e.Rep2, "deal", deal.UUID)
	rooms := dealrooms.NewStore(e.DB())
	owner := testworkspace.OnSeat(e.As(e.Rep1, nil, roomPerms), principal.SeatFull)
	room, err := rooms.CreateRoom(owner, dealrooms.CreateRoomInput{DealID: deal, Title: "Harbor renewal", Source: "manual"})
	if err != nil {
		t.Fatalf("opening the room: %v", err)
	}
	roomID := ids.From[ids.DealRoomKind](ids.UUID(room.Id))
	assignee := testworkspace.OnSeat(e.As(e.Rep2, nil, roomPerms), principal.SeatFull)

	read, err := rooms.GetRoom(assignee, roomID)
	if err != nil {
		t.Fatalf("the assignee reading the room: %v", err)
	}
	if _, err := rooms.PreviewRoom(assignee, roomID); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("the assignee previewing the room: %v, want a permission refusal", err)
	}
	if *read.Writable || *read.PreviewAvailable {
		t.Errorf("the room offers writable=%v preview=%v to a task-only assignee, which the server refuses", *read.Writable, *read.PreviewAvailable)
	}
}
