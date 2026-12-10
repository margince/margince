// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package historyfile

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/clocktest"
)

func TestSweepTempRemovesOnlyOldCopiesOfOurs(t *testing.T) {
	dir := t.TempDir()
	old, fresh, other := "margince-history-old.pst", "margince-history-new.pst", "unrelated.pst"
	for _, name := range []string{old, fresh, other} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	now := clocktest.Now(t)
	for name, at := range map[string]time.Time{old: now.Add(-2 * staleTempAge), other: now.Add(-2 * staleTempAge), fresh: now} {
		if err := os.Chtimes(filepath.Join(dir, name), at, at); err != nil {
			t.Fatal(err)
		}
	}
	sweepTemp(dir, now)
	for name, want := range map[string]bool{old: false, fresh: true, other: true} {
		_, err := os.Stat(filepath.Join(dir, name))
		if got := err == nil; got != want {
			t.Errorf("%s present = %v, want %v", name, got, want)
		}
	}
}
