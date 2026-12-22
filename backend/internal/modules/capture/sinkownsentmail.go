// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// OwnSentMailClaim rewrites a stored received message as the seat's own sent
// mail. activities.ClaimOwnSentMailTx is the implementation; compose injects
// it, because capture never imports a sibling. It answers whether it rewrote
// the row.
type OwnSentMailClaim func(ctx context.Context, tx pgx.Tx, activityID ids.ActivityID, sender, recipient string) (bool, error)

// WithOwnSentMailClaim returns a copy that corrects a colleague's earlier
// reading of this seat's sent mail. Without one, the first reading stands.
func (s *Sink) WithOwnSentMailClaim(claim OwnSentMailClaim) *Sink {
	out := *s
	out.claimOwnSentMail = claim
	return &out
}

// claimOwnSentMailTx runs on a proven replay: the seat's own mailbox delivered,
// from its sent filing, a message another mailbox stored first. When that
// first reading is "received from an address this seat proved", it was this
// seat's outbound mail all along; when it is already this seat's outbound mail
// to the same recipient but unattested, the filing attests it. Gmail and Graph
// only, as in asSentFromOwnAddressTx.
func (s *Sink) claimOwnSentMailTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID, rec connector.NormalizedRecord, fields ActivityFields) error {
	cp := rec.Counterparty
	if s.claimOwnSentMail == nil || !providerFiledTransport(rec.CapturedBy) ||
		cp.Direction != connector.DirectionOutbound || !cp.SentByOwner() || cp.Email == "" {
		return nil
	}
	var direction, stored string
	err := tx.QueryRow(ctx, `
		SELECT coalesce(direction, ''), coalesce(counterparty_email, '') FROM activity
		 WHERE id = $1 AND kind = 'email' AND archived_at IS NULL`, id).Scan(&direction, &stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("capture: reading how %s was first filed: %w", id, err)
	}
	self, err := ownerIdentitiesTx(ctx, tx)
	if err != nil {
		return err
	}
	if self.CoversAddressExactly(cp.Email) {
		return nil
	}
	ours, err := storedAsThisSeatsTx(ctx, tx, id, direction, stored, cp.Email)
	if err != nil || !ours {
		return err
	}
	return s.applySentClaimTx(ctx, tx, id, rec, fields, stored)
}

func (s *Sink) applySentClaimTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID, rec connector.NormalizedRecord, fields ActivityFields, stored string) error {
	// Only the state under lock can authorize retaining the original context.
	var original bool
	err := tx.QueryRow(ctx, `SELECT coalesce(original_mail_context,false) AND hidden_at IS NULL AND restricted_at IS NULL
 FROM activity WHERE id=@id AND archived_at IS NULL FOR UPDATE`, pgx.StrictNamedArgs{"id": id}).Scan(&original)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	matched := false
	if original {
		matched, err = originalSentCopyTx(ctx, tx, id, rec, fields)
		if err != nil {
			return err
		}
	}
	if matched {
		if err := markSentCopyTx(ctx, tx, id.UUID.String()); err != nil {
			return err
		}
	}
	changed, err := s.claimOwnSentMail(ctx, tx, id, stored, rec.Counterparty.Email)
	if err != nil {
		return err
	}
	if matched {
		if err := markSentCopyTx(ctx, tx, ""); err != nil {
			return err
		}
	}
	if changed {
		return RefreshRepairedMailTx(ctx, tx, id.UUID)
	}
	return nil
}

// The trigger can retain existing proof for this row only while the claim runs.
func markSentCopyTx(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `SELECT set_config('margince.verified_sent_copy',@id,true)`, pgx.StrictNamedArgs{"id": id})
	return err
}

func originalSentCopyTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID, rec connector.NormalizedRecord, fields ActivityFields) (bool, error) {
	if fields.forwardedFrom != nil || fields.BodyCompleteness.stored() != BodyComplete || strings.TrimSpace(fields.Body) == "" {
		return false, nil
	}
	masked, err := eitherSideMaskedTx(ctx, tx, id, fields)
	if err != nil || masked {
		return false, err
	}
	// Lock the files before comparing them. A writer finishing while we wait
	// must be visible to the comparison's snapshot.
	const files = ` FROM attachment f WHERE f.activity_id=@id OR (f.entity_type='activity' AND f.entity_id=@id)`
	if _, err := tx.Exec(ctx, `SELECT f.id`+files+` ORDER BY f.id FOR SHARE`, pgx.StrictNamedArgs{"id": id}); err != nil {
		return false, err
	}
	checksums := carriedChecksums(rec.Parts)
	same, err := replayContentMatchesTx(ctx, tx, id, fields, checksums)
	if err != nil || !same {
		return false, err
	}
	// The grant check accepts extra arriving files. The original must match
	// every copy, including duplicate attachments.
	var matched bool
	err = tx.QueryRow(ctx, `SELECT ARRAY(SELECT CASE WHEN NOT f.bytes_withheld AND f.archived_at IS NULL THEN f.checksum::text END`+files+` ORDER BY 1)
 = ARRAY(SELECT unnest(@checksums::text[]) ORDER BY 1)`,
		pgx.StrictNamedArgs{"id": id, "checksums": checksums}).Scan(&matched)
	return matched, err
}

// storedAsThisSeatsTx is the standing to rewrite a row another mailbox stored.
// A matching Message-ID is not enough on its own, and the replay that reaches
// here has already matched the stored content:
//   - a received reading is turned round when its sender is an address this
//     seat proved by connecting that mailbox, or one of the seat's own exact
//     addresses — declared or discovered — that no other seat holds. A seat's
//     known alias is theirs; an address two seats hold is nobody's to claim;
//   - an outbound reading is attested only when it already names this seat as
//     its sender.
func storedAsThisSeatsTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID, direction, stored, recipient string) (bool, error) {
	_, seat := capturePrincipal(ctx)
	switch {
	case direction == connector.DirectionInbound:
		return addressIsSeatsAloneTx(ctx, tx, seat, stored)
	case direction == connector.DirectionOutbound && foldAddress(stored) == foldAddress(recipient):
		var sentBySeat bool
		// The participant row has to stand for the seat being on the message.
		// A row naming only a seat, on mail whose connector stamp names no
		// mailbox, records a guessed owner.
		//
		// Standing to rewrite another mailbox's row is not a guess's to give.
		err := tx.QueryRow(ctx, `
			SELECT EXISTS (
			  SELECT 1 FROM activity_participant p
			    JOIN activity a ON a.id = p.activity_id
			   WHERE p.activity_id = $1 AND p.role = 'from' AND p.user_id = $2
			     AND `+auth.ParticipantStandsSQL("p", "a")+`)`, id, seat).Scan(&sentBySeat)
		if err != nil {
			return false, fmt.Errorf("capture: reading who sent %s: %w", id, err)
		}
		return sentBySeat, nil
	}
	return false, nil
}

// MailboxIsOwnAloneTx reports whether the mailbox a connector stored a message
// from belongs to the acting seat alone. capturedBy is the activity's stamp,
// whose second part names the provider; the run names which of the seat's
// mailboxes of that provider it came through. A mailbox whose address another seat also holds is shared and
// nobody's own. The same rule decides when a received reading is turned round.
func MailboxIsOwnAloneTx(ctx context.Context, tx pgx.Tx, capturedBy string) (bool, error) {
	_, seat := capturePrincipal(ctx)
	kind, rest, _ := strings.Cut(capturedBy, ":")
	provider, _, _ := strings.Cut(rest, ":")
	if kind != "connector" || provider == "" || seat == ids.Nil {
		return false, nil
	}
	connection, found, err := seatMailboxTx(ctx, tx, seat, provider)
	if err != nil || !found {
		return false, err
	}
	var label string
	err = tx.QueryRow(ctx, `
		SELECT coalesce(account_label, '') FROM capture_connection
		 WHERE id = $1 AND user_id = $2`, connection, seat).Scan(&label)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("capture: reading the mailbox a message came from: %w", err)
	}
	address := bareAddress(label)
	if address == "" {
		return false, nil
	}
	return addressIsSeatsAloneTx(ctx, tx, seat, address)
}

// addressIsSeatsAloneTx is AddressIsOwnAloneTx for a named seat. Unambiguously:
// an address two seats proved is nobody's to claim, or whichever seat synced
// first would take it.
func addressIsSeatsAloneTx(ctx context.Context, tx pgx.Tx, seat ids.UUID, address string) (bool, error) {
	proved, err := ProvedUnambiguouslyTx(ctx, tx, seat, address)
	if err != nil || proved {
		return proved, err
	}
	return ownAddressHeldAloneTx(ctx, tx, seat, address)
}

// ownAddressHeldAloneTx reports that address is one of the acting seat's own
// exact addresses and that no other seat holds it.
//
// Under the address's own lock, which every identity writer also takes, so a
// seat adding the same alias in a concurrent transaction is seen or waits.
func ownAddressHeldAloneTx(ctx context.Context, tx pgx.Tx, seat ids.UUID, address string) (bool, error) {
	self, err := ownerIdentitiesTx(ctx, tx)
	if err != nil || !self.CoversAddressExactly(address) {
		return false, err
	}
	if err := storekit.LockSeatAddressClaims(ctx, tx, address); err != nil {
		return false, err
	}
	held, err := addressHeldByAnotherSeatTx(ctx, tx, seat, address)
	return !held, err
}

// addressHeldByAnotherSeatTx reports whether any other seat holds address as one
// of its own: an address identity, or the account a connected mailbox of theirs
// was granted for. Read the way ownerIdentitiesTx reads a seat's own set —
// bareAddress and foldAddress in Go, and a discovered machine address skipped —
// so two spellings of one address are one address here as well.
func addressHeldByAnotherSeatTx(ctx context.Context, tx pgx.Tx, seat ids.UUID, address string) (bool, error) {
	rows, err := tx.Query(ctx, `
		SELECT value, source FROM capture_owner_identity WHERE kind = $2 AND user_id <> $1
		 UNION ALL
		SELECT account_label, '' FROM capture_connection
		 WHERE user_id <> $1 AND status = 'connected'
		   AND coalesce(account_label, '') <> ''`, seat, IdentityKindAddress)
	if err != nil {
		return false, fmt.Errorf("capture: reading whether another seat holds %s: %w", address, err)
	}
	defer rows.Close()
	want := foldAddress(address)
	for rows.Next() {
		var value, source string
		if err := rows.Scan(&value, &source); err != nil {
			return false, fmt.Errorf("capture: reading whether another seat holds %s: %w", address, err)
		}
		if discoveredMachineAddress(source, value) {
			continue
		}
		if foldAddress(bareAddress(value)) == want {
			return true, nil
		}
	}
	return false, rows.Err()
}
