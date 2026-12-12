// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The workspace-level channel connection (telegram-oa design v2 §4): one bot
// binding per row, connected by an admin on behalf of the whole workspace
// rather than by one human over their own mailbox (which is what
// capture_connection models, and why channel_connection is a separate table —
// 0151_channel_connection.up.sql carries that reasoning).
//
// Connect's ORDERING is the load-bearing part of this file, and it is spelled
// out at Connect itself. Ingress PULLS (compose/telegrampoll.go), so there is no
// registration to make and no provider call after the insert: connect either
// succeeds as `connected` or writes nothing.
//
// The write is AUDIT-ONLY, the same ratified posture auditLifecycle documents
// for capture_connection (EVT-NOEVT-3): the closed event catalog
// (shared/kernel/events) defines no verb for a channel connection, so there is
// no event half to emit. Adding one is a spec change, not a local decision.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/platform/teamchat"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// channelConnectionObject is the RBAC object gating the channel-connection
// surface (identity/internal/policy coreObjects). Connecting a bot is
// destructive workspace-wide config — every seat's inbound Telegram traffic
// arrives through it — so create/update/delete are admin/ops-only while every
// role may read the status.
const channelConnectionObject = "channel_connection"

// ProviderTelegram is the provider whose check this module carries itself;
// compose adds the others through WithBotCheck.
const ProviderTelegram = telegram.ProviderName

// The channel_connection lifecycle states. There is deliberately no
// half-connected state: a pull ingress makes no provider call after the insert,
// so no row can be written that is not already live.
const (
	// channelStatusConnected: the binding is live and the dispatcher polls it.
	channelStatusConnected = "connected"
	// channelStatusDisconnected: the operator withdrew the binding. Captured
	// activities remain — disconnecting is not erasing.
	channelStatusDisconnected = "disconnected"
	// channelStatusError: the poll cannot proceed for a reason no retry repairs
	// — another consumer holds this bot's updates. The due-scan stops selecting
	// the row, so this is what actually parks it.
	channelStatusError = "error"
	// channelStatusReauthRequired: Telegram refused the sealed token. The admin
	// re-pastes it (ReplaceToken); nothing else can recover from here.
	channelStatusReauthRequired = "reauth_required"
)

// ChannelPollStopped names the two statuses a failing poll parks a connection
// under, so the poller in the composition layer states them by name rather than
// re-spelling the column's vocabulary.
const (
	ChannelPollStoppedByRivalConsumer = channelStatusError
	ChannelPollStoppedByBadToken      = channelStatusReauthRequired
)

// botConnectionRow selects the bot connections: rows with no upstream account.
// A Telegram Business link is a row of the same table. A reader that means the
// workspace's bot names this. It never assumes one live row per provider.
const botConnectionRow = "account_id IS NULL AND parent_connection_id IS NULL"

// channelConnectionColumns is the read shape scanChannelConnection scans.
var channelConnectionColumns = `id, provider, channel_id, channel_label, address, status, version, created_at, updated_at,
	events_credential_ref IS NOT NULL, last_polled_at, last_update_at, ` + storekit.ChannelEntitySQL("channel_connection")

// ChannelConnection is one channel binding as read back. No vault ref rides this
// shape: the bot token lives sealed in the vault, addressed by a ref no caller
// here has a legitimate reason to hold — List, Get and Connect's own response all
// leave it out, and the poller reads it through its own narrow shape
// (ChannelPollTarget).
type ChannelConnection struct {
	ID        ids.UUID
	Provider  string
	ChannelID string
	// ChannelLabel is the bot's @username — display only. A bot's username is
	// mutable and re-assignable, so it identifies nothing; ChannelID (the
	// bot's global numeric id) is the key.
	ChannelLabel string
	// Address is the web address of a self-hosted provider's install, and
	// empty for a provider with one fixed API.
	Address string
	// EventsSecretSet reports a sealed secret the provider signs its
	// notices with. The secret itself never leaves the vault through here.
	EventsSecretSet bool
	Status          string
	Version         int64
	CreatedAt       time.Time
	UpdatedAt       time.Time
	// LastPolledAt is the last getUpdates Telegram answered, and LastUpdateAt
	// the last poll that brought an update. Both are nil for a provider that
	// is not polled, and before the first poll.
	LastPolledAt *time.Time
	LastUpdateAt *time.Time
	// LegalEntityID is the entity the connection speaks for (storekit.ChannelEntitySQL).
	LegalEntityID *ids.UUID
}

// pollStoppedAfter is four missed ticks of the thirty-second telegram_poll_sweep
// in api/jobs.yaml. Capture cannot import that cadence from compose.
const pollStoppedAfter = 2 * time.Minute

// PollingStopped reports a connected Telegram bot whose last poll is older than
// the grace. A bot never polled counts from UpdatedAt, which a new token moves
// while it clears the poll time; a legal entity change moves neither.
func (c ChannelConnection) PollingStopped(now time.Time) bool {
	if c.Provider != ProviderTelegram || c.Status != channelStatusConnected {
		return false
	}
	since := c.UpdatedAt
	if c.LastPolledAt != nil {
		since = *c.LastPolledAt
	}
	return now.Sub(since) > pollStoppedAfter
}

// ConnectRequest is Connect's input: which provider, and the BotFather token to
// seal. Everything else about the connection — the bot id, its label, the
// connecting human — is server-derived, so a caller cannot claim a bot identity
// it does not hold the token for.
type ConnectRequest struct {
	Provider string
	BotToken string
	Address  string
	// EventsSecret is optional; only a provider that pushes notices takes one.
	EventsSecret string
}

// ErrChannelWorkspaceBotAlreadyBound reports that this installation already
// holds a live bot, and so the remedy is to disconnect that binding.
//
// Only one live bot is permitted, because every outbound reply resolves the
// installation's bot and the send path refuses to guess between two — so a
// second binding would not add a channel, it would take away the ability to
// reply on either.
var ErrChannelWorkspaceBotAlreadyBound = errors.New("capture: this installation already has a live channel connection")

// ErrChannelWiringIncomplete reports that this deployment composed no credential
// custodian, so a bot token can neither be sealed nor destroyed. It is a
// DEPLOYMENT FACT an operator can act on, not an internal fault, so it refuses by
// name (503) instead of the opaque 500 an untyped error would become — which
// sends whoever is looking at the screen to a server log they may not have.
var ErrChannelWiringIncomplete = errors.New("capture: no credential custodian is composed for the channel surface")

// ChannelStore owns channel_connection and its write shape. vault is the
// custodian of the sealed bot token; api is the Telegram boundary.
//
// Connecting needs no public address of our own: a poll dials OUT, so this store
// has nothing to tell the provider about where we are.
//
// api is REQUIRED — every composition of this store supplies one, and a role
// that serves no channel surface composes no store at all rather than a
// client-less one. vault may be absent on a deployment that configured none, and
// every entry point that needs it refuses by name rather than proceeding
// half-wired.
type ChannelStore struct {
	authority func(context.Context, pgx.Tx) (context.Context, error)
	// db binds the workspace this store runs for (ADR-0091 §9 step 3).
	db    *database.DB
	vault keyvault.Vault
	bots  map[string]ChannelBotCheck
	// telegram answers the Telegram setup check, which reads and never connects.
	telegram telegram.API
	log      *slog.Logger
	// now is the server clock that judges poll freshness; tests inject it.
	now func() time.Time
	// whatsappGraph checks a WhatsApp number with Meta before and after it is
	// connected. Nil leaves those checks unavailable.
	whatsappGraph *whatsapp.Client
	// zalo checks an Official Account's credentials before they are saved.
	// Nil refuses the Zalo connect and the replacement of its credentials.
	zalo *zalo.Client
	// replyWork closes a business account's reply tasks when it disconnects.
	replyWork ReplyWorkCloser
	// pollNow queues a new Telegram bot's poll; nil leaves it to the sweep.
	pollNow PollNow
}

// NewChannelStore wires the channel-connection store. vault may be nil when the
// deployment configured none — the mutating paths then refuse with a named,
// actionable error instead of writing a connection whose token nothing could
// unseal.
func NewChannelStore(db *database.DB, vault keyvault.Vault, api telegram.API, log *slog.Logger) *ChannelStore {
	if log == nil {
		log = slog.Default()
	}
	bots := map[string]ChannelBotCheck{ProviderTelegram: TelegramBotCheck{API: api}}
	return &ChannelStore{db: db, vault: vault, bots: bots, telegram: api, log: log, now: time.Now}
}

// WithClock returns a copy of the store that judges poll freshness by now.
func (s *ChannelStore) WithClock(now func() time.Time) *ChannelStore {
	next := *s
	next.now = now
	return &next
}

// withVault returns a copy of the store carrying the credential custodian. The
// composition root learns the vault from a later option than the one that built
// the store, and a copy keeps that late binding from mutating an instance a
// concurrent request could already be reading through.
func (s *ChannelStore) withVault(vault keyvault.Vault) *ChannelStore {
	next := *s
	next.vault = vault
	return &next
}

// Connect binds one bot to this workspace, and the order matters. The
// provider confirms the token before it is sealed, and Telegram's check also
// clears its webhook. So a refusal leaves no secret that nothing names.
// The row is inserted `connected` with its audit row last; no provider call
// follows, so there is no half-connected state.
func (s *ChannelStore) Connect(ctx context.Context, req ConnectRequest) (ChannelConnection, error) {
	if err := auth.Require(ctx, channelConnectionObject, principal.ActionCreate); err != nil {
		return ChannelConnection{}, err
	}
	// Human-only: the token grants read of every message the bot receives, so
	// an agent must not be able to bind one on its own initiative.
	if err := auth.RequireHuman(ctx); err != nil {
		return ChannelConnection{}, err
	}
	check, err := s.requireConnectWiring(req.Provider)
	if err != nil {
		return ChannelConnection{}, err
	}
	address, err := connectAddress(check, req.Address)
	if err != nil {
		return ChannelConnection{}, err
	}
	if err := check.ValidateToken(req.BotToken); err != nil {
		return ChannelConnection{}, err
	}
	if err := checkEventsSecret(check, req.EventsSecret); err != nil {
		return ChannelConnection{}, err
	}
	company, err := s.db.Workspace(ctx)
	if err != nil {
		return ChannelConnection{}, err
	}
	ws := company.UUID
	bot, err := check.Confirm(ctx, address, req.BotToken)
	if err != nil {
		return ChannelConnection{}, err
	}
	refs, err := s.sealConnectionSecrets(ctx, ws, req.BotToken, req.EventsSecret)
	if err != nil {
		return ChannelConnection{}, err
	}
	row, err := s.insertConnected(ctx, req.Provider, address, bot, refs)
	if err != nil {
		if channelAuthorityRefused(err) {
			s.discardUnnamed(ctx, err, ws, "channel-connect-authority-refused", refs.token, refs.events)
			return ChannelConnection{}, err
		}
		// A lost race for a unique index GUARANTEES no row persisted, so the
		// just-sealed refs are safe to destroy. Any other error leaves the commit
		// outcome ambiguous, and deleting then could strand a live credential.
		if constraint, unique := storekit.UniqueViolation(err); unique {
			s.discardUnnamed(ctx, err, ws, "channel-connect-lost-race", refs.token, refs.events)
			return ChannelConnection{}, channelUniquenessRefusal(constraint)
		}
		return ChannelConnection{}, err
	}
	return row, nil
}

// channelUniquenessRefusal answers the ONE live-row uniqueness rule a connect or
// a replacement can lose to: uq_channel_connection_provider permits a single live
// binding per provider, so the remedy is always to disconnect what is bound —
// never to pick a different bot. The refusal says so, because "already
// connected" would send an admin looking for a binding of a bot they have never
// used.
//
// It still takes the constraint name rather than assuming: any OTHER unique
// index this table grows must not be answered as if it were this rule.
func channelUniquenessRefusal(constraint string) error {
	if constraint == channelOneLiveBotIndex {
		return fmt.Errorf("another bot is already connected to this installation; disconnect it first: %w",
			ErrChannelWorkspaceBotAlreadyBound)
	}
	return fmt.Errorf("this bot is already connected: %w", apperrors.ErrConflict)
}

// channelOneLiveBotIndex is the partial unique index that permits ONE live
// bot per installation (0151). Named here because the refusal above branches on
// it, and a rename in the migration must break this compile-time-invisible link
// loudly — which the connect suite's refusal assertion is what enforces.
//
// The index used to be named for a workspace column no table has. The Go name
// followed it, which is how a stale schema word reaches code that never touches
// the schema: it is the ONE live bot the index is about, not a tenant.
const channelOneLiveBotIndex = "uq_channel_connection_provider"

// requireConnectWiring refuses a connect this deployment cannot honestly
// complete: a provider with no composed check, or a missing vault (nothing could
// seal the token). Each refusal names what to fix.
//
//nolint:ireturn // returns the provider's check through the ChannelBotCheck seam, as botCheck does.
func (s *ChannelStore) requireConnectWiring(provider string) (ChannelBotCheck, error) {
	check, err := s.botCheck(provider)
	if err != nil {
		return nil, err
	}
	if s.vault == nil {
		return nil, fmt.Errorf("configure a credential store for this installation, so a bot token can be sealed: %w",
			ErrChannelWiringIncomplete)
	}
	return check, nil
}

// addressScheme is the scheme a self-hosted provider's address uses, with or
// without TLS.
const addressScheme = "http"

// connectAddress holds the provider's address rule: a self-hosted provider
// needs its install's web address, and a fixed-API one takes none. A bare host
// (chat.example.com) is what an address bar shows, so it means https.
func connectAddress(check ChannelBotCheck, raw string) (string, error) {
	address := strings.TrimRight(strings.TrimSpace(raw), "/")
	if !check.NeedsAddress() {
		if address != "" {
			return "", fmt.Errorf("this provider takes no web address: %w", apperrors.ErrInvalidArgument)
		}
		return "", nil
	}
	address = withWebScheme(address)
	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != addressScheme && parsed.Scheme != addressScheme+"s") || parsed.Host == "" {
		return "", fmt.Errorf("enter the chat's web address, such as https://chat.example.com: %w", apperrors.ErrInvalidArgument)
	}
	return address, nil
}

// withWebScheme puts https in front of an address that names no web scheme.
// "host:port" parses as an unknown scheme, so the scheme is checked, not only
// the "://". An address naming another scheme stays, and the caller refuses it.
func withWebScheme(address string) string {
	if address == "" || strings.Contains(address, "://") {
		return address
	}
	if parsed, err := url.Parse(address); err == nil && (parsed.Scheme == addressScheme || parsed.Scheme == addressScheme+"s") {
		return address
	}
	return addressScheme + "s://" + address
}

// sealSecret puts one secret in the vault before any row names it
// (put-then-commit). An empty secret seals nothing and answers an empty ref.
func (s *ChannelStore) sealSecret(ctx context.Context, ws ids.UUID, what, secret string) (keyvault.Ref, error) {
	if secret == "" {
		return "", nil
	}
	if err := auth.RequireRecentSignIn(ctx); err != nil {
		return "", err
	}
	ref, err := s.vault.Put(ctx, ids.From[ids.WorkspaceKind](ws), []byte(secret))
	if err != nil {
		return "", fmt.Errorf("capture: sealing the %s: %w", what, err)
	}
	return ref, nil
}

// insertConnected writes the live row and its audit in one transaction. The
// cursor starts at 0 — "whatever Telegram still holds" — so a freshly connected
// bot collects the messages waiting for it rather than starting from silence.
func (s *ChannelStore) insertConnected(ctx context.Context, provider, address string, bot ChannelBot, refs connectionRefs) (ChannelConnection, error) {
	connectedBy, err := channelActor(ctx)
	if err != nil {
		return ChannelConnection{}, err
	}
	var out ChannelConnection
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		ctx, err = s.writeAuthority(ctx, tx, principal.ActionCreate)
		if err != nil {
			return err
		}
		if err := teamchat.Admit(ctx, tx, provider); err != nil {
			return err
		}
		out, err = scanChannelConnection(tx.QueryRow(ctx, `
			INSERT INTO channel_connection
			  (provider, channel_id, channel_label, address, credential_ref, events_credential_ref, status, poll_offset, connected_by)
			VALUES ($1, $2, $3, NULLIF($4, ''), $5, NULLIF($6, ''), $7, 0, $8)
			RETURNING `+channelConnectionColumns,
			provider, bot.ID, bot.Label, address,
			string(refs.token), string(refs.events), channelStatusConnected, connectedBy))
		if err != nil {
			return err
		}
		if err := s.pollNowTx(ctx, tx, provider, out.ID); err != nil {
			return err
		}
		return auditLifecycle(ctx, tx, "create", channelConnectionObject, out.ID, nil, channelAuditImage(out))
	})
	if err != nil {
		return ChannelConnection{}, err
	}
	return out, nil
}

// channelActor resolves the human a connection is attributed to. connected_by
// is audit only — never an owner — but it is NOT NULL, so a principal with no
// human identity cannot connect a channel.
func channelActor(ctx context.Context) (ids.UUID, error) {
	p, err := storekit.Actor(ctx)
	if err != nil {
		return ids.Nil, err
	}
	switch {
	case !p.UserID.IsZero():
		return p.UserID, nil
	case !p.OnBehalfOf.IsZero():
		return p.OnBehalfOf, nil
	default:
		return ids.Nil, fmt.Errorf("a channel connection records the human who made it: %w", apperrors.ErrPermissionDenied)
	}
}

// channelAuditImage is one side of a channel connection's audit trail. Neither
// vault ref appears: the audit spine must not become a second custodian of the
// credentials, and a ref tells a reader nothing the bot's own identity does not.
// Whether an events secret is sealed does appear, so setting one is on record.
func channelAuditImage(c ChannelConnection) map[string]any {
	return map[string]any{
		"provider":          c.Provider,
		"channel_id":        c.ChannelID,
		"channel_label":     c.ChannelLabel,
		"address":           c.Address,
		"status":            c.Status,
		"events_secret_set": c.EventsSecretSet,
		"legal_entity_id":   c.LegalEntityID,
	}
}

func scanChannelConnection(r pgx.Row) (ChannelConnection, error) {
	var c ChannelConnection
	var address *string
	err := r.Scan(&c.ID, &c.Provider, &c.ChannelID, &c.ChannelLabel, &address,
		&c.Status, &c.Version, &c.CreatedAt, &c.UpdatedAt, &c.EventsSecretSet, &c.LastPolledAt, &c.LastUpdateAt, &c.LegalEntityID)
	if address != nil {
		c.Address = *address
	}
	return c, err
}
