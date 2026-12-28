// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Every pass that sends stored mail to a model, or acts on it unprompted,
// reads it through a query. Each file here holds such a query. Within each
// function, a restricted_at test on an alias needs a hidden_at test on that
// same alias. No pass then reads a thread a colleague hid.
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
		"embedding of mail text":     "../search/pending.go",
	}
	for pass, file := range passes {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("%s: %v", pass, err)
		}
		text := string(src)
		if !strings.Contains(text, "hidden_at IS NULL") {
			t.Errorf("%s (%s): no hidden_at test at all", pass, file)
		}
		for _, defect := range unpairedHiddenTests(text) {
			t.Errorf("%s (%s): %s", pass, file, defect)
		}
	}
}

var restrictedTest = regexp.MustCompile(`(\w+)\.restricted_at IS NULL`)

// unpairedHiddenTests names each function whose restricted_at tests on an
// alias outnumber its hidden_at tests on the same alias. An alias held in a
// variable shows as "`.restricted_at" and is counted as one group.
func unpairedHiddenTests(src string) []string {
	var defects []string
	for fn := range strings.SplitSeq(src, "\nfunc ") {
		name, _, _ := strings.Cut(fn, "\n")
		// Retiring a question reads no mail text, and keeps a hidden one pending.
		if strings.Contains(name, "RetireExhausted") {
			continue
		}
		for _, m := range restrictedTest.FindAllStringSubmatch(fn, -1) {
			alias := m[1]
			if strings.Count(fn, alias+".restricted_at IS NULL") > strings.Count(fn, alias+".hidden_at IS NULL") {
				defects = append(defects, fmt.Sprintf("func %s tests %s.restricted_at without %s.hidden_at", name, alias, alias))
				break
			}
		}
		if strings.Count(fn, "`.restricted_at IS NULL") > strings.Count(fn, "`.hidden_at IS NULL") {
			defects = append(defects, fmt.Sprintf("func %s tests a held alias for restricted_at without hidden_at", name))
		}
	}
	return defects
}

// A hidden_at test on another alias does not pair with the restricted_at test
// on this one, however many of each the function holds.
func TestAHiddenTestOnTheWrongAliasIsCaught(t *testing.T) {
	right := "func q() {\n`WHERE m.restricted_at IS NULL AND m.hidden_at IS NULL`\n}"
	wrong := "func q() {\n`WHERE m.restricted_at IS NULL AND t.hidden_at IS NULL`\n}"
	if got := unpairedHiddenTests(right); len(got) != 0 {
		t.Errorf("a paired alias was flagged: %v", got)
	}
	if got := unpairedHiddenTests(wrong); len(got) != 1 {
		t.Errorf("a hidden test on the wrong alias was not flagged: %v", got)
	}
}
