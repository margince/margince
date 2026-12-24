// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package backfillwire_test

import (
	"testing"

	"github.com/margince/margince/backend/internal/compose/backfillwire"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/capture"
)

func TestCourseReportsARestartedScanAndARetryApart(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name                   string
		run                    capture.BackfillRun
		wantRestarts, wantTrys int
	}{
		{"a restarted scan", capture.BackfillRun{WindowRestarts: 1, RetryAttempts: 1}, 1, 1},
		{"a retried page", capture.BackfillRun{RetryAttempts: 2}, 0, 2},
		{"a run that never stumbled", capture.BackfillRun{}, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var st commonapi.BackfillStatus
			backfillwire.Course(&st, &tc.run)
			if st.WindowRestarts == nil || *st.WindowRestarts != tc.wantRestarts {
				t.Errorf("window_restarts = %v, want %d", st.WindowRestarts, tc.wantRestarts)
			}
			if st.RetryAttempts == nil || *st.RetryAttempts != tc.wantTrys {
				t.Errorf("retry_attempts = %v, want %d", st.RetryAttempts, tc.wantTrys)
			}
		})
	}
}

func TestStatusNamesTheStoredFileOnlyForAFileRun(t *testing.T) {
	t.Parallel()
	ref := "018f3a1b-0000-7000-8000-000000000001"
	file := backfillwire.Status(&capture.BackfillRun{FileRef: &ref, FolderIDs: []string{"11", "12"}}, "")
	if file.FileRef == nil || *file.FileRef != ref {
		t.Errorf("file_ref = %v, want %s", file.FileRef, ref)
	}
	if file.FolderIds == nil || len(*file.FolderIds) != 2 {
		t.Errorf("folder_ids = %v, want the two folders", file.FolderIds)
	}
	window := backfillwire.Status(&capture.BackfillRun{WindowMonths: 6}, "6m")
	if window.FileRef != nil || window.FolderIds != nil {
		t.Errorf("a window run names file %v and folders %v, want neither", window.FileRef, window.FolderIds)
	}
}
