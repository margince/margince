// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind budget H2

package gates

// The packs' instruments that still name no source are a count that only goes down.
//
// gen-messaging-rules -check refuses an instrument with no source-url and no
// check by hand, unless its unit's unsourced.txt waives it. It also refuses a
// line that waives nothing. That keeps each list true, and nothing in it stops
// a new line. This pins the total across every unit, so a new waiver has to raise the
// number here, where a reviewer sees it.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/margince/margince/backend/internal/platform/messagingpolicy"
	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// unsourcedInstrumentCeiling is today's count, with no headroom. Lower it in
// the change that gives a waived instrument its source.
const unsourcedInstrumentCeiling = 8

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
