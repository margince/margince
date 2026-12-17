// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"bufio"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// fileChange is what a diff did to one file, in the line numbers of the new
// side. A deletion has no new line of its own, so it is kept as the line it
// follows.
type fileChange struct {
	wholeFile    bool
	changed      map[int]bool
	deletedAfter []int
}

// touches reports whether the change reaches the lines first to last. A
// deletion counts only when both of its neighbours are in the range, so lines
// removed between two declarations touch neither.
func (c *fileChange) touches(first, last int) bool {
	if c.wholeFile {
		return true
	}
	for line := first; line <= last; line++ {
		if c.changed[line] {
			return true
		}
	}
	for _, after := range c.deletedAfter {
		if after >= first && after < last {
			return true
		}
	}
	return false
}

// testLines are the test functions of one directory whose `func Test…(` line
// the diff removes or adds. A name in both moved inside the package.
type testLines struct {
	removed, added map[string]bool
}

// testFunc is a removed or added line that declares a test function.
var testFunc = regexp.MustCompile(`^([-+])func (Test[\p{L}\p{N}_]*)\(`)

// parseDiff reads `git diff -U0` output into the changes of each file the new
// side still has, keyed by its repository path. It also returns the test
// functions each directory loses or gains. A removed line counts in the
// directory of the old path, so a deleted file's tests count too.
func parseDiff(r io.Reader) (map[string]*fileChange, map[string]*testLines, error) {
	files := map[string]*fileChange{}
	tests := map[string]*testLines{}
	var current *fileChange
	var oldDir, newDir string
	// A content line can start with `---` or `+++` too (a removed SQL comment),
	// so the file headers count only between `diff --git` and the first hunk.
	inHeader := false
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "diff --git "):
			inHeader = true
		case inHeader && strings.HasPrefix(line, "--- "):
			oldDir = ""
			if file, ok := strings.CutPrefix(line, "--- a/"); ok {
				oldDir = path.Dir(file)
			}
		case inHeader && strings.HasPrefix(line, "+++ "):
			current, newDir = nil, ""
			if file, ok := strings.CutPrefix(line, "+++ b/"); ok {
				if files[file] == nil {
					files[file] = &fileChange{changed: map[int]bool{}}
				}
				current, newDir = files[file], path.Dir(file)
			}
		case testFunc.MatchString(line):
			match := testFunc.FindStringSubmatch(line)
			dir := oldDir
			if match[1] == "+" {
				dir = newDir
			}
			if dir != "" {
				recordTestLine(tests, dir, match[2], match[1] == "+")
			}
		case strings.HasPrefix(line, "@@ "):
			inHeader = false
			if current == nil {
				break
			}
			start, length, err := newSide(line)
			if err != nil {
				return nil, nil, err
			}
			if length == 0 {
				current.deletedAfter = append(current.deletedAfter, start)
			}
			for n := start; n < start+length; n++ {
				current.changed[n] = true
			}
		}
	}
	return files, tests, scanner.Err()
}

func recordTestLine(tests map[string]*testLines, dir, name string, added bool) {
	if tests[dir] == nil {
		tests[dir] = &testLines{removed: map[string]bool{}, added: map[string]bool{}}
	}
	if added {
		tests[dir].added[name] = true
	} else {
		tests[dir].removed[name] = true
	}
}

// newSide reads the `+start,length` half of a hunk header. A missing length
// means one line.
func newSide(header string) (start, length int, err error) {
	fields := strings.Fields(header)
	if len(fields) < 3 || !strings.HasPrefix(fields[2], "+") {
		return 0, 0, fmt.Errorf("hunk header %q has no new side", header)
	}
	startText, lengthText, hasLength := strings.Cut(fields[2][1:], ",")
	if start, err = strconv.Atoi(startText); err != nil {
		return 0, 0, fmt.Errorf("hunk header %q: %w", header, err)
	}
	if !hasLength {
		return start, 1, nil
	}
	if length, err = strconv.Atoi(lengthText); err != nil {
		return 0, 0, fmt.Errorf("hunk header %q: %w", header, err)
	}
	return start, length, nil
}
