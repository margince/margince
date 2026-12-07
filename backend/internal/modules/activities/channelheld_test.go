// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// A held channel reply thaws into the reply its rep wrote, field for field, so
// Send anyway sends the words the review showed.
func TestAHeldChannelReplyThawsIntoTheReplyItFroze(t *testing.T) {
	in := SendMessageInput{
		Body:             "Our spring offer",
		AttachmentIDs:    []ids.UUID{ids.NewV7()},
		ConsentPurpose:   "marketing_email",
		Context:          commsauthz.Category("marketing"),
		MarketingPurpose: "newsletter",
		OperatorReason:   "asked at the fair",
		Evidence:         commsauthz.Evidence{DealID: ids.NewV7()},
	}
	raw, err := json.Marshal(freezeChannelReply(outboundChannelMessage{in: in, provider: "telegram"}))
	if err != nil {
		t.Fatal(err)
	}
	var frozen scheduledPayload
	if err := json.Unmarshal(raw, &frozen); err != nil {
		t.Fatal(err)
	}
	if frozen.ChannelProvider != "telegram" || frozen.Subject != "" || frozen.Recipients == nil {
		t.Fatalf("frozen as %+v, want the provider, no subject and an empty recipient list", frozen)
	}
	out, err := frozen.thawChannel()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out, in) {
		t.Fatalf("thawed %+v, want %+v", out, in)
	}
}

// A mail-only path pointed at a held channel reply refuses it by name rather
// than reading it as mail.
func TestAMailReplayOfAHeldChannelReplyIsRefused(t *testing.T) {
	_, _, err := claimedSend{Version: payloadVersionChannel}.replay()
	if !errors.Is(err, errHeldChannelReply) {
		t.Fatalf("replay answered %v, want errHeldChannelReply", err)
	}
}

// A correction keeps the shape of the held message: a mail needs a subject,
// and a channel reply takes none.
func TestACorrectionKeepsTheShapeOfTheHeldMessage(t *testing.T) {
	body := commsauthz.WordingCorrection{Body: "Thank you!"}
	if err := correctionFitsShape(body, "", true); err != nil {
		t.Fatalf("a channel reply's body-only correction was refused: %v", err)
	}
	if err := correctionFitsShape(body, "", false); err == nil {
		t.Fatal("a mail correction with no subject was accepted")
	}
	withSubject := commsauthz.WordingCorrection{Subject: "Hello", Body: "Thank you!"}
	if err := correctionFitsShape(withSubject, "", true); err == nil {
		t.Fatal("a channel reply took a subject")
	}
}
