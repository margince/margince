// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// credentialSender is the channel provider boundary, recording the credential each message went out with.
type credentialSender struct{ sentWith []string }

func (c *credentialSender) SendMessage(_ context.Context, auth connector.Auth, _ connector.ChannelMessage) (connector.SendReceipt, error) {
	c.sentWith = append(c.sentWith, string(auth))
	return connector.SendReceipt{ProviderMessageID: channelReceiptID}, nil
}

// businessResolver sends as a linked account and records which one it was asked for.
type businessResolver struct {
	fakeResolver
	asked ids.UUID
	reply ids.ActivityID
}

func (b *businessResolver) ResolveBusinessChannel(_ context.Context, _ ids.UserID, _ string, seat ids.UUID, reply ids.ActivityID) (connector.MessageSender, connector.Auth, error) {
	b.asked, b.reply = seat, reply
	return b.channel, connector.Auth("account-link"), nil
}

func sendThrough(t *testing.T, d *Dispatcher, del Delivery) {
	t.Helper()
	seam, err := d.channelSeam(context.Background(), del)
	if err != nil {
		t.Fatal(err)
	}
	direct := func(ctx context.Context, send func(context.Context) (connector.SendReceipt, error)) (connector.SendReceipt, error) {
		return send(ctx)
	}
	if _, err := seam.transmit(context.Background(), nil, direct); err != nil {
		t.Fatal(err)
	}
}

func TestAReplyNamingAnAccountGoesOutAsThatAccount(t *testing.T) {
	seat, reply := ids.NewV7(), ids.New[ids.ActivityKind]()
	wire := &credentialSender{}
	res := &businessResolver{channel: wire}
	d := &Dispatcher{resolver: res}
	sendThrough(t, d, Delivery{Provider: "telegram", ConnectionID: &seat, ActivityID: reply})
	sendThrough(t, d, Delivery{Provider: "telegram"})
	if res.asked != seat || res.reply != reply || len(wire.sentWith) != 2 || wire.sentWith[0] != "account-link" || wire.sentWith[1] != "bot-token" {
		t.Fatalf("sent with %q for account %s reply %s, want the account's link for %s and then the bot", wire.sentWith, res.asked, res.reply, seat)
	}
}

func TestAnInstallationThatSendsAsNoAccountParksTheReply(t *testing.T) {
	seat := ids.NewV7()
	d := &Dispatcher{resolver: fakeResolver{channel: &credentialSender{}}}
	_, err := d.channelSeam(context.Background(), Delivery{Provider: "telegram", ConnectionID: &seat})
	if !errors.Is(err, ErrCannotSend) {
		t.Fatalf("resolve = %v, want ErrCannotSend rather than the bot", err)
	}
}
