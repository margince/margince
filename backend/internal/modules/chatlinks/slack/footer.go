// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package slack

import (
	"html"

	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
)

type richBlock struct {
	Type     string        `json:"type"`
	Elements []richElement `json:"elements,omitempty"`
}
type richElement struct {
	Type     string        `json:"type"`
	Text     string        `json:"text,omitempty"`
	URL      string        `json:"url,omitempty"`
	Elements []richElement `json:"elements,omitempty"`
}

func footerBlocks(parts messaging.ChannelText) []richBlock {
	if len(parts) == 1 && parts[0].URL == "" {
		return []richBlock{}
	}
	var elements []richElement
	for _, part := range parts {
		if part.URL != "" {
			elements = append(elements, richElement{Type: "link", URL: part.URL, Text: part.Text})
		} else {
			elements = append(elements, richElement{Type: "text", Text: html.UnescapeString(part.Text)})
		}
	}
	return []richBlock{{Type: "rich_text", Elements: []richElement{{Type: "rich_text_section", Elements: elements}}}}
}
