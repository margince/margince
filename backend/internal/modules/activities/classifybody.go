// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/specifics"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// ClassifierLink stands in for a URL and cannot substantiate a quotation.
const ClassifierLink = "[link]"

// These hints only locate passages in long messages. They cannot set a category or trigger a call.
var ownerPromise = regexp.MustCompile(`(?i)\b((i (will|shall|am going to)|i['’]ll) (send|prepare|deliver|check|review|reply|confirm|schedule|follow up|call|share|provide)|ich (werde (dir|ihnen|den|die|das)|schicke|melde mich|kümmere mich))\b`)

var ownerRequest = regexp.MustCompile(`(?i)\b((please|(can|could|would) you( please)?)\s+(review|sign|approve|confirm|send|provide|share|check|schedule|choose|return|submit|complete)|bitte (prüfen|bestätigen|senden|schicken|unterschreiben)|könn(en sie|test du)( bitte)?)\s+\S`)

var requestOpening = regexp.MustCompile(`(?i)\b(?:could you|can you|would you|please|kannst du|könntest du|können sie|könnt ihr|bitte|vui lòng|xin hãy)\s`)

// ClassifyBody keeps the same evidence for labeling, owed replies and review.
func ClassifyBody(kind, body string, limit int) string {
	if kind == KindMessage {
		return textcut.Runes(textlang.CurrentMessage(body), limit)
	}
	if limit <= 0 {
		return ""
	}
	text := textlang.SenderPassages(body)
	var out strings.Builder
	start := 0
	for _, span := range specifics.LinkSpans(text) {
		out.WriteString(text[start:span[0]])
		out.WriteString(ClassifierLink)
		start = span[1]
	}
	if start != 0 {
		out.WriteString(text[start:])
		text = out.String()
	}
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	// A cue locates useful context. It is never a verdict.
	focus := -1
	for _, pattern := range []*regexp.Regexp{ownerRequest, ownerPromise, requestOpening} {
		if loc := pattern.FindStringIndex(text); loc != nil && (focus < 0 || loc[0] < focus) {
			focus = loc[0]
		}
	}
	if focus < 0 {
		focus = strings.IndexByte(text, '?')
	}
	if focus >= 0 && utf8.RuneCountInString(text[:focus]) < limit/2 {
		return textcut.RunesMarked(text, limit-1, "…")
	}
	return textcut.WithFocus(text, limit, focus)
}
