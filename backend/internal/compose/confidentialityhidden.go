// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture"
)

// hiddenMailWait is how long a released question waits before it is claimed
// again. The claim itself skips hidden mail until the mail returns.
const hiddenMailWait = 10 * time.Minute

// releaseIfHidden stops a claimed thread whose first mail was hidden after the
// claim, before any model sees it. It refunds the attempt and returns true.
// A failed check also releases the thread, so a fault never sends hidden mail.
func (e *ConfidentialityVerdictEngine) releaseIfHidden(ctx context.Context, row capture.PendingThread) bool {
	hidden, err := e.threads.FirstMailHidden(ctx, row)
	if err == nil && !hidden {
		return false
	}
	if err != nil {
		e.log.WarnContext(ctx, "confidentiality verdict: checking a thread's mail failed", "thread", row.ID.String(), "err", err)
	}
	if deferErr := e.threads.Defer(ctx, row, hiddenMailWait, "", true); deferErr != nil {
		e.log.WarnContext(ctx, "confidentiality verdict: releasing a hidden thread failed", "thread", row.ID.String(), "err", deferErr)
	}
	return true
}
