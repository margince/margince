// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package telegram

import (
	"net/http"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/retryafter"
)

// maxRetryAfter caps the throttle interval this package reports. The send path
// snoozes a delivery for that long, so one hostile response must not take a
// message out of circulation past its retry ladder.
const maxRetryAfter = 5 * time.Minute

// retryAfterOf reads how long Telegram says to wait, from the envelope first and
// else from the Retry-After header. Zero means neither named an interval, and
// the caller falls back to its own backoff.
func retryAfterOf(resp *http.Response, env envelope) time.Duration {
	if seconds := env.Parameters.RetryAfter; seconds > 0 {
		return min(time.Duration(seconds)*time.Second, maxRetryAfter)
	}
	return min(retryafter.Of(resp), maxRetryAfter)
}
