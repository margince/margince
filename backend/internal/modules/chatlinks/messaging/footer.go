// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package messaging

import (
	"net/url"
	"strings"
	"unicode"
)

// TextPart carries a visible label and its optional link destination.
type TextPart struct {
	Text string
	URL  string
}

// ChannelText preserves link boundaries until the destination messenger renders them.
type ChannelText []TextPart

// PlainText keeps free-form input separate from generated links.
func PlainText(text string) ChannelText { return ChannelText{{Text: text}} }

func (parts ChannelText) String() string {
	var out strings.Builder
	for _, part := range parts {
		out.WriteString(part.Text)
	}
	return out.String()
}

// WithFooter keeps the generated destination separate from record and model text.
func WithFooter(body, target string) ChannelText {
	const label = "Written by Margince"
	text := body + "\n" + label
	if target == "" {
		return PlainText(text)
	}
	u, err := url.Parse(target)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || strings.IndexFunc(target, unicode.IsSpace) >= 0 {
		return PlainText(text)
	}
	return ChannelText{{Text: body + "\n"}, {Text: label, URL: target}}
}

// Markdown retains link destinations for text-based providers and delivery fingerprints.
func (parts ChannelText) Markdown() string {
	var out strings.Builder
	for _, part := range parts {
		if part.URL == "" {
			out.WriteString(part.Text)
			continue
		}
		out.WriteString("[" + part.Text + "](" + markdownURL.Replace(part.URL) + ")")
	}
	return out.String()
}

var markdownURL = strings.NewReplacer("(", "%28", ")", "%29", "<", "%3C", ">", "%3E", "\\", "%5C")
