// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package whatsappedge is the edge that Meta's WhatsApp Business webhook reaches.
// It answers the subscription check and verifies each delivery's signature.
// It stores every message of a connected number once and queues its ingest job.
// It marks a reply whose status says Meta could not deliver it. All of that
// happens in the request, without a call to Meta. Filing the stored items is a
// later job's work.
package whatsappedge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"

	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose/chatedge"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// Endpoints answers the live numbers with the secrets their calls are checked by.
type Endpoints interface {
	LiveEndpoints(ctx context.Context) ([]capture.WhatsAppEndpoint, error)
}

// TxInserter queues a job in the caller's transaction.
type TxInserter = chatedge.TxInserter

// Receiver implements capture.WhatsAppEventReceiver.
type Receiver struct {
	Endpoints Endpoints
	DB        *database.DB
	Inserter  TxInserter
	// Job builds the ingest job of one stored item.
	Job         func(workspace, connection, rawCapture ids.UUID) river.JobArgs
	MaxAttempts int
	// Undelivered marks a reply Meta took and later reports it could not deliver.
	Undelivered Undelivered
	Log         *slog.Logger
}

// Undelivered records a provider's report that a chat message it accepted did
// not reach its reader.
type Undelivered interface {
	RecordChatUndelivered(ctx context.Context, report comms.ChatUndelivered) (bool, error)
}

// Challenge answers Meta's subscription check with the number whose token
// matched. Every connected number's verify token is compared, so the time
// taken does not say which one matched.
func (r *Receiver) Challenge(ctx context.Context, query url.Values) (string, ids.UUID, error) {
	endpoints, err := r.Endpoints.LiveEndpoints(ctx)
	if err != nil {
		return "", ids.Nil, fmt.Errorf("%w: %w", capture.ErrWhatsAppEventsUnavailable, err)
	}
	var challenge string
	matched := ids.Nil
	for _, endpoint := range endpoints {
		if answer, err := whatsapp.VerifyChallenge(query, endpoint.VerifyToken); err == nil {
			challenge, matched = answer, endpoint.ConnectionID
		}
	}
	if matched == ids.Nil {
		return "", ids.Nil, capture.ErrWhatsAppEventRejected
	}
	return challenge, matched, nil
}

// Receive verifies one delivery and stores its items.
//
// The app secret is per connection, because two numbers may sit under two Meta
// apps. A number whose secret verifies the body is trusted for its own items
// only; numbers that share an app verify together. A body that no secret signs
// is refused, and is read only for the numbers it names, to count the refusal.
// A named number that the delivery's secret does not cover counts it too.
func (r *Receiver) Receive(ctx context.Context, body []byte, signature string) (connectorsapi.WhatsAppWebhookReceipt, error) {
	var none connectorsapi.WhatsAppWebhookReceipt
	endpoints, err := r.Endpoints.LiveEndpoints(ctx)
	if err != nil {
		return none, fmt.Errorf("%w: %w", capture.ErrWhatsAppEventsUnavailable, err)
	}
	trusted := map[string]number{}
	for _, endpoint := range endpoints {
		if whatsapp.VerifySignature(endpoint.AppSecret, body, signature) == nil {
			trusted[endpoint.PhoneNumberID] = number{connection: endpoint.ConnectionID, seat: endpoint.SeatID, waba: endpoint.WABAID}
		}
	}
	if len(trusted) == 0 {
		r.countRefusals(ctx, whatsapp.NamedNumbers(body), trusted)
		return none, capture.ErrWhatsAppEventRejected
	}
	split, err := whatsapp.SplitItems(body)
	if err != nil {
		// A retry cannot fix a signed body that is no payload. It counts as one
		// skipped item and is answered like any other delivery.
		r.Log.WarnContext(ctx, "whatsapp: a signed delivery is not a business account payload")
		split = whatsapp.Split{Errors: []whatsapp.ItemError{{Path: "body", Err: err}}}
	}
	keep, statuses, foreign := partition(split.Items, trusted)
	if len(statuses) > 0 {
		r.Log.DebugContext(ctx, "whatsapp: delivery statuses of a connected number were read and not stored", "statuses", len(statuses))
	}
	// A report waiting on its reply's receipt still lets the messages beside
	// it be stored, then fails the delivery so Meta sends the report again.
	statusErr := r.recordFailures(ctx, statuses, trusted)
	if statusErr != nil && !errors.Is(statusErr, comms.ErrChatReceiptPending) {
		return none, fmt.Errorf("%w: %w", capture.ErrWhatsAppEventsUnavailable, statusErr)
	}
	if foreign > 0 {
		r.Log.InfoContext(ctx, "whatsapp: items that are no message of a number this delivery's secret covers were not stored", "items", foreign)
		r.countRefusals(ctx, namedBy(split.Items), trusted)
	}
	if len(split.Errors) > 0 {
		r.Log.WarnContext(ctx, "whatsapp: items that could not be decoded were not stored", "items", len(split.Errors))
	}
	stored, dropped, err := r.store(ctx, keep, trusted)
	if err != nil {
		return none, fmt.Errorf("%w: %w", capture.ErrWhatsAppEventsUnavailable, err)
	}
	if dropped > 0 {
		r.Log.InfoContext(ctx, "whatsapp: items outside the account’s capture scope were skipped", "items", dropped)
	}
	if statusErr != nil {
		return none, fmt.Errorf("%w: %w", capture.ErrWhatsAppEventsUnavailable, statusErr)
	}
	return connectorsapi.WhatsAppWebhookReceipt{
		Stored:  stored,
		Skipped: len(statuses) + foreign + dropped + len(split.Errors) + len(split.UnhandledFields),
	}, nil
}

func namedBy(items []whatsapp.Item) []whatsapp.Named {
	out := make([]whatsapp.Named, 0, len(items))
	for _, item := range items {
		out = append(out, whatsapp.Named{PhoneNumberID: item.PhoneNumberID, WABAID: item.WABAID})
	}
	return out
}

// countRefusals counts a refused delivery on each live number that names lists
// outside what trusted covers, keyed by the number and its business account.
// Naming a number proves nothing, so the count only says that deliveries naming
// it fail. A stored message of the number sets it back to zero. A failure to
// count does not change the answer.
func (r *Receiver) countRefusals(ctx context.Context, names []whatsapp.Named, trusted map[string]number) {
	var named []capture.ChatAccountKey
	for _, name := range names {
		if n, ok := trusted[name.PhoneNumberID]; !ok || n.waba != name.WABAID {
			named = append(named, capture.ChatAccountKey{Account: name.PhoneNumberID, Channel: name.WABAID})
		}
	}
	if err := chatedge.RecordRefusals(ctx, r.DB, whatsapp.Provider, named); err != nil {
		r.Log.WarnContext(ctx, "whatsapp: a refused delivery could not be counted", "err", err)
	}
}

// number is a connected number whose app secret verified a delivery.
type number struct {
	connection ids.UUID
	// seat is the id the number's replies are recorded under; nil before approval.
	seat *ids.UUID
	waba string
}

// partition splits items three ways: the messages of a trusted number, that
// number's delivery statuses, and the items of any other number. The
// entry's business account must be the one the number was connected under, so a
// delivery cannot name a number under another account. A status is no message,
// so it is never stored, and it is counted apart because it is no refusal.
func partition(items []whatsapp.Item, trusted map[string]number) (keep, statuses []whatsapp.Item, foreign int) {
	for _, item := range items {
		n, ok := trusted[item.PhoneNumberID]
		switch {
		case !ok || n.waba != item.WABAID:
			foreign++
		case item.Status:
			statuses = append(statuses, item)
		default:
			keep = append(keep, item)
		}
	}
	return keep, statuses, foreign
}

// recordFailures marks each reply whose status says Meta could not deliver it.
// Delivered and read statuses change nothing. A failed write is returned, so
// Meta delivers the statuses again and a mark already made is not repeated.
// A report waiting on a receipt is returned after the rest are marked.
func (r *Receiver) recordFailures(ctx context.Context, statuses []whatsapp.Item, trusted map[string]number) error {
	var pending error
	for _, item := range statuses {
		decoded, err := whatsapp.Decode(item.Body)
		if err != nil {
			// The item was cut from a payload that decoded, so a retry reads the same bytes.
			r.Log.WarnContext(ctx, "whatsapp: a delivery status could not be read again", "err", err)
			continue
		}
		for _, status := range decoded.Statuses {
			if status.State != whatsapp.StatusFailed {
				continue
			}
			seat := trusted[item.PhoneNumberID].seat
			if status.MessageID == "" || status.RecipientID == "" || seat == nil {
				// A retry carries the same incomplete status, so it is skipped, not retried.
				r.Log.WarnContext(ctx, "whatsapp: a failed status names no message, customer or approved number and marks nothing")
				continue
			}
			marked, err := r.Undelivered.RecordChatUndelivered(ctx, comms.ChatUndelivered{
				Connection: *seat, Provider: whatsapp.Provider,
				ProviderMessageID: status.MessageID, Recipient: status.RecipientID,
				Cause: whatsapp.StatusFailure(status.ErrorCodes),
			})
			if errors.Is(err, comms.ErrChatReceiptPending) {
				pending = err
				continue
			}
			if err != nil {
				return err
			}
			if marked {
				r.Log.InfoContext(ctx, "whatsapp: a reply Meta accepted was reported undelivered", "codes", status.ErrorCodes)
			}
		}
	}
	return pending
}

// store hands the items to the shared inbox. It writes each item's raw row and
// ingest job in one transaction, and returns the counts stored and dropped.
func (r *Receiver) store(ctx context.Context, items []whatsapp.Item, trusted map[string]number) (stored, dropped int, err error) {
	messages := make([]chatedge.Message, 0, len(items))
	for _, item := range items {
		messages = append(messages, chatedge.Message{
			Connection: trusted[item.PhoneNumberID].connection, OccurredAt: item.OccurredAt, Customers: customers(item),
			SourceSystem: whatsapp.Provider, SourceID: whatsapp.RawSourceID(item.PhoneNumberID, item.Key), Payload: item.Body,
		})
	}
	inbox := chatedge.Inbox{DB: r.DB, Inserter: r.Inserter, Job: r.Job, MaxAttempts: r.MaxAttempts}
	return inbox.Store(ctx, messages)
}

func customers(item whatsapp.Item) []connector.ChannelIdentity {
	out := make([]connector.ChannelIdentity, 0, len(item.Identities))
	for _, id := range item.Identities {
		out = append(out, connector.ChannelIdentity{Provider: whatsapp.Provider, AccountScope: id.Scope, ChannelUserID: id.UserID})
	}
	return out
}
