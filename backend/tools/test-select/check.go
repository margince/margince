// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strings"
)

// verdict is one shadow run: what the selection would have run, and each
// failed test it would have skipped.
type verdict struct {
	selected, total int
	failed          int
	missed          []string
}

// check reads the lane's failed tests, one `module|./package|Test` per line,
// and holds them against the selection. A test outside the backend module is
// outside the map, so the lane would always run it. The test `*` is a package
// that failed with no test named. It is a miss unless the whole lane was
// selected, since no pick can show it held the test that failed.
func check(s selection, failed io.Reader) (verdict, error) {
	v := verdict{total: s.TotalTests, selected: s.TotalTests}
	if !s.All {
		v.selected = 0
		for _, tests := range s.Tests {
			v.selected += len(tests)
		}
	}
	scanner := bufio.NewScanner(failed)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Split(line, "|")
		if len(fields) != 3 {
			return v, fmt.Errorf("failed test %q: want module|./package|Test", line)
		}
		v.failed++
		module, dir, test := fields[0], packageDir(fields[1]), fields[2]
		if s.All || module != "backend" || slices.Contains(s.Tests[dir], test) {
			continue
		}
		if test == "*" {
			test = "(failed with no test named)"
		}
		v.missed = append(v.missed, dir+" "+test)
	}
	return v, scanner.Err()
}

func packageDir(rel string) string {
	if rel == "." || rel == "./" {
		return "."
	}
	return strings.TrimPrefix(rel, "./")
}

// report writes the verdict as the job summary's Markdown. The first line is
// the one a reader of many runs greps for.
func report(out io.Writer, s selection, v verdict) error {
	share := 0.0
	if s.TotalSeconds > 0 {
		share = 100 * s.Seconds / s.TotalSeconds
	}
	lines := []string{
		fmt.Sprintf("test-select: map %.12s, selected %d of %d tests (%.0f%% of mapped time), %d failed, %d missed",
			s.Commit, v.selected, v.total, share, v.failed, len(v.missed)),
		"",
	}
	if s.All {
		lines = append(lines, "The whole lane, because:")
	} else if len(s.Reasons) > 0 {
		lines = append(lines, "Also followed:")
	}
	for i, reason := range s.Reasons {
		if i == 20 {
			lines = append(lines, fmt.Sprintf("- and %d more", len(s.Reasons)-i))
			break
		}
		lines = append(lines, "- "+reason)
	}
	if len(v.missed) > 0 {
		lines = append(lines, "", "Failed tests the selection would have skipped:")
		for _, miss := range v.missed {
			lines = append(lines, "- "+miss)
		}
	}
	_, err := io.WriteString(out, strings.Join(lines, "\n")+"\n")
	return err
}
