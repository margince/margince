// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A meeting filed under a project is read by an agent, and an agent may not
// file a new activity under a project (activities.refuseAnUnattendedFiling).
// The reading writes what it may, leaves the project to a person and says so.

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// projectMeeting is the reading's meeting after it was re-filed under a deal
// and a project, with Rep2 (who speaks the promise) as the one who reads it.
type projectMeeting struct {
	deal, project ids.UUID
}

func (e *transcriptEnv) fileUnderDealAndProject(t *testing.T) projectMeeting {
	t.Helper()
	e.WsExec(t, `UPDATE app_user SET display_name = 'Priya Raman' WHERE id = $1`, e.Rep2)
	e.GrantRole(t, e.Rep2, "rep")
	pipeline, open, _ := integration.DealFixture(t, e.Env)
	deal := e.SeedDeal(t, "Rollout", pipeline, open, &e.Rep2)
	company := e.SeedCompany(t, "Acme", &e.Rep2)
	project := ids.NewV7()
	e.WsExec(t, `INSERT INTO project (id, name, company_id, owner_id, phase, source, captured_by)
		VALUES ($1, 'Rollout project', $2, $3, 'delivering', 'manual', 'human:x')`, project, company, e.Rep2)
	original, err := e.Activities.GetActivity(e.Admin(), e.activity, storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	meeting, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "meeting", Subject: original.Subject, Body: original.Body,
		SourceSystem: original.SourceSystem, Source: "manual", OccurredAt: &original.OccurredAt,
		Links:           []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}, {EntityType: "project", EntityID: project}},
		AttendeeUserIDs: []ids.UserID{ids.From[ids.UserKind](e.Rep2)},
	})
	if err != nil {
		t.Fatalf("filing the meeting under a deal and a project: %v", err)
	}
	if _, err := e.Activities.ArchiveActivity(e.Admin(), e.activity, nil); err != nil {
		t.Fatal(err)
	}
	e.activity = ids.From[ids.ActivityKind](ids.UUID(meeting.Id))
	return projectMeeting{deal: deal, project: project}
}

func (e *transcriptEnv) readAsRep2(t *testing.T, brain completer, store transcriptReadStore) activities.TranscriptRead {
	t.Helper()
	started, _, err := e.Activities.StartTranscriptReadQueued(e.ctx, e.activity, "human:"+e.Rep2.String(), nil)
	if err != nil {
		t.Fatalf("starting the reading: %v", err)
	}
	reader := &transcriptProposeWorker{users: identity.NewService(e.Pool)}
	worker, live, err := reader.readerFor(context.Background(), "human:"+e.Rep2.String(), started.ID)
	if err != nil || !live {
		t.Fatalf("binding the reader for Rep2: live=%t err=%v", live, err)
	}
	proposer := NewTranscriptProposer(e.Pool, brain, e.svc, func() time.Time { return clocktest.Now(t) }, slog.New(slog.DiscardHandler))
	if store == nil {
		store = e.Activities
	}
	err = proposer.Read(worker, store, started.ID, e.activity)
	if err != nil {
		t.Logf("the reading returned %v", err)
	}
	done, getErr := e.Activities.GetTranscriptRead(e.ctx, e.activity, started.ID)
	if getErr != nil {
		t.Fatalf("reading back the run record: %v", getErr)
	}
	return done
}

func (e *transcriptEnv) linksOfTask(t *testing.T, filed projectMeeting) (tasks, underProject, underDeal int) {
	t.Helper()
	tasks = e.WsCount(t, `SELECT count(*) FROM activity WHERE kind = 'task'`)
	underProject = e.WsCount(t, `SELECT count(*) FROM activity a JOIN activity_link l ON l.activity_id = a.id
		WHERE a.kind = 'task' AND l.project_id = $1`, filed.project)
	underDeal = e.WsCount(t, `SELECT count(*) FROM activity a JOIN activity_link l ON l.activity_id = a.id
		WHERE a.kind = 'task' AND l.entity_type = 'deal' AND l.deal_id = $1`, filed.deal)
	return tasks, underProject, underDeal
}

func TestAMeetingFiledUnderAProjectIsReadAndItsTaskLeavesTheProjectToAPerson(t *testing.T) {
	t.Parallel()
	e := setupTranscript(t)
	filed := e.fileUnderDealAndProject(t)

	read := e.readAsRep2(t, cannedBrain{reply: attributedReply(t, "Priya Raman", "seat:"+e.Rep2.String(), 0.9)}, nil)

	if read.Status != activities.TranscriptReadDone {
		t.Fatalf("the reading is %s (%v), want done", read.Status, read.Outcome)
	}
	tasks, underProject, underDeal := e.linksOfTask(t, filed)
	if tasks != 1 || underDeal != 1 || underProject != 0 {
		t.Errorf("tasks=%d under the deal=%d under the project=%d, want one task under the deal and none under the project", tasks, underDeal, underProject)
	}
	if read.Outcome == nil || read.Outcome.TasksWithoutProject != 1 {
		t.Fatalf("the outcome does not record the task written without the project: %+v", read.Outcome)
	}
	if read.StatusDetail == nil || !strings.Contains(*read.StatusDetail, "project") {
		t.Errorf("the rep is told %v, want it to say the project is theirs to add", read.StatusDetail)
	}

	again := e.readAsRep2(t, cannedBrain{reply: attributedReply(t, "Priya Raman", "seat:"+e.Rep2.String(), 0.9)}, nil)
	if again.Status != activities.TranscriptReadDone {
		t.Fatalf("the second reading is %s, want done", again.Status)
	}
	if tasks, _, _ := e.linksOfTask(t, filed); tasks != 1 {
		t.Errorf("a second reading left %d tasks, want the one", tasks)
	}
}

// A person files the task under the project through the real relink path. A
// later reading finds the promise already a task and neither undoes the filing
// nor claims again that the project was left off.
func TestAReadingAfterAPersonFiledTheTaskUnderTheProjectKeepsItAndStaysQuiet(t *testing.T) {
	t.Parallel()
	e := setupTranscript(t)
	filed := e.fileUnderDealAndProject(t)
	brain := cannedBrain{reply: attributedReply(t, "Priya Raman", "seat:"+e.Rep2.String(), 0.9)}
	if first := e.readAsRep2(t, brain, nil); first.Status != activities.TranscriptReadDone {
		t.Fatalf("the first reading is %s, want done", first.Status)
	}
	var task ids.ActivityID
	if err := e.owner.QueryRow(context.Background(), `SELECT id FROM activity WHERE kind = 'task'`).Scan(&task); err != nil {
		t.Fatalf("finding the task: %v", err)
	}
	if _, err := e.Activities.RelinkActivity(e.Admin(), task,
		activities.RelinkActivityInput{EntityType: "project", EntityID: filed.project}); err != nil {
		t.Fatalf("a person filing the task under the project: %v", err)
	}

	again := e.readAsRep2(t, brain, nil)

	if again.Status != activities.TranscriptReadDone {
		t.Fatalf("the second reading is %s (%+v), want done", again.Status, again.Outcome)
	}
	tasks, underProject, _ := e.linksOfTask(t, filed)
	if tasks != 1 || underProject != 1 {
		t.Errorf("tasks=%d under the project=%d, want the one task still under the project", tasks, underProject)
	}
	if again.Outcome != nil && again.Outcome.TasksWithoutProject != 0 {
		t.Errorf("the second reading says %d tasks were left without the project, want none", again.Outcome.TasksWithoutProject)
	}
}

// A proposal carries every link, the project included, and the person who
// accepts it may file under it: no second question.
func TestAcceptingAProposalFromAProjectMeetingFilesItUnderTheProject(t *testing.T) {
	t.Parallel()
	e := setupTranscript(t)
	filed := e.fileUnderDealAndProject(t)

	read := e.readAsRep2(t, cannedBrain{reply: attributedReply(t, "Priya Raman", "seat:"+e.Rep2.String(), 0.6)}, nil)
	if read.Status != activities.TranscriptReadDone || len(read.ProposalIDs) != 1 {
		t.Fatalf("the reading is %s with %d proposals, want done with one", read.Status, len(read.ProposalIDs))
	}
	perms := transcriptPerms
	perms.Objects = map[string]principal.ObjectGrant{}
	for name, grant := range transcriptPerms.Objects {
		perms.Objects[name] = grant
	}
	perms.Objects["project"] = principal.ObjectGrant{Read: true}
	rep2 := e.As(e.Rep2, []ids.UUID{e.Team1}, perms)
	if _, err := e.svc.Decide(rep2, ids.From[ids.ApprovalKind](read.ProposalIDs[0]), true, nil); err != nil {
		t.Fatalf("accepting the proposal: %v", err)
	}
	tasks, underProject, underDeal := e.linksOfTask(t, filed)
	if tasks != 1 || underDeal != 1 || underProject != 1 {
		t.Errorf("tasks=%d under the deal=%d under the project=%d, want the accepted task under both", tasks, underDeal, underProject)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM approval WHERE status = 'pending'`); n != 0 {
		t.Errorf("%d approvals still wait after the accept, want none", n)
	}
}

// failingClose fails the close of a done reading with err, as a writer that
// reached the create door unstripped (or a dropped connection) would.
type failingClose struct {
	transcriptReadStore
	err error
}

func (s failingClose) FinishTranscriptReadTx(ctx context.Context, tx pgx.Tx, id ids.UUID, out activities.TranscriptReadOutcome) error {
	if out.Status == activities.TranscriptReadDone {
		return s.err
	}
	return s.transcriptReadStore.FinishTranscriptReadTx(ctx, tx, id, out)
}

// workAsRep2 runs the production worker once over a fresh reading for Rep2.
func (e *transcriptEnv) workAsRep2(t *testing.T, store transcriptReadStore) (activities.TranscriptRead, error) {
	t.Helper()
	started, _, err := e.Activities.StartTranscriptReadQueued(e.ctx, e.activity, "human:"+e.Rep2.String(), nil)
	if err != nil {
		t.Fatalf("starting the reading: %v", err)
	}
	quiet := slog.New(slog.DiscardHandler)
	brain := cannedBrain{reply: attributedReply(t, "Priya Raman", "seat:"+e.Rep2.String(), 0.9)}
	worker := &transcriptProposeWorker{
		language: installationLanguage(e.Pool), activities: store, users: identity.NewService(e.Pool), log: quiet,
		proposer: NewTranscriptProposer(e.Pool, brain, e.svc, func() time.Time { return clocktest.Now(t) }, quiet),
	}
	job := &river.Job[TranscriptProposeArgs]{
		JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: oneOffJobMaxAttempts},
		Args:   TranscriptProposeArgs{ActivityID: e.activity.UUID, TranscriptReadID: started.ID, RequestedBy: "human:" + e.Rep2.String()},
	}
	workErr := worker.Work(boundBackground(t), job)
	read, err := e.Activities.GetTranscriptRead(e.ctx, e.activity, started.ID)
	if err != nil {
		t.Fatalf("reading back the run record: %v", err)
	}
	return read, workErr
}

func TestAProjectFilingRefusalEndsTheReadingAtOnceAndIsNotRetried(t *testing.T) {
	t.Parallel()
	e := setupTranscript(t)
	e.fileUnderDealAndProject(t)

	read, err := e.workAsRep2(t, failingClose{e.Activities, &activities.UnattendedProjectFilingError{}})

	if err != nil {
		t.Fatalf("Work returned %v, want nil so River does not retry", err)
	}
	if read.Status != activities.TranscriptReadFailed || read.Outcome == nil || read.Outcome.Failure == nil ||
		read.Outcome.Failure.Code != activities.TranscriptFailureProjectFiling {
		t.Fatalf("reading = %s %+v, want failed as project_filing", read.Status, read.Outcome)
	}
	if e.taskCount(t) != 0 {
		t.Error("a refused reading left a task behind")
	}
}

func TestATransientFaultAtTheSamePlaceIsRetriedAndLeavesTheReadingOpen(t *testing.T) {
	t.Parallel()
	e := setupTranscript(t)
	e.fileUnderDealAndProject(t)

	read, err := e.workAsRep2(t, failingClose{e.Activities, errors.New("connection reset")})

	if err == nil {
		t.Fatal("Work returned nil, want the fault so River retries")
	}
	if read.Status != activities.TranscriptReadQueued {
		t.Errorf("reading = %s, want it handed back (queued) for the next try", read.Status)
	}
}
