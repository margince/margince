// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"os"
	"strings"
	"testing"
)

// Every pass that sends stored mail to a model, or acts on it unprompted,
// reads it through a query. Each file here holds such a query, and every
// restricted_at test in it must be paired with a hidden_at test, so no pass
// reads a thread a colleague hid.
func TestEveryAIPassOverMailSkipsHiddenMail(t *testing.T) {
	passes := map[string]string{
		"mail assessment":            "mailassessmentsource.go",
		"owed reply audience":        "owedaudience.go",
		"email request tasks":        "emailrequesttasks.go",
		"reply decision":             "replyverdict.go",
		"unsettled replies":          "replysettled.go",
		"deal topic memo":            "dealtopicmemo.go",
		"spoken request answers":     "requestspokenanswers.go",
		"follow-up mail":             "followupmail.go",
		"business reply":             "businessreply.go",
		"awaiting reply":             "awaitingreply.go",
		"which deal answer":          "whichdealanswer.go",
		"overnight evidence":         "overnightevidence.go",
		"model decline":              "modeldecline.go",
		"request state":              "requeststate.go",
		"capture which deal":         "../../compose/capturewhichdeal.go",
		"deal signal extraction":     "../../compose/signalextractlegacy.go",
		"deal topic read":            "../../compose/capturedealtopicread.go",
		"deal scout request source":  "../../compose/dealscout/sql.go",
		"confidentiality read":       "../../compose/confidentialityverdict.go",
		"capture thread classifier":  "../capture/threadverdict.go",
		"relationship in-touch read": "../../shared/kernel/relstrength/intouch.go",
	}
	for pass, file := range passes {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("%s: %v", pass, err)
		}
		text := string(src)
		restricted := strings.Count(text, "restricted_at IS NULL")
		hidden := strings.Count(text, "hidden_at IS NULL")
		if hidden == 0 || hidden < restricted {
			t.Errorf("%s (%s): %d restricted_at tests but %d hidden_at tests", pass, file, restricted, hidden)
		}
	}
}
