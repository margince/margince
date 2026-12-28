// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package emailview

import (
	"html"
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// PlainHTML renders the blocks as bare paragraphs for mail sent from a
// user's own mailbox. It has no document, style, title row or letterhead,
// only elements an outbound sanitizer keeps. An action is a link in its own paragraph.
func (m Message) PlainHTML() string {
	paragraphs := make([]string, 0, len(m.Blocks))
	for _, block := range m.Blocks {
		if text := strings.TrimSpace(block.text()); text != "" {
			paragraphs = append(paragraphs, "<p>"+plainBlock(block, text)+"</p>")
		}
	}
	return strings.Join(paragraphs, "\n")
}

func plainBlock(block Block, text string) string {
	if block.ActionURL != "" && values.FollowableWebAddress(block.ActionURL) {
		return `<a href="` + html.EscapeString(block.ActionURL) + `">` + html.EscapeString(block.ActionLabel) + `</a>`
	}
	return strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
}
