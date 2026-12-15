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
func Refusal(err error, windowOffer string) (*httperr.DetailedError, bool) {
	switch {
	case errors.Is(err, apperrors.ErrNotFound):
		return &httperr.DetailedError{
			Status: http.StatusNotFound, Code: "connection_not_found",
			Detail: "No connected mailbox for this provider — connect it first.",
		}, true
	case errors.Is(err, capture.ErrWindowInvalid):
		return &httperr.DetailedError{
			Status: http.StatusUnprocessableEntity, Code: "window_invalid",
			Detail: "The window must be one of " + windowOffer + ".",
		}, true
	case errors.Is(err, capture.ErrBackfillFolderUnknown):
		return &httperr.DetailedError{
			Status: http.StatusUnprocessableEntity, Code: "folder_unknown",
			Detail: "A picked folder is not one this mailbox offers. List the folders again and pick from that list.",
		}, true
	case errors.Is(err, capture.ErrBackfillRunning):
		return &httperr.DetailedError{
			Status: http.StatusConflict, Code: "backfill_running",
			Detail: "A backfill is already running for this mailbox.",
		}, true
	case errors.Is(err, capture.ErrWindowNarrowing):
		return &httperr.DetailedError{
			Status: http.StatusConflict, Code: "window_narrowing",
			Detail: "A wider window already ran; the window can only widen.",
		}, true
	case errors.Is(err, capture.ErrBackfillUnsupported):
		return &httperr.DetailedError{
			Status: http.StatusUnprocessableEntity, Code: "connector_unsupported",
			Detail: "This provider cannot enumerate a mailbox backward from a date.",
		}, true
	case errors.Is(err, capture.ErrInternalMailHistoryPreviewChanged):
		return &httperr.DetailedError{
			Status: http.StatusConflict, Code: "internal_mail_preview_changed",
			Detail: "Preview the internal-mail scope again. If it remains unavailable, ask an administrator to review the source.",
		}, true
	case errors.Is(err, apperrors.ErrConflict):
		return &httperr.DetailedError{
			Status: http.StatusConflict, Code: "not_running",
			Detail: "There is no running backfill to cancel.",
		}, true
	}
	return nil, false
}
