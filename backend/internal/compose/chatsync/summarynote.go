// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatsync

// The summary note body and the check on the reply that feeds it.

import (
	"errors"
	"strings"

	"github.com/margince/margince/backend/internal/compose/chatsummary"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// noteHeadings name the lists under a summary, in the language it is written in.
var noteHeadings = map[textlang.Lang][2]string{
	textlang.English:    {"Decisions", "Open questions"},
	textlang.German:     {"Entscheidungen", "Offene Fragen"},
	textlang.Vietnamese: {"Quyết định", "Câu hỏi còn mở"},
}

func noteBody(reply chatsummary.Reply) string {
	headings, ok := noteHeadings[textlang.Detect(reply.Summary)]
	if !ok {
		headings = noteHeadings[textlang.English]
	}
	summary, lists := recapContent(reply)
	var body strings.Builder
	body.WriteString(summary)
	for i, items := range lists {
		if len(items) == 0 {
			continue
		}
		if body.Len() > 0 {
			body.WriteString("\n\n")
		}
		body.WriteString(headings[i] + ":")
		for _, item := range items {
			body.WriteString("\n- " + item)
		}
	}
	return body.String()
}

func recapContent(reply chatsummary.Reply) (string, [2][]string) {
	listed := make(map[string]bool)
	var lists [2][]string
	for i, items := range [2][]string{reply.Decisions, reply.OpenQuestions} {
		seen := make(map[string]bool)
		for _, item := range items {
			line := recapLine(item)
			if !seen[line] {
				lists[i] = append(lists[i], item)
				seen[line] = true
				listed[line] = true
			}
		}
	}
	var kept []string
	for line := range strings.SplitSeq(reply.Summary, "\n") {
		if !listed[recapLine(line)] {
			kept = append(kept, line)
		}
	}
	return strings.TrimSpace(strings.Join(kept, "\n")), lists
}

func recapLine(line string) string {
	return strings.TrimSuffix(strings.TrimSuffix(strings.Join(strings.Fields(line), " "), "."), "。")
}

func checkSummaryReply(raw string, in chatsummary.Input) error {
	reply, err := chatsummary.Parse(raw)
	if err != nil {
		return err
	}
	if err := chatsummary.CheckForInput(reply, in); err != nil {
		return err
	}
	if in.FromCRM && !in.Material && !reply.Relevant {
		return apperrors.ErrInvalidArgument
	}
	if in.Chosen && !reply.Relevant {
		return errors.New("a colleague chose this talk, so summarise it")
	}
	return nil
}
