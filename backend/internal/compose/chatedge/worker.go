// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatedge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// IngestJob is the args of an ingest job, which compose declares.
type IngestJob interface {
	river.JobArgs
	RawCapture() ids.UUID
	Connection() ids.UUID
}

// Outcome says what a decoded stored item is for.
type Outcome int

const (
	// Discard is an item that changes nothing, such as a delivery status or a
	// reaction. Its raw row is destroyed.
	Discard Outcome = iota
	// File is a message to file.
	File
	// Change is an edit or a revoke of a message, applied through the shared
	// change path.
	Change
)

// Decoded is a stored item as the network read it back.
type Decoded struct {
	Outcome Outcome
	// Message is set for File and Change is set for Change.
	Message connector.ChatMessage
	Change  connector.ChatChange
	// OriginalSourceID names the delivery a change may need to wait for.
	OriginalSourceID string
	// Binding states what the live connection says about the item.
	Binding func(connector.ChatLink) connector.ChatBinding
	// Media lists the files a File message carried. The worker downloads them
	// into the message's Parts.
	Media []MediaRef
	// CounterpartyName reads the customer's name from the provider, for a
	// network whose webhook sends none. The worker asks only when the sender has
	// no contact yet. It returns a Refusal for a failure repeating cannot cure,
	// and the message files unnamed.
	CounterpartyName func(ctx context.Context, connection ids.UUID) (string, error)
}

// Worker files one stored item through capture.FileChatMessage while its
// connection is still live. Nothing the item carries is logged, because a
// message's text and its sender are the customer's. Actor is the connector
// principal the filing runs as, and Decode is the network's own reading.
type Worker[T IngestJob] struct {
	// Name prefixes errors and logs, such as "whatsapp_ingest".
	Name   string
	Pool   *pgxpool.Pool
	Sink   connector.Sink
	Actor  principal.Principal
	Log    *slog.Logger
	Decode func(payload []byte) (Decoded, error)
}

// Work implements River's worker for the ingest job. A failure other than a
// refusal is returned, and River's retry is the recovery, because the webhook
// delivered the item once. A file that stays unreachable through the last
// attempt is dropped, so the message files without it.
func (w *Worker[T]) Work(ctx context.Context, job *river.Job[T]) (result error) {
	// The job's health writes are one operation; each filing mints its own id.
	bound := principal.WithCorrelationID(ctx, ids.NewV7())
	defer func() {
		if result == nil {
			return
		}
		healthErr := database.WithTx(bound, w.Pool, func(tx pgx.Tx) error {
			return capture.RecordChatResultTx(principal.WithActor(bound, w.Actor), tx, job.Args.Connection(), result)
		})
		result = jobs.FaultContext(bound, errors.Join(result, healthErr))
	}()
	rawID := job.Args.RawCapture()
	var payload []byte
	err := database.WithTx(bound, w.Pool, func(tx pgx.Tx) error {
		var err error
		payload, err = capture.GetRawCapturePayloadTx(bound, tx, rawID)
		return err
	})
	if err != nil {
		return jobs.FaultContext(ctx, fmt.Errorf("%s: reading the stored item: %w", w.Name, err))
	}
	decoded, err := w.Decode(payload)
	if err != nil {
		return jobs.FaultContext(ctx, fmt.Errorf("%s: decoding the stored item: %w", w.Name, err))
	}
	switch decoded.Outcome {
	case Discard:
		w.Log.InfoContext(bound, w.Name+": discarded a stored item that is no message")
		// Through the live link, so a reaction counts as processed only on an
		// account that captures; a paused link drops it and records nothing.
		_, err := capture.FileThroughLiveChatLink(principal.WithActor(bound, w.Actor), w.Pool, job.Args.Connection().String(), rawID,
			func(pgx.Tx, capture.LiveChatLink) error { return capture.ErrDiscardOriginal })
		return jobs.FaultContext(ctx, err)
	case Change:
		return jobs.FaultContext(ctx, w.change(bound, job.Args.Connection(), rawID, decoded))
	}
	return jobs.FaultContext(ctx, w.file(bound, job.Args.Connection(), rawID, decoded, job.Attempt >= job.MaxAttempts))
}

// file files the message while its connection is live. It destroys the stored item
// when the connection is not live or the customer has been erased.
func (w *Worker[T]) file(ctx context.Context, connection, rawID ids.UUID, decoded Decoded, lastAttempt bool) error {
	decoded.Message.StoredOriginal = rawID
	// A paused or stale link must not reach the provider for files or a name.
	askName := decoded.needsName()
	zone := time.UTC
	if len(decoded.Media) != 0 || askName {
		var live bool
		err := database.WithTx(ctx, w.Pool, func(tx pgx.Tx) error {
			link, found, err := capture.CheckStoredChatLinkTx(ctx, tx, connection, rawID)
			if err != nil || !found {
				return err
			}
			live = true
			if len(decoded.Media) != 0 {
				if zone, err = identity.ZoneAppliedTx(ctx, tx); err != nil {
					return fmt.Errorf("%s: reading the installation's time zone: %w", w.Name, err)
				}
			}
			if askName {
				askName, err = w.createsContact(ctx, tx, link, decoded)
			}
			return err
		})
		if err != nil || !live {
			return err
		}
	}
	// The name and the files come before the transaction, so no database
	// transaction waits on a provider's server. The name comes first: a retry it
	// asks for downloads no file twice, and a failed download costs one name read.
	if askName {
		if err := w.name(ctx, connection, &decoded, lastAttempt); err != nil {
			return fmt.Errorf("%s: reading the customer's name: %w", w.Name, err)
		}
	}
	if err := attach(ctx, connection, decoded.Media, lastAttempt, zone, &decoded.Message); err != nil {
		return fmt.Errorf("%s: downloading a message's file: %w", w.Name, err)
	}
	for _, drop := range decoded.Message.PartDrops {
		w.Log.InfoContext(ctx, w.Name+": files of a message were not kept", "reason", drop.Reason, "count", drop.Count)
	}
	actorCtx := principal.WithCorrelationID(principal.WithActor(ctx, w.Actor), ids.NewV7())
	live, err := capture.FileThroughLiveChatLink(actorCtx, w.Pool, connection.String(), rawID, func(_ pgx.Tx, link capture.LiveChatLink) error {
		if _, err := capture.FileChatMessage(actorCtx, w.Sink, decoded.Binding(link.ChatLink), decoded.Message); err != nil {
			if errors.Is(err, capture.ErrChatCodeRedeemed) || errors.Is(err, capture.ErrChatMessageConsumed) {
				return capture.ErrDiscardOriginal
			}
			if errors.Is(err, connector.ErrSkip) {
				w.Log.InfoContext(actorCtx, w.Name+": refused a record naming an erased channel account")
				return capture.ErrDiscardOriginal
			}
			// The natural key names the customer, so the key stays out of the error.
			return fmt.Errorf("%s: capturing a message: %w", w.Name, err)
		}
		return nil
	})
	if err == nil && !live {
		w.Log.InfoContext(ctx, w.Name+": discarded a message whose connection is no longer live")
	}
	return err
}

// createsContact reports whether the message's sender is bound to no contact
// yet. The provider's name only labels a new contact, and each read of it
// spends the account's API quota.
func (w *Worker[T]) createsContact(ctx context.Context, tx pgx.Tx, link capture.LiveChatLink, decoded Decoded) (bool, error) {
	identity := capture.ChatCounterpartyIdentity(decoded.Binding(link.ChatLink), decoded.Message)
	bound, err := contacts.ChannelIdentityBoundTx(ctx, tx, identity)
	if err != nil {
		return false, fmt.Errorf("%s: looking up the sender's contact: %w", w.Name, err)
	}
	return !bound, nil
}

// name fills in the counterparty's name the stored item lacks. A failure that
// may pass is returned for River to retry, because a contact keeps the name its
// first message gave it. A Refusal, or any failure on the last attempt, files
// the message under the fallback name.
func (w *Worker[T]) name(ctx context.Context, connection ids.UUID, decoded *Decoded, lastAttempt bool) error {
	name, err := decoded.CounterpartyName(ctx, connection)
	var refusal *Refusal
	switch {
	case err == nil:
		decoded.Message.Counterparty.DisplayName = name
	case !errors.As(err, &refusal) && !lastAttempt:
		return err
	default:
		w.Log.InfoContext(ctx, w.Name+": the customer's name could not be read; the message files without it", "error", err)
	}
	return nil
}

func (d *Decoded) needsName() bool {
	return d.CounterpartyName != nil && strings.TrimSpace(d.Message.Counterparty.DisplayName) == ""
}

// change applies an edit or a revoke to the message it names, through
// capture.ChangeChatMessage. The stored item is the message's original when the
// edit lands. A change whose original has not landed fails the job, so River
// retries it after the original.
func (w *Worker[T]) change(ctx context.Context, connection, rawID ids.UUID, decoded Decoded) error {
	sink, ok := w.Sink.(capture.ChatSink)
	if !ok {
		return fmt.Errorf("%s: the sink acts on no chat changes", w.Name)
	}
	decoded.Change.StoredOriginal = rawID
	actorCtx := principal.WithCorrelationID(principal.WithActor(ctx, w.Actor), ids.NewV7())
	live, err := capture.FileThroughLiveChatLink(actorCtx, w.Pool, connection.String(), rawID, func(tx pgx.Tx, link capture.LiveChatLink) error {
		binding := decoded.Binding(link.ChatLink)
		outcome, err := capture.ChangeChatMessage(actorCtx, sink, binding, decoded.Change)
		if errors.Is(err, connector.ErrSkip) {
			w.Log.InfoContext(actorCtx, w.Name+": refused a change to a message that may not be filed")
			return capture.ErrDiscardOriginal
		}
		if err != nil {
			return fmt.Errorf("%s: changing a message: %w", w.Name, err)
		}
		if outcome == connector.ChatChangeNotFiled {
			if link.ResumedAt != nil {
				kept, err := link.StoresOriginalTx(actorCtx, tx, binding.Provider, decoded.OriginalSourceID)
				if err != nil {
					return err
				}
				if !kept {
					return capture.ErrDiscardOriginal
				}
			}
			return fmt.Errorf("%s: the message this change is about has not been filed yet", w.Name)
		}
		return nil
	})
	if err == nil && !live {
		w.Log.InfoContext(ctx, w.Name+": discarded a change whose connection is no longer live")
	}
	return err
}
