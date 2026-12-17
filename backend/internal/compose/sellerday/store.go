// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type reviewStamp struct {
	reader, passport, revision ids.UUID
	cursor, access             [sha256.Size]byte
	valid                      bool
	canQualify                 bool
	next                       int64
}

// Content changes request another review. Access changes also hide the last one.
const reviewStampSQL = `
 SELECT g.passport_id, ` + homeDayCounterSQL + `,
    (SELECT COALESCE(sum(access_version),0) FROM home_day_version_everyone),
    COALESCE((SELECT min(expires_at) FROM record_grant WHERE expires_at > $3
      AND ((subject_type='user' AND subject_id=$1) OR
           (subject_type='team' AND subject_id=ANY($4::uuid[])))), 'epoch'),
    COALESCE(r.revision,'00000000-0000-0000-0000-000000000000'),
    COALESCE((extract(epoch FROM r.next_at)*1000000)::bigint,0), r.cursor_hash, coalesce(r.next_at > $3,false), CASE WHEN $5 THEN r.result END
 FROM agent_standing_grant g
 JOIN passport p ON p.id=g.passport_id AND p.on_behalf_of=g.user_id
 LEFT JOIN home_review r ON r.user_id=g.user_id
 WHERE g.user_id=$1 AND g.agent_spec=$2 AND g.state='granted'
 AND p.revoked_at IS NULL AND p.expires_at>greatest($3,clock_timestamp())
 AND 'read'=ANY(p.scopes)`

// Read holds the grant and publication from the same snapshot.
type Read struct {
	stamp reviewStamp
	body  []byte
}

// Queue lets Home check the review in the same round trip as the rest of the page.
func (r *Read) Queue(ctx context.Context, batch *pgx.Batch, now time.Time, withResult bool) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() || !actor.HumanOrItsAgent() || actor.Areas.Limited ||
		(actor.ActsAsItsUser() && !actor.Scopes.Has(principal.ScopeRead)) {
		return
	}
	batch.Queue(reviewStampSQL, actor.UserID, runner.HomeReviewSpec().Name, now, actor.TeamIDs, withResult).QueryRow(func(row pgx.Row) error {
		var cursor []byte
		var counter, access int64
		var until time.Time
		stamp := reviewStamp{reader: actor.UserID, canQualify: auth.Allows(ctx, "lead", principal.ActionUpdate) && auth.Allows(ctx, "contact", principal.ActionCreate) && auth.Allows(ctx, "deal", principal.ActionCreate)}
		err := row.Scan(&stamp.passport, &counter, &access, &until, &stamp.revision, &stamp.next, &cursor, &stamp.valid, &r.body)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read Home review version: %w", err)
		}
		stamp.cursor = sha256.Sum256(fmt.Appendf(nil, "%s/%s/%d/%d", stamp.reader, stamp.passport, counter, until.UnixMicro()))
		stamp.access = sha256.Sum256(fmt.Appendf(nil, "%s/%s/%d/%d", stamp.reader, stamp.passport, access, until.UnixMicro()))
		stamp.valid = stamp.valid && bytes.Equal(cursor, stamp.cursor[:])
		r.stamp = stamp
		return nil
	})
}

func readReviewStamp(ctx context.Context, tx pgx.Tx, now time.Time, withResult bool) (reviewStamp, []byte, error) {
	var batch pgx.Batch
	var read Read
	read.Queue(ctx, &batch, now, withResult)
	if batch.Len() == 0 {
		return reviewStamp{}, nil, nil
	}
	err := tx.SendBatch(ctx, &batch).Close()
	return read.stamp, read.body, err
}

// Granted distinguishes a pending review from missing permission.
func (r Read) Granted() bool { return !r.stamp.passport.IsZero() }

// Current distinguishes a fresh assessment from the last saved advice.
func (r Read) Current() bool { return r.stamp.valid }

type publication struct {
	homereview.Result
	Access [sha256.Size]byte
}

// Result can still display the last review while its replacement is pending.
func (r Read) Result() (homereview.Result, bool, error) {
	if !r.Granted() || len(r.body) == 0 {
		return homereview.Result{}, false, nil
	}
	var result publication
	if err := json.Unmarshal(r.body, &result); err != nil {
		return homereview.Result{}, false, fmt.Errorf("decode Home review: %w", err)
	}
	if result.Reader != r.stamp.reader.String() || result.Revision != r.stamp.revision.String() {
		return homereview.Result{}, false, nil
	}
	// Older publications have only the exact snapshot check.
	if result.Access != r.stamp.access && (result.Access != [sha256.Size]byte{} || !r.Current()) {
		return homereview.Result{}, false, nil
	}
	if !r.Current() && len(result.Decisions) == 0 {
		return homereview.Result{}, false, nil
	}
	if !r.stamp.canQualify {
		for i := range result.Decisions {
			result.Decisions[i].SuggestDeal = false
		}
	}
	return result.Result, true, nil
}

// HomeReviewTx reads the review under the caller’s transaction and authority.
func HomeReviewTx(ctx context.Context, tx pgx.Tx, now time.Time) (Read, error) {
	stamp, body, err := readReviewStamp(ctx, tx, now, true)
	return Read{stamp, body}, err
}

func (s reviewStamp) check(ctx context.Context, tx pgx.Tx, now time.Time) error {
	current, _, err := readReviewStamp(ctx, tx, now, false)
	if err != nil {
		return err
	}
	if current != s || current.reader.IsZero() {
		return apperrors.ErrConflict
	}
	return nil
}

func (s reviewStamp) publish(ctx context.Context, tx pgx.Tx, result homereview.Result, now, next time.Time) error {
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.ActsAsItsUser() || actor.PassportID != s.passport || actor.UserID != s.reader ||
		result.Reader != s.reader.String() {
		return apperrors.ErrPermissionDenied
	}
	// Serialise only publication against erasure. The counter must be
	// checked after waiting for an in-flight scrub or grant withdrawal.
	if _, err := tx.Exec(ctx, `SELECT id FROM passport WHERE id=$1 FOR SHARE`, s.passport); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `LOCK TABLE home_review IN ROW EXCLUSIVE MODE`); err != nil {
		return err
	}
	if err := s.check(ctx, tx, now); err != nil {
		return err
	}
	revision, err := ids.Parse(result.Revision)
	if err != nil {
		return fmt.Errorf("invalid Home review revision: %w", err)
	}
	tag, err := tx.Exec(ctx, `
  INSERT INTO home_review (user_id,revision,passport_id,cursor_hash,reviewed_at,next_at,result)
   VALUES ($1,$2,$3,$4,$5,$6,$7)
   ON CONFLICT (user_id) DO UPDATE SET revision=excluded.revision,passport_id=excluded.passport_id,
    cursor_hash=excluded.cursor_hash,reviewed_at=excluded.reviewed_at,next_at=excluded.next_at,
    result=excluded.result WHERE home_review.revision=$8
    AND (home_review.cursor_hash,home_review.revision,home_review.next_at)
        IS DISTINCT FROM (excluded.cursor_hash,excluded.revision,excluded.next_at)`,
		s.reader, revision, s.passport, s.cursor[:], result.At, next, publication{Result: result, Access: s.access}, s.revision)
	if err != nil {
		return fmt.Errorf("publish Home review: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return apperrors.ErrConflict
	}
	const object = "home_review"
	action := "update"
	before := map[string]string{"revision": s.revision.String()}
	if s.revision.IsZero() {
		action = "create"
		before = nil
	}
	image := map[string]string{"revision": result.Revision}
	audit, err := storekit.Audit(ctx, tx, action, object, s.reader, before, image)
	if err != nil {
		return err
	}
	return storekit.Emit(ctx, tx, audit, "reporting.changed", object, s.reader, crmcontracts.InternalEventReportingChanged{Object: object, Action: "published"})
}
