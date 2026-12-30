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

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type savedReview struct {
	Access [sha256.Size]byte
	Advice bool
}

type reviewAttempt struct {
	ID       ids.UUID
	Trigger  string
	Attempts int
	State    string
}

// A failed newer reservation still supersedes a slow answer.
const (
	runAttemptSQL    = `coalesce((SELECT ar.attempt FROM agent_run ar WHERE ar.trigger_ref=runner_job.trigger_ref),0)`
	latestAttemptSQL = `SELECT id,trigger_ref,` + runAttemptSQL + ` AS attempts,
 CASE WHEN status='queued' THEN 'queued'
 WHEN status='running' AND (` + reviewBusySQL + `) THEN 'running'
 WHEN status='done' AND EXISTS(SELECT FROM agent_run ar WHERE ar.trigger_ref=runner_job.trigger_ref AND ar.status='completed') THEN 'idle'
 ELSE 'failed' END AS phase
 FROM runner_job WHERE passport_id=g.passport_id AND agent_spec='home_review'
 ORDER BY created_at DESC,id DESC LIMIT 1`
)

type reviewStamp struct {
	attempt                    reviewAttempt
	proof                      savedReview
	reader, passport, revision ids.UUID
	cursor, access, saved      [sha256.Size]byte
	valid                      bool
	canQualify                 bool
	next                       int64
}

// Reuse the same cursor for a single read and the entire scheduling pass.
// Older publications use this byte format including microseconds at expiry.
const reviewCursorSQL = `sha256(convert_to(concat_ws('/',g.user_id,g.passport_id,
    (` + homeDayCounterSQL + `)::bigint, (extract(epoch FROM expiry.until)*1000000)::bigint),'UTF8'))`

const (
	reviewCutoffParam = "cutoff"
	reviewSpecParam   = "spec"
	reviewNowParam    = "now"
)

const attemptJoinSQL = ` LEFT JOIN LATERAL (` + latestAttemptSQL + `) j ON true`

const reviewGrantSQL = `
 FROM agent_standing_grant g
 JOIN passport p ON p.id=g.passport_id AND p.on_behalf_of=g.user_id
 LEFT JOIN home_review r ON r.user_id=g.user_id
`

const reviewExpirySQL = ` CROSS JOIN LATERAL (
    SELECT COALESCE(min(expires_at),'epoch') AS until FROM record_grant
    WHERE expires_at > @now AND ((subject_type='user' AND subject_id=g.user_id)
      OR (subject_type='team' AND subject_id=ANY(`

const liveReviewSQL = `)))) expiry
 WHERE g.agent_spec=@spec AND g.state='granted'
 AND p.revoked_at IS NULL AND p.expires_at>greatest(@now,clock_timestamp())
 AND 'read'=ANY(p.scopes)`

const reviewColumnsSQL = `
 SELECT g.user_id, g.passport_id, ` + reviewCursorSQL + `,
    (SELECT COALESCE(sum(access_version),0) FROM home_day_version_everyone), expiry.until,
    COALESCE(r.revision,'00000000-0000-0000-0000-000000000000'),
    COALESCE((extract(epoch FROM r.next_at)*1000000)::bigint,0), r.cursor_hash, coalesce(r.next_at > @now,false),
    COALESCE(r.proof, home_review_proof(r.result), '{}'::jsonb),
    CASE WHEN @withResult THEN r.result END,
 coalesce(j.id,'00000000-0000-0000-0000-000000000000'),coalesce(j.trigger_ref,''),coalesce(j.attempts,0),coalesce(j.phase,'idle')
 `

const reviewStampSQL = reviewColumnsSQL + reviewGrantSQL + attemptJoinSQL + reviewExpirySQL + `@teams::uuid[]` + liveReviewSQL + ` AND g.user_id=@reader`

const fleetGrantSQL = reviewExpirySQL + `ARRAY(
   SELECT m.team_id FROM team_membership m JOIN team t ON t.id=m.team_id
   WHERE m.user_id=g.user_id AND t.archived_at IS NULL)
 ` + liveReviewSQL

type reviewSeat struct {
	UserID     ids.UserID
	PassportID ids.PassportID
}

// This selects work only. seedReview authenticates each candidate again.
func (s Scheduler) dueReviews(ctx context.Context, now time.Time, spec string) ([]reviewSeat, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	// A team array lets the grant subject index serve both branches.
	const query = `SELECT g.user_id,g.passport_id` + reviewGrantSQL + fleetGrantSQL + `
 AND (r.next_at IS NULL OR r.next_at<=@now OR r.cursor_hash<>` + reviewCursorSQL + `)
 ORDER BY g.user_id`
	var seats []reviewSeat
	err := s.DB.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, query, pgx.NamedArgs{reviewNowParam: now, reviewSpecParam: spec})
		if err != nil {
			return err
		}
		seats, err = pgx.CollectRows(rows, pgx.RowToStructByPos[reviewSeat])
		return err
	})
	return seats, err
}

// Read holds the grant and publication from the same snapshot.
// The read time stays off the stamp: stamps from two reads must compare equal.
type Read struct {
	stamp reviewStamp
	body  []byte
	at    time.Time
}

// Queue lets Home check the review in the same round trip as the rest of the page.
func (r *Read) Queue(ctx context.Context, batch *pgx.Batch, now time.Time, withResult bool) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() || !actor.HumanOrItsAgent() || actor.Areas.Limited ||
		(actor.ActsAsItsUser() && !actor.Scopes.Has(principal.ScopeRead)) {
		return
	}
	batch.Queue(reviewStampSQL, pgx.NamedArgs{"reader": actor.UserID, reviewSpecParam: runner.HomeReviewSpec().Name, reviewNowParam: now, reviewCutoffParam: now.Add(-15 * time.Minute), "teams": actor.TeamIDs, "withResult": withResult}).QueryRow(func(row pgx.Row) error {
		if err := r.scan(row); err != nil {
			return err
		}
		r.at = now
		r.stamp.canQualify = auth.Allows(ctx, "lead", principal.ActionUpdate) && auth.Allows(ctx, "contact", principal.ActionCreate) && auth.Allows(ctx, "deal", principal.ActionCreate)
		return nil
	})
}

func (r *Read) scan(row pgx.Row) error {
	var cursor, current []byte
	var access int64
	var until time.Time
	var stamp reviewStamp
	err := row.Scan(&stamp.reader, &stamp.passport, &current, &access, &until, &stamp.revision, &stamp.next, &cursor, &stamp.valid, &stamp.proof, &r.body, &stamp.attempt.ID, &stamp.attempt.Trigger, &stamp.attempt.Attempts, &stamp.attempt.State)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read Home review version: %w", err)
	}
	copy(stamp.cursor[:], current)
	copy(stamp.saved[:], cursor)
	stamp.access = accessStamp(stamp.reader, stamp.passport, access, until)
	stamp.valid = stamp.valid && bytes.Equal(cursor, stamp.cursor[:])
	r.stamp = stamp
	return nil
}

// Until is the next expiry of a record shared with the reader.
func accessStamp(reader, passport ids.UUID, access int64, until time.Time) [sha256.Size]byte {
	return sha256.Sum256(fmt.Appendf(nil, "%s/%s/%d/%d", reader, passport, access, until.UnixMicro()))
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

// RefreshState hides job history when the reader has no standing grant.
func (r Read) RefreshState() string {
	if !r.Granted() {
		return "unavailable"
	}
	return r.stamp.attempt.State
}

// Granted distinguishes a pending review from missing permission.
func (r Read) Granted() bool { return !r.stamp.passport.IsZero() }

// Current distinguishes a fresh assessment from the last saved advice.
func (r Read) Current() bool { return r.stamp.valid }

type publication struct {
	homereview.Result
	Continuity *continuity `json:"continuity,omitempty"`
	Access     [sha256.Size]byte
}

// Legacy advice without an access proof is valid only for the exact snapshot.
func (s reviewStamp) authorized() bool {
	access := s.proof.Access
	return !s.revision.IsZero() && (access == s.access || (access == [sha256.Size]byte{} && s.valid))
}

func (s reviewStamp) readable() bool {
	return s.authorized() && (s.valid || s.proof.Advice)
}

// A saved publication belongs to one grant and reader revision.
// A matching revision alone never authorizes disclosure of its prose.
func (r Read) publication() (publication, bool, error) {
	var saved publication
	if !r.Granted() || len(r.body) == 0 {
		return saved, false, nil
	}
	if err := json.Unmarshal(r.body, &saved); err != nil {
		return publication{}, false, fmt.Errorf("decode Home review: %w", err)
	}
	return saved, r.stamp.matches(saved) && saved.SourcesKnown(), nil
}

// Result excludes the display-only fallback because callers may reuse advice.
func (r Read) Result() (homereview.Result, bool, error) {
	if !r.stamp.readable() {
		return homereview.Result{}, false, nil
	}
	saved, ok, err := r.publication()
	if !ok || saved.Access != r.stamp.proof.Access {
		return homereview.Result{}, false, err
	}
	if !r.Current() && !r.at.Before(saved.At.Add(72*time.Hour)) {
		return homereview.Result{}, false, nil
	}
	if !r.stamp.canQualify {
		for i := range saved.Decisions {
			saved.Decisions[i].SuggestDeal = false
		}
	}
	return saved.Result, true, nil
}

// HomeReviewTx reads the review under the caller’s transaction and authority.
func HomeReviewTx(ctx context.Context, tx pgx.Tx, now time.Time) (Read, error) {
	stamp, body, err := readReviewStamp(ctx, tx, now, true)
	return Read{stamp: stamp, body: body, at: now}, err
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

func (s reviewStamp) lockPublication(ctx context.Context, tx pgx.Tx, result homereview.Result, now time.Time) error {
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.ActsAsItsUser() || actor.PassportID != s.passport || actor.UserID != s.reader ||
		result.Reader != s.reader.String() {
		return apperrors.ErrPermissionDenied
	}
	if err := lockReviewSeat(ctx, tx, s.reader); err != nil {
		return err
	}
	// Serialise only publication against erasure. The counter must be
	// checked after waiting for an in-flight scrub or grant withdrawal.
	if _, err := tx.Exec(ctx, `SELECT id FROM passport WHERE id=$1 FOR SHARE`, s.passport); err != nil {
		return err
	}
	// Withdrawal can already hold the grant. Never wait for it while
	// holding the passport, or take it after the publication row.
	if _, err := tx.Exec(ctx, `SELECT id FROM agent_standing_grant WHERE user_id=@grantOwner AND agent_spec=@spec FOR SHARE NOWAIT`,
		pgx.NamedArgs{"grantOwner": s.reader, reviewSpecParam: runner.HomeReviewSpec().Name}); err != nil {
		if storekit.IsLockTimeout(err) {
			return apperrors.ErrConflict
		}
		return err
	}
	if err := waitForScrubs(ctx, tx); err != nil {
		return err
	}
	return s.check(ctx, tx, now)
}

// An erasure holds this table until it commits. Read the access version only after this wait.
func waitForScrubs(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `LOCK TABLE home_review IN ROW EXCLUSIVE MODE`)
	return err
}

// A verified publication with unchanged access only needs a fresh cursor.
// Leave the prepared time, forecast and stored model response untouched.
func (s reviewStamp) confirm(ctx context.Context, tx pgx.Tx, result homereview.Result, now time.Time) error {
	if err := s.lockPublication(ctx, tx, result, now); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE home_review SET cursor_hash=$1
	WHERE user_id=$2 AND passport_id=$3 AND revision=$4 AND cursor_hash=$5`,
		s.cursor[:], s.reader, s.passport, s.revision, s.saved[:])
	if err != nil {
		return fmt.Errorf("confirm Home review: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return apperrors.ErrConflict
	}
	return s.recordPublication(ctx, tx, result, nil)
}

// Claim the one clean retry before inference. A failed or abandoned run
// leaves the same advice and preparation time available to the reader.
func (s reviewStamp) reserveReplacement(ctx context.Context, tx pgx.Tx, prior homereview.Result, now time.Time) error {
	if err := s.lockPublication(ctx, tx, prior, now); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE home_review SET result=result || '{"replacement_attempted":true}'::jsonb
 WHERE user_id=@grantOwner AND passport_id=@passport AND revision=@priorRevision AND NOT (result ? 'replacement_attempted')`,
		pgx.NamedArgs{"grantOwner": s.reader, "passport": s.passport, "priorRevision": s.revision})
	if err != nil {
		return fmt.Errorf("reserve Home assessment retry: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return apperrors.ErrConflict
	}
	const object = "home_review"
	audit, err := storekit.Audit(ctx, tx, "update", object, s.reader, map[string]bool{"replacement_attempted": false}, map[string]bool{"replacement_attempted": true})
	if err != nil {
		return err
	}
	return storekit.Emit(ctx, tx, audit, "reporting.changed", object, s.reader, eventsapi.InternalEventReportingChanged{Object: object, Action: "replacement_reserved"})
}

func (s reviewStamp) publish(ctx context.Context, tx pgx.Tx, result homereview.Result, prior *homereview.Result, now, next time.Time, proof *continuity) error {
	if err := s.lockPublication(ctx, tx, result, now); err != nil {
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
    AND (home_review.cursor_hash,home_review.revision,home_review.next_at,home_review.reviewed_at)
        IS DISTINCT FROM (excluded.cursor_hash,excluded.revision,excluded.next_at,excluded.reviewed_at)`,
		s.reader, revision, s.passport, s.cursor[:], result.At, next, publication{Result: result, Access: s.access, Continuity: proof}, s.revision)
	if err != nil {
		return fmt.Errorf("publish Home review: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return apperrors.ErrConflict
	}
	return s.recordPublication(ctx, tx, result, prior)
}

func (s reviewStamp) recordPublication(ctx context.Context, tx pgx.Tx, result homereview.Result, prior *homereview.Result) error {
	const object = "home_review"
	action := "update"
	before := map[string]string{"revision": s.revision.String()}
	if s.revision.IsZero() {
		action = "create"
		before = nil
	}
	image := map[string]string{"revision": result.Revision}
	audit, err := storekit.AuditWithEvidence(ctx, tx, action, object, s.reader, before, image, result.PriorityHistory(prior))
	if err != nil {
		return err
	}
	return storekit.Emit(ctx, tx, audit, "reporting.changed", object, s.reader, eventsapi.InternalEventReportingChanged{Object: object, Action: "published"})
}

// ReviewCounts describes publication proofs for live grants. A scrape never
// loads the private advice or runs evidence checks.
type ReviewCounts struct {
	Current, Previous, Hidden, Missing int
}

// ReviewCounts uses the same access proof as Home so a delayed refresh need not count as lost advice.
func (s Scheduler) ReviewCounts(ctx context.Context, now time.Time) (ReviewCounts, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return ReviewCounts{}, err
	}
	var counts ReviewCounts
	err := s.DB.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, reviewColumnsSQL+reviewGrantSQL+attemptJoinSQL+fleetGrantSQL, pgx.NamedArgs{
			reviewNowParam: now, reviewCutoffParam: now.Add(-15 * time.Minute), reviewSpecParam: runner.HomeReviewSpec().Name, "withResult": false,
		})
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r Read
			if err := r.scan(rows); err != nil {
				return err
			}
			switch {
			case r.stamp.revision.IsZero():
				counts.Missing++
			case !r.stamp.readable():
				counts.Hidden++
			case r.Current():
				counts.Current++
			default:
				counts.Previous++
			}
		}
		return rows.Err()
	})
	return counts, err
}
