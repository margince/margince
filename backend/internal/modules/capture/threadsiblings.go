// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Applying one thread verdict to the messages of that thread this seat had
// ALREADY imported when the answer came back.
//
// A verdict is about a conversation, but the classifier reads one message of
// it. A message arriving after the answer inherits it (verdictinherit.go); a
// message that arrived BEFORE it did not, and stayed held at whatever its own
// import posture asked for — permanently, because the thread's question is
// answered and the unique ledger row stops a second one being opened.
//
// The admission rule is the one inheritance already applies: a sibling takes an
// opening verdict only if its own counterparty is an address the verdict
// actually read. Import ORDER is the accident being corrected here; who wrote
// the message is not.

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
)

// ThreadOutcome is what applying one verdict to a thread changed.
type ThreadOutcome struct {
	// Stamped are the activities whose import row took the verdict. The caller
	// recomputes each one's audience: capture may not reach the activities
	// module, so the recompute is compose's to run.
	Stamped []ids.UUID
	// Moved are the messages of a chat burst the answer did not read, which now
	// form a burst of their own. They need their audience recomputed too.
	Moved []ids.UUID
	// Reopened names the sibling the ledger now points at, or Nil.
	//
	// Set only for an OPENING verdict that found a message from a sender it
	// never read. That message is not published on an answer about somebody
	// else's mail; the thread goes back to pending pointing at it, and the
	// classifier reads it next.
	Reopened ids.UUID
	// onlyBarredLeft says that Reopened is barred and no askable mail is undecided.
	onlyBarredLeft bool
}

// Touched lists the messages whose audience the outcome may have changed.
func (o ThreadOutcome) Touched() []ids.UUID { return append(slices.Clone(o.Stamped), o.Moved...) }

// RecordOutcomeOnRowTx writes the answer to a question onto its messages. A
// mail question reaches the message the model read and the thread's others. A
// chat question reaches the burst's messages.
func (s *ThreadVerdictStore) RecordOutcomeOnRowTx(
	ctx context.Context, tx pgx.Tx, row PendingThread, status, kind string, seen []string,
) (ThreadOutcome, error) {
	if row.IsBurst() {
		return s.recordOutcomeOnBurstTx(ctx, tx, row, status, kind)
	}
	if err := s.RecordOutcomeTx(ctx, tx, row, status, kind); err != nil {
		return ThreadOutcome{}, err
	}
	return s.RecordOutcomeOnWholeThreadTx(ctx, tx, row.ThreadKey, row.UserID, status, kind, seen)
}

// RecordOutcomeTx stamps only the judged message, for the seat whose verdict it
// is. The kind travels as the row's reason, so a held message says why.
//
// Mail hidden since it was read takes no opening answer. It stays undecided, so
// the thread's other messages settle and the question reopens at it.
func (s *ThreadVerdictStore) RecordOutcomeTx(
	ctx context.Context, tx pgx.Tx, row PendingThread, status, kind string,
) error {
	if row.ActivityID == ids.Nil {
		// The message was erased while the question stood. The verdict is still
		// worth recording on the ledger for the threads that inherit from it.
		return nil
	}
	_, err := tx.Exec(ctx, `
		UPDATE capture_import
		   SET verdict_status = $3, verdict_reason = NULLIF($4, '')
		 WHERE activity_id = $1 AND user_id = $2
		   AND ($5 OR NOT EXISTS (SELECT 1 FROM activity hid WHERE hid.id = $1 AND hid.hidden_at IS NOT NULL))`,
		row.ActivityID, row.UserID, status, rowReasonForKind(kind), ClosesOpenMessages(status))
	if err != nil {
		return fmt.Errorf("capture: recording a thread verdict on its import row: %w", err)
	}
	return nil
}

// RecordOutcomeOnThreadTx stamps this seat's verdict onto the messages of the
// thread it had already imported. An opening verdict takes the undecided ones.
// A closing verdict (ClosesOpenMessages) also takes the ones already opened.
//
// Scoped to the seat whose verdict it is, like the single-message stamp beside
// it: a thread reaching two mailboxes is two contacts's correspondence, each may
// conclude differently, and the derivation takes the strictest of their
// answers. A stamp that ignored user_id would let one seat's `ordinary`
// publish a message their colleague's mailbox is holding.
func (s *ThreadVerdictStore) RecordOutcomeOnThreadTx(
	ctx context.Context, tx pgx.Tx, threadKey string, user ids.UUID,
	status, kind string, seen []string,
) (ThreadOutcome, error) {
	return s.settleThreadTx(ctx, tx, threadKey, user, status, kind, seen, CheckMailRevisions(ctx))
}

// settleThreadTx with separate leaves every other message of an
// opened thread to a check of its own.
func (s *ThreadVerdictStore) settleThreadTx(
	ctx context.Context, tx pgx.Tx, threadKey string, user ids.UUID,
	status, kind string, seen []string, separate bool,
) (ThreadOutcome, error) {
	if threadKey == "" || user == ids.Nil {
		return ThreadOutcome{}, nil
	}
	taken := siblingStatusesTaken(status)
	if separate && ClosesOpenMessages(status) {
		taken = []string{VerdictPending, VerdictCleared}
	}
	undecided, err := siblingsTx(ctx, tx, threadKey, user, taken, ClosesOpenMessages(status))
	if err != nil {
		return ThreadOutcome{}, err
	}
	out := sortSiblings(undecided, status, seen, separate)
	if len(out.Stamped) > 0 {
		if err := stampSiblingsTx(ctx, tx, user, out.Stamped, status, kind, taken); err != nil {
			return ThreadOutcome{}, err
		}
	}
	if out.Reopened != ids.Nil {
		if err := reopenAtSiblingTx(ctx, tx, threadKey, user, out.Reopened); err != nil {
			return ThreadOutcome{}, err
		}
	}
	return out, nil
}

// sortSiblings picks the messages the verdict takes, and the first one left for
// a check of its own. A holding verdict is true of the whole conversation, so
// it takes every message. An opening one takes only what it read, which is
// never another message's document nor hidden mail.
func sortSiblings(undecided []sibling, status string, seen []string, separate bool) ThreadOutcome {
	var out ThreadOutcome
	for _, sib := range undecided {
		if ClosesOpenMessages(status) ||
			(!separate && !sib.hidden && addressWasSeen(sib.from, seen) && !sib.carriesDocument) {
			out.Stamped = append(out.Stamped, sib.id)
			continue
		}
		if out.Reopened == ids.Nil {
			out.Reopened, out.onlyBarredLeft = sib.id, sib.barred
		}
	}
	return out
}

// RecordOutcomeOnWholeThreadTx repeats RecordOutcomeOnThreadTx in this
// transaction until a pass stamps less than a full batch. The live verdict
// path calls it, so a thread over one batch long ends with every message
// decided. Each full pass stamps a full batch that leaves the selection, so
// the loop ends.
func (s *ThreadVerdictStore) RecordOutcomeOnWholeThreadTx(
	ctx context.Context, tx pgx.Tx, threadKey string, user ids.UUID,
	status, kind string, seen []string,
) (ThreadOutcome, error) {
	return s.settleWholeThreadTx(ctx, tx, threadKey, user, status, kind, seen, CheckMailRevisions(ctx))
}

func (s *ThreadVerdictStore) settleWholeThreadTx(
	ctx context.Context, tx pgx.Tx, threadKey string, user ids.UUID,
	status, kind string, seen []string, separate bool,
) (ThreadOutcome, error) {
	var whole ThreadOutcome
	for {
		pass, err := s.settleThreadTx(ctx, tx, threadKey, user, status, kind, seen, separate)
		if err != nil {
			return ThreadOutcome{}, err
		}
		whole.Stamped = append(whole.Stamped, pass.Stamped...)
		if whole.Reopened == ids.Nil {
			whole.Reopened, whole.onlyBarredLeft = pass.Reopened, pass.onlyBarredLeft
		}
		if len(pass.Stamped) < threadSiblingBatch {
			return whole, settleReaderRefreshTx(ctx, tx, threadKey, user, whole, status)
		}
	}
}

// refreshesReader reports whether the reader's mail in the thread is assessed
// again. Undecided mail holds that back, unless it is barred from a check.
func (o ThreadOutcome) refreshesReader(status string) bool {
	if o.Reopened == ids.Nil {
		return true
	}
	// An owner's decision is never reopened, so settled-thread passes can meet it
	// again. Without a stamp, each of them would wake the queue.
	return o.onlyBarredLeft && (status == VerdictCleared || len(o.Stamped) > 0)
}

// openedVerdicts are the import statuses a closing verdict overwrites besides
// an undecided one.
var openedVerdicts = []string{VerdictCleared, VerdictSharedByOwner}

// ClosesOpenMessages reports whether a thread verdict closes the seat's
// messages the thread had already opened.
func ClosesOpenMessages(status string) bool {
	return threadverdict.Holds(status)
}

// siblingStatusesTaken lists the import statuses a thread verdict overwrites on
// an earlier message of its thread. A NULL status is always taken.
func siblingStatusesTaken(status string) []string {
	if ClosesOpenMessages(status) {
		return append([]string{VerdictPending}, openedVerdicts...)
	}
	return []string{VerdictPending}
}

// threadSiblingBatch bounds one thread's repair. A thread is a conversation
// and a hundred messages is already a long one, but nothing in the schema caps
// it, and an unbounded pass would hold a transaction open across every message
// of the largest thread in the workspace. What a pass leaves the next takes:
// the selector finds the thread again while any of its messages is undecided.
const threadSiblingBatch = 500

// sibling is one already-imported message of the thread and who wrote it.
// An opening verdict never read its documents, nor the mail while it is hidden.
type sibling struct {
	id              ids.UUID
	from            string
	carriesDocument bool
	hidden          bool
	// barred mail cannot be asked about now (barredMailSQL).
	barred bool
}

// undecidedMailSQL is the messages of a thread that one seat imported and whose
// import status is NULL or one of taken. Each argument is a SQL expression.
func undecidedMailSQL(threadKey, user, taken string) string {
	return `
		  FROM activity a
		  JOIN capture_import i ON i.activity_id = a.id AND i.user_id = ` + user + `
		 WHERE a.thread_key = ` + threadKey + `
		   AND a.archived_at IS NULL AND a.restricted_at IS NULL
		   AND (i.verdict_status IS NULL OR i.verdict_status = ANY(` + taken + `))`
}

// barredMailSQL is true for mail no check may read now: it is hidden, or it is
// about a contact whose processing is restricted. ClaimDue skips such mail.
func barredMailSQL(activity string) string {
	return `(` + activity + `.hidden_at IS NOT NULL OR ` + auth.ActivityRestrictedSQL(activity+".id") + `)`
}

// siblingsTx reads one page of undecidedMailSQL.
//
// `pending` counts as undecided alongside NULL: a message that inherited a
// pending verdict carries the word but no answer, and the derivation reads the
// two identically.
//
// byID orders a closing verdict's page by activity id. The thread-hold data
// task pages the same rows by activity id, so each page it hands over is the
// front of this one. An opening verdict's page has barred mail last, so a
// question reopens there only when no other mail is undecided.
//
// Archived and restricted rows are excluded, matching the writer below and the
// owner's own decision path. A selector that reached rows its writer refuses
// would return the same page every tick and starve everything behind it.
func siblingsTx(
	ctx context.Context, tx pgx.Tx, threadKey string, user ids.UUID, taken []string, byID bool,
) ([]sibling, error) {
	rows, err := tx.Query(ctx, `
		SELECT a.id, lower(btrim(coalesce(a.counterparty_email, ''))), a.hidden_at IS NOT NULL,
		       `+barredMailSQL("a")+` AS barred, `+storedFilesSQL("a.id", "$5")+
		undecidedMailSQL("$1", "$2", "$3")+`
		 ORDER BY CASE WHEN $6 THEN a.id END, barred, a.occurred_at, a.id
		 LIMIT $4`, threadKey, user, taken, threadSiblingBatch, maxStoredFiles+1, byID)
	if err != nil {
		return nil, fmt.Errorf("capture: reading a thread's undecided messages: %w", err)
	}
	defer rows.Close()
	var out []sibling
	for rows.Next() {
		var s sibling
		var files []ThreadDocument
		if err := rows.Scan(&s.id, &s.from, &s.hidden, &s.barred, &files); err != nil {
			return nil, fmt.Errorf("capture: reading a thread's undecided messages: %w", err)
		}
		s.carriesDocument = hasThreadDocument(files)
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("capture: reading a thread's undecided messages: %w", err)
	}
	return out, nil
}

// stampSiblingsTx writes the verdict onto the import rows named.
//
// No audit row of its own, for the same reason RecordOutcomeTx writes none: a
// capture_import row is one seat's CONTRIBUTION to a derivation, not a domain
// record, and what a reader is owed a trail of is the message's audience. Every
// change to that goes through activities.RecomputeAudienceTx, which audits and
// emits when the row actually moves. A stamp that moves nothing — because a
// colleague's mailbox is still holding the message — has nothing to report, and
// an audit row saying otherwise would claim a disclosure that did not happen.
//
// The status predicate is restated in the UPDATE rather than trusted from the
// read. Between the two, another pass may have decided one of these rows. A
// decision overwritten by one taken before it is how a held message becomes an
// open one. Only a closing verdict passes the opened statuses in taken.
func stampSiblingsTx(
	ctx context.Context, tx pgx.Tx, user ids.UUID, ids_ []ids.UUID, status, kind string, taken []string,
) error {
	_, err := tx.Exec(ctx, `
		UPDATE capture_import
		   SET verdict_status = $3, verdict_reason = NULLIF($4, '')
		 WHERE user_id = $1 AND activity_id = ANY($2)
		   AND (verdict_status IS NULL OR verdict_status = ANY($5))`,
		user, ids_, status, rowReasonForKind(kind), taken)
	if err != nil {
		return fmt.Errorf("capture: recording a thread verdict on its earlier messages: %w", err)
	}
	return nil
}

// reopenAtSiblingTx sends the thread back for an answer about the message the
// verdict could not speak for.
//
// Unlike the arrival-path re-open this KEEPS seen_addresses and points the
// ledger at a specific message rather than clearing the pointer. Both matter:
// the pointer is what the classifier reads, and the accumulated addresses are
// what stops the senders this verdict already cleared from re-opening the
// thread again the next time one of them writes.
//
// Due on the NEXT pass rather than immediately. A thread re-opened inside the
// pass that re-opened it is claimed again by that same pass, which turns one
// answer per cycle into a chain of them: the budget a pass was given is spent
// on one thread, and every cohort of a long conversation is judged in a single
// unbounded run. The delay is what keeps a pass's cost proportional to the
// threads it claimed.
//
// The answer it held was about the message it read, and the reopened question
// carries none of it. A classification left beside the new pointer would read
// as an answer about a message nobody has judged.
//
// A CLASSIFIER's answer only. An owner who shared their own thread ended the
// question — no later pass re-asks, because a classifier that could overturn
// them would make the click advisory, which is not what somebody pressing
// "share this thread" is told they are doing. So their decision stands and the
// message they never spoke for simply stays held: unstamped, because its party
// is not one their decision covered.
func reopenAtSiblingTx(
	ctx context.Context, tx pgx.Tx, threadKey string, user ids.UUID, at ids.UUID,
) error {
	_, err := tx.Exec(ctx, `
		UPDATE capture_thread_verdict
		   SET `+threadReopenSQL("now() + interval '1 minute'")+`,
		       first_activity_id = $3, updated_at = now()
		 WHERE thread_key = $1 AND user_id = $2
		   AND status = $4`,
		threadKey, user, at, VerdictCleared)
	if err != nil {
		return fmt.Errorf("capture: re-opening a thread for the message its verdict did not read: %w", err)
	}
	return nil
}
