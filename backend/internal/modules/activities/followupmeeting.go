// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// A meeting with a task's contact closes the task, and a meeting that stops
// answering it reopens the task. Every event that can move one of the rule's
// inputs runs it. Those are a meeting landing, its guests answering, a move, a
// call-off or restore, a host named, and a task made after the meeting.

import (
	"context"
	"encoding/json"
	"fmt"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// meetingAnswersTask is one trigger's arm of the meeting rule.
type meetingAnswersTask struct {
	store   *Store
	name    string
	trigger string
}

func meetingAnswersTaskWorkflows(store *Store) []workflow.Handler {
	return []workflow.Handler{
		meetingAnswersTask{store: store, name: "meeting_answers_task", trigger: activityCapturedTrigger},
		meetingAnswersTask{store: store, name: "meeting_answers_task_on_change", trigger: activityUpdatedTrigger},
	}
}

func (w meetingAnswersTask) Spec() workflow.Spec {
	return workflow.Spec{
		Name:    w.name,
		Trigger: workflow.Trigger{EventType: w.trigger},
		Tier:    mcp.TierAutoExecute,
		// Closing sees only open tasks and reopening only done ones a meeting
		// answered, so a second pass over one event finds nothing to change.
		RedrivableWithoutDuplicating: true,
	}
}

// Match admits a captured meeting or task. Any update may be a meeting's, and
// the payload carries no kind, so Apply reads the row and ignores another kind.
func (w meetingAnswersTask) Match(_ context.Context, ev workflow.Event) (bool, error) {
	if w.trigger != activityCapturedTrigger {
		return true, nil
	}
	captured, err := decodeCaptured(ev.Payload)
	if err != nil {
		return false, err
	}
	return captured.Kind == string(crmcontracts.ActivityKindMeeting) || captured.Kind == string(crmcontracts.ActivityKindTask), nil
}

func (w meetingAnswersTask) Plan(_ context.Context, ev workflow.Event) (workflow.Effect, error) {
	args, err := json.Marshal(map[string]any{auditFieldIsDone: true})
	if err != nil {
		return workflow.Effect{}, fmt.Errorf("activities: encoding the meeting answer effect: %w", err)
	}
	return workflow.Effect{Actions: []workflow.Action{{
		Kind: workflow.ActionUpdateRecord, Target: ev.Entity, Args: args,
	}}}, nil
}

func (w meetingAnswersTask) Apply(ctx context.Context, ev workflow.Event, eff workflow.Effect, _ *workflow.ApprovalToken) (workflow.RunResult, error) {
	entity := ids.From[ids.ActivityKind](ev.Entity.ID)
	changed := 0
	var err error
	if w.trigger == activityCapturedTrigger && w.capturedATask(ev) {
		changed, err = w.store.CloseTaskAnsweredByMeetings(ctx, entity)
	} else {
		changed, err = w.store.ReconcileTasksAnsweredByMeeting(ctx, entity)
	}
	if err != nil {
		return workflow.RunResult{}, fmt.Errorf("activities: tasks a meeting answers around %s: %w", entity, err)
	}
	if changed == 0 {
		return workflow.RunResult{}, nil
	}
	return workflow.RunResult{Applied: eff.Actions}, nil
}

func (w meetingAnswersTask) capturedATask(ev workflow.Event) bool {
	captured, err := decodeCaptured(ev.Payload)
	return err == nil && captured.Kind == string(crmcontracts.ActivityKindTask)
}

// IdempotencyKey keys on the event: one delivery is one run.
func (w meetingAnswersTask) IdempotencyKey(ev workflow.Event) string {
	return w.name + ":" + ev.ID.String()
}
