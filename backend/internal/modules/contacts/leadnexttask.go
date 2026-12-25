// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"encoding/json"
	"fmt"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// leadNextTask is the next open task's subject with the descriptor it was
// written with, selected as one row so the two describe one task.
type leadNextTask struct {
	ID         *ids.UUID             `json:"id"`
	Subject    *string               `json:"subject"`
	SystemText *systemtext.Message   `json:"system_text"`
	DueHasTime bool                  `json:"due_has_time"`
	DueIntent  *commonapi.IntentTime `json:"due_intent"`
}

// decodeNextTask reads a next task's descriptor and names its subject for the
// reader: in their language when Margince wrote it, as typed otherwise. It
// answers nil without a task.
func decodeNextTask(raw []byte, reader textlang.Lang) (*leadNextTask, *string, error) {
	if len(raw) == 0 {
		return nil, nil, nil
	}
	var task leadNextTask
	if err := json.Unmarshal(raw, &task); err != nil {
		return nil, nil, fmt.Errorf("decode the next task: %w", err)
	}
	if task.Subject == nil {
		return &task, nil, nil
	}
	return &task, new(task.SystemText.SubjectIn(*task.Subject, reader)), nil
}

// subjectBySystem says Margince wrote the subject and nobody has changed it:
// the descriptor the task was written with still matches its text.
func (t leadNextTask) subjectBySystem() bool {
	if t.Subject == nil {
		return false
	}
	shown, _ := t.SystemText.Displays(*t.Subject, "", textlang.English)
	return systemtext.SubjectBySystem(shown, t.SystemText.GeneratedParts(*t.Subject, ""))
}

// nameNextTask names the lead's next task for the reader.
func nameNextTask(l *commonapi.Lead, raw []byte, reader textlang.Lang) error {
	task, subject, err := decodeNextTask(raw, reader)
	if err != nil || task == nil {
		return err
	}
	l.NextTaskSubject = subject
	l.NextTaskDueHasTime = new(task.DueHasTime && l.NextTaskDueAt != nil)
	l.NextTaskDueIntent = task.DueIntent
	return nil
}
