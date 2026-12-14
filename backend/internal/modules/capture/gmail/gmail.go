// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package gmail is a read-only Gmail capture connector: it authorizes a
// user's mailbox over OAuth2, pulls mail incrementally through the Gmail
// history API, and normalizes each message into an email activity. It
// implements connector.Connector, so every captured row lands through the
// ONE capture Sink (audit + outbox in one transaction) — this package owns
// the provider I/O (client.go) and composes the pure RFC822 mapping
// (capture/mailmap), nothing about the write.
//
// Unlike the one-shot IMAP puller, a Gmail connection is standing: the
// refresh token is persisted (via the registry → keyvault) and the sync
// cursor is Gmail's historyId, so each Sync resumes where the last left off
// and is idempotent on (gmail, RFC822 Message-ID).
package gmail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"golang.org/x/sync/semaphore"

	"github.com/margince/margince/backend/internal/modules/capture/googleconn"
	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

const (
	connectorName = "gmail"

	// backfillWindow bounds the first sync (before any cursor exists) so a
	// large mailbox does not stream unbounded on connect; steady-state sync
	// is delta-only via the history API.
	backfillWindow = 50
)

// bounceAuthority is what Gmail's own Authentication-Results can prove about a
// delivery report: Gmail wrote the header, and its mail system reports from
// these domains.
var bounceAuthority = mailmap.BounceAuthority{
	Server:           connector.GmailAuthServer,
	ReportingDomains: []string{"googlemail.com", "google.com"},
}

// Connector authorizes and syncs Gmail mailboxes. It holds NO per-mailbox or
// per-run state: one instance is registered and shared, and every Sync derives
// the owner + counters as locals so concurrent syncs of different connections
// never race. (owner is a field only for the pure Normalize surface, which is
// test-only — Sync never touches it.)
type Connector struct {
	oauth googleconn.Authorizer
	api   API
	owner string // used ONLY by Normalize (the test-guarded pure mapping); never set by Sync
	// bounces records the delivery reports this mailbox receives against the
	// outbound mail they name. Nil keeps the old behaviour: the report is
	// dropped with the rest of the delivery-system mail.
	bounces   connector.BounceSink
	rawMemory *semaphore.Weighted
	tuning    connector.BackfillTuning
	// shared mints shared mailboxes' tokens; nil on a connector that reads none.
	shared *SharedAuthorizer
}

var (
	_ connector.Connector      = (*Connector)(nil)
	_ connector.Watcher        = (*Connector)(nil)
	_ connector.AccountLabeler = (*Connector)(nil)
	_ connector.GrantedScoper  = (*Connector)(nil)

	_ connector.SharedMailboxReader = (*Connector)(nil)
	_ connector.SharedMailboxSender = (*Connector)(nil)
)

// authState is the persisted credential bundle (the opaque connector.Auth).
// The refresh token is the durable secret; the short-lived access token is
// re-minted from it each Sync and never stored.
type authState struct {
	RefreshToken string `json:"refresh_token"`
	Owner        string `json:"owner_email"`
	// Scopes is this system's INTERNAL permission vocabulary (the connector's
	// declared principal scopes), frozen at grant time.
	Scopes []string `json:"scopes"`
	// Granted is what GOOGLE says it granted, in Google's own vocabulary. A
	// separate field because the two vocabularies mean different things and
	// must never overwrite one another; empty for a bundle sealed before the
	// grant was recorded.
	Granted []string `json:"granted_scopes,omitempty"`
}

// cursorState is the persisted incremental watermark: Gmail's historyId,
// plus the mailbox address the watermark belongs to — the Pub/Sub push
// notification names only the mailbox, so the webhook routes on
// sync_cursor->>'email' without unsealing any credential.
type cursorState struct {
	HistoryID string `json:"history_id"`
	Email     string `json:"email"`
}

// authPayload is the connect request the transport hands to Authenticate:
// the OAuth authorization code and the redirect URI it was issued against.
type authPayload struct {
	Code        string `json:"code"`
	RedirectURI string `json:"redirect_uri"`
}

// AuthRequestFrom packages an OAuth callback's code into the opaque
// connector AuthRequest the callback handler passes to Authenticate.
func AuthRequestFrom(code, redirectURI string) (connector.AuthRequest, error) {
	payload, err := json.Marshal(authPayload{Code: code, RedirectURI: redirectURI})
	if err != nil {
		return connector.AuthRequest{}, fmt.Errorf("gmail: encoding auth payload: %w", err)
	}
	return connector.AuthRequest{Payload: payload}, nil
}

// Descriptor is the connector's static metadata: name "gmail", read-only
// (TierAutoExecute), producing activities. Read at registration.
func (c *Connector) Descriptor() connector.Descriptor {
	return connector.Descriptor{
		Name:     connectorName,
		Version:  "1",
		Scopes:   []principal.Scope{principal.ScopeRead},
		RiskTier: mcp.TierAutoExecute, // read-only capture
		Produces: []datasource.EntityType{datasource.EntityActivity},
	}
}

// Authenticate exchanges the authorization code for a refresh token, resolves
// the mailbox owner, and returns the opaque Auth the registry seals into the
// vault. The access token is discarded — only the refresh token persists.
func (c *Connector) Authenticate(ctx context.Context, req connector.AuthRequest) (connector.Auth, error) {
	var p authPayload
	if err := json.Unmarshal(req.Payload, &p); err != nil {
		return nil, fmt.Errorf("gmail: malformed auth payload: %w", err)
	}
	if p.Code == "" {
		return nil, fmt.Errorf("gmail: authorization code required: %w", ErrAuthRejected)
	}
	grant, err := c.oauth.Exchange(ctx, p.Code, p.RedirectURI)
	if err != nil {
		return nil, err
	}
	refresh := grant.RefreshToken
	access, err := c.oauth.AccessToken(ctx, refresh)
	if err != nil {
		return nil, err
	}
	owner, _, err := c.api.Profile(ctx, access)
	if err != nil {
		return nil, err
	}
	state := authState{
		RefreshToken: refresh, Owner: owner,
		Scopes: scopeStrings(c.Descriptor().Scopes), Granted: grant.Scopes,
	}
	//nolint:gosec // G117: sealing the connector's own refresh token into the opaque Auth bundle IS the intended path — the registry stores it encrypted in the vault, never logged or returned
	auth, err := json.Marshal(state)
	if err != nil {
		return nil, fmt.Errorf("gmail: encoding auth state: %w", err)
	}
	return auth, nil
}

// Sync takes the mailbox's access token and pulls incrementally. With no cursor
// it anchors at the mailbox's current historyId and backfills a bounded
// window. With a cursor it walks the history API for messages added since.
// A cursor Gmail no longer holds (ErrHistoryGone) degrades to a bounded
// re-list rather than a full re-scan. The advanced historyId is returned as
// the new cursor; the registry persists it only on a fully-successful Sync.
func (c *Connector) Sync(ctx context.Context, auth connector.Auth, cursor connector.Cursor, sink connector.Sink) (connector.Cursor, error) {
	var st authState
	if err := json.Unmarshal(auth, &st); err != nil {
		return nil, fmt.Errorf("gmail: malformed auth state: %w", err)
	}
	start, err := parseCursor(cursor)
	if err != nil {
		// A stored cursor we can't read is a bug/corruption, NOT a fresh mailbox:
		// stop and let the next cycle retry rather than silently backfilling and
		// overwriting the watermark (which would drop everything in between).
		return nil, err
	}
	return authorized(ctx, c, st, func(ctx context.Context, access string) (connector.Cursor, error) {
		return c.syncFrom(ctx, access, st.Owner, start, sink)
	})
}

// syncFrom is one Sync's pull under one access token.
func (c *Connector) syncFrom(
	ctx context.Context, access, owner, start string, sink connector.Sink,
) (connector.Cursor, error) {
	ids, deleted, nextHistory, relisted, err := c.selectMessages(ctx, access, start)
	if err != nil {
		return nil, err
	}
	var oldestRead time.Time
	// The owner's own deletions, reported before this round's new mail lands.
	// Order matters only in the degenerate case — a message deleted and
	// re-delivered within one history span — and reporting first is the safe
	// half: the re-delivery re-captures it, where the other order would destroy
	// the copy that had just arrived.
	if err := reportRemovals(ctx, sink, deleted); err != nil {
		return nil, err
	}

	for _, id := range ids {
		msg, err := c.api.GetRaw(ctx, access, id)
		if errors.Is(err, ErrMessageGone) {
			// Deleted or moved since enumeration — nothing to capture. Skip it
			// and keep going; one vanished id must not abort the batch and
			// wedge the whole mailbox behind the backoff ladder.
			continue
		}
		if err != nil {
			// A fetch fault is transient — stop the pull without advancing the
			// cursor so the next cycle retries from the same watermark.
			return nil, err
		}
		if _, err := captureOne(ctx, msg, sink, c.bounces, owner); err != nil {
			return nil, err
		}
		if !msg.ReceivedAt.IsZero() && (oldestRead.IsZero() || msg.ReceivedAt.Before(oldestRead)) {
			oldestRead = msg.ReceivedAt
		}
	}
	// Gmail dropped the stored cursor and the bounded list came back full, so
	// mail older than it was left out. That span is recorded, never skipped silently.
	if start != "" && relisted && len(ids) >= backfillWindow {
		if err := connector.RecordLostCursor(ctx, oldestRead); err != nil {
			return nil, err
		}
	}

	if nextHistory == "" {
		nextHistory = start // nothing new; keep the prior watermark
	}
	return marshalCursor(nextHistory, owner), nil
}

// selectMessages resolves which message ids to pull, which the owner deleted,
// and the historyId to advance to — choosing the initial-backfill or the
// incremental path and folding the stale-cursor fallback into one place.
//
// A BACKFILL reports no deletions, and that is right rather than a gap: it
// anchors a cursor from the mailbox's current state, so it has no prior state
// to say anything was removed from.
func (c *Connector) selectMessages(ctx context.Context, access, start string) (ids, deleted []string, next string, relisted bool, err error) {
	if start == "" {
		anchored, historyID, backfillErr := c.backfill(ctx, access)
		return anchored, nil, historyID, true, backfillErr
	}
	added, removed, next, err := c.api.History(ctx, access, start)
	if errors.Is(err, ErrHistoryGone) {
		anchored, historyID, backfillErr := c.backfill(ctx, access)
		return anchored, nil, historyID, true, backfillErr
	}
	if err != nil {
		return nil, nil, "", false, err
	}
	return added, removed, next, false, nil
}

// backfill anchors the cursor at the mailbox's current historyId and returns
// a bounded window of recent messages — used on first connect and when the
// stored cursor has aged out.
func (c *Connector) backfill(ctx context.Context, access string) ([]string, string, error) {
	_, historyID, err := c.api.Profile(ctx, access)
	if err != nil {
		return nil, "", err
	}
	ids, err := c.api.ListRecent(ctx, access, backfillWindow)
	if err != nil {
		return nil, "", err
	}
	return ids, historyID, nil
}

// captureOne parses, drops, or upserts one raw message — the same discipline
// the IMAP connector uses. A parse failure or a deliberate skip is a no-op;
// only a real Sink write fault returns a non-nil error (which stops the pull).
// It is a package function (no receiver) so a pull holds no shared state.
func captureOne(ctx context.Context, fetched Message, sink connector.Sink, bounces connector.BounceSink, owner string) (captured bool, err error) {
	// A DRAFT was never sent, so putting one on a customer's timeline records
	// a message that does not exist — and reads as one that does, because an
	// outbound row with no delivery beside it IS a send as far as every reader
	// downstream is concerned.
	//
	// Checked HERE rather than at either enumeration because both paths meet
	// here: the initial backfill's messages.list and the incremental
	// history.list. A rule spelled at one of them is a rule the other puts
	// back.
	//
	// The Graph connector keeps the same invariant by walking delta per
	// well-known folder rather than /me/messages/delta, and says why in the
	// same words (capture/graph/client.go). Gmail has no folders to walk, so
	// the label is where the rule lives on this side.
	//
	// Gmail mints a NEW message id on every autosave, so one message under
	// composition arrives as a stream of distinct ids — which is why the
	// reported symptom was five "sent" rows in eleven minutes for one email
	// nobody had sent, rather than a single wrong row.
	//
	// Before the parse: a draft needs no reading to be refused. Spam and trash
	// too: both enumerations ask Gmail to leave them out, but a message can be
	// moved between the listing and this read.
	if refusedUnread(fetched) {
		return false, nil
	}
	msg, err := parseTimed(ctx, fetched.RFC822, owner)
	if err != nil {
		return false, nil //nolint:nilerr // a single unparseable message is a skip, not a fatal pull error (mirrors the IMAP connector)
	}
	if unsentOwnMail(fetched, msg) {
		return false, nil
	}
	if _, drop := msg.SkipReason(); drop {
		return false, mailmap.RecordIfBounce(ctx, fetched.RFC822, bounces, bounceAuthority)
	}
	msg = msg.AttestSentByOwner(fetched.FiledAsSent)
	rec := msg.ToRecord(connectorName, fetched.RFC822)
	rec.ProviderReceivedAt = fetched.ReceivedAt
	rec.ProviderMessageID = fetched.ID
	// Where Gmail filed it, so an owner who keeps a label out of the CRM is
	// answered before the message is stored. Set here rather than in
	// mailmap.ToRecord because a label is provider metadata off the
	// messages.get response and not in the RFC822 bytes — which is also why
	// Normalize, the pure re-parse of those bytes, carries none.
	rec.Containers = labelContainers(fetched.Labels)
	if _, err := sink.Upsert(ctx, rec); err != nil {
		if errors.Is(err, connector.ErrSkip) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// Normalize maps ONE raw RFC822 message (a Gmail format=RAW payload, already
// decoded) to its activity record. Pure — no I/O — so the mapping is the
// test-guarded surface; it returns an ErrSkip-wrapped error for mail this
// connector intentionally drops.
func (c *Connector) Normalize(_ context.Context, raw connector.RawRecord) ([]connector.NormalizedRecord, error) {
	msg, err := mailmap.Parse(raw, c.owner)
	if err != nil {
		return nil, err
	}
	if reason, drop := msg.SkipReason(); drop {
		return nil, fmt.Errorf("gmail: dropping %s (%s): %w", msg.ID(), reason, connector.ErrSkip)
	}
	return []connector.NormalizedRecord{msg.ToRecord(connectorName, raw)}, nil
}

// Watch registers a Gmail users.watch against the Pub/Sub topic so Gmail
// publishes change notifications for the mailbox, returning the mailbox's
// historyId at watch time and when the watch expires (Gmail caps it at 7 days).
// Re-calling it renews the watch. Like Sync, it takes an access token from the
// stored refresh token. It never touches the CRM or the connection row: the
// registry persists the expiration into capture_connection.watch_expires_at.
func (c *Connector) Watch(ctx context.Context, auth connector.Auth, topic string) (connector.WatchResult, error) {
	var st authState
	if err := json.Unmarshal(auth, &st); err != nil {
		return connector.WatchResult{}, fmt.Errorf("gmail: malformed auth state: %w", err)
	}
	return authorized(ctx, c, st, func(ctx context.Context, access string) (connector.WatchResult, error) {
		historyID, expiration, err := c.api.Watch(ctx, access, topic)
		if err != nil {
			return connector.WatchResult{}, err
		}
		return connector.WatchResult{HistoryID: historyID, ExpiresAt: expiration}, nil
	})
}

// HealthCheck confirms the stored credential still mints a token and the
// mailbox answers. An outage degrades capture but never blocks core CRM.
func (c *Connector) HealthCheck(ctx context.Context, auth connector.Auth) error {
	var st authState
	if err := json.Unmarshal(auth, &st); err != nil {
		return fmt.Errorf("gmail: malformed auth state: %w", err)
	}
	_, err := authorized(ctx, c, st, func(ctx context.Context, access string) (string, error) {
		_, historyID, err := c.api.Profile(ctx, access)
		return historyID, err
	})
	return err
}

// AccountLabel reports the authorizing mailbox, read from the sealed bundle the
// caller already holds — no vault round-trip, no network.
func (c *Connector) AccountLabel(auth connector.Auth) (string, error) {
	var st authState
	if err := json.Unmarshal(auth, &st); err != nil {
		return "", fmt.Errorf("gmail: malformed auth bundle: %w", err)
	}
	return st.Owner, nil
}

// GrantedScopes reports the Google scopes this connection actually holds, read
// from the sealed bundle the consent produced — Google's vocabulary, never
// this system's. A bundle sealed before the grant was recorded reports none.
func (c *Connector) GrantedScopes(auth connector.Auth) ([]string, error) {
	var st authState
	if err := json.Unmarshal(auth, &st); err != nil {
		return nil, fmt.Errorf("gmail: malformed auth bundle: %w", err)
	}
	return st.Granted, nil
}

// parseCursor reads the stored watermark. An empty cursor means a genuinely
// fresh mailbox (→ initial backfill); a NON-empty but unreadable cursor is an
// error, not a silent re-anchor — the caller stops rather than backfill and
// overwrite the watermark (which would drop everything in between).
func parseCursor(cur connector.Cursor) (string, error) {
	if len(cur) == 0 {
		return "", nil
	}
	var cs cursorState
	if err := json.Unmarshal(cur, &cs); err != nil {
		return "", fmt.Errorf("gmail: unreadable sync cursor: %w", err)
	}
	return cs.HistoryID, nil
}

func marshalCursor(historyID, email string) connector.Cursor {
	// cursorState has only string fields, so Marshal cannot fail here.
	b, _ := json.Marshal(cursorState{HistoryID: historyID, Email: email}) //nolint:errchkjson // string-only struct never errors
	return b
}

func scopeStrings(scopes []principal.Scope) []string {
	out := make([]string, 0, len(scopes))
	for _, s := range scopes {
		out = append(out, string(s))
	}
	return out
}

// labelContainers qualifies Gmail's label ids for the exclusion match.
func labelContainers(labels []string) []string {
	if len(labels) == 0 {
		return nil
	}
	out := make([]string, 0, len(labels))
	for _, label := range labels {
		out = append(out, connector.Container(connectorName, label))
	}
	return out
}

func reportRemovals(ctx context.Context, sink connector.Sink, removed []string) error {
	return connector.ReportMessageRemovals(ctx, sink, connectorName, removed)
}

// ListContainers returns the mailbox's labels, satisfying
// connector.ContainerLister.
//
// The auth state is unmarshalled here rather than taken apart by the caller for
// the reason Sync does it: the refresh token is this connector's to hold, and a
// registry that opened the blob to mint a token would be a second place that
// knows what shape it has.
// Never truncated: the labels endpoint answers the whole set in one call, so
// there is no budget for this walk to run out of.
func (c *Connector) ListContainers(
	ctx context.Context, auth connector.Auth,
) ([]connector.NamedContainer, bool, error) {
	var st authState
	if err := json.Unmarshal(auth, &st); err != nil {
		return nil, false, fmt.Errorf("gmail: malformed auth state: %w", err)
	}
	labels, err := authorized(ctx, c, st, c.api.ListLabels)
	return labels, false, err
}

// unsentOwnMail reports whether the owner wrote this message and Gmail has not
// sent it. The API shows a "Schedule send" message with no label at all, and
// Gmail files every message the owner sent under SENT. It is captured once
// Gmail adds SENT, which History reports as a label change.
func unsentOwnMail(m Message, parsed mailmap.Message) bool {
	return len(m.Labels) == 0 && parsed.Outbound()
}
