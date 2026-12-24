// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
)

// Events describe requested fields; audit images describe the persisted row.
// Body content stays out of events because it can be large and private. The
// precision is named whenever the time is, as in the audit images. A consumer
// then never reads a day's stored noon as an hour.
func activityUpdatedChangedFields(in UpdateActivityInput, current commonapi.Activity) eventsapi.PublicEventActivityChangedFields {
	var fields eventsapi.PublicEventActivityChangedFields
	if in.sourceActivityID != nil {
		source := openapi_types.UUID(*in.sourceActivityID)
		fields.SourceActivityId = &source
	}
	if in.Subject != nil {
		fields.Subject = in.Subject
	}
	if in.MeetingNotes != nil {
		fields.MeetingNotes = new(true)
	}
	if in.Body != nil {
		bodyTouched := true
		fields.Body = &bodyTouched
	}
	if in.OccurredAt != nil {
		fields.OccurredAt = in.OccurredAt
	}
	if precision := eventPrecision(in, current); precision != "" {
		fields.OccurredPrecision = &precision
	}
	if in.DueAt != nil {
		fields.DueAt = in.DueAt
		fields.DueHasTime = in.DueHasTime
	}
	if in.RemindAt != nil {
		fields.RemindAt = in.RemindAt
	}
	// A cleared reminder is a change a consumer must hear: one that mirrors
	// reminders would otherwise keep firing a reminder this row no longer has.
	// The clear may be the caller's null or the server ending a reminder when
	// the due date moved; both are in Clear by now.
	if in.clears("remind_at") && current.RemindAt != nil {
		fields.RemindAtCleared = new(true)
	}
	if in.AssigneeID != nil {
		assignee := openapi_types.UUID(in.AssigneeID.UUID)
		fields.AssigneeId = &assignee
	}
	if in.IsDone != nil {
		fields.IsDone = in.IsDone
	}
	outcomeChangedFields(in, current, &fields)
	if in.TaskType != nil {
		taskType := eventsapi.PublicEventActivityChangedFieldsTaskType(*in.TaskType)
		fields.TaskType = &taskType
	}
	return fields
}

// outcomeChangedFields names a set or cleared meeting status and call outcome.
func outcomeChangedFields(in UpdateActivityInput, current commonapi.Activity, fields *eventsapi.PublicEventActivityChangedFields) {
	if in.MeetingStatus != nil {
		status := eventsapi.PublicEventActivityChangedFieldsMeetingStatus(*in.MeetingStatus)
		fields.MeetingStatus = &status
	}
	// A cleared status is a change too: the meeting is unanswered again.
	if in.clears(auditFieldMeetingStatus) && current.MeetingStatus != nil {
		fields.MeetingStatusCleared = new(true)
	}
	if in.CallOutcome != nil {
		outcome := eventsapi.PublicEventActivityChangedFieldsCallOutcome(*in.CallOutcome)
		fields.CallOutcome = &outcome
	}
	// A cleared outcome is a change too: the call is back to "no outcome",
	// which counts as contact again.
	if in.clears(fieldCallOutcome) && current.CallOutcome != nil {
		fields.CallOutcomeCleared = new(true)
	}
}

// eventPrecision is the precision an update event names: the patch's whenever
// it names a time or a new precision, empty when it names neither.
func eventPrecision(in UpdateActivityInput, current commonapi.Activity) eventsapi.PublicEventActivityChangedFieldsOccurredPrecision {
	precision := string(current.OccurredPrecision)
	if in.OccurredPrecision != nil {
		precision = *in.OccurredPrecision
	}
	if in.OccurredAt == nil && precision == string(current.OccurredPrecision) {
		return ""
	}
	return eventsapi.PublicEventActivityChangedFieldsOccurredPrecision(precision)
}

// precisionBesideTime puts the precision in both audit images whenever the time
// is there. A moved day entry then still says its time is only a date.
func precisionBesideTime(before, after map[string]any, current, out commonapi.Activity) {
	if _, moved := after[auditFieldOccurredAt]; !moved {
		return
	}
	before[fieldOccurredPrecision] = string(current.OccurredPrecision)
	after[fieldOccurredPrecision] = string(out.OccurredPrecision)
}
