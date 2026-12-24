// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package imap is a mail-capture connector. It dials a user's mailbox over
// IMAPS, pulls the recent messages, and maps each to an email activity.
// Sending through the mailbox's SMTP server is opt-in (send.go).
//
// It implements connector.Connector, so every captured row lands through the
// one capture Sink (audit + outbox in one transaction). This package owns the
// provider I/O and the pure RFC822→activity mapping, nothing about the write.
//
// It is a STANDING connector, at parity with gmail: NewStanding builds one,
// Authenticate probes and seals the credentials to the vault, and every Sync
// dials a fresh session and advances a persisted UID cursor
// (capture_connection row + CAP-DDL-5 sidecar). See standing.go for the
// sync mechanics; this file holds the provider-agnostic pieces both share:
// Descriptor, the RFC822→activity mapping (Normalize), and the streamed-body
// reader.
//
// It uses go-imap v2, whose FETCH exposes each body as a streamed reader: we
// read it through readCapped so the per-message allocation is bounded by
// maxRawLen, not by the size the (tenant-supplied, possibly hostile) server
// declares. v1's client buffered the whole literal up front with no reachable
// size limit — an unbounded-allocation DoS — so this connector is v2-only.
package imap

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

const (
	connectorName = "imap"

	defaultPort        = 993
	defaultMailbox     = "INBOX"
	defaultMaxMessages = 50
	maxMessagesCap     = 200

	// dialTimeout bounds the TLS connect. pullDeadline is set on the connection
	// before the select+fetch phase, and what it actually bounds is NARROWER
	// than it reads.
	//
	// v2 manages this connection's deadlines itself: it sets its own before
	// every response read (respReadTimeout, 30s in the pinned beta.8) and
	// CLEARS it afterwards — readResponse defers setReadTimeout(0), which is
	// SetReadDeadline(time.Time{}). So the read half of what is armed here is
	// overridden by the first read and gone after it, and it bounds only the
	// exchanges before that.
	//
	// The PHASE is bounded by abortAfter, which closes the connection on the
	// same duration. A deadline cannot do it — the client clears whatever is
	// armed — and without it a server answering every command inside its own
	// 30s keeps a pull alive indefinitely.
	//
	// The client owning these deadlines is also why nothing else may set one:
	// it reads on ONE goroutine, and a read deadline firing closes the
	// connection and fails every pending command. A caller "bounding" a single
	// exchange more tightly is rejecting the session, not the exchange.
	dialTimeout  = 15 * time.Second
	pullDeadline = 90 * time.Second

	// maxRawLen bounds how many bytes we read from any one message's streamed
	// body. The host is tenant-supplied and the server declares each literal's
	// size, so reading it whole would be a memory/storage-amplification vector:
	// a hostile server could stream a multi-gigabyte body. A message larger
	// than this is skipped, not truncated — a truncated MIME blob is neither
	// parseable nor honest evidence.
	maxRawLen = 2 << 20 // 2 MiB
)

// errMessageTooLarge marks a message whose body exceeds maxRawLen; Sync counts
// it as skipped rather than reading or persisting an unbounded blob.
var errMessageTooLarge = errors.New("imap: message exceeds the size cap")

// errNoBodySection marks a FETCH response that carried no BODY[] literal.
var errNoBodySection = errors.New("imap: message carried no body section")

// Connector pulls recent mail from one persisted connection. The registry
// holds one instance as the compiled-in provider (like every other
// connector); every Authenticate/Sync call is self-contained (dial, act,
// close) so nothing leaks or races between the connections it serves — see
// syncStanding's own note on why per-pull state never lives on c.
type Connector struct {
	// owner is the mailbox address Normalize maps From/To against to decide
	// inbound vs outbound. It is a direct constructor field for that pure,
	// no-I/O mapping (see Normalize) — the standing Authenticate/Sync path
	// carries the owner through the sealed Credentials bundle instead.
	owner string

	// dial establishes one session; injectable so the sync logic tests
	// against an in-memory server (the production dialer's TLS + SSRF guard
	// are its own tested properties).
	dial func(context.Context, Credentials) (*imapclient.Client, net.Conn, error)

	// bounces records the delivery reports this mailbox receives against the
	// outbound mail they name. Nil keeps the old behaviour: the report is
	// dropped with the rest of the delivery-system mail.
	bounces connector.BounceSink

	// schedulePhase is how the abort above is armed; nil is the real clock.
	// Injectable so a test fires it at a chosen point in the phase rather than
	// racing one.
	schedulePhase phaseTimer

	// smtpDial and smtpRoots replace the SMTP transport in tests; nil is the
	// guarded dialer and the system trust store.
	smtpDial  func(ctx context.Context, network, addr string) (net.Conn, error)
	smtpRoots *x509.CertPool
}

// WithBounceSink returns a copy that records delivery reports instead of
// only dropping them.
func (c *Connector) WithBounceSink(sink connector.BounceSink) *Connector {
	copied := *c
	copied.bounces = sink
	return &copied
}

// syncState is one pull's mutable state — owner identity, counters, and the
// counterparty tally. It is always a local of the sync in progress: the
// standing Connector is a registry singleton shared by every IMAP
// connection, so per-pull state on the struct would race across mailboxes.
type syncState struct {
	owner string
	stats Stats
	// sentMailbox records that the server reported the selected mailbox with
	// the \Sent special-use attribute, making every message in it one the
	// authenticated owner sent — the T1 correspondence evidence (ADR-0072 §1).
	// A pull selects exactly one mailbox, so the attestation is per-pull.
	sentMailbox bool
	// mailbox is the one this pull selected, kept because it is the only
	// container an IMAP message has — the server tells us nothing about where
	// else a copy might live. A pull selects exactly one, so it is per-pull like
	// the attestation above.
	mailbox string
	// conn is the session's connection, whose budget a streamed body is given
	// back to.
	conn     net.Conn
	contacts map[string]struct{}
}

// Stats is one pull's outcome tally — internal bookkeeping accumulated on
// syncState as capture/captureFetched process each message. No caller reads
// it today; it exists so a future health/ops surface has something to log
// without threading new counters through the sync loop.
type Stats struct {
	Captured int // messages that landed as activities (new or idempotent replay)
	Skipped  int // messages intentionally dropped (automated/system mail, unparseable, oversized)
	Contacts int // distinct counterparties seen across the captured messages
}

var (
	_ connector.Connector       = (*Connector)(nil)
	_ connector.AccountLabeler  = (*Connector)(nil)
	_ connector.ContainerLister = (*Connector)(nil)
)

// Credentials is the request payload the transport hands to Authenticate.
// The transport marshals it into the opaque AuthRequest.Payload; the
// password lives here only for the span of the login and is never persisted.
type Credentials struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Email       string `json:"email"`
	Password    string `json:"password"`
	Mailbox     string `json:"mailbox"`
	MaxMessages int    `json:"max_messages"`
	// SMTP, when set, turns sending on. Nil keeps the connection read-only.
	SMTP *SMTPSettings `json:"smtp,omitempty"`
}

// AuthRequestFrom packages credentials into the opaque connector AuthRequest.
func AuthRequestFrom(creds Credentials) (connector.AuthRequest, error) {
	payload, err := json.Marshal(creds) //nolint:gosec // transient credentials — marshaled into the opaque AuthRequest for this one call, never persisted or logged
	if err != nil {
		return connector.AuthRequest{}, fmt.Errorf("imap: encoding credentials: %w", err)
	}
	return connector.AuthRequest{Payload: payload}, nil
}

// ErrLoginRejected marks an authentication failure the server reported
// (bad user/password/host). The transport maps it to an actionable 422
// without echoing the provider's raw message. Wraps the shared connector
// vocabulary so the registry parks, not retries (ADR-0063).
var ErrLoginRejected = fmt.Errorf("imap: the mailbox rejected these credentials: %w", connector.ErrAuthRejected)

// ErrUnreachable marks a transport-level failure reaching the server
// (DNS, TCP, TLS, timeout). The transport maps it to a 502 without
// leaking the underlying network detail; the registry backs off and retries.
var ErrUnreachable = fmt.Errorf("imap: could not reach the mail server: %w", connector.ErrUnreachable)

func (c *Connector) Descriptor() connector.Descriptor {
	return connector.Descriptor{
		Name:     connectorName,
		Version:  "1",
		Scopes:   []principal.Scope{principal.ScopeRead},
		RiskTier: mcp.TierAutoExecute, // read-only capture
		Produces: []datasource.EntityType{datasource.EntityActivity},
	}
}

// Authenticate probes the credentials end to end and returns the sealed
// bundle the registry vaults; see authenticateStanding (standing.go).
func (c *Connector) Authenticate(ctx context.Context, req connector.AuthRequest) (connector.Auth, error) {
	return c.authenticateStanding(ctx, req)
}

// Sync dials fresh and advances the persisted UID cursor; see syncStanding
// (standing.go).
func (c *Connector) Sync(ctx context.Context, auth connector.Auth, cursor connector.Cursor, sink connector.Sink) (connector.Cursor, error) {
	return c.syncStanding(ctx, auth, cursor, sink)
}

// capture processes one message's raw bytes: parse, drop if
// automated/unparseable/suppressed, else upsert through the Sink and tally the
// counterparty. A dropped message is counted as skipped and returns nil; only
// a real Sink write fault returns a non-nil error (which stops the pull).
func (c *Connector) capture(ctx context.Context, raw []byte, sink connector.Sink, st *syncState, receivedAt time.Time) error {
	parsed, err := mailmap.Parse(raw, st.owner)
	if err != nil {
		// A single unparseable message is dropped, not fatal — one bad MIME
		// structure must not abort the whole pull.
		st.stats.Skipped++
		return nil
	}
	if _, drop := parsed.SkipReason(); drop {
		if err := mailmap.RecordIfBounce(ctx, raw, c.bounces, mailmap.BounceAuthority{}); err != nil {
			return err
		}
		st.stats.Skipped++
		return nil
	}
	parsed = parsed.AttestSentByOwner(st.sentMailbox)
	rec := parsed.ToRecord(connectorName, raw)
	rec.ProviderReceivedAt = receivedAt
	// The mailbox this pull selected, so an owner who keeps a container out of
	// the CRM is answered before the message is stored. Set here rather than in
	// mailmap.ToRecord because the mailbox is a property of the SESSION and not
	// of the RFC822 bytes — which is also why Normalize, the pure re-parse of
	// those bytes, carries none.
	if st.mailbox != "" {
		rec.Containers = []string{connector.Container(connectorName, st.mailbox)}
	}
	if _, err := sink.Upsert(ctx, rec); err != nil {
		if errors.Is(err, connector.ErrSkip) {
			// The Sink dropped it (e.g. an erased subject's suppression list) —
			// a deliberate skip, counted like any other.
			st.stats.Skipped++
			return nil
		}
		return err
	}
	st.stats.Captured++
	if cp := parsed.Counterparty(); cp != "" {
		st.contacts[strings.ToLower(cp)] = struct{}{}
	}
	return nil
}

// Normalize maps ONE raw RFC822 message to its activity record. It is pure
// (no I/O) so the mapping is the test-guarded surface; it returns an
// ErrSkip-wrapped error for mail this connector intentionally drops.
func (c *Connector) Normalize(_ context.Context, raw connector.RawRecord) ([]connector.NormalizedRecord, error) {
	parsed, err := mailmap.Parse(raw, c.owner)
	if err != nil {
		return nil, err
	}
	if reason, drop := parsed.SkipReason(); drop {
		return nil, fmt.Errorf("imap: dropping %s (%s): %w", parsed.ID(), reason, connector.ErrSkip)
	}
	return []connector.NormalizedRecord{parsed.ToRecord(connectorName, raw)}, nil
}

// HealthCheck dials and logs in with the sealed bundle to confirm the
// mailbox is still reachable with these credentials — a fresh probe, since
// the persisted connector keeps no live session between calls.
func (c *Connector) HealthCheck(ctx context.Context, auth connector.Auth) error {
	var creds Credentials
	if err := json.Unmarshal(auth, &creds); err != nil {
		return fmt.Errorf("imap: malformed auth bundle: %w", err)
	}
	_, _, end, err := c.boundedSession(ctx, creds, pullDeadline)
	if err != nil {
		return err
	}
	end()
	return nil
}

// AccountLabel reports the mailbox login this connection authenticates as.
func (c *Connector) AccountLabel(auth connector.Auth) (string, error) {
	var creds Credentials
	if err := json.Unmarshal(auth, &creds); err != nil {
		return "", fmt.Errorf("imap: malformed auth bundle: %w", err)
	}
	return creds.Email, nil
}

// readMessageBodyUID reads the message's BODY[] literal (bounded to
// maxRawLen) and captures its UID (the sync watermark). It walks the FETCH
// data items to the end so the streamed literal is fully consumed (or
// discarded, past the cap) before the next message — leaving it half-read
// would desync the connection.
func readMessageBodyUID(msg *imapclient.FetchMessageData, conn net.Conn) ([]byte, uint32, time.Time, error) {
	var raw []byte
	var readErr error
	var uid uint32
	var receivedAt time.Time
	found := false
	for {
		item := msg.Next()
		if item == nil {
			break
		}
		switch it := item.(type) {
		case imapclient.FetchItemDataInternalDate:
			receivedAt = it.Time.UTC()
		case imapclient.FetchItemDataUID:
			uid = uint32(it.UID)
		case imapclient.FetchItemDataBodySection:
			if it.Literal == nil || found {
				continue
			}
			body := streamedBody{Reader: it.Literal, conn: conn}
			raw, readErr = readCapped(body)
			if errors.Is(readErr, errMessageTooLarge) {
				// The rest of a skipped message is no reply the parser holds either.
				if _, err := io.Copy(io.Discard, body); err != nil {
					readErr = err
				}
			}
			found = true
		}
	}
	if !found {
		return nil, uid, receivedAt, errNoBodySection
	}
	return raw, uid, receivedAt, readErr
}

// readCapped reads at most maxRawLen bytes from r; a source larger than the cap
// is rejected as too-large rather than truncated (a truncated MIME blob is not
// parseable, honest evidence). It reads one byte past the cap to distinguish
// "exactly at the cap" from "over".
func readCapped(r io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxRawLen+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxRawLen {
		return nil, errMessageTooLarge
	}
	return raw, nil
}

// boundedWindow clamps a requested pull size onto [1, maxMessagesCap].
func boundedWindow(requested int) uint32 {
	if requested > 0 && requested <= maxMessagesCap {
		return uint32(requested)
	}
	return uint32(maxMessagesCap)
}

// ListContainers returns the account's mailboxes, satisfying
// connector.ContainerLister.
//
// One LIST over the whole account ("*" under the empty reference), because a
// picker asks about the mailbox somebody keeps private mail in and that is
// rarely beside the one being captured. The server's own hierarchy delimiter is
// left in the name: "INBOX/Privat" is what the owner reads in their client, and
// rewriting it to something tidier would offer a name no rule can match.
//
// \Noselect mailboxes are dropped. They are hierarchy nodes rather than places
// mail sits — a folder that cannot be opened cannot hold a message to exclude —
// and offering one gives somebody a choice that excludes nothing.
// Never truncated: a listing past the session's time or read budget fails
// rather than answering part of the account.
func (c *Connector) ListContainers(
	ctx context.Context, auth connector.Auth,
) ([]connector.NamedContainer, bool, error) {
	var creds Credentials
	if err := json.Unmarshal(auth, &creds); err != nil {
		return nil, false, fmt.Errorf("imap: malformed auth bundle: %w", err)
	}
	client, _, end, err := c.boundedSession(ctx, creds, pullDeadline)
	if err != nil {
		return nil, false, err
	}
	defer end()

	mailboxes, err := client.List("", "*", nil).Collect()
	if err != nil {
		// Joined with ErrUnreachable like every other failed command on this
		// transport: a LIST that did not answer is the server not answering,
		// and the caller tells "we could not ask" apart from "no folders".
		return nil, false, fmt.Errorf("imap: listing the account's mailboxes: %w",
			errors.Join(ErrUnreachable, err))
	}
	out := make([]connector.NamedContainer, 0, len(mailboxes))
	for _, m := range mailboxes {
		if m.Mailbox == "" || slices.Contains(m.Attrs, imap.MailboxAttrNoSelect) {
			continue
		}
		// The id and the name are the SAME string here, and that is the
		// provider's doing rather than a shortcut: an IMAP mailbox is named by
		// its path, so there is no opaque token to hide behind a label.
		out = append(out, connector.NamedContainer{ID: m.Mailbox, Name: m.Mailbox})
	}
	return out, false, nil
}
