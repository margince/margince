// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
)

// A failing draft purge still lets the screenshot purge run, and the job still
// reports the failure so River retries it.
func TestAFailingDraftPurgeStillDeletesHeldScreenshots(t *testing.T) {
	screenshotPurges := 0
	worker := &mailDraftRetentionWorker{
		purgeDrafts: func(context.Context, int) (int, error) {
			return 0, errors.New("draft purge failed")
		},
		purgeScreenshots: func(_ context.Context, limit int) (int, error) {
			screenshotPurges++
			return limit, nil
		},
		log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	if err := worker.Work(context.Background(), nil); err == nil {
		t.Error("the job hid the draft purge's failure")
	}
	if screenshotPurges != 1 {
		t.Errorf("screenshot purge ran %d times, want 1", screenshotPurges)
	}
}
