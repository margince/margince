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
	markdownHeading  = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.*?)[ \t#]*$`)
	setextUnderline  = regexp.MustCompile(`^ {0,3}(=+|-+)[ \t]*$`)
	notASetextTitle  = regexp.MustCompile(`^\s*(?:$|[-*+>|]|\d+[.)]|#{1,6}(?:\s|$))`)
	commentOnOneLine = regexp.MustCompile(`<!--.*?-->`)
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

// writtenLines is the part of the notes a person wrote and a reader sees:
// what stands above the generated half, without HTML comments.
func writtenLines(notes string) []string {
	var written []string
	inComment := false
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
		line = commentOnOneLine.ReplaceAllString(line, "")
		line, _, inComment = strings.Cut(line, "<!--")
		written = append(written, line)
	}
	return written
}

// announces needs the route and the operationId on one line: a note such as
// "`GET /v1/digest` answers 501" names a route and announces no deprecation.
func announces(lines []string, op Operation) bool {
	route := regexp.MustCompile(regexp.QuoteMeta(op.String()) + `(?:[^\w/{}-]|$)`)
	id := regexp.MustCompile(`\b` + regexp.QuoteMeta(op.ID) + `\b`)
	return slices.ContainsFunc(lines, func(line string) bool {
		return route.MatchString(line) && id.MatchString(line)
	})
}
