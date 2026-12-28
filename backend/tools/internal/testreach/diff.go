// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package testreach

import (
	"bufio"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// FileChange is what a diff did to one file, in the line numbers of the new
// side. A deletion has no new line of its own, so it is kept as the line it
// follows.
type FileChange struct {
	changed      map[int]bool
	deletedAfter []int
	// whole is a change git shows without line hunks: a binary file, or a
	// rename with no edit. It touches every line.
	whole bool
	// Removed holds the text of each line the diff removes, without its `-`.
	Removed []string
}

// Touches reports whether the change reaches the lines first to last. A
// deletion counts only when both of its neighbours are in the range, so lines
// removed between two declarations touch neither.
func (c *FileChange) Touches(first, last int) bool {
	if c.whole {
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

// TestLines are the test functions of one directory whose `func Test…(` line
// the diff removes or adds. A name in both moved inside the package.
type TestLines struct {
	Removed, Added map[string]bool
}

// testFunc is a removed or added line that declares a test function.
var testFunc = regexp.MustCompile(`^([-+])func (Test[\p{L}\p{N}_]*)\(`)

// Diff is one `git diff -U0`, read. Files holds the changes of each file the
// new side still has, keyed by its repository path, and Deleted the paths it
// no longer has. Tests holds the test functions each directory loses or gains.
// A removed line counts in the directory of the old path, so a deleted file's
// tests count too.
type Diff struct {
	Files   map[string]*FileChange
	Tests   map[string]*TestLines
	Deleted []string
}

// ParseDiff reads `git diff -U0` output.
func ParseDiff(r io.Reader) (Diff, error) {
	d := &diffReader{diff: Diff{Files: map[string]*FileChange{}, Tests: map[string]*TestLines{}}}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	for scanner.Scan() {
		if err := d.line(scanner.Text()); err != nil {
			return Diff{}, err
		}
	}
	d.endFile()
	return d.diff, scanner.Err()
}

// diffReader is ParseDiff's place in the diff: the file whose lines it reads.
type diffReader struct {
	diff    Diff
	current *FileChange
	oldFile string
	newDir  string
	// The file pair of the `diff --git` line, kept until a `+++` header names
	// the new side. A pair that never gets one changed without line hunks.
	headerOld, headerNew string
	deletedMode, sawNew  bool
	// A content line can start with `---` or `+++` too (a removed SQL comment),
	// so the file headers count only between `diff --git` and the first hunk.
	inHeader bool
}

func (d *diffReader) line(line string) error {
	switch {
	case strings.HasPrefix(line, "diff --git "):
		d.endFile()
		d.startFile(line)
	case d.inHeader && strings.HasPrefix(line, "deleted file mode"):
		d.deletedMode = true
	case d.inHeader && strings.HasPrefix(line, "--- "):
		d.oldFile, _ = strings.CutPrefix(line, "--- a/")
		if d.oldFile == line {
			d.oldFile = ""
		}
	case d.inHeader && strings.HasPrefix(line, "+++ "):
		d.newFile(line)
	case testFunc.MatchString(line):
		d.testLine(testFunc.FindStringSubmatch(line))
	case strings.HasPrefix(line, "@@ "):
		d.inHeader = false
		return d.hunk(line)
	case !d.inHeader && d.current != nil && strings.HasPrefix(line, "-"):
		d.current.Removed = append(d.current.Removed, line[1:])
	}
	return nil
}

// startFile reads `diff --git a/<old> b/<new>`. A path with ` b/` in it reads
// wrong here, but such a pair has `---` and `+++` headers that correct it.
func (d *diffReader) startFile(line string) {
	d.inHeader, d.deletedMode, d.sawNew = true, false, false
	d.current, d.oldFile, d.newDir = nil, "", ""
	pair := strings.TrimPrefix(line, "diff --git a/")
	oldPath, newPath, ok := strings.CutLast(pair, " b/")
	if !ok {
		d.headerOld, d.headerNew = "", ""
		return
	}
	d.headerOld, d.headerNew = oldPath, newPath
}

// endFile records a pair git showed without line hunks: a deleted binary file
// as deleted, any other as changed whole. A rename also deletes the old path.
func (d *diffReader) endFile() {
	if d.sawNew || d.headerNew == "" {
		return
	}
	if d.deletedMode {
		d.diff.Deleted = append(d.diff.Deleted, d.headerOld)
		d.headerNew = ""
		return
	}
	if d.diff.Files[d.headerNew] == nil {
		d.diff.Files[d.headerNew] = &FileChange{changed: map[int]bool{}}
	}
	d.diff.Files[d.headerNew].whole = true
	if d.headerOld != d.headerNew {
		d.diff.Deleted = append(d.diff.Deleted, d.headerOld)
	}
	d.headerNew = ""
}

// newFile reads the `+++` header. `+++ /dev/null` means the diff deletes the
// old file.
func (d *diffReader) newFile(line string) {
	d.current, d.newDir, d.sawNew = nil, "", true
	file, ok := strings.CutPrefix(line, "+++ b/")
	if !ok {
		if d.oldFile != "" {
			d.diff.Deleted = append(d.diff.Deleted, d.oldFile)
		}
		return
	}
	if d.diff.Files[file] == nil {
		d.diff.Files[file] = &FileChange{changed: map[int]bool{}}
	}
	d.current, d.newDir = d.diff.Files[file], path.Dir(file)
}

func (d *diffReader) testLine(match []string) {
	dir := ""
	if d.oldFile != "" {
		dir = path.Dir(d.oldFile)
	}
	if match[1] == "+" {
		dir = d.newDir
	}
	if dir != "" {
		recordTestLine(d.diff.Tests, dir, match[2], match[1] == "+")
	}
}

func (d *diffReader) hunk(header string) error {
	if d.current == nil {
		return nil
	}
	start, length, err := newSide(header)
	if err != nil {
		return err
	}
	if length == 0 {
		d.current.deletedAfter = append(d.current.deletedAfter, start)
	}
	for n := start; n < start+length; n++ {
		d.current.changed[n] = true
	}
	return nil
}

func recordTestLine(tests map[string]*TestLines, dir, name string, added bool) {
	if tests[dir] == nil {
		tests[dir] = &TestLines{Removed: map[string]bool{}, Added: map[string]bool{}}
	}
	if added {
		tests[dir].Added[name] = true
	} else {
		tests[dir].Removed[name] = true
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
