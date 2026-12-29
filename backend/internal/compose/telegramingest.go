// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The Telegram ingest worker (design §6.3): the other half of the poller
// (telegrampoll.go), and the only place that closes the loop from a persisted raw
// update to a captured activity. It re-establishes the workspace context from its
// job args exactly as CaptureSyncArgs does (jobs_capture.go), reads back what the
// poll wrote in the SAME transaction it was written in, joins the bot id that poll
// pinned onto the payload (capture/telegram's Normalize is pure and knows nothing
// of connections), and hands every resulting record to the ONE guarded Sink every
// capture path shares.

package compose

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// TelegramIngestArgs is the durable work request one poll's transaction enqueues
// alongside each raw row. The worker below re-establishes the workspace context
// from these args (as CaptureSyncArgs already does) and runs Normalize → Sink.
// RawCaptureID names the exact row to normalize, so a re-delivered update that
// refreshed an existing raw_capture row (rather than minting a new one) still
// points the job at the right payload.
//
// BotID is the bot that RECEIVED this update, pinned here by the poll that read
// it, and never resolved from the connection row when the job runs. ReplaceToken
// re-points a live connection at a different bot in place, so the row's channel_id
// is mutable state: a job reading it later would build the message's natural key
// and thread_key from whichever bot is current, filing one bot's message into
// another bot's conversation — and because Telegram's message ids restart per chat
// per bot, that re-keyed natural key can equal a real message of the new bot's,
// whereupon the Sink's idempotent upsert merges two different customers' messages
// into one activity. The bot an update arrived through is a fact about that
// arrival, so it travels with it.
//
// A field constant per raw row does not weaken river's ByArgs dedupe: every
// re-delivery of one update resolves to the same raw row and therefore the same
// bot.
type TelegramIngestArgs struct {
	// ConnectionID names which connection read the update. The worker resolves
	// nothing from it — that is the point of BotID — but it is the operational link
	// between a queued job and the connection an operator is looking at, and the
	// key the ingest jobs are queried by.
	ConnectionID string `json:"connection_id"`
	BotID        string `json:"bot_id"`
	RawCaptureID string `json:"raw_capture_id"`
	// BusinessLinkID is the approved Telegram Business link the poll admitted
	// the update through, empty for an update to the bot itself. It travels for
	// the same reason BotID does: it is a fact about the arrival.
	BusinessLinkID string `json:"business_link_id,omitempty"`
}

// Kind names this job to River.
func (TelegramIngestArgs) Kind() string { return "telegram_ingest" }

// telegramIngestWorker consumes TelegramIngestArgs: args → raw
// payload → Normalize → Sink. sink is the connector.Sink SEAM, not the
// concrete *capture.Sink, so a test can inject a fake that fails in a
// specific, controlled way (a unique-constraint race) without a real
// Postgres write path to provoke one.
type telegramIngestWorker struct {
	pool     *pgxpool.Pool
	sink     connector.Sink
	contacts *contacts.Store
	log      *slog.Logger
}

// newTelegramIngestWorker builds the worker over the SAME fully-guarded Sink
// every other capture connector shares (newCaptureSink) — Telegram is one
// more source into the one chokepoint, not a second one. contacts is the SAME
// module the Sink's channel ensurer resolves through (compose/capture.go's
// contactsEnsurer) — composed here directly rather than through an interface
// seam because this IS the composition layer contacts.Store already reaches
// into for that ensurer.
func newTelegramIngestWorker(pool *pgxpool.Pool, cfg CaptureConfig, log *slog.Logger) *telegramIngestWorker {
	return &telegramIngestWorker{pool: pool, sink: newCaptureSink(pool, cfg), contacts: newContactsStore(InstallationDB(pool)), log: log}
}

// Work re-establishes the workspace context from job.Args (never inherited
// from ctx, which carries none — the job queue is not a request), reads back
// the raw update the poll persisted, and normalizes+captures. Every
// identity the message is keyed on comes from the args, which were stamped when
// the update was read. Every failure past that point — a missing raw row,
// a decode fault, a Sink error including a unique-constraint
// race the Sink's own idempotent upserts did not absorb — is returned
// unswallowed: River's retry is Telegram's ONLY recovery path (there is no
// history API to re-fetch a dropped update from), so treating any of these
// as poison would silently lose a customer's message rather than redeliver
// it (design §6.3).
func (w *telegramIngestWorker) Work(ctx context.Context, job *river.Job[TelegramIngestArgs]) error {
	rawID, err := ids.Parse(job.Args.RawCaptureID)
	if err != nil {
		return jobs.FaultContext(ctx, fmt.Errorf("telegram_ingest: raw capture id: %w", err))
	}

	wsCtx := ctx

	var payload []byte
	err = database.WithTx(wsCtx, w.pool, func(tx pgx.Tx) error {
		var err error
		payload, err = capture.GetRawCapturePayloadTx(wsCtx, tx, rawID)
		return err
	})
	if err != nil {
		return jobs.FaultContext(ctx, fmt.Errorf("telegram_ingest: reading the raw payload: %w", err))
	}

	// job.Args.BotID, never a read of the connection row: the bot that received
	// this update is pinned by the poll that read it, and the row's channel_id is mutable
	// (ReplaceToken re-points a live connection at a different bot). See
	// TelegramIngestArgs for what re-keying an already-delivered message costs.
	raw, err := telegram.BuildRawEnvelope(job.Args.BotID, payload)
	if err != nil {
		return jobs.FaultContext(ctx, fmt.Errorf("telegram_ingest: building the normalize envelope: %w", err))
	}

	// Everything past the read is a WRITE, and every write in this repo is
	// attributed: the connector principal and one correlation id per update
	// are established here, once, so both branches below — the reachability
	// change and the captured message — commit under the same named actor
	// and the same trace. A write reached under wsCtx alone would have no
	// actor for storekit to stamp.
	actorCtx := principal.WithCorrelationID(principal.WithActor(wsCtx, telegramChannelPrincipal()), ids.NewV7())

	// A my_chat_member update is not a message (design §4.2 D9): classify it
	// BEFORE Normalize ever runs, so it can never take the message path or
	// mint an activity. Every other update kind falls through unchanged.
	membership, isMembership, err := telegram.ParseMembership(raw)
	if err != nil {
		return jobs.FaultContext(ctx, fmt.Errorf("telegram_ingest: parsing membership: %w", err))
	}
	if isMembership {
		return jobs.FaultContext(ctx, w.applyMembership(actorCtx, job, membership))
	}

	return jobs.FaultContext(ctx, w.fileChatUpdate(actorCtx, job.Args.BusinessLinkID, rawID, raw))
}

// fileChatUpdate files one stored chat update. A business update is filed only
// while its link is still live, and its original is destroyed when it is not.
// The original of an update that may not be filed is destroyed on both paths.
func (w *telegramIngestWorker) fileChatUpdate(actorCtx context.Context, businessLinkID string, rawID ids.UUID, raw connector.RawRecord) error {
	if businessLinkID == "" {
		err := w.parseAndFile(actorCtx, raw, nil, rawID, capture.ChatCaptureWindow{})
		if errors.Is(err, capture.ErrDiscardOriginal) {
			return database.WithTx(actorCtx, w.pool, func(tx pgx.Tx) error {
				return capture.DropUnlinkedRawTx(actorCtx, tx, rawID)
			})
		}
		return err
	}
	live, err := capture.FileThroughLiveChatLink(actorCtx, w.pool, businessLinkID, rawID, func(_ pgx.Tx, link capture.LiveChatLink) error {
		return w.parseAndFile(actorCtx, raw, &link.ChatLink, rawID, link.ChatCaptureWindow)
	})
	if err == nil && !live {
		w.log.InfoContext(actorCtx, "telegram_ingest: discarded a business message whose link is no longer connected")
	}
	return err
}

func (w *telegramIngestWorker) parseAndFile(actorCtx context.Context, raw connector.RawRecord, link *telegram.BusinessLink, rawID ids.UUID, window capture.ChatCaptureWindow) error {
	binding, msg, err := telegram.ParseChatMessage(raw, link)
	if errors.Is(err, connector.ErrSkip) {
		// Not a new message. An edit or a deletion goes through the change
		// path, and any other update kind is never a fault.
		return w.changeChat(actorCtx, raw, link, rawID, window)
	}
	if err != nil {
		return fmt.Errorf("telegram_ingest: normalizing: %w", err)
	}
	// The poll stored the update before this job existed. Naming its row is what
	// lets a retention purge destroy the original, because raw_capture and the
	// activity are keyed differently and nothing else joins them.
	msg.StoredOriginal = rawID
	if link == nil && msg.Forward == nil && telegram.IsBareStart(msg.Body) {
		if err := w.settleStart(actorCtx, msg); err != nil {
			return err
		}
	}
	if _, err := capture.FileChatMessage(actorCtx, w.sink, binding, msg); err != nil {
		return w.settleFilingError(actorCtx, err)
	}
	return nil
}

// heldUpdateRecheck is how soon an update that waits for another is tried again.
const heldUpdateRecheck = time.Minute

// settleStart keeps a colleague's Start press from being filed as a customer's
// message. A colleague must press Start before they can send their code, and
// nothing on the press says who they are. So it waits while a code can still
// come, and is destroyed once its sender is confirmed. A customer's press is
// then filed with the time it was sent. Looking again each minute ends the wait
// soon after the last code was used or canceled.
func (w *telegramIngestWorker) settleStart(ctx context.Context, msg connector.ChatMessage) error {
	var sender identity.TelegramConfirming
	if err := database.WithTx(ctx, w.pool, func(tx pgx.Tx) error {
		var err error
		sender, err = identity.TelegramConfirmingTx(ctx, tx, msg.Counterparty.UserID, msg.OccurredAt)
		return err
	}); err != nil {
		return fmt.Errorf("telegram_ingest: reading who pressed Start: %w", err)
	}
	if sender.Confirmed {
		return capture.ErrDiscardOriginal
	}
	if sender.Wait > 0 {
		return river.JobSnooze(min(sender.Wait, heldUpdateRecheck))
	}
	return nil
}

// settleFilingError answers a refused filing. The Sink skips a record naming an
// erased account, and one the provider already removed. Neither is a fault, and
// neither may keep its original, so the caller is told to destroy it. The log
// names the job, never the record.
func (w *telegramIngestWorker) settleFilingError(ctx context.Context, err error) error {
	if errors.Is(err, connector.ErrSkip) {
		w.log.InfoContext(ctx, "telegram_ingest: refused a record that may not be filed")
		return capture.ErrDiscardOriginal
	}
	// River persists returned job errors, and the natural key holds the
	// customer's account id, so the key stays out of this error.
	return fmt.Errorf("telegram_ingest: capturing an update: %w", err)
}

// changeChat applies an edit or a deletion through capture.ChangeChatMessage, which
// every chat network changes a message through. A change to a message that has not landed
// and could not be restated fails the job, so River retries it after the
// original.
func (w *telegramIngestWorker) changeChat(actorCtx context.Context, raw connector.RawRecord, link *telegram.BusinessLink, rawID ids.UUID, window capture.ChatCaptureWindow) error {
	binding, changes, err := telegram.ParseChatChanges(raw, link)
	if errors.Is(err, connector.ErrSkip) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("telegram_ingest: normalizing a change: %w", err)
	}
	sink, ok := w.sink.(capture.ChatSink)
	if !ok {
		return errors.New("telegram_ingest: the sink acts on no chat changes")
	}
	for _, change := range changes {
		// The row the report arrived in is the message's stored original once the
		// edit lands, and is deleted when it changes nothing.
		change.StoredOriginal = rawID
		beforeResume := change.Restated != nil && !window.Allows(change.Restated.OccurredAt)
		if beforeResume {
			change.Restated = nil
		}
		outcome, err := capture.ChangeChatMessage(actorCtx, sink, binding, change)
		if err != nil {
			return w.settleFilingError(actorCtx, err)
		}
		if outcome == connector.ChatChangeNotFiled {
			if beforeResume {
				return capture.ErrDiscardOriginal
			}
			return errors.New("telegram_ingest: the message this change is about has not been filed yet")
		}
	}
	return nil
}

// applyMembership carries out the reachability change a my_chat_member
// update reports (design §4.2 D9): kicked sets blocked_at, member clears it.
// Only a PRIVATE-chat update reaches here — ParseMembership declines every
// other chat type — so the group-only standings are not a case this switch
// has to answer. A status it does not classify is logged rather than
// absorbed, so one Telegram adds later is visible instead of falling through
// quietly.
//
// actorCtx carries the workspace this job's args resolved plus the connector
// principal Work established, so SetChannelIdentityBlocked runs under the
// SAME tenant as the read and under a named actor its audit row can be
// attributed to. It gets its own transaction: there is no invariant tying
// this write to the earlier read, unlike a captured record's atomic write
// shape.
//
// The bot the update arrived through travels with it from the job args, for
// the same reason the envelope reads it from there: the connection row's
// channel_id is mutable, and the watermark this write orders itself by is that
// bot's own update sequence.
func (w *telegramIngestWorker) applyMembership(actorCtx context.Context, job *river.Job[TelegramIngestArgs], m telegram.Membership) error {
	botID := job.Args.BotID
	var blocked bool
	switch m.Status {
	case telegram.StatusKicked:
		blocked = true
	case telegram.StatusMember:
		blocked = false
	default:
		w.log.Warn("telegram_ingest: unhandled my_chat_member status", "status", m.Status)
		return nil
	}
	err := database.WithTx(actorCtx, w.pool, func(tx pgx.Tx) error {
		// The account lock and the update watermark answer two different
		// questions and neither substitutes for the other: the lock keeps this
		// write from interleaving with an erasure of the same human, the
		// watermark keeps two transitions from applying in the wrong order.
		if err := storekit.LockChannelIdentities(actorCtx, tx, []storekit.ChannelIdentityKey{
			{Provider: m.Identity.Provider, ChannelUserID: m.Identity.ChannelUserID},
		}); err != nil {
			return err
		}
		// An earlier update still being worked, such as a held Start press, may
		// yet make this account's contact. Applied now, the change is lost.
		earlier, err := jobs.EarlierUnfinishedTx(actorCtx, tx, job, "bot_id", botID)
		if err != nil {
			return err
		}
		if earlier {
			known, err := contacts.ChannelIdentityBoundTx(actorCtx, tx, m.Identity)
			if err != nil {
				return err
			}
			if !known {
				return river.JobSnooze(heldUpdateRecheck)
			}
		}
		return w.contacts.SetChannelIdentityBlocked(actorCtx, tx, m.Identity, blocked, botID, m.UpdateID)
	})
	if err != nil {
		return fmt.Errorf("telegram_ingest: applying membership status %q: %w", m.Status, err)
	}
	return nil
}

// telegramChannelPrincipal is the principal Telegram capture files as.
func telegramChannelPrincipal() principal.Principal {
	return chatChannelPrincipal(telegram.CapturedByTelegram)
}

// chatChannelPrincipal keeps channel capture workspace-scoped, without impersonating the admin who connected it.
// Its grants cover captured activity, contacts and employer resolution.
func chatChannelPrincipal(id string) principal.Principal {
	return principal.Principal{
		Type: principal.PrincipalConnector,
		ID:   id,
		Permissions: principal.Permissions{
			RoleKeys: []string{"channel"},
			Objects: map[string]principal.ObjectGrant{
				tableActivity:             {Create: true},
				tableContact:              {Create: true},
				string(recordTypeCompany): {Create: true, Read: true},
			},
			RowScope: principal.RowScopeAll,
		},
	}
}
