// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"time"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// CheckKindFields is the one rule for which fields an activity's kind may carry.
// The wire mapper and the import ask it, so a request and a spreadsheet row are
// refused for the same field with the same error.
//
// The order is the order a caller fixes things in: the kind, what only a
// meeting carries, the transport, then the duration. The wire mapper asks the
// same four checks one at a time, where its own earlier errors win.
func CheckKindFields(kind string, durationSeconds *int, meetingStatus, callOutcome *string, channelProvider string) error {
	if err := checkKind(kind); err != nil {
		return err
	}
	if err := checkMeetingStatusKind(kind, meetingStatus); err != nil {
		return err
	}
	if err := checkCallOutcomeKind(kind, callOutcome); err != nil {
		return err
	}
	if err := refuseKindProviderMismatch(kind, channelProvider); err != nil {
		return err
	}
	if err := checkDurationKind(kind, durationSeconds); err != nil {
		return err
	}
	return validateActivityDuration(durationSeconds)
}

func checkKind(kind string) error {
	if kind == "" {
		return &RequiredFieldError{Field: fieldKind}
	}
	// A kind outside the contract's list is a picklist mistake, refused here
	// rather than by activity_kind_fkey, which a transport reads as a missing record.
	if !activitiesapi.CreateActivityRequestKind(kind).Valid() {
		return &InvalidKindError{Kind: kind}
	}
	return nil
}

// fieldCallOutcome is how a call ended; only a call carries one.
const fieldCallOutcome = "call_outcome"

// onlyATask names the kind a task-only field belongs to, in its refusal.
const onlyATask = "a task"

// checkCallOutcomeKind refuses an outcome outside the contract's list, naming
// the field, and an outcome on anything but a call.
func checkCallOutcomeKind(kind string, callOutcome *string) error {
	if callOutcome == nil {
		return nil
	}
	if !commonapi.ActivityCallOutcome(*callOutcome).Valid() || *callOutcome == "" {
		return &callOutcomeValueError{}
	}
	if kind != string(commonapi.ActivityKindCall) {
		return &KindFieldError{Field: fieldCallOutcome, Only: "a call"}
	}
	return nil
}

// callOutcomeValueError is an outcome the fixed list does not hold.
type callOutcomeValueError struct{}

func (e *callOutcomeValueError) Error() string {
	return "call_outcome takes one of reached, not_reached, voicemail, call_back_later, put_through"
}

// FieldFault names call_outcome on every surface.
func (e *callOutcomeValueError) FieldFault() (string, string, string) {
	return fieldCallOutcome, faultInvalid, e.Error()
}

// checkTaskTypeKind refuses a task type the fixed list does not hold, and a
// type on anything but a task.
func checkTaskTypeKind(kind string, taskType *commonapi.TaskType) error {
	if taskType == nil {
		return nil
	}
	if !taskType.Valid() {
		return &taskTypeValueError{}
	}
	if kind != string(commonapi.ActivityKindTask) {
		return &KindFieldError{Field: fieldTaskType, Only: onlyATask}
	}
	return nil
}

// taskTypeList names the values crm.yaml's TaskType holds, for the refusal.
const taskTypeList = "reply, reach_out, meet, review, decide, do"

// taskTypeValueError is a task type the fixed list does not hold.
type taskTypeValueError struct{}

func (e *taskTypeValueError) Error() string {
	return "task_type takes one of " + taskTypeList
}

// FieldFault names task_type on every surface.
func (e *taskTypeValueError) FieldFault() (string, string, string) {
	return fieldTaskType, faultInvalid, e.Error()
}

func checkMeetingStatusKind(kind string, meetingStatus *string) error {
	if meetingStatus != nil && kind != KindMeeting {
		return &MeetingStatusKindError{Kind: kind}
	}
	return nil
}

const (
	fieldDueAt         = "due_at"
	fieldRemindAt      = "remind_at"
	fieldTaskType      = "task_type"
	fieldMeetingIntent = "meeting_intent"
	// fieldAIAssisted is the mark that a model rewrote the words.
	fieldAIAssisted = "ai_assisted"
)

// taskFields are the update's members that only a task carries. The
// activity_task_fields CHECK refuses them on any other kind, with an answer
// that names no field.
type taskFields struct {
	dueAt, remindAt *time.Time
	assignee        *ids.UserID
	isDone          *bool
}

// checkTaskFieldsKind refuses a task-only field on another kind, naming it. A
// false is_done is what such a row already holds, so only true is refused.
func checkTaskFieldsKind(kind string, f taskFields) error {
	if kind == string(commonapi.ActivityKindTask) {
		return nil
	}
	for _, set := range []struct {
		field string
		is    bool
	}{
		{fieldDueAt, f.dueAt != nil},
		{fieldRemindAt, f.remindAt != nil},
		{fieldAssignee, f.assignee != nil},
		{auditFieldIsDone, f.isDone != nil && *f.isDone},
	} {
		if set.is {
			return &KindFieldError{Field: set.field, Only: onlyATask}
		}
	}
	return nil
}

// checkDurationKind is the kind half of the duration rule. The contract
// promises field_not_valid_for_kind for this, and only the two kinds that
// occupy a span of time have a duration to state.
func checkDurationKind(kind string, durationSeconds *int) error {
	if durationSeconds != nil && kind != KindMeeting && kind != string(commonapi.ActivityKindCall) {
		return &KindFieldError{Field: fieldDurationSeconds, Only: onlyMeetingOrCall}
	}
	return nil
}

// meetingStatusOf is the wire's meeting status as the plain string the rule reads.
func meetingStatusOf(status *activitiesapi.CreateActivityRequestMeetingStatus) *string {
	if status == nil {
		return nil
	}
	s := string(*status)
	return &s
}

// providerOf is the wire's transport, empty when the request names none.
func providerOf(provider *string) string {
	if provider == nil {
		return ""
	}
	return *provider
}

// MaxLinks is how many records one activity may be filed under.
const MaxLinks = maxActivityLinks

// CheckLinkTypes is the rule for which records an activity of a kind may be
// filed under, held against the record types alone. An import asks it before
// any record is looked up, so a row is refused for its cell and not at commit.
func CheckLinkTypes(kind string, entityTypes []string) error {
	if len(entityTypes) > maxActivityLinks {
		return &TooManyLinksError{Count: len(entityTypes)}
	}
	for _, entityType := range entityTypes {
		if linkColumn(entityType) == "" {
			return &InvalidLinkTypeError{EntityType: entityType}
		}
		if err := CheckActivityLinkKind(kind, ActivityLinkInput{EntityType: entityType}); err != nil {
			return err
		}
	}
	return nil
}
