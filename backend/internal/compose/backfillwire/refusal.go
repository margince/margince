// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package backfillwire

import (
	"errors"
	"net/http"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

// Refusal maps a backfill failure the caller can act on onto its problem
// response. The second result is false for a failure that is the server's own.
// The window offer and the unsupported-provider code come from the caller.
func Refusal(err error, windowOffer, unsupportedCode string) (*httperr.DetailedError, bool) {
	unprocessable := func(code, detail string) (*httperr.DetailedError, bool) {
		return &httperr.DetailedError{Status: http.StatusUnprocessableEntity, Code: code, Detail: detail}, true
	}
	conflict := func(code, detail string) (*httperr.DetailedError, bool) {
		return &httperr.DetailedError{Status: http.StatusConflict, Code: code, Detail: detail}, true
	}
	switch {
	case errors.Is(err, apperrors.ErrNotFound):
		return &httperr.DetailedError{
			Status: http.StatusNotFound, Code: "connection_not_found",
			Detail: "No connected mailbox for this provider — connect it first.",
		}, true
	case errors.Is(err, capture.ErrWindowInvalid):
		return unprocessable("window_invalid", "The window must be one of "+windowOffer+".")
	case errors.Is(err, capture.ErrBackfillFolderUnknown):
		return unprocessable("folder_unknown", "A picked folder is not one this mailbox offers. List the folders again and pick from that list.")
	case errors.Is(err, capture.ErrBackfillRunning):
		return conflict("backfill_running", "A backfill is already running for this mailbox.")
	case errors.Is(err, capture.ErrWindowNarrowing):
		return conflict("window_narrowing", "A wider window already ran; the window can only widen.")
	case errors.Is(err, capture.ErrBackfillUnsupported):
		return unprocessable(unsupportedCode, "This provider cannot enumerate a mailbox backward from a date.")
	case errors.Is(err, capture.ErrInternalMailHistoryPreviewChanged):
		return conflict("internal_mail_preview_changed", "Preview the internal-mail scope again. If it remains unavailable, ask an administrator to review the source.")
	case errors.Is(err, apperrors.ErrConflict):
		return conflict("not_running", "There is no running backfill to cancel.")
	}
	return nil, false
}
