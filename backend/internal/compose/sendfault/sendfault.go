// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package sendfault reads capture's answer about a send credential for the
// dispatcher. A fact about the deployment parks the delivery. Any other error
// is a failure to get an answer, and the send tries again.
package sendfault

import (
	"errors"
	"fmt"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// Translate wraps each deployment fact in the comms sentinel that parks it,
// keeping capture's cause. Any other error passes unchanged.
func Translate(err error) error {
	switch {
	case errors.Is(err, capture.ErrNoConnection):
		return fmt.Errorf("%w: %w", comms.ErrNoMailbox, err)
	case errors.Is(err, capture.ErrConnectorCannotSend), errors.As(err, new(*capture.SharedReplyUnsupportedError)):
		return fmt.Errorf("%w: %w", comms.ErrCannotSend, err)
	case errors.As(err, new(*connector.CaptureOnlyConversationError)):
		return fmt.Errorf("%w: %w", comms.ErrColleaguesChat, err)
	case errors.Is(err, capture.ErrBusinessReplyWindowClosed):
		return fmt.Errorf("%w: %w", comms.ErrReplyWindowClosed, err)
	case errors.Is(err, capture.ErrConnectorNotConfigured):
		return fmt.Errorf("%w: %w", comms.ErrProviderNotConfigured, err)
	case errors.Is(err, capture.ErrSharedReplyRefused):
		return fmt.Errorf("%w: %w", comms.ErrNotMailboxReader, err)
	}
	return err
}
