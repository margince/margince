// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// CreateTask is the one door that knows a task is an activity of kind `task`.
// It folds the task's shape into the activity write and goes through exactly
// the store path LogActivity does, so a task created here and one logged
// there are the same row with the same gates.
func (h Handlers) CreateTask(w http.ResponseWriter, r *http.Request, _ activitiesapi.CreateTaskParams) {
	var req commonapi.CreateTaskRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in, err := TaskInputFrom(req)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	activity, created, err := h.store.LogActivity(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/activities/"+activity.Id.String())
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httperr.WriteJSON(w, status, activity)
}

// TaskInputFrom maps a createTask request onto the store's input, for this
// door and for a bulk change that files one task per record. The activity writer admits a blank subject (a captured mail may
// carry none); a task is nothing but its subject, so a task refuses one.
func TaskInputFrom(req commonapi.CreateTaskRequest) (LogActivityInput, error) {
	subject, err := taskSubject(req.Subject)
	if err != nil {
		return LogActivityInput{}, err
	}
	req.Subject = subject
	activityReq, err := activityOfTask(req)
	if err != nil {
		return LogActivityInput{}, err
	}
	return LogActivityInputFrom(activityReq)
}

// taskSubject is the one rule for what a task may be called, held by create and
// by a patch of an existing task alike: the trimmed text, and never blank.
func taskSubject(raw string) (string, error) {
	subject := strings.TrimSpace(raw)
	if !values.HasVisibleText(subject) {
		return "", &RequiredFieldError{Field: fieldSubject}
	}
	return subject, nil
}

// activityOfTask is the fold: the task request as the activity request the
// writer understands. Kept as a function rather than inlined so a field the
// task grows is added here once, where its mapping is visible.
func activityOfTask(req commonapi.CreateTaskRequest) (activitiesapi.CreateActivityRequest, error) {
	subject := req.Subject
	out := activitiesapi.CreateActivityRequest{
		Recommendation:    req.Recommendation,
		Kind:              activitiesapi.CreateActivityRequestKindCreateActivityRequestKindTask,
		Subject:           &subject,
		Body:              req.Body,
		RequestActivityId: req.RequestActivityId,
		SourceActivityId:  req.SourceActivityId,
		DueAt:             req.DueAt,
		DueIntent:         req.DueIntent,
		DueHasTime:        req.DueHasTime,
		TaskType:          req.TaskType,
		AssigneeId:        req.AssigneeId,
		Source:            req.Source,
	}
	if req.Links != nil {
		// The two link shapes are generated separately and identical on the
		// wire; a round trip through JSON is the one spelling of the copy that
		// cannot drift from either generated struct.
		raw, err := json.Marshal(req.Links)
		if err != nil {
			return out, fmt.Errorf("encode task links: %w", err)
		}
		if err := json.Unmarshal(raw, &out.Links); err != nil {
			return out, fmt.Errorf("decode task links as activity links: %w", err)
		}
	}
	return out, nil
}
