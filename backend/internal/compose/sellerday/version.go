// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

// The version of a reader's Home, in one statement.
//
// An open Home asks every minute whether anything changed. The answer is the
// ETag of GET /home/deals. It holds the reader's id, their day version and the
// backstop bucket. The day version is the sum of the seller's rows in
// home_day_version and of home_day_version_everyone, raised by triggers. The reader's id is in the tag, so two sellers never
// share one.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// homeVersionBackstop is how long a Home with no raised counter keeps one
// version. Home also shows what no trigger raises: system issues, approvals and
// what the clock alone changes (a due time passing). Each of those reaches the
// screen at the latest this long after it changed. A seller with
// an idle tab costs one build in this time and one statement a minute.
const homeVersionBackstop = 10 * time.Minute

const homeDayCounterSQL = `(SELECT COALESCE(sum(v.version), 0) FROM home_day_version v WHERE v.seller_id = g.user_id)
	  + (SELECT COALESCE(sum(e.version), 0) FROM home_day_version_everyone e)`

// homeVersionSQL reads the reader's day version: the counter the triggers of
// migration 1797205200 raise in the transaction of every write that can change
// that reader's Home. A reader with no row has version 0.
//
// A grant that expires writes nothing, so the tag holds the next grant expiry.
// Once it passes, the next live expiry is another number. $2 is the backstop
// seconds, $3 the instant of the read, $4 the reader's teams.
// Bump the first tag field when a cached Home would lack fields the screen needs.
const homeVersionSQL = `
SELECT concat_ws('-', '6', $1::uuid::text,
    (SELECT concat_ws('/',o.revision,extract(epoch FROM o.reviewed_at),jsonb_array_length(o.choices))
       FROM home_priority_order o WHERE o.user_id=$1::uuid),
    ` + homeDayCounterSQL + `,
    (SELECT concat_ws('-', 'active', r.revision,extract(epoch FROM r.reviewed_at),encode(r.cursor_hash,'hex'),extract(epoch FROM r.next_at),r.next_at>$3::timestamptz)
       FROM agent_standing_grant g
       JOIN passport p ON p.id=g.passport_id AND p.on_behalf_of=g.user_id
       LEFT JOIN home_review r ON r.user_id=g.user_id AND r.passport_id=g.passport_id
      WHERE g.user_id=$1::uuid AND g.agent_spec='home_review' AND g.state='granted'
        AND p.revoked_at IS NULL AND p.expires_at>greatest($3,clock_timestamp()) AND 'read'=ANY(p.scopes)),
	COALESCE((SELECT floor(extract(epoch FROM min(g.expires_at)))::bigint
	            FROM record_grant g
	           WHERE g.expires_at > $3::timestamptz
	             AND ((g.subject_type = 'user' AND g.subject_id = $1::uuid)
	               OR (g.subject_type = 'team' AND g.subject_id = ANY($4::uuid[])))), 0),
	floor(extract(epoch FROM $3::timestamptz) / $2)::bigint) FROM (SELECT $1::uuid AS user_id) g`

// HomeVersion is the version of the reader's Home as of now: equal for two
// reads when nothing it lists changed in between.
func HomeVersion(ctx context.Context, pool *pgxpool.Pool, now time.Time) (string, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return "", auth.RequireMember(ctx)
	}
	if err := auth.Require(ctx, dealKind, principal.ActionRead); err != nil {
		return "", err
	}
	teams := actor.TeamIDs
	if teams == nil {
		teams = []ids.UUID{}
	}
	var version string
	// pool-exempt: one read of the reader's own counter row, so a minute's poll costs one statement and no transaction. No row is written and no audit row describes it.
	err := pool.QueryRow(ctx, homeVersionSQL, actor.UserID,
		int64(homeVersionBackstop/time.Second), now.UTC(), teams).Scan(&version)
	return version, err
}
