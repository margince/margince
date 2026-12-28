// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package apideprecation

import (
	"regexp"
	"slices"
	"strings"
)

// generatedMarker is the line release-tag.yml writes above the changes it generates.
const generatedMarker = "<!-- release-tag: generated below -->"

var (
	markdownHeading = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.*?)[ \t#]*$`)
	setextUnderline = regexp.MustCompile(`^ {0,3}(=+|-+)[ \t]*$`)
	notASetextTitle = regexp.MustCompile(`^\s*(?:$|[-*+>|]|\d+[.)]|#{1,6}(?:\s|$))`)
	// The rest of an opening line may hold a backtick only after tildes.
	codeFence     = regexp.MustCompile("^ {0,3}(?:(`{3,})([^`]*)|(~{3,})(.*))$")
	codeOrComment = regexp.MustCompile("`+[^`]*`+|<!--.*?-->|<!--.*$")
)

// announcement is what the notes hold under AnnouncementHeading. A line elsewhere,
// such as a bug fix, can name the same route and operationId and announces nothing.
func (r Release) announcement() (lines []string, found bool) {
	level, above := 0, ""
	for _, line := range writtenLines(r.Notes) {
		depth, title := headingOf(line, above)
		above = line
		if depth == 0 {
			if level > 0 {
				lines = append(lines, line)
			}
			continue
		}
		if title == "" && level > 0 {
			// An underline makes a title of the line above it, which is no part of the section.
			lines = lines[:max(0, len(lines)-1)]
		}
		if depth <= level {
			level = 0
		}
		if level == 0 && title == AnnouncementHeading {
			level, found = depth, true
		}
	}
	return lines, found
}

// headingOf answers depth 0 for a line that is no heading, and no title for an underline.
func headingOf(line, above string) (depth int, title string) {
	if heading := markdownHeading.FindStringSubmatch(line); heading != nil {
		return len(heading[1]), heading[2]
	}
	underline := setextUnderline.FindStringSubmatch(line)
	if underline == nil || notASetextTitle.MatchString(above) {
		return 0, ""
	}
	if underline[1][0] == '=' {
		return 1, ""
	}
	return 2, ""
}

// writtenLines is the hand-written part of the notes, above the generated half.
// It leaves out code blocks and HTML comments.
func writtenLines(notes string) []string {
	var written []string
	inComment, fence := false, ""
	for line := range strings.Lines(notes) {
		line = strings.TrimRight(line, "\r\n")
		if line == generatedMarker {
			break
		}
		if inComment {
			_, after, closed := strings.Cut(line, "-->")
			if !closed {
				continue
			}
			line, inComment = after, false
		}
		if mark := codeFence.FindStringSubmatch(line); fence == "" && mark != nil {
			fence = mark[1] + mark[3]
			written = append(written, "")
			continue
		} else if fence != "" {
			if mark != nil && strings.HasPrefix(mark[1]+mark[3], fence) && strings.TrimSpace(mark[2]+mark[4]) == "" {
				fence = ""
			}
			continue
		}
		written = append(written, codeOrComment.ReplaceAllStringFunc(line, func(span string) string {
			if span[0] == '`' {
				return span
			}
			inComment = !strings.HasSuffix(span, "-->")
			return ""
		}))
	}
	return written
}

// announces needs the route and the operationId on one line: a note such as
// "`GET /v1/digest` answers 501" names a route and announces no deprecation.
func announces(lines []string, op Operation) bool {
	// A dot or a colon goes on with a name, as in `/old.csv` and `/old:preview`, or ends the sentence.
	const end = `(?:$|[^\w/{}.:-]|[.:](?:$|\W))`
	route := regexp.MustCompile(`(?:^|\W)` + regexp.QuoteMeta(op.String()) + end)
	id := regexp.MustCompile(`(?:^|[^\w.:/-])` + regexp.QuoteMeta(op.ID) + end)
	return slices.ContainsFunc(lines, func(line string) bool {
		return route.MatchString(line) && id.MatchString(line)
	})
}
