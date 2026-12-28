// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sharedmailboxhttp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/costestimate"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// History starts a shared mailbox's history import on the personal import's
// scheduler and answers it the way the personal start does.
type History struct {
	Registry *capture.Registry
	// Months maps the wire window onto months; false for a window not offered.
	Months func(window string) (int, bool)
	// Schedule runs one start with the enqueue that schedules its pager.
	Schedule func(context.Context, func(context.Context, capture.EnqueueBackfill) (capture.BackfillRun, error)) (capture.BackfillRun, error)
	// Refuse answers a start that opened no run.
	Refuse func(http.ResponseWriter, *http.Request, error)
	// Accepted renders a queued run.
	Accepted func(*capture.BackfillRun) commonapi.BackfillStatus
	// Estimator projects the AI cost of reading a message count; nil leaves a
	// preview with the count alone.
	Estimator interface {
		EstimateBackfill(context.Context, capture.Mailbox, ids.UserID, int64, int) (costestimate.BackfillCost, error)
	}
	Log *slog.Logger
}

// Start queues the import for one window.
func (h History) Start(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req connectorsapi.SharedMailboxHistoryImportRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	months, ok := h.Months(string(req.Window))
	if !ok {
		h.Refuse(w, r, capture.ErrWindowInvalid)
		return
	}
	// A failed count starts the import without a progress denominator, as a
	// member's start does.
	counted, err := h.Registry.EstimateSharedBackfill(r.Context(), ids.UUID(id), months)
	if err != nil {
		h.Log.WarnContext(r.Context(), "shared history import: window count", "err", err)
	}
	run, err := h.Schedule(r.Context(), func(ctx context.Context, enqueue capture.EnqueueBackfill) (capture.BackfillRun, error) {
		return h.Registry.StartSharedBackfill(ctx, ids.UUID(id), months, counted.BackfillEstimate, enqueue)
	})
	h.answer(w, r, err, func(context.Context) { httperr.WriteJSON(w, http.StatusAccepted, h.Accepted(&run)) })
}

// Preview answers the scope and the AI cost of a window before it is started.
func (h History) Preview(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req connectorsapi.SharedMailboxHistoryImportRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	months, ok := h.Months(string(req.Window))
	if !ok {
		h.Refuse(w, r, capture.ErrWindowInvalid)
		return
	}
	counted, err := h.Registry.EstimateSharedBackfill(r.Context(), ids.UUID(id), months)
	h.answer(w, r, err, func(ctx context.Context) {
		preview := commonapi.BackfillPreview{
			Window:            commonapi.BackfillPreviewWindow(req.Window),
			EstimatedMessages: counted.Messages,
			ComputedAt:        time.Now().UTC(),
			AfterDate:         &types.Date{Time: counted.AfterDate},
			Folders:           costestimate.FolderCounts(counted.Folders),
		}
		if counted.Floor {
			floor := true
			preview.EstimateIsFloor = &floor
		}
		// Cost is advisory: a failed projection leaves the count alone.
		if h.Estimator != nil {
			cost, err := h.Estimator.EstimateBackfill(ctx, capture.Mailbox{ID: ids.UUID(id)}, ids.UserID{}, int64(counted.Messages), months)
			if err != nil {
				h.Log.ErrorContext(ctx, "shared history preview cost estimate", "err", err)
			} else {
				cost.ApplyTo(&preview)
			}
		}
		httperr.WriteJSON(w, http.StatusOK, preview)
	})
}

// answer writes a failure, or runs ok.
func (h History) answer(w http.ResponseWriter, r *http.Request, err error, ok func(context.Context)) {
	switch {
	case errors.Is(err, apperrors.ErrPermissionDenied):
		httperr.Write(w, r, err)
	case err != nil:
		h.Refuse(w, r, err)
	default:
		ok(r.Context())
	}
}
