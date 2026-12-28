// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package apideprecation

import (
	"fmt"
	"regexp"
	"strings"
)

// generatedMarker is the line release-tag.yml writes above the changes it generates.
const generatedMarker = "<!-- release-tag: generated below -->"

var announcementStart = regexp.MustCompile(`^(#{1,6}) ` + regexp.QuoteMeta(AnnouncementHeading) + `$`)

// hidingMark opens or closes a code block or an HTML comment.
var hidingMark = regexp.MustCompile("```|~~~|<!--|-->")

// announcement is the lines of the hand-written notes under AnnouncementHeading.
// It reads no Markdown: notes that could show a reader something else are refused.
func (r Release) announcement() (lines []string, found bool, err error) {
	level, closer, openedAt := 0, "", 0
	for i, line := range strings.Split(r.Notes, "\n") {
		line, number := strings.TrimSuffix(line, "\r"), i+1
		if line == generatedMarker {
			break
		}
		if start := announcementStart.FindStringSubmatch(line); start != nil {
			if found {
				return nil, true, fmt.Errorf("line %d of the notes of %s repeats the heading %q; keep one, then run this again", number, r.Tag, AnnouncementHeading)
			}
			if closer != "" {
				return nil, true, r.hidden(openedAt)
			}
			level, found = len(start[1]), true
			continue
		}
		if endsSection(line, level) {
			level = 0
		}
		if level > 0 {
			if hidingMark.MatchString(line) {
				return nil, true, r.hidden(number)
			}
			lines = append(lines, line)
			continue
		}
		wasOpen := closer != ""
		if closer = closerAfter(line, closer); closer != "" && !wasOpen {
			openedAt = number
		}
	}
	return lines, found, nil
}

// closerAfter is the mark that closes what is still open at the end of line, and empty when nothing is.
func closerAfter(line, closer string) string {
	for _, mark := range hidingMark.FindAllString(line, -1) {
		switch {
		case mark == closer:
			closer = ""
		case closer != "" || mark == "-->":
		case mark == "<!--":
			closer = "-->"
		default:
			closer = mark
		}
	}
	return closer
}

func (r Release) hidden(number int) error {
	return fmt.Errorf("line %d of the notes of %s holds the mark of a code block or an HTML comment, which can hide lines under %q; "+
		"take the block or the comment out of that section, then run this again", number, r.Tag, AnnouncementHeading)
}

// endsSection holds for a heading of the level or above, an empty one included, and for an underline.
func endsSection(line string, level int) bool {
	line = strings.TrimSpace(line)
	hashes := len(line) - len(strings.TrimLeft(line, "#"))
	return hashes > 0 && hashes <= level || line != "" && (strings.Trim(line, "=") == "" || strings.Trim(line, "-") == "")
}
