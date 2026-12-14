// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatwire

import (
	"context"

	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
)

// ReviewedWriter requires the expected audience alongside shared provider writes.
type ReviewedWriter interface {
	PostReviewed(context.Context, string, messaging.ChannelText, string, string, string) (Posted, error)
	UpdateReviewed(context.Context, string, string, messaging.ChannelText, string) error
}
