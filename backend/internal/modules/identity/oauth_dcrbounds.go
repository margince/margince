// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// The bounds on the clients that make themselves: by registering (DCR) or by
// presenting a metadata document (CIMD). Neither needs a sign-in, so the rate
// limit alone would let oauth_client grow for as long as someone keeps
// posting. A cap holds how many never-used ones may exist, and the sweep
// removes them once no sign-in can still be on its way.

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
)

// DefaultUnusedDynamicClientCap is far above what real tools make: one client
// per connection a user starts, most of which a consent then uses.
const DefaultUnusedDynamicClientCap = 1000

// DefaultUnusedDynamicClientRetention is how long a self-made client may wait
// for its first consent. A sign-in runs within minutes of registering, and a
// tool that comes back later registers again.
const DefaultUnusedDynamicClientRetention = 24 * time.Hour

// unusedSelfMadeClient is the predicate on an oauth_client aliased c. It made
// itself, no consent ever made a grant through it, and no admin disabled it. A
// disabled document client is the ban on its URL. Deleting it would let the
// next sign-in fetch the document again and bring the client back live.
const unusedSelfMadeClient = `c.created_via IN ('dcr', 'cimd') AND c.disabled_at IS NULL
	AND NOT EXISTS (SELECT 1 FROM oauth_grant g WHERE g.client_id = c.client_id)`

// SelfMadeClientSignInWindow is how long a new client is left alone to finish
// its first sign-in. Its grant appears only at the token exchange, so a
// younger client may be mid-consent; evicting it would fail that sign-in.
//
// It is short so that one caller cannot fill the ceiling: what the edge's
// per-peer registration limit admits inside the window stays below it, and
// older unused clients are always there to evict.
const SelfMadeClientSignInWindow = 15 * time.Minute

// unusedSelfMadeClientLock serialises the count and the insert of a self-made
// client, so two registrations racing at the cap cannot both pass it.
const unusedSelfMadeClientLock = "identity.oauth_client.self_made_cap"

// evictionReach is how far past the cap one admission looks, so a cap an
// operator lowered is reached again within a few registrations.
const evictionReach = 100

// WithUnusedDynamicClientCap sets how many never-used self-made clients may
// exist. Handlers built without it hold DefaultUnusedDynamicClientCap.
func (h Handlers) WithUnusedDynamicClientCap(limit int) Handlers {
	h.unusedDynamicClientCap = limit
	return h
}

func (h Handlers) unusedDynamicClientLimit() int {
	if h.unusedDynamicClientCap > 0 {
		return h.unusedDynamicClientCap
	}
	return DefaultUnusedDynamicClientCap
}

// SelfMadeClientCeiling is how many times the cap the unused self-made clients
// may reach while they are all inside their sign-in window. It leaves room for
// real tools during a burst and still bounds the table at every moment.
const SelfMadeClientCeiling = 2

// errSelfMadeClientsFull refuses a new self-made client while the unused ones
// stand at the ceiling and none is old enough to evict.
var errSelfMadeClientsFull = errors.New("identity: too many new clients wait for their first sign-in")

// makeRoomForSelfMadeClient admits one more self-made client. At the cap it
// deletes the oldest never-used ones past the sign-in window, so a real tool
// can register. Younger ones are admitted up to SelfMadeClientCeiling times the
// cap, and past that the registration is refused with errSelfMadeClientsFull.
// A client a consent holds locked is skipped, so the consent wins.
func makeRoomForSelfMadeClient(ctx context.Context, tx pgx.Tx, limit int) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, unusedSelfMadeClientLock); err != nil {
		return err
	}
	ceiling := SelfMadeClientCeiling * limit
	var unused int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 FROM oauth_client c WHERE `+unusedSelfMadeClient+`
		LIMIT @reach) reached`, pgx.NamedArgs{"reach": ceiling + evictionReach}).Scan(&unused); err != nil {
		return err
	}
	if unused < limit {
		return nil
	}
	deleted, err := deleteUnusedSelfMadeClients(ctx, tx, unused-limit+1, SelfMadeClientSignInWindow)
	if err != nil {
		return err
	}
	if unused-deleted >= ceiling {
		return errSelfMadeClientsFull
	}
	return nil
}

// deleteUnusedSelfMadeClients deletes up to limit never-used self-made clients,
// oldest first, registered more than olderThan ago. A row a
// consent has locked is skipped, and the grant check runs again under the row
// lock. A consent landing at the same moment keeps its client, and the rest
// still go.
func deleteUnusedSelfMadeClients(ctx context.Context, tx pgx.Tx, limit int, olderThan time.Duration) (int, error) {
	args := pgx.NamedArgs{"limit": limit, "older_secs": olderThan.Seconds()}
	tag, err := tx.Exec(ctx, `
		WITH picked AS MATERIALIZED (
		       SELECT c.id FROM oauth_client c
		        WHERE `+unusedSelfMadeClient+`
		          AND c.created_at < now() - make_interval(secs => @older_secs::float8)
		        ORDER BY c.created_at, c.id LIMIT @limit
		          FOR UPDATE SKIP LOCKED)
		DELETE FROM oauth_client WHERE id IN (SELECT id FROM picked)
		   AND NOT EXISTS (SELECT 1 FROM oauth_grant g WHERE g.client_id = oauth_client.client_id)`, args)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// insertDynamicClient stores one self-registered client, making room under the
// cap first.
func insertDynamicClient(ctx context.Context, tx pgx.Tx, limit int, clientID string, req dcrRequest) error {
	if err := makeRoomForSelfMadeClient(ctx, tx, limit); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO oauth_client (client_id, client_name, redirect_uris)
		VALUES ($1, $2, $3)`,
		clientID, req.ClientName, req.RedirectURIs)
	return err
}

// PurgeUnusedDynamicClients deletes up to limit self-made clients that no
// consent used and that registered more than olderThan ago, oldest first, and
// answers how many went. The sweep calls it as the system.
//
// It writes no audit row, as the registration that made the row wrote none.
// Nobody in the workspace acted on either, and no connection ran through it.
func (s *Service) PurgeUnusedDynamicClients(ctx context.Context, olderThan time.Duration, limit int) (int, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	var purged int
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		purged, err = deleteUnusedSelfMadeClients(ctx, tx, limit, olderThan)
		return err
	})
	if err != nil {
		return 0, err
	}
	return purged, nil
}
