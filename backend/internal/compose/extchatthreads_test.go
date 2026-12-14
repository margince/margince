// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/pkg/extension"
)

func TestAJobTickCannotListChatThreads(t *testing.T) {
	_, err := extensionCore{unit: "chat-unit", unattended: true}.ChatThreads().List(context.Background(), extension.ChatThreadQuery{Provider: "teams", Channel: "TEAM/CHANNEL"})
	if !errors.Is(err, extension.ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
}
