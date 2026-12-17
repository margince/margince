// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/modules/ai"
)

// committedRecordDir is where the lane writes the records the runtime grades
// bindings by, relative to this package.
const committedRecordDir = "records"

// validateTaskThinking refuses a THINKING= run whose record could pass for a
// certification, or whose answers could come from another level. The record key,
// the resume key and STALE_ONLY all name a binding. A binding names no task level,
// so each of the three would take one level's run for another's.
func validateTaskThinking(cfg RunnerConfig) error {
	level := cfg.TaskThinking
	switch {
	case level == "":
		return nil
	case !slices.Contains(ai.TaskThinkingLevels, level):
		return fmt.Errorf("THINKING=%q is not one of %s", level, strings.Join(ai.TaskThinkingLevels, " | "))
	case sameDir(cfg.RecordDir, committedRecordDir):
		return errors.New("THINKING= measures a setting no binding names, so its record cannot go into records/; " +
			"name another directory with MARGINCE_AICERT_RECORD_DIR (make e2e-ai does)")
	case cfg.ResumeDir != "":
		return errors.New("THINKING= with the resume journal would replay answers given at another level; pass RESUME=")
	case cfg.StaleOnly:
		return errors.New("THINKING= with STALE_ONLY would skip on a record of another level; pass STALE_ONLY=0")
	}
	return nil
}

// sameDir says two paths name one directory, however each is spelled: relative
// or absolute, with or without a link on the way.
func sameDir(a, b string) bool {
	return canonicalDir(a) == canonicalDir(b)
}

func canonicalDir(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return filepath.Clean(dir)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}
