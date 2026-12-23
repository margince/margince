// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A fixture that mixes frozen service time and the database clock can cross a threshold as it ages.

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// databaseClockArithmetic finds a fixture leaning on the database's clock.
var databaseClockArithmetic = regexp.MustCompile(`now\(\)\s*[-+]\s*interval`)

// frozenClockFixture finds a file that pins the clock its services read.
var frozenClockFixture = regexp.MustCompile(`(?i)fixedNow|func\(\) time\.Time \{ return`)

// gateOwnFile is this file, excluded below.
const gateOwnFile = "fixtureclock_integration_test.go"

func TestAFrozenClockFixtureDoesNotSeedAgainstTheDatabaseClock(t *testing.T) {
	t.Parallel()
	var frozen int
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, "_test.go") || path == gateOwnFile {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// A direct clocktest.Now call reads the clock on every invocation.
		text := strings.ReplaceAll(string(source), "func() time.Time { return clocktest.Now(t) }", "")
		if !frozenClockFixture.MatchString(text) {
			return nil
		}
		frozen++
		for _, offending := range databaseClockArithmetic.FindAllString(text, -1) {
			t.Errorf("%s freezes the clock its services read and then seeds with %q: "+
				"those are two clocks, and the distance between them grows by a day "+
				"every day this suite is not run. Pass the timestamp as a parameter, "+
				"derived from the frozen value (viewfixture.FixedNow).",
				path, strings.TrimSpace(offending))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking integration fixtures: %v", err)
	}
	if frozen == 0 {
		t.Fatal("no suite here freezes a clock, so this gate matched nothing — " +
			"the detector is broken rather than the tree being clean")
	}
}
