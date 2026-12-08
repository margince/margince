// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package messagingpolicy

import (
	"strings"
	"testing"
	"testing/fstest"
)

const sourcelessAct = "instruments: [{name: Act A, provision: §1}]\n"

// sourcedVerdict compiles the folder and answers what CheckSourced says of it.
func sourcedVerdict(t *testing.T, fsys fstest.MapFS) error {
	t.Helper()
	unit, err := CompileUnit(fsys)
	if err != nil {
		t.Fatal(err)
	}
	return CheckSourced(fsys, unit)
}

func TestAnInstrumentWithNeitherASourceNorACheckByHandFailsNamingItsLayer(t *testing.T) {
	err := sourcedVerdict(t, perCountryFS(sourcelessAct, ""))
	if err == nil {
		t.Fatal("an instrument with no source-url and no checked-by-hand passed")
	}
	if !strings.Contains(err.Error(), `regional/eu.md: instrument "Act A"`) || !strings.Contains(err.Error(), "source-url") {
		t.Errorf("the failure does not name the layer, the instrument and what to add: %v", err)
	}
}

func TestAnInstrumentPassesWithASourceOrACheckByHand(t *testing.T) {
	for name, front := range map[string]string{
		"a source-url":      actA,
		"a check by hand":   "instruments: [{name: Act A, checked-by-hand: 2026-02-20, checked-by: A. Reader}]\n",
		"both, by hand too": "instruments: [{name: Act A, source-url: https://example.org/a, checked-by-hand: 2026-02-20, checked-by: A. Reader}]\n",
	} {
		if err := sourcedVerdict(t, policyFS(country+front)); err != nil {
			t.Errorf("an instrument with %s failed: %v", name, err)
		}
	}
}

// A check by hand names who read the law. A date alone is no reader, so the
// pack does not pass.
func TestACheckByHandWithNoReaderFails(t *testing.T) {
	fsys := policyFS(country + "instruments: [{name: Act A, checked-by-hand: 2026-02-20}]\n")
	unit, err := CompileUnit(fsys)
	if err == nil {
		err = CheckSourced(fsys, unit)
	}
	if err == nil {
		t.Fatal("an instrument checked by hand with no checked-by passed")
	}
}

func TestAWaiverExcusesOnlyTheInstrumentItNames(t *testing.T) {
	fsys := perCountryFS(sourcelessAct, "instruments: [{name: Act B}]\n")
	fsys[UnsourcedWaiverFile] = &fstest.MapFile{Data: []byte("# why\nregional/eu.md | Act A | no official address found; tracked in #1\n")}
	err := sourcedVerdict(t, fsys)
	if err == nil || !strings.Contains(err.Error(), `aa/aa.md: instrument "Act B"`) {
		t.Fatalf("want the unwaived country instrument to fail alone, got %v", err)
	}
	if strings.Contains(err.Error(), "regional/eu.md: instrument") {
		t.Errorf("the waived instrument failed: %v", err)
	}
}

func TestAWaiverThatNamesNoSourcelessInstrumentFails(t *testing.T) {
	for name, line := range map[string]string{
		"an instrument that has a source": "aa.md | Act A | stale",
		"an instrument that is not there": "aa.md | Act Z | gone",
		"a line with no reason":           "aa.md | Act A |",
	} {
		fsys := policyFS(country + actA)
		fsys[UnsourcedWaiverFile] = &fstest.MapFile{Data: []byte(line + "\n")}
		if err := sourcedVerdict(t, fsys); err == nil {
			t.Errorf("a waiver of %s passed", name)
		}
	}
}

func TestAWaiverWhoseReasonNamesNoIssueFails(t *testing.T) {
	fsys := perCountryFS(sourcelessAct, "")
	fsys[UnsourcedWaiverFile] = &fstest.MapFile{Data: []byte("regional/eu.md | Act A | no official address found\n")}
	err := sourcedVerdict(t, fsys)
	if err == nil || !strings.Contains(err.Error(), "#<number>") {
		t.Fatalf("want a waiver with no tracking issue to fail and say what to add, got %v", err)
	}
}
