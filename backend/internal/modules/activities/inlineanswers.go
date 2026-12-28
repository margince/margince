// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/mailquote"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// Outlook leaves both speakers unmarked. Only remove a quote when every
// line of the visible prior message matches in order.
func (m OwedCandidate) classifierBody(limit, priorLimit int) string {
	current := ClassifyBody(m.Kind, m.Body, limit)
	if m.Kind != kindEmail {
		return current
	}
	lines := strings.Split(strings.ReplaceAll(m.Body, "\r\n", "\n"), "\n")
	for i, line := range lines {
		if !mailquote.OpensReplyHeader(strings.TrimSpace(line), lines[i+1:]) {
			continue
		}
		_, tail, ok := strings.Cut(strings.Join(lines[i:], "\n"), "\n\n")
		if ok && m.PriorOutbound != nil && utf8.RuneCountInString(m.PriorOutbound.Body) < priorLimit {
			if additions := inlineAdditions(tail, m.PriorOutbound.Body); additions != "" {
				return ClassifyBody(m.Kind, current+"\n"+additions, limit)
			}
		}
		// An explicit pointer to missing evidence goes to unconfirmed mail.
		intro := strings.ToLower(current)
		for _, cue := range []string{"see below", "answers below", "replies below", "answers inline", "siehe unten", "antworten unten", "xem bên dưới", "trả lời bên dưới"} {
			if strings.Contains(intro, cue) {
				return ""
			}
		}
		break
	}
	return current
}

func inlineAdditions(tail, prior string) string {
	original := strings.Split(strings.ReplaceAll(prior, "\r\n", "\n"), "\n")
	original = slices.DeleteFunc(original, func(line string) bool { return strings.TrimSpace(line) == "" })
	if len(original) == 0 || strings.TrimSpace(original[0]) == "" {
		return ""
	}
	initial := len(original)
	var added []string
	for line := range strings.SplitSeq(textlang.CurrentMessage(tail), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(original) > 0 && line == strings.TrimSpace(original[0]) {
			original = original[1:]
			continue
		}
		if len(original) == initial {
			return ""
		}
		added = append(added, line)
	}
	if len(original) > 0 {
		return ""
	}
	return strings.Join(added, "\n")
}
