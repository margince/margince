// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sendfault

import (
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestOnlyTheDeploymentFactsPark(t *testing.T) {
	transient := errors.New("keyvault timed out")
	for _, tc := range []struct{ from, want error }{
		{capture.ErrNoConnection, comms.ErrNoMailbox},
		{capture.ErrConnectorCannotSend, comms.ErrCannotSend},
		{&capture.SharedReplyUnsupportedError{}, comms.ErrCannotSend},
		{&connector.CaptureOnlyConversationError{Provider: "whatsapp"}, comms.ErrColleaguesChat},
		{capture.ErrBusinessReplyWindowClosed, comms.ErrReplyWindowClosed},
		{capture.ErrConnectorNotConfigured, comms.ErrProviderNotConfigured},
		{capture.ErrSharedReplyRefused, comms.ErrNotMailboxReader},
		{capture.ErrChannelConnectionAmbiguous, capture.ErrChannelConnectionAmbiguous},
		{transient, transient},
	} {
		got := Translate(tc.from)
		if !errors.Is(got, tc.want) || !errors.Is(got, tc.from) {
			t.Errorf("Translate(%v) = %v, want %v carrying its cause", tc.from, got, tc.want)
		}
	}
	if Translate(nil) != nil {
		t.Error("an answer was read as a fault")
	}
}
