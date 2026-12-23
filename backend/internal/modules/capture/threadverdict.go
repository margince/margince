// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The thread confidentiality ledger: one open question per thread per seat, and
// the answers that close it.
//
// Per seat, not per thread, for the reason capture_import exists: a thread
// reaching two mailboxes is two contacts's correspondence, and each may conclude
// differently about it. The audience derivation takes the strictest.
//
// This is the WRITE side of what verdictinherit.go reads. That file states the
// contract this one has to satisfy — an opening answer is inherited only by a
// sender the verdict actually saw, a holding answer is inherited from anyone —
// so read it before changing what this writes into seen_addresses or status.

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ReasonThreadUnreadable retires a question whose message nothing can read —
// erased while the question stood, or placed under a statutory hold since. It
// is not an exhaustion: such a row can have spent no attempts at all.
const ReasonThreadUnreadable = "the message the question was about is no longer readable"

// threadVerdictLease is how long a claimed thread stays off other workers'
// scans, matching the sender ledger's for the same reason.
const threadVerdictLease = pendingLease

// PendingThread is one thread awaiting a confidentiality answer, with the text
// the classifier is allowed to see.
//
// Each mail claim covers one message. Revision checks require its full text
// before an ordinary verdict can open it.
type PendingThread struct {
	mailRevision []byte
	ID           ids.UUID
	ThreadKey    string
	UserID       ids.UUID
	ActivityID   ids.UUID
	Subject      string
	Body         string
	// Attachments are the filenames on the first message. A name can carry the
	// answer on its own — `Aufhebungsvertrag_final.pdf` is a termination
	// agreement whatever the covering note says.
	Attachments []string
	// Documents are the stored documents among them, at most
	// MaxThreadDocuments, for the engine to read an excerpt of.
	Documents []ThreadDocument
	// DocumentsOmitted counts the first message's documents past that cap.
	DocumentsOmitted int
	// BurstMembers are the chat messages a burst question judges, oldest first;
	// empty for a mail thread. ChatThread is the chat thread they belong to.
	// The verdict covers these messages only (see chatburst.go).
	BurstMembers []ids.UUID
	ChatThread   string
	// Attempts counts the tries made, this one included.
	Attempts int
	// Claim is the lease token this row was taken under. Every write back to
	// the row carries it, so a worker that outran its lease cannot overwrite an
	// answer the row's new holder has since written.
	Claim ids.UUID
}

// ThreadVerdictStore is the ledger's write side.
type ThreadVerdictStore struct {
	db   *database.DB
	tell ExhaustedTeller
	now  func() time.Time
}

// NewThreadVerdictStore builds the store over the pool.
func NewThreadVerdictStore(db *database.DB) *ThreadVerdictStore {
	return &ThreadVerdictStore{db: db}
}

// EnsureTx opens the question for one seat's view of one thread, and does
// nothing when it is already open or already answered.
//
// Called from inside the capture transaction under the connector principal, so
// a message that lands is either on the ledger or not captured at all — there
// is no window in which mail exists with nobody scheduled to judge it. That is
// also why it carries no auth gate of its own: it is reached only from the sink,
// which took the grant, and the exception is ratified in the RBAC gate.
//
// The conflict clause writes in exactly one case: a row that is pending and has
// no message to judge. That is the state a reopen leaves behind — it clears the
// pointer so the re-ask cannot read the text a previous answer already covered
// — and this is what supplies the new one.
//
// It does NOT re-open an answered thread. A settled row fails the WHERE and is
// left alone: re-opening is a deliberate act, taken where that decision is made
// (an unseen sender on an opening verdict, or a confidential marker), never a
// side effect of the next message arriving.
func (s *ThreadVerdictStore) EnsureTx(
	ctx context.Context, tx pgx.Tx, threadKey string, user ids.UUID, firstActivity ids.UUID, due time.Time,
) error {
	return s.bindTriggerTx(ctx, tx, threadKey, user, firstActivity, due, true)
}

func (s *ThreadVerdictStore) bindTriggerTx(
	ctx context.Context, tx pgx.Tx, threadKey string, user, firstActivity ids.UUID, due time.Time, create bool,
) error {
	if threadKey == "" || user == ids.Nil {
		// A message with no thread key is judged by its own posture; there is
		// no conversation for a verdict to be about.
		return nil
	}
	current, err := storekit.LockActivityThreadTx(ctx, tx, firstActivity)
	if err != nil {
		return err
	}
	if current != "" {
		threadKey = current
	}
	if err := LockThreadHoldTx(ctx, tx, threadKey); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO capture_thread_verdict (thread_key, user_id, first_activity_id, status, next_attempt_at)
		SELECT @thread, @user, @activity, 'pending', @due
 WHERE @create OR EXISTS (SELECT 1 FROM capture_thread_verdict
 WHERE thread_key = @thread AND user_id = @user AND status = 'pending')
		ON CONFLICT (thread_key, user_id) DO UPDATE
		   SET first_activity_id = EXCLUDED.first_activity_id,
		       next_attempt_at = EXCLUDED.next_attempt_at,
		       updated_at = now()
		 WHERE capture_thread_verdict.status = 'pending'
		   AND capture_thread_verdict.first_activity_id IS NULL`,
		pgx.StrictNamedArgs{"thread": threadKey, "user": user, "activity": firstActivity, "due": due, "create": create})
	if err != nil {
		return fmt.Errorf("capture: opening the confidentiality question for a thread: %w", err)
	}
	return nil
}

// ClaimDue takes up to limit threads whose next attempt has come round, and
// only for a mailbox that asked to be classified.
//
// The posture is re-read HERE, not trusted from whatever opened the question,
// because a question outlives the moment it was raised. A seat whose thread was
// cleared last week can switch their mailbox to `always held` today; the ledger
// row is re-opened by the next unseen sender either way, and a `cleared` answer
// to that re-opened question maps straight to a workspace audience. The claim is
// the one chokepoint every question passes through, whoever opened it, so the
// promise the posture makes — held to the contacts on it, whatever any classifier
// concludes — is kept here rather than at each of the places a row is written.
//
// A row belonging to a mailbox that is no longer classified is left pending
// rather than retired: the seat may switch back, and the question is still the
// right one to ask if they do.
//
// The attempt is charged AT CLAIM, not at answer, which is what makes a worker
// that dies mid-call cost one attempt rather than nothing: the bound is a
// property of the row, so a thread whose content reliably kills the verdict
// step retires instead of being re-claimed at every lease expiry forever.
func (s *ThreadVerdictStore) ClaimDue(ctx context.Context, limit int) ([]PendingThread, error) {
	claim := ids.NewV7()
	at := s.clock()
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	p := func(v any) string { return "$" + strconv.Itoa(arg(v)) }
	var out []PendingThread
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		// The pick is MATERIALIZED so it runs once. An IN over a LIMITed subquery can be
		// re-run per row, and one statement then claims more rows than its limit.
		rows, err := tx.Query(ctx, `
			WITH picked AS MATERIALIZED (
			   SELECT id FROM capture_thread_verdict
			    WHERE `+threadOwedAnswerSQL+`
			      AND next_attempt_at <= `+p(at)+`
			      AND (capture_thread_verdict.first_activity_id IS NULL
			           OR NOT `+auth.ActivityRestrictedSQL("capture_thread_verdict.first_activity_id")+`)
			      -- A hidden question waits unclaimed, and spends no attempt, until the mail returns.
			      AND NOT EXISTS (SELECT 1 FROM activity hid
			                       WHERE hid.id = capture_thread_verdict.first_activity_id AND hid.hidden_at IS NOT NULL)
			      AND (claimed_until IS NULL OR claimed_until <= `+p(at)+`)
			    ORDER BY next_attempt_at
			    LIMIT `+p(limit)+`
			    FOR UPDATE SKIP LOCKED)
			UPDATE capture_thread_verdict v
			   SET attempts = v.attempts + 1,
			       claimed_until = `+p(at)+`::timestamptz + make_interval(secs => `+p(threadVerdictLease.Seconds())+`),
			       claimed_by = `+p(claim)+`,
			       updated_at = now()
			 WHERE v.id IN (SELECT id FROM picked)
			RETURNING v.id, v.thread_key, v.user_id, v.first_activity_id, v.attempts, `+claimRevisionSQL(ctx)+`,
			          coalesce(left((SELECT a.subject FROM activity a
			                          WHERE a.id = v.first_activity_id AND a.restricted_at IS NULL AND a.hidden_at IS NULL), `+p(MaxCapturedSubjectChars)+`), ''),
			          coalesce((SELECT `+reviewBodySQL(ctx)+`
                               FROM activity a WHERE a.id=v.first_activity_id AND a.restricted_at IS NULL AND a.hidden_at IS NULL), ''),
			          coalesce((SELECT array_agg(at.filename ORDER BY at.filename)
			                      FROM attachment at
			                     WHERE at.entity_type = 'activity' AND at.entity_id = v.first_activity_id
			                       AND at.archived_at IS NULL
			                       AND NOT EXISTS (SELECT 1 FROM activity hid WHERE hid.id = at.entity_id AND hid.hidden_at IS NOT NULL)), '{}'),
			          coalesce((SELECT `+storedFilesSQL("v.first_activity_id", p(maxStoredFiles+1))+`
			             WHERE EXISTS (SELECT 1 FROM activity a
			                            WHERE a.id = v.first_activity_id AND a.restricted_at IS NULL AND a.hidden_at IS NULL)), '[]')`,
			args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			t := PendingThread{Claim: claim}
			var activity *ids.UUID
			var files []ThreadDocument
			if err := rows.Scan(&t.ID, &t.ThreadKey, &t.UserID, &activity, &t.Attempts, &t.mailRevision,
				&t.Subject, &t.Body, &t.Attachments, &files); err != nil {
				return err
			}
			if activity != nil {
				t.ActivityID = *activity
			}
			t.Documents, t.DocumentsOmitted = threadDocuments(files, t.HasMailRevision())
			out = append(out, t)
		}
		return rows.Err()
	})
	if err == nil {
		out, err = s.readBursts(ctx, out)
	}
	if err != nil {
		return nil, fmt.Errorf("capture: claiming threads awaiting a confidentiality verdict: %w", err)
	}
	return out, nil
}

// ResolveAs closes the question, recording the kind and the addresses the
// verdict saw.
//
// seen is what binds a later message to this answer: verdictinherit.go admits
// an OPENING verdict only for a sender in this list. Writing it is therefore
// not bookkeeping — an empty list on a cleared thread means every later message
// re-opens it, and a list containing an address the classifier did not actually
// see is a hole.
//
// Guarded by the claim, so a worker that outran its lease cannot overwrite the
// answer its successor wrote.
// seen_addresses ACCUMULATES rather than replacing.
//
// A thread re-opened for a sender the last answer did not read is classified
// again, and a replace would drop the senders already cleared — so the next
// message from one of them reads as unseen, re-opens the thread, and buys
// another model call to reach the answer already on the row. The column means
// "addresses some verdict on this thread has read", which is the question the
// admission rule asks. The arrival-path re-open still empties it first, so its
// behaviour is unchanged: a union over nothing is a replace.
func (s *ThreadVerdictStore) ResolveAs(
	ctx context.Context, tx pgx.Tx, t PendingThread, status, kind string, confidence float64, seen []string, reason string,
) (bool, error) {
	tag, err := tx.Exec(ctx, `
		UPDATE capture_thread_verdict
		   SET status = $2, kind = NULLIF($3, ''), confidence = $4,
		       seen_addresses = (SELECT coalesce(array_agg(DISTINCT x), '{}')
		                           FROM unnest(seen_addresses || $5::text[]) AS x),
		       disposition_reason = NULLIF($6, ''),
		       resolved_at = now(), next_attempt_at = NULL,
		       claimed_until = NULL, claimed_by = NULL, updated_at = now()
		 WHERE id = $1 AND status = 'pending' AND claimed_by = $7`,
		t.ID, status, kind, confidence, seen, reason, t.Claim)
	if err != nil {
		return false, fmt.Errorf("capture: resolving the confidentiality verdict for a thread: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// Defer returns a claimed thread to the queue for a later pass.
//
// refundAttempt says whether this cause reached a model, and the distinction is
// the same one the sender ledger draws: a budget stop or an outage never asked
// the question, so charging for it would let two quiet cycles exhaust a
// thread's allowance and retire it to `unsure` for no reason but the workspace
// running out of budget. A reply the validator rejected DID reach a model and
// its cause is the message itself, which an outsider writes.
func (s *ThreadVerdictStore) Defer(
	ctx context.Context, t PendingThread, backoff time.Duration, reason string, refundAttempt bool,
) error {
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE capture_thread_verdict
			   SET attempts = CASE WHEN $4 THEN greatest(attempts - 1, 0) ELSE attempts END,
			       next_attempt_at = $6::timestamptz + make_interval(secs => $2),
			       disposition_reason = NULLIF($3, ''),
			       claimed_until = NULL, claimed_by = NULL, updated_at = now()
			 WHERE id = $1 AND status = 'pending' AND claimed_by = $5`,
			t.ID, backoff.Seconds(), reason, refundAttempt, t.Claim, s.clock())
		return err
	})
	if err != nil {
		return fmt.Errorf("capture: deferring the confidentiality verdict for a thread: %w", err)
	}
	return nil
}

// RetireExhausted ends the threads that spent every attempt without an answer,
// moving them to `unsure` — which HOLDS, because a thread nothing could judge
// is exactly the one not to publish on a guess.
//
// It also ends the threads that CANNOT be judged: a row whose first_activity_id
// names nothing readable. The column is nullable and the foreign key is
// ON DELETE SET NULL, so erasing the message a question was raised about leaves
// the question standing with nothing to ask about; a message later put under a
// statutory hold reads the same way, because the claim's own subject and body
// lookups exclude a restricted row. Both used to be claimed anyway and judged
// on an empty prompt. Retiring them costs the model call and holds the mail,
// which is the safe direction for a thread nothing can read.
//
// The two arms record two reasons. A row retired for an unreadable message can
// have spent no attempts at all, and writing the caller's exhaustion reason on
// it would put a false explanation in the ledger: nobody ran out of anything.
//
// A terminal state, reached by spending the attempts rather than by a second
// spelling of "give up".
func (s *ThreadVerdictStore) RetireExhausted(ctx context.Context, reason string) (int64, error) {
	var retired int64
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			WITH retired AS (
			UPDATE capture_thread_verdict
			   SET status = 'unsure',
			       disposition_reason = CASE
			         WHEN attempts >= $2 THEN NULLIF($1, '')
			         ELSE $3
			       END,
			       resolved_at = now(), next_attempt_at = NULL,
			       claimed_until = NULL, claimed_by = NULL, updated_at = now()
			 WHERE status = 'pending'
			   AND (claimed_until IS NULL OR claimed_until <= now())
			   -- A row a capture is filling in RIGHT NOW is not this pass's to
			   -- end: the arriving message supplies the pointer in its own
			   -- transaction, and retiring on a read taken before that commits
			   -- would answer a question the mailbox had just re-asked. The
			   -- grace is on updated_at, which every write to this row touches.
			   AND updated_at < now() - interval '1 minute'
			   -- Hidden mail is left pending: restoring it restores the question.
			   AND (attempts >= $2 OR NOT EXISTS (
			         SELECT 1 FROM activity a
			          WHERE a.id = capture_thread_verdict.first_activity_id
			            AND a.restricted_at IS NULL))
			RETURNING user_id, attempts >= $2 AS exhausted)
			SELECT user_id, count(*) FILTER (WHERE exhausted), count(*) FROM retired GROUP BY user_id`,
			reason, ThreadVerdictMaxAttempts, ReasonThreadUnreadable)
		if err != nil {
			return err
		}
		defer rows.Close()
		var owners []ExhaustedOwner
		for rows.Next() {
			var owner ExhaustedOwner
			var all int64
			if err := rows.Scan(&owner.User, &owner.Threads, &all); err != nil {
				return err
			}
			retired += all
			if owner.Threads > 0 {
				owners = append(owners, owner)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if s.tell == nil || len(owners) == 0 {
			return nil
		}
		return s.tell(ctx, tx, owners)
	})
	if err != nil {
		return 0, fmt.Errorf("capture: retiring threads that exhausted their verdict attempts: %w", err)
	}
	return retired, nil
}

// RecordOutcomeTx writes this seat's answer onto its own import row for the
// message the verdict was about.
//
// It lives here rather than in the engine because capture owns capture_import.
// It takes the caller's transaction, which is the one ResolveAs just wrote the
// ledger row on: both land together or neither does.
//
// The MESSAGE the model actually read. The thread's other messages are stamped
// by RecordOutcomeOnThreadTx beside it, under the admission rule inheritance
// already applies — a sender the verdict actually read.
//
// That rule is what makes the wider stamp safe. A routine opening message can
// be followed by a termination agreement before the pass runs, or while the
// model call is in flight, and an answer about the first message says nothing
// about that one: it comes from a lawyer the verdict never saw, so it is not
// stamped, and the thread re-opens pointing at it instead.
//
// Scoped to the seat whose verdict it is. A thread reaching two mailboxes is
// two contacts's correspondence, each may conclude differently, and the
// derivation takes the strictest — so a stamp that ignored user_id would let
// one seat's answer publish a message their colleague's mailbox is holding.
//
// The KIND travels with the status as the row's reason, so a held message says
// what held it. Without it the derivation falls back to a generic `verdict` and
// `personnel`, `legal` and `security_incident` never reach the row a reader
// sees.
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
		 WHERE activity_id = $1 AND user_id = $2`,
		row.ActivityID, row.UserID, status, rowReasonForKind(kind))
	if err != nil {
		return fmt.Errorf("capture: recording a thread verdict on its import row: %w", err)
	}
	return nil
}

// openConfidentialityQuestionTx schedules the thread this message belongs to
// for a confidentiality answer, for the seat that just imported it. A chat
// message is scheduled in its burst instead of its thread.
//
// Held messages only, and only where the MAILBOX POSTURE is what holds them.
// A `held` mailbox is never asked: its owner said "hold this whatever a
// classifier concludes", and the derivation evaluates a verdict before a
// posture, so a cleared answer would override the strongest privacy setting the
// product offers. The other holds — a workspace floor, a counterparty hold, a
// confidential marker — hold on their own authority and are not a classifier's
// to lift either.
//
// An already-open message is not asked about at all: there is nothing for a
// verdict to open, and a `shared` mailbox would spend one model call per
// message to be told what its posture already said.
//
// Due immediately: the engine's own claim scan paces the work, and a delay here
// would be a second, quieter place where the cadence is decided.
func openConfidentialityQuestionTx(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID, owner ids.UUID,
	rec connector.NormalizedRecord, fields ActivityFields, birth birthDecision,
) error {
	if fields.Kind == ChatMessageKind {
		return openChatBurstQuestionTx(ctx, tx, id, owner, birth)
	}
	if fields.Kind != kindEmail {
		// Only mail and chat have a seat whose posture commissions a verdict.
		return nil
	}
	// The posture decides whether this mailbox has a question at all, and it is
	// read here rather than taken from the birth decision.
	//
	// A message that INHERITED a verdict returns from the birth ladder before
	// the posture is ever consulted, so birth.posture is empty for exactly the
	// message a re-open is waiting for. Testing that empty field would open a
	// question for an `always held` mailbox, whose mail stays with the contacts
	// on it whatever a classifier concludes — and a `cleared` answer publishes
	// to the workspace, which is the one thing that posture promises will not
	// happen.
	posture := birth.posture
	if posture == "" {
		read, err := mailboxPostureTx(ctx, tx)
		if err != nil {
			return err
		}
		posture = read
	}
	// Checked on the posture rather than the derived audience, because `held`
	// and `classified` collapse to the same audience and only the posture can
	// tell them apart.
	if posture != PostureClassified {
		return (&ThreadVerdictStore{}).bindTriggerTx(ctx, tx, rec.ThreadKey, owner, id.UUID, time.Now(), false)
	}
	// A message that inherited a PENDING verdict is the one the re-open is
	// waiting for. The re-open cleared first_activity_id so the classifier is
	// not shown the text a previous answer was about; this message is what the
	// question is now about, and only this path has it in hand.
	if birth.verdictStatus == VerdictPending {
		return (&ThreadVerdictStore{}).EnsureTx(ctx, tx, rec.ThreadKey, owner, id.UUID, time.Now())
	}
	if audience, _ := birth.bornAudience(); audience != audienceParticipants {
		return nil
	}
	// A zero-value store: EnsureTx runs entirely on the caller's transaction and
	// touches no pool, which is what lets the capture path and the engine share
	// one spelling of what opening a question means.
	return (&ThreadVerdictStore{}).EnsureTx(ctx, tx, rec.ThreadKey, owner, id.UUID, time.Now())
}
