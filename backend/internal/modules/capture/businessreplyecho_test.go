// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const echoThread = "telegram:biz:880001:990001"

var echoAt = time.Date(2026, 7, 28, 9, 0, 0, 0, time.UTC)

// echoSeam answers as comms and activities would: the reply it found, or that a send is still out.
type echoSeam struct {
	reply                    ids.ActivityID
	inFlight                 bool
	seat                     ids.UUID
	conversation, sent, body string
	copiedAt                 time.Time
}

func (e *echoSeam) echo(_ context.Context, _ pgx.Tx, seat ids.UUID, _, conversation, sent, body string, copiedAt time.Time,
	_ connector.NaturalKey,
) (ids.ActivityID, bool, error) {
	e.seat, e.conversation, e.sent, e.body, e.copiedAt = seat, conversation, sent, body, copiedAt
	return e.reply, e.inFlight, nil
}

func outboundEcho(ctx context.Context, thread string) context.Context {
	msg := connector.ChatMessage{Direction: connector.DirectionOutbound, IdempotencyKey: "5021", Body: "Yes, until noon.", OccurredAt: echoAt}
	return withBusinessEcho(ctx, connector.ChatBinding{Provider: "telegram"}, msg, thread)
}

func TestTheAccountsCopyOfASentReplyFilesOntoThatReply(t *testing.T) {
	seat, reply := ids.NewV7(), ids.New[ids.ActivityKind]()
	seam := &echoSeam{reply: reply}
	sink := (&Sink{}).WithBusinessReplyEcho(seam.echo)
	ctx := outboundEcho(withChatSeat(context.Background(), seat), echoThread)
	if err := sink.adoptBusinessReplyEchoTx(ctx, nil, connector.NormalizedRecord{}); err != nil {
		t.Fatal(err)
	}
	if adoptedBusinessReply(ctx) != reply || seam.seat != seat || seam.conversation != "990001" || seam.sent != "5021" || seam.body != "Yes, until noon." || !seam.copiedAt.Equal(echoAt) {
		t.Fatalf("adopted %s for seat %s conversation %q message %q %q", adoptedBusinessReply(ctx), seam.seat, seam.conversation, seam.sent, seam.body)
	}
}

func TestACopyWhileAReplyIsStillSendingWaits(t *testing.T) {
	sink := (&Sink{}).WithBusinessReplyEcho((&echoSeam{inFlight: true}).echo)
	ctx := outboundEcho(withChatSeat(context.Background(), ids.NewV7()), echoThread)
	if err := sink.adoptBusinessReplyEchoTx(ctx, nil, connector.NormalizedRecord{}); !errors.Is(err, ErrBusinessReplyInFlight) {
		t.Fatalf("adopt = %v, want the copy deferred", err)
	}
}

func TestOnlyAnOutboundBusinessMessageIsAskedAbout(t *testing.T) {
	seam := &echoSeam{reply: ids.New[ids.ActivityKind]()}
	sink := (&Sink{}).WithBusinessReplyEcho(seam.echo)
	seat := withChatSeat(context.Background(), ids.NewV7())
	inbound := withBusinessEcho(seat, connector.ChatBinding{Provider: "telegram"},
		connector.ChatMessage{Direction: connector.DirectionInbound, IdempotencyKey: "5021"}, echoThread)
	for name, ctx := range map[string]context.Context{
		"bot thread": outboundEcho(seat, "telegram:42:990001"),
		"inbound":    inbound,
		"seatless":   outboundEcho(context.Background(), echoThread),
	} {
		if err := sink.adoptBusinessReplyEchoTx(ctx, nil, connector.NormalizedRecord{}); err != nil || seam.sent != "" || !adoptedBusinessReply(ctx).IsZero() {
			t.Errorf("%s: asked about %q (%v)", name, seam.sent, err)
		}
	}
}
