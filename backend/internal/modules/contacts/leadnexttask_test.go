// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func TestATasksSubjectIsMarginceOwnUntilSomebodyChangesIt(t *testing.T) {
	t.Parallel()
	planned := systemtext.Literal("automation.new_lead")
	written := systemtext.ForWrite(context.Background(), &systemtext.Message{Subject: systemtext.Sentence("automation.new_lead")}, planned, "")
	for name, tc := range map[string]struct {
		subject string
		message *systemtext.Message
		want    bool
	}{
		"planned by Margince":       {planned, written, true},
		"renamed since":             {"Call Anna about the demo", written, false},
		"typed":                     {"Call Anna about the demo", nil, false},
		"typed with the same words": {planned, nil, false},
	} {
		raw, err := json.Marshal(leadNextTask{Subject: &tc.subject, SystemText: tc.message})
		if err != nil {
			t.Fatal(err)
		}
		task, _, err := decodeNextTask(raw, textlang.German)
		if err != nil {
			t.Fatal(err)
		}
		if got := task.subjectBySystem(); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}
