// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestAFileRunNamesItsFileRefAndFoldersFromItsSource(t *testing.T) {
	t.Parallel()
	var run BackfillRun
	setFileSource(&run, json.RawMessage(`{"file":"ws/u/ref-9.pst","name":"archive.pst","folders":[11,12]}`))
	if run.FileName == nil || *run.FileName != "archive.pst" {
		t.Errorf("name = %v, want archive.pst", run.FileName)
	}
	if run.FileRef == nil || *run.FileRef != "ref-9" {
		t.Errorf("ref = %v, want ref-9", run.FileRef)
	}
	if len(run.FolderIDs) != 2 || run.FolderIDs[0] != "11" || run.FolderIDs[1] != "12" {
		t.Errorf("folders = %v, want [11 12]", run.FolderIDs)
	}
	for _, source := range []string{`not json`, ``} {
		var none BackfillRun
		setFileSource(&none, json.RawMessage(source))
		if none.FileName != nil || none.FileRef != nil {
			t.Errorf("source %q gave a name or ref, want none", source)
		}
	}
}

func TestAFileRunReadsThroughTheFilePagerWithItsOwnSource(t *testing.T) {
	t.Parallel()
	var gotSource json.RawMessage
	var gotToken string
	r := (&Registry{}).WithFilePager(func(_ context.Context, _ connector.Auth, source json.RawMessage, _ time.Time, token string, _ connector.Sink) (connector.BackfillPageResult, error) {
		gotSource, gotToken = source, token
		return connector.BackfillPageResult{}, nil
	})
	read, ok := r.readerOf(nil, nil, []byte(`{"file":"k"}`))
	if !ok {
		t.Fatal("a file run with a pager must have a reader")
	}
	if _, err := read(context.Background(), connector.Auth{}, time.Time{}, "2.5", nil); err != nil {
		t.Fatalf("page: %v", err)
	}
	if string(gotSource) != `{"file":"k"}` || gotToken != "2.5" {
		t.Errorf("pager saw source %s token %q", gotSource, gotToken)
	}
}

func TestAFileRunWithoutAPagerHasNoReader(t *testing.T) {
	t.Parallel()
	if _, ok := (&Registry{}).readerOf(nil, nil, []byte(`{}`)); ok {
		t.Error("a file run with no pager must end as unsupported")
	}
}
