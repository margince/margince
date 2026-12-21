// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"os"
	"strings"
	"testing"
)

// Every pass that sends stored mail to a model reads it through a source that
// excludes hidden mail. The census names each pass and the file whose query
// carries the exclusion.
func TestEveryAIPassOverMailSkipsHiddenMail(t *testing.T) {
	passes := map[string]string{
		"mail assessment":             "mailassessmentsource.go",
		"owed reply and task passes":  "owedaudience.go",
		"email request tasks":         "emailrequesttasks.go",
		"deal signal extraction":      "../../compose/signalextractlegacy.go",
		"deal topic read":             "../../compose/capturedealtopicread.go",
		"deal scout request source":   "../../compose/dealscout/sql.go",
		"confidentiality judgement":   "../../compose/confidentialityverdict.go",
		"every gate-composing reader": "../../platform/auth/inheritedscope.go",
	}
	for pass, file := range passes {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("%s: %v", pass, err)
		}
		if !strings.Contains(string(src), "hidden_at IS NULL") {
			t.Errorf("%s (%s) does not exclude hidden mail", pass, file)
		}
	}
}
