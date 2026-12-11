// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package connector

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// The shared sync-failure vocabulary (ADR-0063). Providers wrap their own
// package errors with these so the registry can schedule without knowing any
// provider: auth parks the connection until its human reconnects, a rate
// limit honors Retry-After, everything else backs off — and no class ever
// tombstones a connection.

// ErrAuthRejected marks a credential the provider refused: expired, revoked,
// or insufficient. The connection needs its human, not a retry.
var ErrAuthRejected = errors.New("connector: authorization rejected")

// ErrUnreachable marks a transient provider/network failure worth backing
// off and retrying.
var ErrUnreachable = errors.New("connector: provider unreachable")

// ErrSendOutcomeUnknown marks a transmission whose OUTCOME the provider never
// reported: the request went out and no usable answer came back — a timeout, a
// reset connection, a response that could not be read. The message may be on
// its way and may not, and nothing on hand can tell.
//
// Separate from ErrUnreachable because retrying is only safe where a retry can
// DISCOVER that an earlier attempt transmitted. Mail can: the staged RFC822
// identity is searchable at the provider. Telegram's sendMessage offers neither
// an idempotency key nor a prior-send lookup, so a retry would message a
// customer twice with nothing able to detect it.
//
// A caller therefore NEVER retries this class — the delivery stops with the
// uncertainty on the record. Only a seam that cannot detect a prior send may
// report it.
var ErrSendOutcomeUnknown = errors.New("connector: the provider never reported the outcome of this transmission")

// ErrRecipientUnreachable marks a recipient the provider will not deliver to,
// permanently: on a messaging channel, a customer who blocked the sender or an
// account that no longer exists. The provider gave a DEFINITE answer, so nothing
// was transmitted and the message may be re-addressed elsewhere — but no retry
// and no reconnection changes the verdict.
//
// Separate from ErrAuthRejected because the two send an operator after opposite
// problems: a credential fault is repaired by reconnecting, a blocked recipient
// is not repaired at all, and telling an operator to rotate a working credential
// wastes the one action they were given.
//
// Only a seam that can TELL the two apart may report it.
var ErrRecipientUnreachable = errors.New("connector: the provider will not deliver to this recipient")

// ErrRecipientNotAllowed marks a recipient missing from the list a sender may
// message, as a test number has. Adding them to that list is the repair, so it
// is told apart from a block. errors.Is still matches ErrRecipientUnreachable.
var ErrRecipientNotAllowed = fmt.Errorf("connector: this sender may only message the recipients on its allowed list: %w",
	ErrRecipientUnreachable)

// ErrOutsideReplyWindow marks a message to someone the provider only lets the
// sender answer within a window after they last wrote, when that window has
// passed. The provider gave a definite answer and nothing was transmitted, and
// no retry helps until they write again.
var ErrOutsideReplyWindow = errors.New("connector: the recipient last wrote outside the provider's reply window")

// ErrClarificationRecipient refuses a question to someone who is no verified
// member of the workspace. A company account asks only its own colleagues.
var ErrClarificationRecipient = errors.New("a company account asks only a verified colleague who wrote the messages they forwarded")

// ErrCursorGone marks a stored sync watermark the provider no longer honors
// (e.g. Gmail 404 on an old historyId): the connector recovers with its
// bounded re-list; the registry records the class, nothing more.
var ErrCursorGone = errors.New("connector: sync cursor no longer valid")

// ErrSourceRefused marks a source that cannot be read at all, such as a damaged
// file. Another attempt reads the same bytes and fails the same way, so the
// run ends instead of retrying.
var ErrSourceRefused = errors.New("connector: the source cannot be read")

// ErrRateLimited is the errors.Is target for RateLimitedError.
var ErrRateLimited = errors.New("connector: provider rate limit")

// RateLimitedError carries the provider's Retry-After. RetryAfter zero means
// the provider named no delay — the caller falls back to its own backoff.
// Reason is which of the provider's limits was met, one of the RateLimit*
// reasons below ("" when the connector names none), and Status the HTTP status
// that carried it (0 when unknown).
type RateLimitedError struct {
	RetryAfter time.Duration
	Reason     string
	Status     int
}

func (e *RateLimitedError) Error() string {
	if e.RetryAfter > 0 {
		return fmt.Sprintf("connector: provider rate limit (retry after %s)", e.RetryAfter)
	}
	return "connector: provider rate limit"
}

// Is makes every RateLimitedError answer errors.Is(err, ErrRateLimited), so
// callers classify on the sentinel and read Retry-After via errors.As.
func (e *RateLimitedError) Is(target error) bool { return target == ErrRateLimited }

// MailboxScoped identifies limits that do not require other mailboxes to stop.
func (e *RateLimitedError) MailboxScoped() bool {
	return e.Reason == RateLimitUser || e.Reason == RateLimitConcurrent
}

// The closed set RateLimitedError.Reason is drawn from, so a metric label and
// a log field stay bounded. The provider-specific codes are Google's spellings;
// RateLimitConcurrent is a per-user concurrency cap, RateLimitOther a code the
// connector does not know, RateLimitUnspecified a refusal that named none.
const (
	RateLimitConcurrent  = "concurrent"
	RateLimitUser        = "userRateLimitExceeded"
	RateLimitDaily       = "dailyLimitExceeded"
	RateLimitQuota       = "quotaExceeded"
	RateLimitRate        = "rateLimitExceeded"
	RateLimitGeneric     = "limitExceeded"
	RateLimitOther       = "other"
	RateLimitUnspecified = "unspecified"
)

var rateLimitReasons = map[string]bool{
	RateLimitConcurrent: true, RateLimitUser: true, RateLimitDaily: true, RateLimitQuota: true,
	RateLimitRate: true, RateLimitGeneric: true, RateLimitOther: true, RateLimitUnspecified: true,
}

// RateLimitReasonLabel folds a reason onto the closed set: unspecified when it
// is empty, other when it is not one of the set.
func RateLimitReasonLabel(reason string) string {
	switch {
	case reason == "":
		return RateLimitUnspecified
	case rateLimitReasons[reason]:
		return reason
	default:
		return RateLimitOther
	}
}

// RateLimitLogAttr answers the reason and status of a rate limit err carries as
// one inlined log attribute, or the empty attribute a handler omits when err is
// no rate limit.
func RateLimitLogAttr(err error) slog.Attr {
	limited, ok := errors.AsType[*RateLimitedError](err)
	if !ok {
		return slog.Attr{}
	}
	return slog.Group("", "reason", RateLimitReasonLabel(limited.Reason), "status", limited.Status)
}

// ProviderError carries the provider's OWN diagnosis alongside the shared class.
// The class answers "park or retry?", which is all the scheduler needs, but not
// WHY — and two failures that schedule identically can need opposite human
// responses: a refused credential wants its human to reconnect, an API never
// enabled for the deployment wants an administrator. Op, Status and Reason are
// what turn "the authorization was rejected" into an actionable log line.
//
// Reason is the provider's fixed machine code, never its prose message and never
// a fragment of its body: the raw body stops at the transport boundary.
//
// It classifies exactly as the sentinel it wraps, so scheduling can never come
// to depend on the detail.
type ProviderError struct {
	// Op is the failing call, in the provider's own terms: an API path
	// ("/calendars/primary") or the handshake step ("token").
	Op string
	// Status is the provider's HTTP status. Every construction site is an
	// HTTP-response path, so it is always set — a transport failure that never
	// reached a response carries its own wrapped sentinel instead.
	Status int
	// Reason is the provider's machine reason code; empty when it named none.
	Reason string
	// Class is the ADR-0063 sentinel (through the connector's own wrapper, so
	// the provider's log identity survives) this failure classifies as.
	Class error
}

func (e *ProviderError) Error() string {
	op := boundedOp(e.Op)
	if e.Reason != "" {
		return fmt.Sprintf("%s: provider said %d %s: %v", op, e.Status, e.Reason, e.Class)
	}
	return fmt.Sprintf("%s: provider said %d: %v", op, e.Status, e.Class)
}

// maxOpLen bounds the rendered call name. Op carries provider-supplied path
// segments on some calls (a message id, a continuation link's path), and this
// string is not only logged — a sync failure persists it as the detail of a
// system_log row — so the same amplification bound Reason gets applies here.
// Truncation is visible rather than silent: an operator sees the ellipsis and
// knows the name was longer.
const maxOpLen = 120

// boundedOp truncates on a RUNE boundary. A byte-offset cut can split a UTF-8
// sequence, and this string is bound for a jsonb column: the encoder replaces
// the broken bytes, so what an operator would read is a mangled tail in the one
// record that explains a failure. Cutting short of the boundary keeps the
// truncated name valid text.
func boundedOp(op string) string {
	return textcut.BytesMarked(op, maxOpLen, "…")
}

// maxReasonLen bounds a machine reason. Every real one is a short identifier
// (Google's accessNotConfigured, OAuth2's invalid_grant, Graph's
// InvalidAuthenticationToken); the bodies they are parsed out of, by contrast,
// are read up to megabytes. Without a bound, one hostile or corrupted response
// could put an arbitrarily long string into a log line and into the system_log
// row a sync failure writes.
//
// Microsoft's finer-grained AADSTS codes live in error_description, which no
// parser here reads (it is free prose): an operator gets invalid_client and the
// remedy that follows from it, which is the same remedy either way.
const maxReasonLen = 64

// MachineReason accepts s only if it looks like a provider's machine code — a
// short identifier of letters, digits, '_', '-' and '.' — and returns "" for
// anything else. Every parser passes its extracted reason through here, so
// prose, an oversized value, and control characters (a newline would be a
// log-forgery attempt) are all rejected at one chokepoint rather than trusted
// because the provider is nominally reputable.
func MachineReason(s string) string {
	if s == "" || len(s) > maxReasonLen {
		return ""
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '_', r == '-', r == '.':
		default:
			return ""
		}
	}
	return s
}

// Unwrap exposes the wrapped class, so errors.Is(err, ErrAuthRejected) — and
// every other sentinel check — answers exactly as it did before the detail
// was carried.
func (e *ProviderError) Unwrap() error { return e.Class }

// ProviderReason returns the provider's machine reason code carried by err, or
// "" when err carries none. It is the one read path for the detail, so a
// caller never has to know whether the error is wrapped.
func ProviderReason(err error) string {
	if pe, ok := errors.AsType[*ProviderError](err); ok {
		return pe.Reason
	}
	return ""
}
