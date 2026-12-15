// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package graph is a read-only Microsoft 365 (Outlook) capture connector: it
// authorizes a user's mailbox over the Microsoft identity platform, pulls
// mail incrementally through the Graph delta query over the mailbox's inbox
// and Sent Items folders, and normalizes each message into an email activity. It implements connector.Connector, so every
// captured row lands through the ONE capture Sink (audit + outbox in one
// transaction) — this package owns the provider I/O (client.go) and composes
// the pure RFC822 mapping (capture/mailmap; Graph serves each message's MIME
// via /$value), nothing about the write.
//
// Like Gmail, a Graph connection is standing: the refresh token is persisted
// (via the registry → keyvault) and the sync cursor is Graph's deltaLink, so
// each Sync resumes where the last left off and is idempotent on
// (graph, RFC822 Message-ID).
package graph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/graphconn"
	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/modules/capture/oauthflow"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const (
	connectorName       = "graph"
	immutableMessageIDs = `IdType="ImmutableId"`

	// anchorWindow bounds the first sync (before any deltaLink exists) and the
	// delta-gone re-anchor: the initial delta is filtered to messages received
	// this recently, so a large mailbox does not stream unbounded on connect.
	// The deliberate historical pull is the bounded backfill (backfill.go);
	// steady-state sync is delta-only.
	anchorWindow = 7 * 24 * time.Hour
)

// Connector authorizes and syncs Microsoft 365 mailboxes. It holds NO
// per-mailbox or per-run state: one instance is registered and shared, and
// every Sync derives the owner + counters as locals so concurrent syncs of
// different connections never race. (owner is a field only for the pure
// Normalize surface, which is test-only — Sync never touches it.)
type Connector struct {
	oauth Authorizer
	api   API
	// historyFolders is what a history import counts and walks and the standing
	// sync reads; nil is the synced folders alone.
	historyFolders []string
	// pickable says the installation lets a mailbox owner pick the folders a
	// history import reads (FolderPickable).
	pickable bool
	// subtrees keeps each mailbox's resolved history folders across the pages
	// of one import, so a page does not re-walk Archive's subfolders.
	subtrees *subtreeCache
	owner    string // used only by Normalize (the test-guarded pure mapping); never set by Sync
	// now anchors the initial-sync window; a field so tests pin the clock.
	now func() time.Time
	// bounces records the delivery reports this mailbox receives against the
	// outbound mail they name. Nil keeps the old behaviour: the report is
	// dropped with the rest of the delivery-system mail.
	bounces connector.BounceSink
	// rotations receives the replacement credential Microsoft issues on every
	// token redemption. Nil drops it, which is what every caller but the
	// standing sync wants: a health probe and a one-shot send have nowhere to
	// persist one, and a rotation reported to nobody is the behaviour this
	// connector had before the seam existed.
	rotations connector.CredentialSink
	// shared reads shared mailboxes; nil on a connector that reads none.
	shared *sharedReader
	// checkpointMessages also checkpoints a round once this many messages
	// passed since the last one. Zero checkpoints by pages alone.
	checkpointMessages int
	// tuning sizes a history page; the zero value keeps the built-in sizes.
	tuning connector.BackfillTuning
}

// WithBounceSink returns a copy that records delivery reports instead of
// only dropping them.
func (c *Connector) WithBounceSink(sink connector.BounceSink) *Connector {
	copied := *c
	copied.bounces = sink
	return &copied
}

// WithClock returns a copy that reads the time from now, the clock the
// deletion hold runs on.
func (c *Connector) WithClock(now func() time.Time) *Connector {
	copied := *c
	copied.now = now
	return &copied
}

// WithCredentialSink returns a COPY that reports the refresh token Microsoft
// replaces on every redemption (connector.CredentialRotator).
//
// A copy, not a field on the shared instance: one registry entry serves every
// connection the fleet syncs at once, and a sink stored on it would carry one
// mailbox's credential into another mailbox's re-seal.
//
//nolint:ireturn // implements connector.CredentialRotator, whose contract returns the Connector seam
func (c *Connector) WithCredentialSink(sink connector.CredentialSink) connector.Connector {
	copied := *c
	copied.rotations = sink
	return &copied
}

// WithBackfillTuning returns a copy that walks history pages by t. Microsoft
// allows four requests at once per mailbox, so the fetch workers are held to
// that however high the setting is.
func (c *Connector) WithBackfillTuning(t connector.BackfillTuning) *Connector {
	copied := *c
	copied.tuning = t
	return &copied
}

// WithHistoryFolders returns a copy whose history import also reads the named
// extra folders, and whose standing sync follows them too; see HistoryFolders.
func (c *Connector) WithHistoryFolders(extra []string) *Connector {
	copied := *c
	copied.historyFolders = HistoryFolders(extra)
	copied.pickable = slices.Contains(extra, FolderPickable)
	copied.subtrees = &subtreeCache{}
	return &copied
}

// New returns a Graph connector over the given Authorizer + API surfaces.
//
// The Authorizer is the TOKEN half of the handshake, not the whole of it: a
// connector never sends anybody to a consent screen, and the installation's app
// may be resolved per call, which building a consent URL cannot report a failure
// from. The transport holds the wider OAuth surface.
func New(oauth Authorizer, api API) *Connector {
	return &Connector{oauth: oauth, api: api, now: time.Now, subtrees: &subtreeCache{}}
}

var (
	_ connector.BackfillFolderLister = (*Connector)(nil)
	_ connector.Connector            = (*Connector)(nil)
	_ connector.Backfiller           = (*Connector)(nil)
	_ connector.Watcher              = (*Connector)(nil)
	_ connector.GrantedScoper        = (*Connector)(nil)
	_ connector.AccountLabeler       = (*Connector)(nil)
	_ connector.CredentialRotator    = (*Connector)(nil)
	_ connector.SharedMailboxReader  = (*Connector)(nil)
	_ connector.SharedMailboxSender  = (*Connector)(nil)
)

// cursorState is the persisted incremental watermark: Graph's deltaLink, plus
// the mailbox address the watermark belongs to — mirroring the Gmail cursor
// shape so anything that routes on sync_cursor->>'email' works unchanged.
type cursorState struct {
	// DeltaLink is the INBOX watermark. Its name predates there being a second
	// folder and is kept: it is the key already stored on every connected
	// mailbox, and renaming it would re-anchor the fleet to save a word.
	DeltaLink string `json:"delta_link"`
	// SentDeltaLink is the Sent Items watermark. Empty on a mailbox connected
	// before this folder was followed, which anchors it once — bounded by the
	// same window a fresh connection gets, so an old mailbox picks up its
	// recent sent mail rather than its whole history.
	SentDeltaLink string `json:"sent_delta_link,omitempty"`
	// ArchiveDeltaLink is the Archive watermark. Empty until the folder is
	// opted in, which anchors it once inside the same window.
	ArchiveDeltaLink string `json:"archive_delta_link,omitempty"`
	Email            string `json:"email"`
	// Rounds holds a folder's round still in progress, keyed by folder: where a
	// checkpoint left it. Absent once the folder's round has closed.
	Rounds map[string]*DeltaResume `json:"rounds,omitempty"`
	// DeletionsDeltaLink is the Recoverable Items Deletions watermark.
	DeletionsDeltaLink string `json:"deletions_delta_link,omitempty"`
	// DeletionsListing is set only while that folder's delta fails.
	DeletionsListing *deletionsListing `json:"deletions_listing,omitempty"`
	// PendingPurges maps a message seen arriving in Deletions to when it was
	// seen; deletions.go purges it once deletionHold has passed.
	PendingPurges map[string]pendingPurge `json:"pending_purges,omitempty"`
}

// link is the stored watermark of one folder.
func (s *cursorState) link(folder string) string {
	switch folder {
	case folderSent:
		return s.SentDeltaLink
	case FolderArchive:
		return s.ArchiveDeltaLink
	}
	return s.DeltaLink
}

func (s *cursorState) setLink(folder, link string) {
	switch folder {
	case folderSent:
		s.SentDeltaLink = link
	case FolderArchive:
		s.ArchiveDeltaLink = link
	default:
		s.DeltaLink = link
	}
}

// AuthRequestFrom packages an OAuth callback's code into the opaque connector
// AuthRequest the callback handler passes to Authenticate — the shared
// Microsoft payload.
func AuthRequestFrom(code, redirectURI string) (connector.AuthRequest, error) {
	return graphconn.AuthRequestFrom(connectorName, code, redirectURI)
}

// Descriptor is the connector's static metadata — the shared Microsoft shape,
// named "graph".
func (c *Connector) Descriptor() connector.Descriptor {
	d := graphconn.Descriptor(connectorName)
	// Declared here and not in graphconn: the calendar connector shares that
	// descriptor and reads no mail, so it anchors nothing.
	d.FirstSyncWindow = anchorWindow
	return d
}

// Authenticate exchanges the authorization code for a refresh token, resolves
// the mailbox owner, and returns the opaque Auth the registry seals into the
// vault. The access token is discarded — only the refresh token persists.
func (c *Connector) Authenticate(ctx context.Context, req connector.AuthRequest) (connector.Auth, error) {
	code, redirectURI, err := graphconn.ReadAuthRequest(connectorName, req)
	if err != nil {
		return nil, err
	}
	if code == "" {
		return nil, fmt.Errorf("graph: authorization code required: %w", ErrAuthRejected)
	}
	grant, err := c.oauth.Exchange(ctx, code, redirectURI)
	if err != nil {
		return nil, err
	}
	refresh := grant.RefreshToken
	access, err := c.oauth.AccessToken(ctx, refresh)
	if err != nil {
		return nil, err
	}
	owner, err := c.api.Profile(ctx, access)
	if err != nil {
		return nil, err
	}
	state := graphconn.AuthState{
		RefreshToken: refresh, Owner: owner,
		Scopes: graphconn.ScopeStrings(c.Descriptor().Scopes), Granted: grant.Scopes,
	}
	return graphconn.Seal(connectorName, state)
}

// AccountLabel reports the authorizing mailbox, read from the sealed bundle the
// caller already holds — no vault round-trip, no network. It is what lets a
// human holding two Microsoft connections tell them apart, and what binds a
// connection's cursor to an account rather than a row. A bundle that names no
// mailbox reports none: absence is not a failure.
func (c *Connector) AccountLabel(auth connector.Auth) (string, error) {
	var st graphconn.AuthState
	if err := json.Unmarshal(auth, &st); err != nil {
		return "", fmt.Errorf("graph: malformed auth bundle: %w", err)
	}
	return st.Owner, nil
}

// GrantedScopes reports the Microsoft scopes this connection actually holds,
// read from the sealed bundle the consent produced — Microsoft's vocabulary,
// never this system's. A bundle sealed before the grant was recorded reports
// none.
func (c *Connector) GrantedScopes(auth connector.Auth) ([]string, error) {
	var st graphconn.AuthState
	if err := json.Unmarshal(auth, &st); err != nil {
		return nil, fmt.Errorf("graph: malformed auth bundle: %w", err)
	}
	return st.Granted, nil
}

// Sync takes the mailbox's access token and pulls incrementally. With no cursor
// it starts a bounded initial delta (messages received within anchorWindow);
// with a cursor it resumes the stored deltaLink. A deltaLink Graph no longer
// honors (ErrDeltaGone, HTTP 410) degrades to the same bounded re-anchor
// rather than a full re-scan. The advanced deltaLink is returned as the new
// cursor; the registry persists it only on a fully-successful Sync.
// Sync bounds a first pull at its own window. The registry calls SyncFrom with
// a point it held instead, so a retry of a first sync reads where the first
// attempt did.
func (c *Connector) Sync(ctx context.Context, auth connector.Auth, cursor connector.Cursor, sink connector.Sink) (connector.Cursor, error) {
	return c.SyncFrom(ctx, auth, cursor, c.now().Add(-anchorWindow), sink)
}

// SyncFrom is Sync with the first pull's lower bound supplied.
func (c *Connector) SyncFrom(
	ctx context.Context, auth connector.Auth, cursor connector.Cursor,
	from time.Time, sink connector.Sink,
) (connector.Cursor, error) {
	var st graphconn.AuthState
	if err := json.Unmarshal(auth, &st); err != nil {
		return nil, fmt.Errorf("graph: malformed auth state: %w", err)
	}
	return authorized(ctx, c, st, func(refreshed oauthflow.TokenRefresh) (connector.Cursor, error) {
		// Reported before the pull: the replacement is issued and the old token
		// spent by the time Graph answers. Waiting for the pull would drop the
		// rotation on every sync that fails for another reason, the mailbox that
		// most needs its credential kept fresh.
		graphconn.ReportRotation(ctx, connectorName, c.rotations, st, refreshed.Rotated)
		return c.syncWith(ctx, refreshed.AccessToken, st.Owner, cursor, from, sink)
	})
}

// syncWith is one SyncFrom's pull under one access token, from the stored
// cursor each time, so a repeated pull starts where the first one did.
func (c *Connector) syncWith(
	ctx context.Context, access, owner string, cursor connector.Cursor,
	from time.Time, sink connector.Sink,
) (connector.Cursor, error) {
	start, err := parseCursor(cursor)
	if err != nil {
		// A stored cursor we can't read is a bug/corruption, NOT a fresh mailbox:
		// stop and let the next cycle retry rather than silently re-anchoring and
		// overwriting the watermark (which would drop everything in between).
		return nil, err
	}
	start.boundPendingPurges(c.now().UTC())
	// TWO folders, each with its own watermark. What arrived is half the
	// correspondence; what the owner SENT is the other half, and it is the half
	// that attests the counterparty — ADR-0072 §1: an outbound activity to an
	// address is what makes it correspondence-positive. Reading the inbox alone
	// left an Outlook mailbox telling a different story from the same mailbox's
	// own backfill, which has always read Sent Items.
	//
	// SENT ITEMS FIRST, and the order is load-bearing. One RFC822 message can sit
	// in both folders — a message the owner sent to a list they are on, or to
	// themselves — and the Sink is idempotent on the natural key, so whichever
	// pass reaches it first is the one whose attestation sticks and the second is
	// a no-op. Inbox-first left exactly those messages permanently unattested,
	// which is the T1 evidence this change exists to collect.
	start.Email = owner
	for _, folder := range c.historyFolderList(ctx) {
		if folder == FolderArchive && !c.archiveExists(ctx, access) {
			continue
		}
		next, err := c.pullFolder(ctx, access, folder, &start, from, sink, owner)
		if err != nil {
			return nil, err
		}
		start.setLink(folder, next)
		delete(start.Rounds, folder)
	}
	// After both folders, so a message restored to one of them this cycle has
	// already cancelled its purge.
	if err := c.trackDeletions(ctx, access, &start); err != nil {
		return nil, err
	}
	if err := c.purgeDeleted(ctx, access, &start, sink); err != nil {
		return nil, err
	}
	// The sync's own cursor carries no round in progress: both folders closed.
	// A checkpoint may already have stored Sent Items' closed link while the
	// inbox walked, which is safe because that folder's round was complete.
	start.Rounds = nil
	return marshalCursor(start)
}

// archiveExists reports whether the mailbox has an Archive folder. A mailbox
// that never created one is skipped; any other failure reads as present so the
// pull surfaces the real error.
func (c *Connector) archiveExists(ctx context.Context, access string) bool {
	_, err := c.api.FolderID(ctx, access, FolderArchive)
	return !errors.Is(err, errFolderAbsent)
}

// captureOne parses, drops, or upserts one raw message — the same discipline
// the Gmail and IMAP connectors use. A parse failure or a deliberate skip is
// a no-op; only a real Sink write fault returns a non-nil error (which stops
// the pull). It is a package function (no receiver) so a pull holds no shared
// state.
//
// receivedAt is Graph's receivedDateTime when the listing carried it, and zero
// when it did not (the delta rounds name ids only).
func captureOne(
	ctx context.Context, raw []byte, sink connector.Sink, bounces connector.BounceSink,
	owner, folderID, providerMessageID string, sentByOwner bool, receivedAt time.Time,
) (captured bool, err error) {
	msg, err := mailmap.Parse(raw, owner)
	if err != nil {
		return false, nil //nolint:nilerr // a single unparseable message is a skip, not a fatal pull error (mirrors the Gmail connector)
	}
	if _, drop := msg.SkipReason(); drop {
		return false, mailmap.RecordIfBounce(ctx, raw, bounces, mailmap.BounceAuthority{})
	}
	msg = msg.AttestSentByOwner(sentByOwner)
	rec := msg.ToRecord(connectorName, raw)
	rec.ProviderReceivedAt = receivedAt
	rec.ProviderMessageID = providerMessageID
	// Which folder Graph filed it in, so an owner who keeps one out of the CRM
	// is answered before the message is stored. Set here rather than in
	// mailmap.ToRecord because the folder is provider metadata off the message
	// resource and not in the MIME bytes — which is also why Normalize, the
	// pure re-parse of those bytes, carries none. Empty on a delta round that
	// did not name a folder, which simply matches no rule.
	if folderID != "" {
		rec.Containers = []string{connector.Container(connectorName, folderID)}
	}
	if _, err := sink.Upsert(ctx, rec); err != nil {
		if errors.Is(err, connector.ErrSkip) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// Normalize maps ONE raw RFC822 message (a Graph /$value payload) to its
// activity record. Pure — no I/O — so the mapping is the test-guarded
// surface; it returns an ErrSkip-wrapped error for mail this connector
// intentionally drops.
func (c *Connector) Normalize(_ context.Context, raw connector.RawRecord) ([]connector.NormalizedRecord, error) {
	msg, err := mailmap.Parse(raw, c.owner)
	if err != nil {
		return nil, err
	}
	if reason, drop := msg.SkipReason(); drop {
		return nil, fmt.Errorf("graph: dropping %s (%s): %w", msg.ID(), reason, connector.ErrSkip)
	}
	return []connector.NormalizedRecord{msg.ToRecord(connectorName, raw)}, nil
}

// HealthCheck confirms the stored credential still mints a token and the
// mailbox answers. An outage degrades capture but never blocks core CRM.
func (c *Connector) HealthCheck(ctx context.Context, auth connector.Auth) error {
	var st graphconn.AuthState
	if err := json.Unmarshal(auth, &st); err != nil {
		return fmt.Errorf("graph: malformed auth state: %w", err)
	}
	_, err := authorized(ctx, c, st, func(refreshed oauthflow.TokenRefresh) (string, error) {
		return c.api.Profile(ctx, refreshed.AccessToken)
	})
	return err
}

// parseCursor reads the stored watermark. An empty cursor means a genuinely
// fresh mailbox (→ bounded initial delta); a NON-empty but unreadable cursor
// is an error, not a silent re-anchor — the caller stops rather than
// re-anchor and overwrite the watermark (which would drop everything in
// between).
func parseCursor(cur connector.Cursor) (cursorState, error) {
	if len(cur) == 0 {
		return cursorState{}, nil
	}
	var cs cursorState
	if err := json.Unmarshal(cur, &cs); err != nil {
		return cursorState{}, fmt.Errorf("graph: unreadable sync cursor: %w", err)
	}
	return cs, nil
}

func marshalCursor(state cursorState) (connector.Cursor, error) {
	b, err := json.Marshal(state)
	if err != nil {
		return nil, fmt.Errorf("graph: encoding the sync cursor: %w", err)
	}
	return b, nil
}

func reportRemovals(ctx context.Context, sink connector.Sink, removed []string) error {
	return connector.ReportMessageRemovals(ctx, sink, connectorName, removed)
}

// ListContainers returns the mailbox's folders, satisfying
// connector.ContainerLister.
func (c *Connector) ListContainers(
	ctx context.Context, auth connector.Auth,
) ([]connector.NamedContainer, bool, error) {
	var st graphconn.AuthState
	if err := json.Unmarshal(auth, &st); err != nil {
		return nil, false, fmt.Errorf("graph: malformed auth state: %w", err)
	}
	type listing struct {
		folders []connector.NamedContainer
		partial bool
	}
	listed, err := authorized(ctx, c, st, func(refreshed oauthflow.TokenRefresh) (listing, error) {
		folders, partial, err := c.api.ListFolders(ctx, refreshed.AccessToken)
		return listing{folders, partial}, err
	})
	return listed.folders, listed.partial, err
}
