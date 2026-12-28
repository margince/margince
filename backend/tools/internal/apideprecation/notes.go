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
// It reads no Markdown: a mark that could hide a line, above the section or in it, refuses the notes.
func (r Release) announcement() (lines []string, found bool, err error) {
	level, markedAt := 0, 0
	for i, line := range strings.Split(r.Notes, "\n") {
		line, number := strings.TrimSuffix(line, "\r"), i+1
		if line == generatedMarker {
			break
		}
		if start := announcementStart.FindStringSubmatch(line); start != nil {
			if found {
				return nil, true, fmt.Errorf("line %d of the notes of %s repeats the heading %q; keep one, then run this again", number, r.Tag, AnnouncementHeading)
			}
			if markedAt > 0 {
				return nil, true, r.hidden(markedAt, fmt.Sprintf("move the section above line %d, or ", markedAt))
			}
			level, found = len(start[1]), true
			continue
		}
		if endsSection(line, level) {
			level = 0
		}
		marked := hidingMark.MatchString(line)
		switch {
		case level > 0 && marked:
			return nil, true, r.hidden(number, "")
		case level > 0:
			lines = append(lines, line)
		case marked && markedAt == 0:
			markedAt = number
		}
	}
	return lines, found, nil
}

func (r Release) hidden(number int, move string) error {
	return fmt.Errorf("line %d of the notes of %s holds the mark of a code block or an HTML comment, which can hide lines under %q; "+
		"%stake the whole block or comment out with every line in it, then run this again. "+
		"An operation that was in it goes in the notes of the next release", number, r.Tag, AnnouncementHeading, move)
}

// endsSection holds for a heading of the level or above, an empty one included, and for an underline.
func endsSection(line string, level int) bool {
	line = strings.TrimSpace(line)
	hashes := len(line) - len(strings.TrimLeft(line, "#"))
	return hashes > 0 && hashes <= level || line != "" && (strings.Trim(line, "=") == "" || strings.Trim(line, "-") == "")
}
