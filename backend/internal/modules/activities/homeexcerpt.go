// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"strings"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/calendarevent"
	"github.com/margince/margince/backend/internal/shared/kernel/mailquote"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

const (
	homeEmailExcerptChars  = 180
	homeSourceExcerptChars = 120
)

// homeText is the text of one activity a Home row may quote.
type homeText struct {
	subject, body *string
	completeness  string
	system        *systemtext.Message
}

// homeEmailExcerpt is what the sender of a mail said, or nil.
func homeEmailExcerpt(body, subject *string, completeness string) *string {
	return excerptOrNil(homeOwnWords(body, subject, completeness), homeEmailExcerptChars)
}

// homeSourceExcerpt quotes the activity a row cites, or answers nil when it
// holds no words of its author.
func homeSourceExcerpt(ctx context.Context, kind string, text homeText) *string {
	title := optional.OrEmpty(text.subject)
	shown, _ := text.system.Displays(title, "", systemtext.Locale(ctx))
	if systemtext.SubjectBySystem(shown, text.system.GeneratedParts(title, "")) {
		title = ""
	}
	words := ""
	switch commonapi.ActivityKind(kind) {
	case commonapi.ActivityKindEmail, commonapi.ActivityKindMessage:
		if words = homeOwnWords(text.body, text.subject, text.completeness); words == "" {
			words = title
		}
	case commonapi.ActivityKindMeeting, commonapi.ActivityKindNote, commonapi.ActivityKindCall:
		if words = title; strings.TrimSpace(words) == "" && !bodyBySystem(text.system) {
			words = firstPlainLine(optional.OrEmpty(text.body))
		}
	}
	return excerptOrNil(words, homeSourceExcerptChars)
}

func excerptOrNil(words string, limit int) *string {
	excerpt := strings.TrimSpace(mailcopy.WordSnippet(words, limit))
	if excerpt == "" {
		return nil
	}
	return &excerpt
}

// Keep the sender's own text. A forwarded message or quoted history alone
// cannot establish what the sender said about the next step.
func homeOwnWords(body, subject *string, completeness string) string {
	// Only a body read in full or in part is known to be the sender's. A forwarded,
	// unreadable or unchecked one may hold another author's words.
	if body == nil || completeness != "complete" && completeness != "partial" {
		return ""
	}
	title := optional.OrEmpty(subject)
	written, _, _ := strings.Cut(*body, "\n\n["+htmlAlternativeNote+"]")
	_, text := mailquote.Preamble(written)
	lines := strings.Split(text, "\n")
	end := mailquote.OwnTextEnd(lines, title)
	if blocks := mailquote.ForwardedBlocks(lines, title); len(blocks) > 0 {
		end = min(end, blocks[0].Header)
	}
	for _, line := range lines[:end] {
		if strings.HasPrefix(strings.TrimSpace(line), ">") {
			return ""
		}
	}
	own := strings.TrimSpace(strings.Join(lines[:end], "\n"))
	if own == "" {
		return ""
	}
	return EmailSummaryText(own, title)
}

// bodyBySystem trusts the stored origin alone: the read cuts long bodies, so
// the digest of the whole text cannot be compared.
func bodyBySystem(message *systemtext.Message) bool {
	return message != nil && message.Body != nil && message.Body.Origin != systemtext.Quote
}

// firstPlainLine is the first line that says something, without its Markdown marks.
func firstPlainLine(body string) string {
	if strings.HasPrefix(body, calendarevent.OrganizerLabel) {
		_, body, _ = strings.Cut(body, "\n\n")
	}
	for line := range strings.Lines(body) {
		line = strings.ReplaceAll(line, "**", "")
		if line = strings.TrimSpace(strings.TrimLeft(line, "#*-• \t")); line != "" {
			return line
		}
	}
	return ""
}
