// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The two facts an ingest establishes about the member it runs as, and the
// declaration lookup that decides whether the unit may ingest at all.
//
// They live beside the port rather than inside it because each is a question
// with one answer the whole tier shares: has this member asked THIS unit to act
// for them, and what may they do right now. Neither is the unit's to assert.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
	"github.com/margince/margince/backend/pkg/extension"
)

// ingressFor returns the ingress sources the named unit declared in this
// composition.
//
// It reads the composed declarations rather than a second registry, for the
// reason Extensions exists. The set the boot reconciliation validated answers
// "what may this unit do". A parallel copy could describe a unit that is not
// serving.
func (x *Extensions) ingressFor(unit string) []extension.IngressSource {
	declared := x.unit(unit)
	return declared.Ingress
}

// channelsFor returns the transports the named unit declared in this
// composition. It is ingressFor's twin for the same reason: what a unit may name
// at a write door is what the boot reconciliation validated.
func (x *Extensions) channelsFor(unit string) []extension.Channel {
	declared := x.unit(unit)
	return declared.Channels
}

// userSecretKeys are the user-scoped secret keys the named unit
// declares in THIS boot's composition.
//
// The consent check reads them rather than accepting any row in the unit's
// namespace, and the difference is a real one: extension_secret keeps a
// mapping row after a unit stops declaring the key it was deposited under, so
// a credential a member gave an earlier version of a unit would go on
// authorizing a capability the current manifest does not describe. What an
// operator can read has to be what the core acts on.
func (x *Extensions) userSecretKeys(unit string) []string {
	declared := x.unit(unit)
	var keys []string
	for _, request := range declared.Secrets {
		if request.Scope == extension.SecretScopeUser {
			keys = append(keys, request.Key)
		}
	}
	return keys
}

// extensionMemberConsented reports whether the member currently holds a
// user-scoped secret under one of this unit's DECLARED keys.
//
// It also subsumes the refusal of the installation's own agent-runner seat,
// which is why no separate check for it exists: that seat has no password and
// no session, so it can never have deposited a credential through the screen
// that deposits them. A check that can only ever agree with this one would be
// two spellings of a single fact, which is how the two drift apart later.
//
// DEPOSITING A CREDENTIAL IS THE CONSENT ACT. A member who pastes their
// provider token into a unit's screen is saying "poll this account for me", and
// that is the fact an ingest needs before it may act as them — without it a unit
// could name any colleague and land records on their authority, which is the
// confused deputy this check exists to close.
//
// It reads the MAPPING ROW only, never the material: the question is whether a
// credential is on deposit, and unsealing one to answer it would spend the
// custodian and hand this path a secret it has no use for.
//
// The read is the installation's: ADR-0091 §8 phase D took the tenant column
// off extension_secret and then off app_user, and one installation serves one
// company (ADR-0061), so the deposit either exists or it does not.
func extensionMemberConsented(ctx context.Context, deps extensionRuntimeBinding, unit string, member ids.UUID) (bool, error) {
	pool := deps.pool
	if pool == nil {
		return false, errExtensionRuntimeUnwired
	}
	if len(deps.composed.userSecretKeys(unit)) == 0 {
		return false, nil
	}
	var consented bool
	err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		var err error
		consented, err = memberConsentedTx(ctx, tx, deps.composed, unit, member)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("compose: reading whether a member has deposited a credential with %s: %w", unit, err)
	}
	return consented, nil
}

// memberConsentedTx is extensionMemberConsented on a transaction already held,
// for a door that may not take a second connection. A service member consents
// for the unit it was declared for and no other. Without the join, a unit could
// name another unit's service member and borrow the authority the operator gave
// that feed.
func memberConsentedTx(ctx context.Context, tx pgx.Tx, composed *Extensions, unit string, member ids.UUID) (bool, error) {
	declared := composed.userSecretKeys(unit)
	if len(declared) == 0 {
		// Such a unit gives a member no way to consent. Nobody is left to act for.
		return false, nil
	}
	var consented bool
	err := tx.QueryRow(ctx, memberConsentedSQL, unit, member, declared).Scan(&consented)
	return consented, err
}

// memberConsentHeldTx is memberConsentedTx for a write that acts on the answer.
// It locks the deposit, so a withdrawal still in flight waits for this
// transaction to end, and one that committed first refuses it.
func memberConsentHeldTx(ctx context.Context, tx pgx.Tx, composed *Extensions, unit string, member ids.UUID) (bool, error) {
	declared := composed.userSecretKeys(unit)
	if len(declared) == 0 {
		return false, nil
	}
	var one int
	err := tx.QueryRow(ctx, memberConsentHeldSQL, unit, member, declared).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// consentHeldTx is memberConsentHeldTx under the runtime's composition.
func (r *callRuntime) consentHeldTx(ctx context.Context, tx pgx.Tx, unit string, member ids.UUID) (bool, error) {
	return memberConsentHeldTx(ctx, tx, r.deps.composed, unit, member)
}

const memberDepositSQL = `
	SELECT 1 FROM extension_secret s
	JOIN app_user u ON u.id = s.user_id
	WHERE s.extension_name = $1
	  AND s.user_id = $2
	  AND s.key = ANY($3)
	  AND (u.service_extension IS NULL OR u.service_extension = $1)`

const (
	memberConsentedSQL   = `SELECT EXISTS (` + memberDepositSQL + `)`
	memberConsentHeldSQL = memberDepositSQL + ` LIMIT 1 FOR SHARE OF s`
)

// memberConnectedTx reports whether the member is active now and holds one of
// the unit's user-scoped secrets. A member who has left keeps the credential
// they deposited. A door that acts for a named member asks this, not the deposit.
func memberConnectedTx(ctx context.Context, tx pgx.Tx, composed *Extensions, unit string, member ids.UUID) (bool, error) {
	return memberLiveAndTx(ctx, tx, composed, unit, member, memberConsentedTx)
}

// memberConnectedHeldTx is memberConnectedTx for a write made on the member's
// authority in the same transaction: it locks the deposit like memberConsentHeldTx.
func memberConnectedHeldTx(ctx context.Context, tx pgx.Tx, composed *Extensions, unit string, member ids.UUID) (bool, error) {
	return memberLiveAndTx(ctx, tx, composed, unit, member, memberConsentHeldTx)
}

func memberLiveAndTx(
	ctx context.Context, tx pgx.Tx, composed *Extensions, unit string, member ids.UUID,
	consented func(context.Context, pgx.Tx, *Extensions, string, ids.UUID) (bool, error),
) (bool, error) {
	var live bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM app_user u WHERE u.id = $1 AND `+workforce.LiveMemberSQL("u")+`)`, member).Scan(&live); err != nil || !live {
		return false, err
	}
	return consented(ctx, tx, composed, unit, member)
}

// liveMemberPrincipal resolves what the member may do now, per call, so a
// demotion binds from the next record. An archived, suspended or gone member
// answers ErrNotFound and lands nothing. The pool-built resolver is why the
// runtime binding needs no entry for it.
func liveMemberPrincipal(ctx context.Context, pool *pgxpool.Pool, member ids.UUID) (principal.Principal, error) {
	if pool == nil {
		return principal.Principal{}, errExtensionRuntimeUnwired
	}
	return authz.MemberPrincipal(ctx, IdentityService(pool), member)
}
