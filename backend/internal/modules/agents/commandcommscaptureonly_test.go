// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

func TestAReplyIntoABusinessAccountsChatIsRefusedBeforeItIsStaged(t *testing.T) {
	id := ids.NewV7()
	reply := func(provider, threadKey string) error {
		fields := `{"kind":"message","channel_provider":"` + provider + `","thread_key":"` + threadKey + `"}`
		call := NewSendMessageCall(oneRecord(datasource.EntityActivity, id, fields, 1),
			channelProviderSet{"telegram": true, "whatsapp": true}, nil, SendMessageCommand{ActivityID: id, Body: "hello"})
		return call.Guards(context.Background())
	}

	var needsHuman *connector.BusinessReplyRefusedError
	if err := reply("telegram", "telegram:biz:880001:990001"); !errors.As(err, &needsHuman) || needsHuman.Reason != connector.BusinessReplyNeedsHuman {
		t.Fatalf("an agent's reply into a Telegram Business chat is refused with %v, want the needs-a-human refusal", err)
	}
	if err := reply("whatsapp", "whatsapp:biz:880001:990001"); !errors.As(err, &needsHuman) || needsHuman.Reason != connector.BusinessReplyNeedsHuman {
		t.Fatalf("an agent's reply into a WhatsApp business chat is refused with %v, want the needs-a-human refusal", err)
	}
	var readOnly *connector.CaptureOnlyConversationError
	if err := reply("whatsapp", "biz:880001:990001:42"); !errors.As(err, &readOnly) {
		t.Fatalf("a reply into a retained WhatsApp forward is refused with %v, want the capture-only conversation error", err)
	}
	if err := reply("telegram", "telegram:42:990001"); err != nil {
		t.Fatalf("a reply on the bot's own thread is refused: %v", err)
	}
}
