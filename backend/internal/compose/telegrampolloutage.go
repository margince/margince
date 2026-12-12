// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"time"

	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const (
	// telegramOutageSnoozeWindow is how long a poll waits out a Telegram outage
	// before it counts as failed. Telegram's short daily outage fits inside it.
	// An outage that outlives it spends the attempts, so a real one still alerts.
	telegramOutageSnoozeWindow = 15 * time.Minute
	// telegramOutageSnoozeWait is one wait, the dispatcher's own cadence.
	telegramOutageSnoozeWait = 30 * time.Second
)

// telegramOutageSnooze says whether a poll that met an outage is put back for
// later. A snooze is not an attempt, so a short outage spends none of the three.
// The cursor has not moved, so waiting loses nothing.
func telegramOutageSnooze(err error, enqueuedAt, now time.Time) (time.Duration, bool) {
	if !errors.Is(err, connector.ErrUnreachable) || now.Sub(enqueuedAt) >= telegramOutageSnoozeWindow {
		return 0, false
	}
	return telegramOutageSnoozeWait, true
}

// pollFailed answers a poll Telegram did not serve. A young outage snoozes, and
// anything else goes to answerPollFailure for its one disposition. The caller
// passes the result through jobs.FaultContext, which keeps a snooze as it is.
func (w *telegramPollWorker) pollFailed(wsCtx context.Context, job *river.Job[TelegramPollArgs],
	target capture.ChannelPollTarget, token string, err error,
) error {
	if wait, snooze := telegramOutageSnooze(err, job.CreatedAt, w.now()); snooze {
		w.log.WarnContext(wsCtx, "telegram_poll: Telegram is unreachable; waiting before polling again",
			"connection", target.ID.String(), "retry_in", wait.String(), "err", err)
		return river.JobSnooze(wait)
	}
	return w.answerPollFailure(wsCtx, target, token, err)
}
