// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

// The erasure-suppression probe (A13): erased subjects live on as
// hashes in erasure_suppression, and every ingest path that could
// resurrect one consults the SAME spelling — the eraser writes with
// SuppressionHash, capture reads with EmailSuppressed; a second
// hand-rolled hash would silently fork the list.

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/mailidentity"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// SuppressionHash is the one identifier hashing rule, in the form a writer
// stores now. It is an HMAC under the installation's suppression key over the
// sha256 of the trimmed, lowercased value. Without a bound key it is the sha256.
// Writer and reader must normalize identically or a stray space resurrects an
// erased subject. A writer stamps SuppressionKeyID beside it.
func SuppressionHash(ctx context.Context, value string) string {
	digest := identifierDigest(value)
	if key, ok := currentIdentifierKey(ctx); ok {
		return key.keyed(digest)
	}
	return digest
}

// EscapeLike neutralizes LIKE/ILIKE wildcards in a value that is about
// to be embedded in a pattern. Postgres' default LIKE escape is the
// backslash, so no ESCAPE clause is needed. An identifier containing %
// or _ must match itself, not everything: in an erasure purge an
// unescaped % would delete the whole evidence store.
func EscapeLike(value string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(value)
}

// EscapeLikeSQL is EscapeLike for an operand that exists only inside the
// statement, such as a column or a bound parameter. The chain it returns
// holds raw `%` verbs, so splice it in through %s, never into a format string.
func EscapeLikeSQL(expr string) string {
	return `replace(replace(replace(` + expr + `, '\', '\\'), '%', '\%'), '_', '\_')`
}

// EmailSuppressed reports whether an address belongs to an erased
// subject in this INSTALLATION. There is no tenant predicate and there is
// nothing for one to key on: core 0217 (ADR-0091) retired every isolation
// policy and core 0255 dropped erasure_suppression.workspace_id outright,
// so the list is installation-wide by construction. What makes that the
// right scope is ADR-0061 — one installation serves one company,
// and an installation holds one company for good.
// Naming the guarantee matters here more than most places: this is an
// erasure gate, and the expensive mistake is a later reader assuming
// something narrower already scoped it.
//
// A row the subject lifted no longer refuses the address.
func EmailSuppressed(ctx context.Context, tx pgx.Tx, email string) (bool, error) {
	suppressed, err := SuppressedEmails(ctx, tx, []string{email})
	return suppressed[correspondence.Fold(email)], err
}

// SuppressedEmails batches durable erasure checks before a participant list is admitted.
func SuppressedEmails(ctx context.Context, tx pgx.Tx, emails []string) (map[string]bool, error) {
	result := map[string]bool{}
	if len(emails) == 0 {
		return result, nil
	}
	args := []any{EmailSuppressionForms(ctx, emails...)}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT value_hash FROM erasure_suppression WHERE kind='email' AND value_hash=ANY($%d::text[]) AND lifted_at IS NULL`, len(args)), args...)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	held := map[string]bool{}
	for _, hash := range found {
		held[hash] = true
	}
	// An address erased in one spelling of its domain is erased in the other.
	for _, email := range emails {
		for _, form := range EmailSuppressionForms(ctx, email) {
			if held[form] {
				result[correspondence.Fold(email)] = true
			}
		}
	}
	return result, nil
}

// EmailSuppressionForms answers the hashes the erasure list holds addresses
// under: each spelling of the domain, keyed and unkeyed.
func EmailSuppressionForms(ctx context.Context, emails ...string) []string {
	return SuppressionForms(ctx, EmailLookups(emails...)...)
}

// ErasedIdentifierCode is the contract's machine code for a write refused
// because the identifier belongs to an erased subject.
const ErasedIdentifierCode = "address_erased"

// ErasedIdentifierError refuses a write that would store an erased subject's
// address or channel account again. It names the field and nothing else: the
// caller typed the value, and whose record it once was is gone.
type ErasedIdentifierError struct {
	Field string
}

func (e *ErasedIdentifierError) Error() string {
	return "storekit: " + e.Field + " is on the erasure list and is not stored again"
}

// FieldFault answers 422 naming the field the caller must leave out.
func (e *ErasedIdentifierError) FieldFault() (field, code, message string) {
	return e.Field, ErasedIdentifierCode,
		"This address is on the erasure list and is not stored again. Leave the address out."
}

// ErasureAdmission says whether a contact write may store an address the
// erasure list names. Every write refuses one, except a public booking.
type ErasureAdmission int

const (
	// RefuseErased is the default for a contact write.
	RefuseErased ErasureAdmission = iota
	// AdmitSelfBooking is the public booking page alone. A refusal there would
	// tell an anonymous caller that the address was erased. Booking a meeting
	// with consent is the admission, and the host sees a real meeting. The erasure list keeps the address.
	AdmitSelfBooking
)

// RefuseErasedEmail is RefuseErasedEmails for one address.
func RefuseErasedEmail(ctx context.Context, tx pgx.Tx, field, email string) error {
	return RefuseErasedEmails(ctx, tx, field, []string{email})
}

// RefuseErasedEmails is the check every writer of an address runs: a hit on
// any address is an *ErasedIdentifierError naming field.
//
// It takes the eraser's subject lock over all the addresses at once, in
// LockSubjectKeys' one order, before it reads the list. Without the lock an
// erasure can commit between this read and the caller's insert, and the
// erased address lands anyway. The lock is held to commit.
func RefuseErasedEmails(ctx context.Context, tx pgx.Tx, field string, emails []string) error {
	if len(emails) == 0 {
		return nil
	}
	if err := LockSubjectKeys(ctx, tx, nil, emails); err != nil {
		return err
	}
	for _, email := range emails {
		suppressed, err := EmailSuppressed(ctx, tx, email)
		if err != nil {
			return fmt.Errorf("storekit: checking an address against the erasure list: %w", err)
		}
		if suppressed {
			return &ErasedIdentifierError{Field: field}
		}
	}
	return nil
}

// ChannelIdentityHash is the suppression key for a messaging-channel
// identity: "provider:channel_user_id" under the hashing rule above,
// applied per FIELD before they are joined. The two sides read the value
// from different places — the eraser from the stored column, the ingest
// probe from a freshly parsed provider payload — so trimming only the
// joined string would let whitespace on one side alone fork the list.
//
// The bot (channel) id is deliberately absent. Telegram user ids are
// GLOBAL rather than bot-scoped, so keying on the bot would make an
// erasure stop holding the moment the workspace rotated its bot — the
// erased subject's next message would resurrect them, with nothing
// erroring and nothing logged. contact_channel_identity's unique key omits
// the bot id for the same reason (0152).
func ChannelIdentityHash(ctx context.Context, provider, channelUserID string) string {
	return SuppressionHash(ctx, channelIdentityValue(provider, channelUserID))
}

// ChannelSuppressionAccount is the account string every writer and reader of the
// channel suppression list keys an identity by. An identity seen through no
// connected account is its bare id. Entries written before scopes existed, and
// every Telegram entry, stay valid. A scoped identity is the scope and the id
// behind a control character and a length prefix. No provider id holds that
// character, so no pair can spell another pair or a bare id.
func ChannelSuppressionAccount(scope, channelUserID string) string {
	if scope == "" {
		return channelUserID
	}
	return "\x1f" + strconv.Itoa(len(scope)) + "\x1f" + scope + channelUserID
}

// ChannelRawSubjectKey is how a raw_capture row names one channel identity in
// channel_subjects. Every network that stores a raw row writes it for the
// identities of the message. An erasure or access request reads it, so none of
// them parses a provider's payload to find its subject.
func ChannelRawSubjectKey(provider, scope, channelUserID string) string {
	return provider + ":" + ChannelSuppressionAccount(scope, channelUserID)
}

// ChannelRawAuthorKey names an identity whose words a raw row quotes without
// being theirs, such as the author of a forward. An erasure finds the row by it.
// An access request must not disclose the row, because the sender is in it too.
func ChannelRawAuthorKey(provider, scope, channelUserID string) string {
	return "by:" + ChannelRawSubjectKey(provider, scope, channelUserID)
}

// ChannelIdentityForms is SuppressionForms for a channel account.
func ChannelIdentityForms(ctx context.Context, provider, channelUserID string) []string {
	return SuppressionForms(ctx, channelIdentityValue(provider, channelUserID))
}

func channelIdentityValue(provider, channelUserID string) string {
	return strings.TrimSpace(provider) + ":" + strings.TrimSpace(channelUserID)
}

// ChannelIdentitySuppressed reports whether a channel identity belongs to
// an erased subject in this installation, under exactly the scope
// EmailSuppressed documents. It is the channel twin of EmailSuppressed: an
// ingest path that can create or re-bind a Contact from an inbound message
// consults it first.
func ChannelIdentitySuppressed(ctx context.Context, tx pgx.Tx, provider, channelUserID string) (bool, error) {
	var suppressed bool
	err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM erasure_suppression WHERE kind = 'channel_identity' AND value_hash = ANY($1) AND lifted_at IS NULL)`,
		ChannelIdentityForms(ctx, provider, channelUserID)).Scan(&suppressed)
	return suppressed, err
}

// RefuseErasedChannelIdentity is RefuseErasedEmail for a channel account,
// under the same lock.
func RefuseErasedChannelIdentity(ctx context.Context, tx pgx.Tx, field, provider, channelUserID string) error {
	if err := LockChannelIdentities(ctx, tx, []ChannelIdentityKey{{Provider: provider, ChannelUserID: channelUserID}}); err != nil {
		return err
	}
	suppressed, err := ChannelIdentitySuppressed(ctx, tx, provider, channelUserID)
	if err != nil {
		return fmt.Errorf("storekit: checking a channel account against the erasure list: %w", err)
	}
	if suppressed {
		return &ErasedIdentifierError{Field: field}
	}
	return nil
}

// ChannelIdentityKey names one channel account for the lock below: the same
// (provider, channel_user_id) pair the hash and the probe above are built from.
type ChannelIdentityKey struct {
	Provider      string
	ChannelUserID string
}

// LockChannelIdentities blocks until the calling transaction exclusively owns
// every named account, and holds them until it ends. It is the mutex between
// an erasure and an ingest of the SAME human, and both sides must take it or
// neither is protected.
//
// The probe above cannot carry that on its own. Postgres runs these
// transactions at READ COMMITTED, so an ingest that probes, finds nothing, and
// then writes can have a whole erasure commit between its two statements: the
// row it goes on to write names a subject whose suppression is already armed,
// which guarantees contact_channel_identity is never recreated — and every lane
// that could reach that row later (the erasure raw purge, the SAR raw section)
// drives off exactly those rows. Re-probing after the write narrows the window
// without closing it, because the erasure's own purge has already run by the
// time it commits. Serializing the two is the only answer that holds.
//
// The key is per account since ADR-0091 §5 dropped its workspace half, so two
// humans' deliveries never wait on each other and an erasure only ever stalls
// the subject it is erasing. hashtextextended is Postgres' own hash of that
// identity hash, so the key is derived in ONE place for both callers rather
// than in Go on one side and SQL on the other.
//
// The accounts are locked in a FIXED order, deduplicated: two transactions
// taking the same pair in opposite orders would deadlock, and Postgres would
// resolve that by killing one of them — an erasure or a customer's message
// lost to an ordering nobody chose.
func LockChannelIdentities(ctx context.Context, tx pgx.Tx, keys []ChannelIdentityKey) error {
	return LockSubjectKeys(ctx, tx, keys, nil)
}

// LockSubjectKeys is the same mutex over EVERY identifier one subject can be
// recognised by — their channel accounts and their addresses alike.
//
// Both families are needed because either one alone leaves the other unguarded,
// and the gap is not symmetric. An erasure reads the subject's own identifiers:
// a mail-only subject holds no channel account, so locking accounts alone makes
// the eraser take no lock at all, and an inbound message naming that subject by
// ADDRESS then serializes against nothing. It can bind a live channel account to
// the subject mid-purge; the erasure works from its pre-erasure read, so that
// binding is neither purged nor suppressed, and the account outranks the address
// in the resolution ladder — so the certified-erased subject stays reachable and
// no later erasure can find them by the address that has already been destroyed.
//
// The two families share ONE ordering, which is why they share one function.
// Locking accounts in one function and addresses in another would let two
// transactions take the same pair in opposite orders, and Postgres resolves that
// by killing one of them — an erasure or a customer's message lost to an
// ordering nobody chose. Hashing both into a single sorted, deduplicated set
// makes that impossible to express.
func LockSubjectKeys(ctx context.Context, tx pgx.Tx, keys []ChannelIdentityKey, emails []string) error {
	for _, hash := range SubjectLockKeys(keys, emails) {
		if _, err := tx.Exec(ctx, `
			SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
			hash); err != nil {
			return fmt.Errorf("storekit: locking a subject identifier against a concurrent erasure: %w", err)
		}
	}
	return nil
}

// SubjectLockKeys keeps session readers and transaction writers in the same
// identifier namespace, including both supported spellings of an address.
func SubjectLockKeys(keys []ChannelIdentityKey, emails []string) []string {
	hashes := make([]string, 0, len(keys)+len(emails))
	// The unkeyed digest, so the lock never depends on which key is bound.
	for _, key := range keys {
		hashes = append(hashes, identifierDigest(channelIdentityValue(key.Provider, key.ChannelUserID)))
	}
	// Writers of either spelling of one mailbox share its identity lock.
	for _, email := range emails {
		hashes = append(hashes, identifierDigest(email), identifierDigest(mailidentity.FoldAddress(email)))
	}
	slices.Sort(hashes)
	return slices.Compact(hashes)
}

// LockTranscriptBody serialises a reading of one activity's transcript against
// the engines that destroy it, and holds it until the transaction ends.
//
// It is the mutex between a reading and an erasure of the SAME body, and both
// sides must take it or neither is protected. A reading loads the lines, puts
// them to a model — seconds — and only then stages proposals quoting up to 500
// characters of them. Nothing ordered that against the two engines that empty
// the same activity, so an erasure could land in the middle: the timeline scrub
// nulled the body, the citing scrub found no proposals because none were staged
// yet, and the tombstone committed certifying the words destroyed. The worker
// then came back and staged them.
//
// Nothing heals that. The erasure set archived_at, so the retention selector
// (`archived_at IS NULL`) can never pick the activity up again; the body is
// NULL, so the transcript selector (`body IS NOT NULL`) cannot either; and a
// subject-only activity is redacted by no other contact's erasure. The
// quotations stay in the approvals inbox permanently.
//
// A re-check without this lock only narrows the window while reading as
// complete, which is worse than the honest gap.
//
// The activities are locked in a FIXED order, deduplicated, for the reason
// LockChannelIdentities states: two transactions taking one pair in opposite
// orders deadlock, and Postgres resolves that by killing one — an erasure or a
// rep's reading lost to an ordering nobody chose.
func LockTranscriptBody(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID) error {
	sorted := slices.Clone(activityIDs)
	slices.SortFunc(sorted, func(a, b ids.UUID) int { return strings.Compare(a.String(), b.String()) })
	for _, id := range slices.Compact(sorted) {
		if _, err := tx.Exec(ctx, `
			SELECT pg_advisory_xact_lock(hashtextextended('activity_transcript:' || $1, 0))`,
			id.String()); err != nil {
			return fmt.Errorf("storekit: locking an activity's transcript against a concurrent erasure: %w", err)
		}
	}
	return nil
}
