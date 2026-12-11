// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package historyfile

import (
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// staleTempAge is how old a local copy of a data file must be before it is a
// dead worker's. Generous, so a sibling process still reading one keeps it.
const staleTempAge = 24 * time.Hour

// sweepTemp removes the local copies a crashed worker left in dir. The pager
// removes its own copy when it evicts one, so nothing else ever does.
func sweepTemp(dir string, now time.Time) {
	names, err := filepath.Glob(filepath.Join(dir, tempPattern))
	if err != nil {
		return
	}
	for _, name := range names {
		info, err := os.Stat(name)
		if err != nil || !info.Mode().IsRegular() || now.Sub(info.ModTime()) < staleTempAge {
			continue
		}
		if err := os.Remove(name); err != nil {
			slog.Debug("removing a stale data file copy failed", "err", err)
		}
	}
}
