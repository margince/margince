// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// threadIsPrivateTx reports whether the confidentiality classifier has judged
// this thread PERSONAL — the mailbox owner's own life rather than the
// workspace's business.
//
// The two verdict lanes never spoke, and a founder's aunt is what that cost.
// Twenty of her threads were judged personal and held, and she was a contact in
// the shared CRM the whole time: the confidentiality lane decided what could be
// READ, the tier ladder decided what got CREATED, and nothing carried the first
// answer to the second. Deciding a conversation is somebody's private life and
// then filing its author as a business contact is one system disagreeing with
// itself in front of the contact it is about.
//
// It reads the KIND and not only the status. A thread can be held for many
// reasons — legal, personnel, an explicit confidentiality marking — and those
// are business the workspace conducts privately, whose parties are genuine
// contacts. Only `personal` says the conversation is not the workspace's at all.
//
// Scoped to this seat's own verdict row, because that is how the ledger is keyed
// and because the question is about THEIR mailbox: another seat's conversation
// with the same contact says nothing about whose this one is.
//
// The caller refuses the CREATE and writes no ledger row. That is deliberate:
// the disposition ledger is keyed on the ADDRESS and this is a fact about one
// THREAD, so a row here would bar an aunt who later sends a genuine business
// enquiry — or a customer who once wrote about something private — from ever
// becoming a contact, on a decision that was never about them as a sender.
//
// The message itself commits and keeps its audience. A personal thread is
// already held to the contacts on it, and refusing the record is not a reason to
// lose the mail.
func threadIsPrivateTx(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord) (bool, string, error) {
	return threadIsPrivateForTx(ctx, tx, actorUserID(ctx), verdictThread(rec), verdictSender(rec))
}

// threadIsPrivateForTx is threadIsPrivateTx for one seat, thread and sender,
// so a message already stored is judged by the same rule as an arriving one.
func threadIsPrivateForTx(ctx context.Context, tx pgx.Tx, user ids.UUID, threadKey, sender string) (bool, string, error) {
	if user == ids.Nil || threadKey == "" {
		return false, "", nil
	}
	var status, kind string
	var seen []string
	if err := tx.QueryRow(ctx, `
		SELECT status, COALESCE(kind, ''), seen_addresses FROM capture_thread_verdict
		 WHERE thread_key = $1 AND user_id = $2`, threadKey, user).Scan(&status, &kind, &seen); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// No verdict yet. The thread may still turn out to be personal, and
			// the sweep that runs after the classifier answers is what catches
			// the contact this pass creates — see the compose seam.
			return false, "", nil
		}
		return false, "", fmt.Errorf("capture: reading whether this thread is private: %w", err)
	}
	if privateThreadForSender(status, kind, sender, seen) {
		return true, status, nil
	}
	return false, "", nil
}

func privateThreadForSender(status, kind, sender string, seen []string) bool {
	if kind != ThreadKindPersonal {
		return false
	}
	// Bound to the addresses the classifier actually SAW, exactly as an opening
	// verdict is (senderWasSeen, verdictinherit.go). thread_key is the message's
	// own References root, so a sender picks it verbatim: without this, anybody
	// who learns or provokes a personal thread key could write from a fresh
	// address onto that root and be refused a record — quietly keeping
	// themselves out of the CRM by borrowing somebody else's private
	// conversation.
	//
	// A party the verdict never saw is not in the conversation it judged, and
	// the ordinary ladder decides about them.
	if !addressWasSeen(sender, seen) {
		return false
	}
	// held_by_owner is the seat's own hand: they marked the conversation
	// private, which is a stronger statement than the classifier's and says the
	// same thing about whether its author is a business contact.
	// The STATUS travels with the answer, because the two are different acts:
	// held is the classifier's reading and held_by_owner is the seat saying so
	// by hand. Anything recording why a message was treated as private must be
	// able to name which, and a caller handed only a bool would have to guess.
	return status == VerdictHeld || status == VerdictHeldByOwner
}

// PrivateThreadContact names one contact a personal verdict has just orphaned:
// somebody capture created whose correspondence with this seat is now entirely
// private.
type PrivateThreadContact struct {
	ContactID ids.ContactID
	OwnerID   ids.UUID
	Email     string
}

// ContactsOrphanedByPrivacyTx answers which contacts a thread's personal
// verdict has left with no business reason to exist.
//
// The verdict almost always arrives after the contact — capture creates on
// commit, classification reads the thread later — so the gate at creation time
// catches only the messages that arrive afterwards. This is what answers for the
// records already made.
//
// It asks about the contact's WHOLE correspondence with this seat, not about the
// thread that triggered it. Somebody who writes about a private matter on
// Monday and a contract on Tuesday is a business contact who also has a private
// thread, and retracting them would lose a real counterparty. Only somebody
// whose every conversation here is personal has no business reason to be in the
// CRM.
//
// What counts as a business conversation is EVIDENCE, not the absence of an
// answer. A thread with no verdict row was read as business for a year, and it
// is the single reason a founder's clinic kept its contact: the clinic's second
// thread had never been judged at all, because it arrived before alias
// discovery knew the address it was sent to. There are three states, and only
// one of them protects the record:
//
//   - JUDGED, and not personal-held — cleared, shared, or held for a business
//     reason like legal or personnel. Evidence. The contact stays. A row the
//     OWNER held carries no kind at all, and NULL is not `personal`: they held
//     a conversation without saying it was their private life, which is a
//     business hold like any other. `IS NOT DISTINCT FROM` is what makes that
//     read true rather than NULL.
//   - OPEN TO THE WORKSPACE already, whatever the ledger says. A cleared
//     sender's mail is born workspace-visible and opens no question at all, so
//     requiring a verdict row would retract exactly the contacts the workspace
//     has already agreed are its own.
//   - Anything else — never judged, or still pending. NOT evidence. A pending
//     row is a question in flight and resolving it personal runs this again;
//     an unjudged thread is silence, and silence is not a business
//     relationship.
//
// The thread that triggered the verdict is excluded explicitly, because the
// engine recomputes its rows' audience AFTER this runs — reading their stored
// audience here would read the answer from before the verdict.
//
// It reads addresses rather than contact ids from the thread, because that is
// what the activity carries; the caller resolves each to the record capture
// made for it.
//
// One bound to know: it matches on counterparty_email, so business
// correspondence reaching the same human at a DIFFERENT address does not
// protect them. Widening to contact identity would also widen the retraction
// across seats, which the owner bound deliberately narrows; the address is the
// unit the thread ledger and the activity rows both key on.
func ContactsOrphanedByPrivacyTx(
	ctx context.Context, tx pgx.Tx, threadKey string, user ids.UUID,
) ([]PrivateThreadContact, error) {
	if threadKey == "" || user == ids.Nil {
		return nil, nil
	}
	if burst, ok := burstOfKey(threadKey); ok {
		return contactsOrphanedByBurstTx(ctx, tx, burst, user)
	}
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT p.id, p.owner_id, pe.email
		  FROM activity a
		  JOIN contact_email pe ON pe.email = a.counterparty_email AND pe.archived_at IS NULL
		  JOIN contact p ON p.id = pe.contact_id AND p.archived_at IS NULL
		 WHERE a.thread_key = $1
		   AND a.counterparty_email <> ''
		   AND p.owner_id = $2
		   -- No thread this seat shares with them is business. One ordinary
		   -- conversation makes them a business contact who also has a private
		   -- one, and retracting that loses a real counterparty — but silence
		   -- about a thread is not that conversation.
		   AND NOT EXISTS (
		         SELECT 1
		           FROM activity other
		           LEFT JOIN capture_thread_verdict tv
		             ON tv.thread_key = other.thread_key AND tv.user_id = $2
		          WHERE other.counterparty_email = a.counterparty_email
		            AND other.thread_key <> ''
		            AND other.thread_key <> $1
		            AND other.archived_at IS NULL
		            AND other.restricted_at IS NULL
		            AND ((tv.id IS NOT NULL
		                  AND NOT (tv.kind IS NOT DISTINCT FROM $3
		                           AND tv.status IN ($4, $5)))
		                 OR other.audience = $6))`,
		threadKey, user, ThreadKindPersonal, VerdictHeld, VerdictHeldByOwner, audienceWorkspace)
	if err != nil {
		return nil, fmt.Errorf("capture: reading the contacts a private verdict orphaned: %w", err)
	}
	defer rows.Close()
	var out []PrivateThreadContact
	for rows.Next() {
		var c PrivateThreadContact
		if err := rows.Scan(&c.ContactID, &c.OwnerID, &c.Email); err != nil {
			return nil, fmt.Errorf("capture: reading the contacts a private verdict orphaned: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("capture: reading the contacts a private verdict orphaned: %w", err)
	}
	return out, nil
}

// SettledPersonalThread is one thread already judged private, and the seat
// whose mailbox it arrived in.
type SettledPersonalThread struct {
	ThreadKey string
	UserID    ids.UUID
}

// SettledPersonalThreads lists private threads that still have a contact
// standing against them.
//
// The verdict-time retraction runs once, inside the transaction that settles
// the thread, and that is the whole of it. A SENDER verdict landing afterwards
// mints its own record — ThreadHoldsItsCounterparty is true of a settled
// `personal` thread, so createContactForVerdict takes the owner-scoped arm —
// and nothing looks at that record again. One ordering of two background
// passes, and a private correspondent has a contact record the product
// promised would not be created.
//
// A CANDIDATE scan, deliberately: it asks only whether some live contact of
// this seat's stands on the thread's counterparty addresses, and leaves the
// full bound — no other business thread with the same address, no human touch,
// no workspace promotion — to ContactsOrphanedByPrivacyTx and the retraction
// itself, re-read per thread inside their own transaction. Same shape as the
// noise sweep beside it: a broad scan and a precise recheck, because the scan
// commits before the write opens.
//
// Drawn at random for the reason that one does: a thread whose contacts the
// retraction refuses stays selectable, and under a stable order a page of
// refusals would starve every thread behind it while reporting success.
func (s *PendingStore) SettledPersonalThreads(ctx context.Context, limit int) ([]SettledPersonalThread, error) {
	var out []SettledPersonalThread
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT tv.thread_key, tv.user_id
			  FROM capture_thread_verdict tv
			 WHERE tv.kind = $1
			   AND tv.status IN ($2, $3)
			   AND tv.thread_key <> ''
			   AND (EXISTS (
			         SELECT 1
			           FROM capture_import b
			           JOIN activity_participant ap ON ap.activity_id = b.activity_id AND ap.contact_id IS NOT NULL
			           JOIN contact p ON p.id = ap.contact_id AND p.archived_at IS NULL
			          WHERE b.user_id = tv.user_id AND p.owner_id = tv.user_id
			            AND `+threadverdict.BurstKeySQL("b.burst_id")+` = tv.thread_key)
			    OR EXISTS (
			         SELECT 1
			           FROM activity a
			           JOIN contact_email pe ON pe.email = a.counterparty_email
			                                AND pe.archived_at IS NULL
			           JOIN contact p ON p.id = pe.contact_id AND p.archived_at IS NULL
			          WHERE a.thread_key = tv.thread_key
			            AND a.counterparty_email <> ''
			            AND p.owner_id = tv.user_id))
			 ORDER BY random()
			 LIMIT $4`, ThreadKindPersonal, VerdictHeld, VerdictHeldByOwner, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t SettledPersonalThread
			if err := rows.Scan(&t.ThreadKey, &t.UserID); err != nil {
				return err
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("capture: listing private threads whose contacts still stand: %w", err)
	}
	return out, nil
}

// PrivateLeadLink is one lead link capture derived for a message that a
// personal verdict has since made private to the only seat that imported it.
type PrivateLeadLink struct {
	ActivityID ids.ActivityID
	LeadID     ids.UUID
}

// LeadLinksOrphanedByPrivacyTx answers the lead links on a thread's messages
// that the seat's thread verdict now makes private.
func LeadLinksOrphanedByPrivacyTx(ctx context.Context, tx pgx.Tx, threadKey string, user ids.UUID) ([]PrivateLeadLink, error) {
	if threadKey == "" {
		return nil, nil
	}
	if burst, ok := burstOfKey(threadKey); ok {
		return privateLeadLinksTx(ctx, tx, `a.id IN (SELECT b.activity_id FROM capture_import b WHERE b.burst_id = $1::uuid AND b.user_id = $2)`, burst.String(), user)
	}
	return privateLeadLinksTx(ctx, tx, `a.thread_key = $1`, threadKey, user)
}

// LeadLinksOfPersonalSenderTx answers the lead links on a sender's messages
// that the seat's personal sender verdict now makes private.
func LeadLinksOfPersonalSenderTx(ctx context.Context, tx pgx.Tx, address string, user ids.UUID) ([]PrivateLeadLink, error) {
	address = normalizeEmail(address)
	if address == "" {
		return nil, nil
	}
	return privateLeadLinksTx(ctx, tx, `a.counterparty_email = $1`, address, user)
}

// privateLeadLinksTx answers the lead links on the messages scope selects
// that are private to the seat, by the rule that refuses them at capture
// (storedMessageIsPrivateTx). A message a colleague also imported stays filed:
// their copy is not private to them. scope is a compile-time literal over $1.
func privateLeadLinksTx(ctx context.Context, tx pgx.Tx, scope, key string, user ids.UUID) ([]PrivateLeadLink, error) {
	if user == ids.Nil {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT l.activity_id, l.lead_id
		  FROM activity a
		  JOIN activity_link l ON l.activity_id = a.id AND l.entity_type = 'lead'
		 WHERE `+scope+` AND a.archived_at IS NULL AND a.restricted_at IS NULL
		   AND EXISTS (SELECT 1 FROM capture_import ci WHERE ci.activity_id = a.id AND ci.user_id = $2)
		   AND NOT EXISTS (SELECT 1 FROM capture_import o WHERE o.activity_id = a.id AND o.user_id IS DISTINCT FROM $2)
		 ORDER BY l.activity_id, l.lead_id`, key, user)
	if err != nil {
		return nil, fmt.Errorf("capture: reading the lead links on private mail: %w", err)
	}
	links, err := pgx.CollectRows(rows, pgx.RowToStructByPos[PrivateLeadLink])
	if err != nil {
		return nil, fmt.Errorf("capture: reading the lead links on private mail: %w", err)
	}
	var out []PrivateLeadLink
	for _, link := range links {
		private, err := storedMessageIsPrivateTx(ctx, tx, link.ActivityID, user)
		if err != nil {
			return nil, err
		}
		if private {
			out = append(out, link)
		}
	}
	return out, nil
}
