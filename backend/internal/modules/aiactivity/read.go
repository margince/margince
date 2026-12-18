// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aiactivity

// One contact's view of what the AI is doing for them.
//
// It reads ONE table. The vocabulary of "what kinds of AI work exist" lives at
// the emitters, not here — a new kind adds a publisher and this read does not
// change, which is the whole reason the projection exists rather than a union
// over every source's own tables.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/textbounds"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// recentBound caps what settled today. An unbounded per-contact history is the
// per-contact activity ledger this installation deliberately does not keep, so
// this is a requirement rather than a page size.
const recentBound = 10

// liveBound caps what is reported as in flight.
//
// The live set is not bounded by anything a colleague controls: one rep can press
// "read this document" on twenty attachments, and every live row ships to every
// open tab on every poll. Higher than recentBound because a live occurrence is
// the thing the reader is actually waiting on, and cutting one is worse than
// cutting a finished one.
const liveBound = 25

// faultBound caps what went wrong today.
//
// Its own number rather than recentBound's, because it answers a different
// question: recentBound is "how much history does this installation keep on a
// contact", and this is "how many broken runs can a reader be asked to deal with
// before the list stops helping". Higher than recentBound so that a day whose
// every settled run failed still delivers every one of them — the arm exists so
// success cannot evict a fault, and a bound below the settled one would let a
// fault evict a fault instead.
const faultBound = 25

// The free-text columns this read forwards are capped on the way to the wire,
// and the contract publishes each cap as maxLength. Exported so a root-package
// fitness test can hold them to it. Summary and label are their column's own
// limit (the projection cuts to it), so the read never promises more than a row
// holds. Degrade reason is a closed server-authored set, cut below its column.
var (
	SummaryBound      = textbounds.LimitOf(summaryColumn)
	SubjectLabelBound = textbounds.LimitOf(subjectLabelColumn)
)

const (
	DegradeReasonBound = 500
	SubjectTypeBound   = 64
)

// The three arms feedSQL labels its rows with. Named because the statement
// writes them and the scan reads them, and a literal that agreed in only one of
// the two places would route every row of that arm to the default branch.
const (
	armLive    = "live"
	armSettled = "settled"
	armFault   = "fault"
)

// Feed is one contact's view of the AI's work: what is in flight, what settled
// today, and what went wrong today.
//
// Faults are NOT a subset of Settled, which is the whole point of carrying
// them: Settled is the newest ten occurrences of any outcome, so ten later
// successes push a fault off it while the reader still has not seen it. They do
// overlap, and deliberately — a fault that settled a minute ago appears in both,
// because both statements about it are true.
type Feed struct {
	Live    []Item
	Settled []Item
	Faults  []Item
	// LiveTotal counts the caller's live occurrences of every kind, past both
	// the kinds filter and liveBound: a rail that narrates part of the record
	// still has to know the AI is busy with the rest, or it reports idle.
	LiveTotal int
}

// Item is one occurrence, as facts. The reader's locale decides the words, so
// nothing here is a sentence.
type Item struct {
	ID            ids.UUID
	Kind          string
	State         string
	StartedAt     time.Time
	FinishedAt    *time.Time
	Recovered     *bool
	DegradeReason *string
	Summary       *string
	// SubjectLabel is what the occurrence was about, named, as the SOURCE knew
	// it when it emitted. Never re-resolved here: the stored snapshot is what
	// that line was actually about, and this package has no source table to ask
	// even if it wanted a fresher answer.
	SubjectLabel *string
	// SubjectType and SubjectID identify the record the label names, so the
	// rail can make the name a way to reach it. Forwarded as stored, on the
	// same ground as the label: the source emitted them only where the actor
	// is the contact that record was already displayed to. They are NOT a
	// filter — the read stays keyed on the contact alone, and a subject-scoped
	// read is a different authorization this package declines to hold.
	SubjectType *string
	SubjectID   *ids.UUID
	// Processed and Total are the live position the source last reported, nil
	// while unknown. Total is only ever set beside Processed.
	Processed *int
	Total     *int
}

// StateStalled is derived at READ time and never stored.
//
// Nothing writes it, so nothing can forget to: a live occurrence past the lease
// its own source declared is reported stalled, unconditionally, without a
// second query and even if every other recovery mechanism has failed. That is
// what stops a worker which died mid-run from being displayed as working.
const StateStalled = "stalled"

// pastLeaseSQL is the one rule for a live run past the lease its source
// declared: the feed renders it stalled, troubled lists it, the count omits it.
const pastLeaseSQL = `stale_after IS NOT NULL AND stale_after < now()`

// feedSQL reads both halves of the feed in ONE statement, and that is what
// makes "one occurrence, one line" true rather than asserted.
//
// The transaction is READ COMMITTED — platform/database opens it with a bare
// pool.Begin and nothing sets an isolation level — so two statements would take
// two snapshots, and an occurrence that settled between them would appear in
// both: the rail would say "reading your document" and "I've read your
// document" about one reading at once. One statement is one snapshot, so the
// window does not exist to be closed.
//
// Two arms rather than one predicate, because each needs its own ordering and
// its own bound, and because each matches one of the table's partial indexes:
//
//	live     queued IS live — an occurrence waiting for a worker is work in
//	         progress to the contact who asked — and ai_task_run_live indexes
//	         exactly this predicate. `stalled` is decided here, in SQL, against
//	         the DATABASE clock: stale_after was computed from timestamps the
//	         database stamped, and comparing them to a reader's host clock
//	         would answer a different question on every machine.
//
//	settled  bounded by finished_at, because "what the AI finished for me
//	         today" is a question about when it finished. An occurrence that
//	         started at 23:50 and finished at 00:10 belongs in today's feed;
//	         keyed on its start it would fall out of settled AND have already
//	         left live, so it would vanish from the rail entirely.
//	kinds    NULL means every kind, and the predicate is written so that the
//	         common case adds no work: `$7::text[] IS NULL OR kind = ANY($7)`
//	         is a constant-false-free branch the planner discards outright when
//	         the argument is NULL. It sits INSIDE each arm rather than around
//	         the union because the bound has to fall on the client's own set —
//	         filtering the result would hand back ten rows the caller draws
//	         nothing for and call the rail empty.
//	faults   what WENT WRONG today, and the arm this issue exists for. Bounded
//	         like settled, but on its own count: `settled` is the newest ten
//	         occurrences of any outcome, so ten later successes push a fault off
//	         it — and an unacknowledged fault the reader never saw is exactly
//	         what the orb is holding. Failed and degraded both count: one is a
//	         break and the other kept partial state, and the rail draws them red
//	         and amber rather than dropping either. The stalled shape is NOT
//	         here, because a run past its lease is still live and the first arm
//	         already carries it — listing it twice would report one occurrence
//	         as two.
const feedSQL = `
(
  SELECT 'live' AS arm, id, kind,
         CASE WHEN ` + pastLeaseSQL + ` THEN '` + StateStalled + `' ELSE state END,
         COALESCE(started_at, queued_at), finished_at,
         left(degrade_reason, $4), left(summary, $5), left(subject_label, $8),
         left(subject_type, $10), subject_id,
         progress_processed, progress_total, NULL::boolean
    FROM ai_task_run
   WHERE actor_user_id = $1
     AND state IN ('queued','running')
     AND ($7::text[] IS NULL OR kind = ANY($7))
   ORDER BY queued_at DESC, id DESC
   LIMIT $6
)
UNION ALL
(
  SELECT 'settled' AS arm, id, kind, state,
         COALESCE(started_at, queued_at), finished_at,
         left(degrade_reason, $4), left(summary, $5), left(subject_label, $8),
         left(subject_type, $10), subject_id,
         progress_processed, progress_total, NULL::boolean
    FROM ai_task_run
   WHERE actor_user_id = $1
     AND state IN ('done','degraded','failed')
     AND finished_at >= $2
     AND ($7::text[] IS NULL OR kind = ANY($7))
   ORDER BY finished_at DESC, id DESC
   LIMIT $3
)
UNION ALL
(
  SELECT 'fault' AS arm, id, kind, state,
         COALESCE(started_at, queued_at), finished_at,
         left(degrade_reason, $4), left(summary, $5), left(subject_label, $8),
         left(subject_type, $10), subject_id,
         progress_processed, progress_total,
         CASE WHEN kind = 'home_review' THEN EXISTS (
           SELECT 1 FROM ai_task_run newer
            WHERE newer.actor_user_id = fault.actor_user_id
              AND newer.kind = fault.kind AND newer.state = 'done'
              AND newer.finished_at > fault.finished_at
         ) END
    FROM ai_task_run fault
   WHERE actor_user_id = $1
     AND state IN ('degraded','failed')
     AND finished_at >= $2
     AND ($7::text[] IS NULL OR kind = ANY($7))
   ORDER BY finished_at DESC, id DESC
   LIMIT $9
)`

// liveTotalSQL counts the live arm's rows within their lease, every kind, unbounded.
// It reads a later snapshot than feedSQL, so a run settling between them could
// put the total under the list; Mine's clamp keeps it >= the live rows it counts.
const liveTotalSQL = `
SELECT count(*)
  FROM ai_task_run
 WHERE actor_user_id = $1
   AND state IN ('queued','running')
   AND NOT (` + pastLeaseSQL + `)`

// Mine is what the AI is doing for THE CALLER now, and what it finished for
// them today.
//
// The contact is taken from the bound principal and is NOT a parameter, which is
// the whole of the authorization. A store method that accepted a user id would
// let any in-process caller ask for somebody else's feed, and the only thing
// standing between that and a leak would be every caller remembering to pass
// its own — the shape this repo gates against everywhere else. Here there is
// nothing to remember: another seat's feed cannot be expressed.
// kinds narrows the arrays before their bounds; LiveTotal ignores it. Nil
// means every kind — the complete record — and that is deliberately what an
// omitted filter gives: every AI task reports here, so the server's answer is
// complete unless a client says which part of it that client draws.
func (s *Store) Mine(ctx context.Context, startOfToday time.Time, kinds []string) (Feed, error) {
	contact, contactErr := personalReader(ctx)
	if contactErr != nil {
		return Feed{}, contactErr
	}
	// An EMPTY slice is not an absent one and must not collapse into it: a
	// caller that asked for no kinds gets no rows, where nil asks for all of
	// them. Conflating the two would answer "the AI did nothing" to a client
	// whose list went missing — the one reply indistinguishable from the truth.
	var filter any
	if kinds != nil {
		filter = kinds
	}
	feed := Feed{Live: []Item{}, Settled: []Item{}, Faults: []Item{}}
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, txErr := tx.Query(ctx, feedSQL,
			contact, startOfToday, recentBound, DegradeReasonBound, SummaryBound, liveBound, filter,
			SubjectLabelBound, faultBound, SubjectTypeBound)
		if txErr != nil {
			return txErr
		}
		defer rows.Close()
		feed = Feed{Live: []Item{}, Settled: []Item{}, Faults: []Item{}}
		for rows.Next() {
			var item Item
			var arm string
			if scanErr := rows.Scan(&arm, &item.ID, &item.Kind, &item.State,
				&item.StartedAt, &item.FinishedAt, &item.DegradeReason, &item.Summary,
				&item.SubjectLabel, &item.SubjectType, &item.SubjectID,
				&item.Processed, &item.Total, &item.Recovered); scanErr != nil {
				return scanErr
			}
			// An arm the statement cannot produce is a statement this loop has
			// stopped understanding, and silently dropping the row would report
			// a quieter day than the one the database answered with.
			switch arm {
			case armLive:
				feed.Live = append(feed.Live, item)
			case armSettled:
				feed.Settled = append(feed.Settled, item)
			case armFault:
				feed.Faults = append(feed.Faults, item)
			default:
				return fmt.Errorf("unknown feed arm %q", arm)
			}
		}
		if rowsErr := rows.Err(); rowsErr != nil {
			return rowsErr
		}
		if countErr := tx.QueryRow(ctx, liveTotalSQL, contact).Scan(&feed.LiveTotal); countErr != nil {
			return countErr
		}
		feed.LiveTotal = max(feed.LiveTotal, withinLease(feed.Live))
		return nil
	})
	if err != nil {
		return Feed{}, fmt.Errorf("aiactivity: %w", err)
	}
	return feed, nil
}

// withinLease counts the live items liveTotalSQL also admits: every one the
// feed did not render stalled.
func withinLease(live []Item) int {
	count := 0
	for _, item := range live {
		if item.State != StateStalled {
			count++
		}
	}
	return count
}
