// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// When a message may take the answer a classifier already gave its thread.
//
// A thread's verdict is about the conversation the classifier SAW. A reply from
// a party who was not in it is not that conversation, and treating it as one is
// how a settled customer thread carries a lawyer's first message into a shared
// timeline: same thread key, same subject line, entirely different message.
//
// So inheritance binds to the exact addresses the verdict saw, never to their
// domain. `x@acme.com` clearing a thread says nothing about `y@acme.com` — one
// is the buyer, the other may be their counsel, and a domain match cannot tell
// them apart.

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// The verdict states a thread's ledger row can be in.
const (
	VerdictPending       = threadverdict.Pending
	VerdictCleared       = threadverdict.Cleared
	VerdictHeld          = threadverdict.Held
	VerdictUnsure        = threadverdict.Unsure
	VerdictSharedByOwner = threadverdict.SharedByOwner
	VerdictHeldByOwner   = threadverdict.HeldByOwner
)

// ThreadKindPersonal is the confidentiality verdict for a thread that is the
// mailbox owner's own life rather than the workspace's business — family,
// friends, a doctor, a landlord.
//
// The vocabulary is the classifier's and lives in compose; this names the one
// value capture itself has to act on, because a module may not import a sibling
// and the column belongs to this module. Every other kind — legal, personnel,
// an explicit confidentiality marking — is business the workspace conducts
// privately, whose parties are genuine contacts.
const ThreadKindPersonal = threadverdict.KindPersonal

// A classifier's confidentiality judgement is separate from a sender's explicit marking.
// The sender's marking remains binding when an owner shares the thread.
func rowReasonForKind(kind string) string { return threadverdict.ReasonForKind(kind) }

// inheritedVerdictTx answers the verdict status this message takes from its
// thread, or "" when it takes none and the posture decides.
//
// An OPENING verdict (cleared, shared_by_owner) is inherited only when this
// message's sender is among the addresses the verdict saw. Any other sender
// re-opens the thread to pending and the message is born held — the classifier
// gets to look at the conversation again now that somebody new is in it.
//
// A HOLDING verdict (held, unsure, held_by_owner) is inherited whoever sent it.
// The asymmetry is deliberate: an unseen sender is a reason to doubt an opening
// answer and no reason at all to doubt a holding one.
func inheritedVerdictTx(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord) (string, error) {
	user := actorUserID(ctx)
	thread := verdictThread(rec)
	if user == ids.Nil || thread == "" {
		return "", nil
	}
	var status string
	var seen []string
	err := tx.QueryRow(ctx, `
		SELECT status, seen_addresses FROM capture_thread_verdict
		 WHERE thread_key = $1 AND user_id = $2`, thread, user).Scan(&status, &seen)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", nil
		}
		return "", fmt.Errorf("capture: reading this thread's verdict: %w", err)
	}

	status, err = applicableThreadVerdictTx(ctx, tx, status)
	if err != nil {
		return "", err
	}
	if threadverdict.HoldsMessages(status) {
		return status, nil
	}
	switch status {
	case VerdictCleared, VerdictSharedByOwner:
		known := senderWasSeen(rec, seen) && !recordCarriesDocument(rec)
		if known && !CheckMailRevisions(ctx) {
			return status, nil
		}
		pending, err := applicableThreadVerdictTx(ctx, tx, VerdictPending)
		if err != nil {
			return "", err
		}
		if known && pending == "" {
			return status, nil
		}
		// Only classified mail reopens on every revision. A new party or document always breaks inheritance.
		if err := reopenClearedThreadTx(ctx, tx, thread); err != nil {
			return "", err
		}
		return pending, nil
	}
	return "", nil
}

// recordCarriesDocument says whether an arriving mail carries a document, by
// the rule the claim reads documents by. Only mail asks this. A file the parser
// dropped was never seen, so it counts as one.
func recordCarriesDocument(rec connector.NormalizedRecord) bool {
	if len(rec.PartDrops) > 0 {
		return true
	}
	files := make([]ThreadDocument, 0, len(rec.Parts))
	for _, part := range rec.Parts {
		files = append(files, ThreadDocument{
			Filename: part.Filename, ContentType: part.ContentType, ByteSize: int64(len(part.Body)), InMail: true,
		})
	}
	return hasThreadDocument(files)
}

// senderWasSeen answers whether this message's author is one of the addresses
// the thread's verdict was given.
//
// The counterparty alone, not every party on the message. A cleared thread that
// a new recipient is copied on is still the conversation the classifier read;
// a message whose OTHER PARTY it never saw is not.
//
// counterparty_email is the party across the exchange, so it is the author of
// an inbound message and the recipient of an outbound one — and the rule is
// deliberately the same for both. A verdict is about a CORRESPONDENCE with
// somebody: the seat's own reply to a customer whose mail was just called
// ordinary belongs to that same exchange, and holding it while publishing what
// it answers would show a conversation with half its turns missing. A message
// to or from a party the verdict never read is a different correspondence
// whatever direction it travelled in, and is not admitted.
func senderWasSeen(rec connector.NormalizedRecord, seen []string) bool {
	return addressWasSeen(rec.Counterparty.Email, seen)
}

// addressWasSeen is that rule with the message taken away, so the arriving
// message and an already-stored sibling are admitted on identical terms.
//
// Spelled once on purpose: two copies of "was this sender part of what the
// verdict read" drift, and the direction they drift in publishes mail.
//
// Held by: TestTheSeenSenderRuleIsSpelledOnce (backend/gates/seenaddressrule_test.go)
func addressWasSeen(address string, seen []string) bool {
	from := correspondence.Fold(address)
	if from == "" {
		return false
	}
	return slices.Contains(seen, from)
}

// reopenClearedThreadTx returns a settled thread to pending, so the classifier
// looks at it again.
//
// Only an OPENING verdict is re-opened. A thread already held stays held: new
// information that a conversation involves somebody unexpected is never a
// reason to re-ask whether it may be published.
func reopenClearedThreadTx(ctx context.Context, tx pgx.Tx, threadKey string) error {
	if threadKey == "" {
		return nil
	}
	user := actorUserID(ctx)
	if user == ids.Nil {
		return nil
	}
	// first_activity_id is CLEARED, not kept.
	//
	// The classifier is shown the message that row names, so leaving it
	// pointing at the message a previous answer was about would re-ask the same
	// question about the same text — and then apply the answer to whatever
	// triggered the re-ask. The unseen sender that caused the reopen would be
	// judged by correspondence they were never part of.
	//
	// The message that triggered this reopen supplies a new one: it inherits
	// VerdictPending, and openConfidentialityQuestionTx fills the column with
	// that message in this same transaction. A claim requires a readable
	// activity, so a row that somehow reaches one without a pointer retires
	// rather than being judged on an empty prompt.
	if _, err := tx.Exec(ctx, `
		UPDATE capture_thread_verdict
		   SET `+threadReopenSQL("now()")+`,
		       first_activity_id = NULL, seen_addresses = '{}', updated_at = now()
		 WHERE thread_key = $1 AND user_id = $2
		   AND status IN ('cleared', 'shared_by_owner')`,
		threadKey, user); err != nil {
		return fmt.Errorf("capture: re-opening the thread's verdict: %w", err)
	}
	return nil
}

// Pending questions hold new mail only while this mailbox still asks for classification.
func applicableThreadVerdictTx(ctx context.Context, tx pgx.Tx, status string) (string, error) {
	if status != VerdictPending {
		return status, nil
	}
	posture, err := mailboxPostureTx(ctx, tx)
	if err != nil {
		return "", err
	}
	if posture != PostureClassified {
		return "", nil
	}
	return status, nil
}
