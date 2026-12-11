// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// What the sweep does to an uploaded history file and its index, judged by the
// runs that name the file.

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/platform/storedobjects"
)

// A history file is kept while a run can still read it, on both of its keys.
//
// The index sits beside the data file and no run names it, so it is judged by the
// file it describes. A run that ended on an error keeps its page and a start again
// continues it, so only an error with no page, a finished run or no run at all
// leaves the file to the reaper.
func TestTheSweepJudgesAHistoryFileAndItsIndexByTheRunsThatNameTheFile(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, status, cursor string
		kept                 bool
	}{
		{name: "no run started", kept: false},
		{name: "a queued run", status: "queued", kept: true},
		{name: "a running run", status: "running", kept: true},
		{name: "an error that kept its page", status: "error", cursor: `{"page":2}`, kept: true},
		{name: "an error with no page", status: "error", kept: false},
		{name: "a finished run", status: "done", kept: false},
		{name: "a cancelled run", status: "cancelled", kept: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := integration.Setup(t)
			blob := newReapBlobstore()
			file := "ws/history-file/member/ref.pst"
			index := "ws/history-file/member/ref.json"
			for _, key := range []string{file, index} {
				orphanedObjectOfKind(t, e, blob, key, storedobjects.KindHistoryFile)
			}
			if tc.status != "" {
				e.WsExec(t, `
					WITH conn AS (
					  INSERT INTO capture_connection (user_id, provider, status, credential_ref)
					  VALUES ($1, 'gmail', 'connected', 'vault:test')
					  RETURNING id)
					INSERT INTO capture_backfill (connection_id, after_date, status, cursor, source)
					SELECT conn.id, DATE '2025-07-01', $2, NULLIF($3, '')::jsonb, jsonb_build_object('file', $4::text) FROM conn`,
					e.Rep1, tc.status, tc.cursor, file)
			}
			if err := reapWorkerOver(e, blob).reap(context.Background(), unbudgeted); err != nil {
				t.Fatalf("the sweep: %v", err)
			}
			for _, key := range []string{file, index} {
				if blob.deleted[key] == tc.kept {
					t.Errorf("%s: %s deleted = %v, want %v", tc.name, key, blob.deleted[key], !tc.kept)
				}
			}
		})
	}
}
