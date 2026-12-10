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

func TestAFileRunNamesItsFileFromItsSource(t *testing.T) {
	t.Parallel()
	if got := fileNameOf(json.RawMessage(`{"file":"k.pst","name":"archive.pst"}`)); got == nil || *got != "archive.pst" {
		t.Errorf("name = %v, want archive.pst", got)
	}
	for _, source := range []string{`{"file":"k.pst"}`, `not json`, ``} {
		if got := fileNameOf(json.RawMessage(source)); got != nil {
			t.Errorf("source %q gave a name %q, want none", source, *got)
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
