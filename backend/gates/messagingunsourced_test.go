// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind budget H2

package gates

// The packs' instruments that still name no source are a count that only goes down.
//
// gen-messaging-rules -check refuses an instrument with no source unless its
// unit's unsourced.txt waives it, and refuses a line that waives nothing. This
// pins the total across every unit. It also refuses a line the base branch
// does not hold, or whose instrument has a source there. So a sourced
// instrument's slot cannot pass to a new one.

import (
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/margince/margince/backend/internal/platform/messagingpolicy"
	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// unsourcedInstrumentCeiling is today's count, with no headroom. Lower it in
// the change that gives a waived instrument its source.
const unsourcedInstrumentCeiling = 6

func TestNoMessagingInstrumentJoinsTheUnsourcedWaivers(t *testing.T) {
	t.Parallel()
	folders, err := gatekit.Glob("../extensions/*/policy")
	if err != nil {
		t.Fatal(err)
	}
	if len(folders) == 0 {
		t.Fatal("no unit has a policy folder; the packs moved, and their waivers are unread")
	}
	waived := 0
	for _, folder := range folders {
		lines, err := messagingpolicy.UnsourcedWaivers(os.DirFS(folder))
		if err != nil {
			t.Fatalf("%s: %v", filepath.Join(folder, messagingpolicy.UnsourcedWaiverFile), err)
		}
		waived += len(lines)
		assertWaiversAlreadyHeld(t, folder, lines)
	}
	switch {
	case waived > unsourcedInstrumentCeiling:
		t.Errorf("the policy folders waive %d instruments without a source, over the ceiling of %d; "+
			"give the new instrument its official source-url instead of a waiver", waived, unsourcedInstrumentCeiling)
	case waived < unsourcedInstrumentCeiling:
		t.Errorf("the policy folders waive %d instruments without a source; lower unsourcedInstrumentCeiling "+
			"from %d to %d so the freed slots cannot be taken again", waived, unsourcedInstrumentCeiling, waived)
	}
}

// assertWaiversAlreadyHeld fails a waiver the base branch does not already
// hold. The base's list must hold the line, when the base has a list, and the
// base's layer must name the instrument with no source. So a new list cannot
// waive an instrument that had a source before.
func assertWaiversAlreadyHeld(t *testing.T, folder string, lines map[string]string) {
	t.Helper()
	base := os.Getenv("CHECK_BASE_REF")
	if base == "" {
		base = "origin/main"
	}
	rel, err := filepath.Rel(repoRoot, folder)
	if err != nil {
		t.Fatal(err)
	}
	list := path.Join(filepath.ToSlash(rel), messagingpolicy.UnsourcedWaiverFile)
	if raw, found := showAtBase(t, repoRoot, base, list); found {
		held, err := messagingpolicy.UnsourcedWaivers(fstest.MapFS{messagingpolicy.UnsourcedWaiverFile: {Data: raw}})
		if err != nil {
			t.Fatalf("%s at %s: %v", list, base, err)
		}
		for line := range lines {
			if _, ok := held[line]; !ok {
				t.Errorf("%s waives %q, which %s does not: give that instrument its official source-url instead "+
					"of a new waiver", list, line, base)
			}
		}
	}
	for line := range lines {
		layer, instrument, _ := strings.Cut(line, " | ")
		var unsourced []string
		if raw, found := showAtBase(t, repoRoot, base, path.Join(filepath.ToSlash(rel), layer)); found {
			if unsourced, err = messagingpolicy.UnsourcedIn(fstest.MapFS{layer: {Data: raw}}, layer); err != nil {
				t.Fatalf("%s at %s: %v", layer, base, err)
			}
		}
		if !slices.Contains(unsourced, instrument) {
			t.Errorf("%s waives %q, which %s names nowhere without a source: give that instrument its official "+
				"source-url instead of a new waiver", list, line, base)
		}
	}
}

// showAtBase reads one file of the base branch, and reports false when the
// base does not have it. A base ref that cannot be read fails the test.
func showAtBase(t *testing.T, root, base, rel string) ([]byte, bool) {
	t.Helper()
	raw, err := exec.Command("git", "-C", root, "show", base+":"+rel).Output()
	if err == nil {
		return raw, true
	}
	if exec.Command("git", "-C", root, "rev-parse", "--verify", "--quiet", base).Run() != nil {
		t.Fatalf("cannot read %s to compare this branch against it: fetch it, or set CHECK_BASE_REF", base)
	}
	return nil, false
}
