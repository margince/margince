// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// A seat's OTHER addresses: a send-as alias, a private domain the same contact
// reads, an address they forward from.
//
// Mail among a contact's own addresses is not correspondence with anybody, and
// an alias is not a contact. The sink reads this list twice — once to decide a
// message is wholly internal (internalOnlyTx) and once to decide who the
// creation ladder is even about (ladderSubjectTx) — so an address a seat
// declares as their own can never become a contact record.
//
// Per USER, never per workspace. One seat's alias says nothing about another
// seat's mail, and a workspace-wide list would let anyone silence a colleague's
// counterparty by claiming their address. The workspace's own mail DOMAINS are
// a different list (workspace_email_domain) saying "we are all colleagues here";
// this one says "that is also me".

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
)

// The identity vocabulary, the Go spelling of the table's CHECKs. The kinds
// are exclusion kinds by design: both answer "which addresses does this rule
// cover". One spelling lets them share validRuleValue, so no second parser
// folds case differently on some path nobody tests.
const (
	IdentityKindAddress = ExclusionKindAddress
	IdentityKindDomain  = ExclusionKindDomain

	// IdentitySourceUser is a seat typing in their own address.
	IdentitySourceUser = "user"
	// IdentitySourceProvider is an address a provider attests. Nothing writes
	// it yet: reading Gmail's sendAs list needs a scope the grant does not
	// request, and asking for a wider scope is a decision about what the
	// product asks of a user rather than a detail of this store.
	IdentitySourceProvider = "provider"
	// IdentitySourceDeliveredTo is a forwarding alias the product discovered
	// from the receiving server's own delivery header (aliasdiscovery.go). Its
	// own word rather than 'user', because a seat looking at an address they
	// never typed deserves to see that it was inferred — and to remove it.
	IdentitySourceDeliveredTo = "delivered_to"
)

// aliasDiscoveryActor is what created_by records for an identity nobody typed.
// The column takes a principal in the contract's declared grammar, and the
// discovery runs under the capturing connector — but naming that connector
// would say a provider attested this address, which is what
// IdentitySourceProvider means and is not what happened.
const aliasDiscoveryActor = "system:alias-discovery"

// OwnerIdentity is one of a seat's own addresses as stored.
type OwnerIdentity struct {
	ID        ids.UUID
	UserID    ids.UUID
	Kind      string
	Value     string
	Source    string
	CreatedAt time.Time
}

// OwnerIdentityStore reads and writes the per-seat identity list.
type OwnerIdentityStore struct {
	db             *database.DB
	addressClaimed AddressClaimHook
	// addressWithdrawn undoes addressClaimed when the claim is withdrawn.
	addressWithdrawn AddressWithdrawnHook
}

// NewOwnerIdentityStore builds the store over the app pool.
func NewOwnerIdentityStore(db *database.DB) *OwnerIdentityStore {
	return &OwnerIdentityStore{db: db}
}

// seatItself is the caller when they are a HUMAN seat acting for themselves,
// and a refusal otherwise.
//
// auth.RequireHumanOrItsAgent is not enough here: it admits the connector and
// system principals. A connector carries the granting seat's UserID, so it could
// list, add and withdraw that seat's private identities. The list says which of
// a user's mail is theirs alone, so only they or their own agent touch it.
func seatItself(ctx context.Context) (principal.Principal, error) {
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return principal.Principal{}, err
	}
	actor, err := storekit.Actor(ctx)
	if err != nil {
		return principal.Principal{}, err
	}
	if !actor.HumanOrItsAgent() || actor.UserID == ids.Nil {
		return principal.Principal{}, fmt.Errorf(
			"an owner identity is a user's own claim about themselves: %w", apperrors.ErrPermissionDenied)
	}
	return actor, nil
}

// List answers the caller's own identities and nobody else's. A colleague's
// alias is not a workspace fact: it says which of their mail is private, which
// is the thing this list exists to protect.
func (s *OwnerIdentityStore) List(ctx context.Context) ([]OwnerIdentity, error) {
	actor, err := seatItself(ctx)
	if err != nil {
		return nil, err
	}
	var out []OwnerIdentity
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, user_id, kind, value, source, created_at
			  FROM capture_owner_identity
			 WHERE user_id = $1
			 ORDER BY kind, value`, actor.UserID)
		if err != nil {
			return fmt.Errorf("capture: listing owner identities: %w", err)
		}
		defer rows.Close()
		out, err = pgx.CollectRows(rows, scanOwnerIdentity)
		if err != nil {
			return fmt.Errorf("capture: listing owner identities: %w", err)
		}
		out = slices.DeleteFunc(out, func(identity OwnerIdentity) bool {
			return discoveredMachineAddress(identity.Source, identity.Value)
		})
		return nil
	})
	return out, err
}

// scanOwnerIdentity reads one row in the column order this table's SELECT list
// uses. It is a function rather than an inline loop body so a second reader
// takes the same order rather than restating it.
func scanOwnerIdentity(row pgx.CollectableRow) (OwnerIdentity, error) {
	var identity OwnerIdentity
	err := row.Scan(&identity.ID, &identity.UserID, &identity.Kind,
		&identity.Value, &identity.Source, &identity.CreatedAt)
	return identity, err
}

// Add records one of the caller's own addresses. It takes a human seat and
// nothing more: a contact claiming their own address needs no grant, and the
// claim binds only their own mail. Idempotent on the folded value, so re-adding
// answers the existing row rather than refusing.
func (s *OwnerIdentityStore) Add(ctx context.Context, kind, raw string) (OwnerIdentity, error) {
	return s.AddConfirmed(ctx, kind, raw, false)
}

// AddConfirmed is Add for a caller that may carry the answer to a question.
// A contact's address or a company's domain is stored only when confirmed.
// A consumer-mail domain is refused either way.
func (s *OwnerIdentityStore) AddConfirmed(ctx context.Context, kind, raw string, confirmed bool) (OwnerIdentity, error) {
	actor, err := seatItself(ctx)
	if err != nil {
		return OwnerIdentity{}, err
	}
	value, err := validRuleValue(identityKinds, kind, raw)
	if err != nil {
		return OwnerIdentity{}, err
	}
	var out OwnerIdentity
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := checkIdentityClaim(ctx, tx, kind, value, confirmed); err != nil {
			return err
		}
		if kind == IdentityKindAddress {
			if err := storekit.LockSeatAddressClaims(ctx, tx, value); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO capture_owner_identity (user_id, kind, value, source, created_by)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (user_id, kind, value) DO UPDATE SET value = EXCLUDED.value,
				source = CASE WHEN capture_owner_identity.source = '`+IdentitySourceDeliveredTo+`' THEN EXCLUDED.source
				ELSE capture_owner_identity.source END
			RETURNING id, user_id, kind, value, source, created_at`,
			actor.UserID, kind, value, IdentitySourceUser, actor.ID).
			Scan(&out.ID, &out.UserID, &out.Kind, &out.Value, &out.Source, &out.CreatedAt); err != nil {
			return fmt.Errorf("capture: adding an owner identity: %w", err)
		}
		if err := storekit.CaptureFactsChanged(ctx, tx); err != nil {
			return err
		}
		// A claim about an address already WAITING on a verdict retires that
		// question. Without this the gates only bind mail that arrives from
		// now on: an address deferred moments before the claim keeps its
		// pending row, a verdict lands on it afterwards, and the seat's own
		// address becomes a contact through the door the claim was made to
		// close. Only the claimant's own rows — the ledger is owner-scoped,
		// and a colleague's verdict about the same address is theirs.
		if err := retirePendingForIdentityTx(ctx, tx, actor.UserID, out); err != nil {
			return err
		}
		if err := s.addressClaimedTx(ctx, tx, out); err != nil {
			return err
		}
		// Audit-only, like the exclusion list and the own-domain list beside it:
		// the closed event catalog (events.md) carries no type for it.
		installation, err := storekit.Workspace(ctx, tx)
		if err != nil {
			return err
		}
		_, err = storekit.AuditEvent(ctx, tx, "update", captureSettingsObject,
			installation, ownerIdentityAuditImage(out))
		return err
	})
	return out, err
}

// Remove withdraws one claim, kept aside for its undo. Somebody else's answers
// not-found like a row that is not there. A refusal that told "not yours" from
// "not there" would confirm the colleague's alias.
func (s *OwnerIdentityStore) Remove(ctx context.Context, id ids.UUID) error {
	actor, err := seatItself(ctx)
	if err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := purgeExpiredWithdrawalsTx(ctx, tx); err != nil {
			return err
		}
		if err := lockIdentityClaimTx(ctx, tx, id, actor.UserID); err != nil {
			return err
		}
		var withdrawn withdrawnIdentity
		err := tx.QueryRow(ctx, `
			DELETE FROM capture_owner_identity WHERE id = $1 AND user_id = $2
			RETURNING id, user_id, kind, value, source, created_by, created_at`, id, actor.UserID).
			Scan(&withdrawn.ID, &withdrawn.UserID, &withdrawn.Kind, &withdrawn.Value,
				&withdrawn.Source, &withdrawn.createdBy, &withdrawn.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("capture: removing an owner identity: %w", err)
		}
		if err := storekit.CaptureFactsChanged(ctx, tx); err != nil {
			return err
		}
		// "archive", not a delete verb: the audit vocabulary is closed and
		// withdrawing a claim IS retiring it, as the exclusion list reads it.
		installation, err := storekit.Workspace(ctx, tx)
		if err != nil {
			return err
		}
		auditID, err := storekit.Audit(ctx, tx, "archive", captureSettingsObject,
			installation, ownerIdentityAuditImage(withdrawn.OwnerIdentity), nil)
		if err != nil {
			return err
		}
		withdrawn.auditID, withdrawn.withdrawnBy = auditID, actor.ID
		if err := s.addressWithdrawnTx(ctx, tx, withdrawn.OwnerIdentity); err != nil {
			return err
		}
		return keepWithdrawalTx(ctx, tx, withdrawn)
	})
}

// ownerIdentityAuditImage is what the trail records about a claim: its id and
// kind, and never its VALUE.
//
// This is the same ruling the user-scoped exclusion follows, and for a stronger
// reason: an owner identity is always one contact's, and its whole purpose is to
// keep a private address out of the CRM. Writing it into the audit log would
// put it back in, where nothing erases it and every admin reads it. The
// id and kind answer "who declared an address, and when", which is what an
// auditor asks; which address is the seat's own business.
func ownerIdentityAuditImage(identity OwnerIdentity) map[string]any {
	return map[string]any{"id": identity.ID, auditKeyKind: identity.Kind}
}

// Read once per gate rather than carried through the sink. Three gates ask it
// for one message — the pre-store drop, the participant stamp, the ladder — and
// each is one indexed lookup on a per-seat table that holds a handful of rows,
// inside a transaction already writing an activity, its links, its participants
// and its trace. Threading a value through those three call sites to save it
// would be an abstraction bought with no measurement, and the rule here is that
// the narrowest correct thing wins until a number says otherwise.
//
// ownerIdentitiesTx is the acting seat's identities as a SelfSet the sink's
// gates test addresses against, or an empty set when no seat is acting (a
// background sweep, a system principal). An empty set changes no decision: it
// leaves every gate exactly where it was before a seat declared anything.
func ownerIdentitiesTx(ctx context.Context, tx pgx.Tx) (SelfSet, error) {
	if shared, ok := sharedMailboxOf(ctx); ok {
		return sharedMailboxAddressTx(ctx, tx, shared)
	}
	_, user := capturePrincipal(ctx)
	if user == ids.Nil {
		return SelfSet{}, nil
	}
	// A message asks this about eight times in one transaction; the
	// transaction remembers it, and every writer of what it reads forgets it.
	return storekit.RememberCaptureFact(ctx, tx, ownerIdentitiesMemo+user.String(), func() (SelfSet, error) { return readOwnerIdentitiesTx(ctx, tx, user) })
}

// ownerIdentitiesMemo prefixes a seat's identities in a transaction's memo.
// Every writer of an owner identity or a connection label forgets it
// (gates/capturefactwriters_test.go).
const ownerIdentitiesMemo = storekit.CaptureFactsMemo + "owner_identities:"

func readOwnerIdentitiesTx(ctx context.Context, tx pgx.Tx, user ids.UUID) (SelfSet, error) {
	// The MAILBOX OWNER, resolved the way the creation ladder resolves them:
	// OnBehalfOf when a connector names one, else UserID. Reading UserID
	// directly would load one seat's claims while ingesting and assigning
	// records for another — the two fields agree in every principal the
	// registry builds today, and a gate that depends on that agreement without
	// asking for it is one refactor away from applying A's claims to B's mail.
	// The connected mailbox's OWN address is part of the set, and it is not in
	// the table: nobody declares it, the grant established it. Without it the
	// gates protect a seat's aliases and leave their primary address exposed —
	// on a consumer mailbox (owner@gmail.com) the workspace's own domains do
	// not cover it either, so a message between the owner's two addresses would
	// stand the OWNER in as its own counterparty. account_label is what every
	// mail connector reports at grant, and capture_connection holds it per seat.
	//
	// The label arrives in whatever form the provider gave it, `Rep <rep@co>`
	// included, so it is parsed in Go through bareAddress rather than folded in
	// SQL: a display-form label compared as a whole address matches no header,
	// and the seat's primary address would be missing from the set with nothing
	// to say so.
	// The seat's LOGIN address belongs to the set for the same reason the
	// connection label does, and it is a different address in the ordinary case:
	// somebody signs in as themselves and connects a mailbox that is also
	// theirs, and the two agree — but a seat who signs in with a work address
	// and connects a second mailbox has two addresses, both of them their own,
	// and only one of them was known here. The other stood in as a counterparty
	// to itself, and a founder's own address became a contact in his workspace.
	//
	// It is read rather than declared because nobody should have to declare who
	// they are to the product they are signed in to.
	rows, err := tx.Query(ctx, `
		SELECT own.kind, own.value, own.source, own.source = '`+IdentitySourceDeliveredTo+`' AND EXISTS (
		         SELECT 1 FROM capture_owner_identity other
		           JOIN app_user u ON u.id = other.user_id AND `+workforce.CaptureSeatSQL("u")+`
		          WHERE other.user_id <> own.user_id AND other.kind = own.kind
		            AND other.value = own.value AND other.source = '`+IdentitySourceDeliveredTo+`')
		  FROM capture_owner_identity own WHERE own.user_id = $1
		 UNION ALL
		SELECT 'address', account_label, '', false FROM capture_connection
		 WHERE user_id = $1 AND coalesce(account_label, '') <> ''
`, user)
	if err != nil {
		return SelfSet{}, fmt.Errorf("capture: reading the mailbox owner's identities: %w", err)
	}
	defer rows.Close()
	var addresses, domains, shared []string
	for rows.Next() {
		var kind, value, source string
		var heldByAnotherSeat bool
		if err := rows.Scan(&kind, &value, &source, &heldByAnotherSeat); err != nil {
			return SelfSet{}, fmt.Errorf("capture: reading the mailbox owner's identities: %w", err)
		}
		if discoveredMachineAddress(source, value) {
			continue
		}
		if kind == IdentityKindDomain {
			domains = append(domains, value)
			continue
		}
		// bareAddress on every address, not only the label: a declared value is
		// already stored bare (ValidExclusionValue parses it), so this changes
		// nothing for those and is what makes the label usable.
		addresses = append(addresses, bareAddress(value))
		if heldByAnotherSeat {
			shared = append(shared, value)
		}
	}
	if err := rows.Err(); err != nil {
		return SelfSet{}, fmt.Errorf("capture: reading the mailbox owner's identities: %w", err)
	}
	login, err := seatLoginAddressTx(ctx, tx, user)
	if err != nil {
		return SelfSet{}, err
	}
	// The login address goes in IDENTITY-ONLY, never among the proven ones. It
	// says who the seat is; it does not say that their mailbox received
	// anything, and one reader of this set treats an exact address as proof of
	// delivery in order to grant read access to an incumbent message. Proving
	// identity and proving delivery are two questions and this address answers
	// only the first.
	var identityOnly []string
	if login != "" {
		identityOnly = append(identityOnly, login)
	}
	return NewSelfSetWithIdentityOnly(addresses, identityOnly, domains).withShared(shared), nil
}

// seatLoginAddressTx is the address this seat signs in with.
//
// It is read on its own rather than UNIONed into the query above, because it
// asks a different question of a different table: that query is about what a
// seat has DECLARED and what their connection reports, and neither has a
// liveness condition. This one reads app_user, where "still works here" is
// status AND archived_at together — deactivation sets the status and leaves
// archived_at NULL, so either half alone goes on offering a departed
// colleague's address as somebody's own.
//
// A seat whose account is no longer live yields nothing, which is the safe
// direction: their address then falls to the ordinary ladder, where it is
// judged like any other rather than silently treated as the caller's. In
// practice a deactivated seat cannot reach the sink at all — the grant dies
// with them, and capture refuses the message before this is read — so the
// liveness condition here is a second lock on a door that is already shut, and
// it is spelled correctly so that it stays one if that ever changes.
//
// The liveness predicate is the shared one and names both halves. Either alone
// offers a departed colleague's address.
func seatLoginAddressTx(ctx context.Context, tx pgx.Tx, user ids.UUID) (string, error) {
	email, err := scanSeatLogin(tx.QueryRow(ctx, seatLoginAddressSQL, user))
	if err != nil {
		return "", fmt.Errorf("capture: reading the seat's own login address: %w", err)
	}
	return email, nil
}

func scanSeatLogin(row pgx.Row) (string, error) {
	var email string
	if err := row.Scan(&email); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return bareAddress(email), nil
}

var seatLoginAddressSQL = `SELECT coalesce(email, '') FROM app_user WHERE id = $1 AND ` + workforce.LiveMemberSQL("")

// retirePendingForIdentityTx settles the seat's own open questions about an
// address they have just claimed as theirs.
//
// `suppressed` is the ledger's terminal answer for "this is not a counterparty",
// which is exactly what the claim says. The rows are left in place rather than
// deleted: the Senders surface reads them, and an address that silently
// vanished from it would be a decision nobody could see or reverse.
//
// The rows are chosen in Go through the same SelfSet the capture gates use,
// never by a second predicate in SQL. A domain claim covers subdomains, folds
// case and normalizes IDNA, and a SQL `split_part(...) = $2` would agree with
// that on the ordinary cases and disagree on exactly the ones the claim was
// made for — a ledger and a gate answering differently about the same address
// is the shape nobody notices until a record appears.
//
// It waits on a row a transition holds. Every transition out of pending or
// unsure takes the address's check lock first, so none holds a row this
// claim's lock is blocking.
func retirePendingForIdentityTx(ctx context.Context, tx pgx.Tx, user ids.UUID, identity OwnerIdentity) error {
	var covered SelfSet
	if identity.Kind == IdentityKindDomain {
		covered = NewSelfSet(nil, []string{identity.Value})
	} else {
		covered = NewSelfSet([]string{identity.Value}, nil)
	}
	rows, err := tx.Query(ctx, `
		SELECT id, email FROM capture_pending_counterparty
		 WHERE owner_id = $1 AND status IN ('pending', 'unsure')`, user)
	if err != nil {
		return fmt.Errorf("capture: reading the open questions about a claimed address: %w", err)
	}
	defer rows.Close()
	var settle []ids.UUID
	for rows.Next() {
		var id ids.UUID
		var email string
		if err := rows.Scan(&id, &email); err != nil {
			return fmt.Errorf("capture: reading the open questions about a claimed address: %w", err)
		}
		if covered.Covers(email) {
			settle = append(settle, id)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("capture: reading the open questions about a claimed address: %w", err)
	}
	if len(settle) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE capture_pending_counterparty
		   SET status = 'suppressed', resolved_at = now()
		 WHERE id = ANY($1)`, settle); err != nil {
		return fmt.Errorf("capture: retiring the open questions about a claimed address: %w", err)
	}
	return nil
}
