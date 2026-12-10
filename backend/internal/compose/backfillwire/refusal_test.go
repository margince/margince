// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package backfillwire_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/backfillwire"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

func TestRefusalMapsEachCallerActionableFailureToItsProblem(t *testing.T) {
	t.Parallel()
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{apperrors.ErrNotFound, http.StatusNotFound, "connection_not_found"},
		{capture.ErrWindowInvalid, http.StatusUnprocessableEntity, "window_invalid"},
		{capture.ErrBackfillFolderUnknown, http.StatusUnprocessableEntity, "folder_unknown"},
		{capture.ErrBackfillRunning, http.StatusConflict, "backfill_running"},
		{capture.ErrWindowNarrowing, http.StatusConflict, "window_narrowing"},
		{capture.ErrBackfillUnsupported, http.StatusUnprocessableEntity, "connector_unsupported"},
		{capture.ErrInternalMailHistoryPreviewChanged, http.StatusConflict, "internal_mail_preview_changed"},
		{apperrors.ErrConflict, http.StatusConflict, "not_running"},
	}
	for _, tc := range cases {
		got, ok := backfillwire.Refusal(fmt.Errorf("wrapped: %w", tc.err), "30, 90")
		if !ok || got.Status != tc.status || got.Code != tc.code {
			t.Errorf("%v: got %+v ok=%v, want %d %s", tc.err, got, ok, tc.status, tc.code)
		}
	}
	got, _ := backfillwire.Refusal(capture.ErrWindowInvalid, "30, 90")
	if !strings.Contains(got.Detail, "30, 90") {
		t.Errorf("detail %q lacks the offered windows", got.Detail)
	}
	if got, ok := backfillwire.Refusal(errors.New("disk on fire"), ""); ok || got != nil {
		t.Errorf("an unknown failure must stay the server's own, got %+v", got)
	}
}
