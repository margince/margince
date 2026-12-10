// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package historyfile

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSweepTempRemovesOnlyOldCopiesOfOurs(t *testing.T) {
	dir := t.TempDir()
	old, fresh, other := "margince-history-old.pst", "margince-history-new.pst", "unrelated.pst"
	for _, name := range []string{old, fresh, other} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	aged := time.Now().Add(-2 * staleTempAge)
	for _, name := range []string{old, other} {
		if err := os.Chtimes(filepath.Join(dir, name), aged, aged); err != nil {
			t.Fatal(err)
		}
	}
	sweepTemp(dir, time.Now())
	for name, want := range map[string]bool{old: false, fresh: true, other: true} {
		_, err := os.Stat(filepath.Join(dir, name))
		if got := err == nil; got != want {
			t.Errorf("%s present = %v, want %v", name, got, want)
		}
	}
}
