// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/mailidentity"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// asSentByColleagueTx re-reads a colleague's mail to an outside party, received
// as a copy in this seat's mailbox, as the workspace's own outbound mail.
//
// Filed inbound, the copy made the customer's question look unanswered and
// stood as a question owed to the colleague. The From must be a seat's exact
// login address, never a domain: a domain names every mailbox at it. And the
// receiving server must have authenticated it (fromAuthenticated), since a
// sender types From. The row is still not attested: no provider filed it as
// sent. It names the colleague in SentByColleague, which no correspondence
// gate reads. The stamp also lets that colleague open this one copy
// (auth.activityAttendanceArm).
//
// The counterparty is the ladder's stand-in, picked among the recipients only.
// rec.Addresses also lists every From address, so a co-author beside the
// colleague would otherwise stand in for the customer. Past the participant cap
// every recipient is withheld, so the withheld parties are candidates too.
func (s *Sink) asSentByColleagueTx(
	ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields ActivityFields,
) (connector.NormalizedRecord, ActivityFields, error) {
	cp := rec.Counterparty
	if fields.Kind != kindEmail {
		return rec, fields, nil
	}
	_, seat := capturePrincipal(ctx)
	received := mailboxReceipt{importer: seat}
	// An invitation a colleague organised stays received mail: whom they
	// invited is not whom they wrote to, so no stand-in counterparty is picked.
	if fields.HasCalendarPart {
		sender, err := colleagueInvitationTx(ctx, tx, rec, fields, received)
		if err != nil || sender.IsZero() {
			return rec, fields, err
		}
		fields.InvitationFromSeat = sender
		rec.Fields = fields
		return rec, fields, nil
	}
	colleague, err := colleagueSenderTx(ctx, tx, rec, received)
	if err != nil || colleague.IsZero() {
		return rec, fields, err
	}
	from := foldAddress(cp.Email)
	recipients := rec
	recipients.Addresses = make([]string, 0, len(rec.Participants)+len(rec.WithheldParties))
	for _, p := range slices.Concat(rec.Participants, rec.WithheldParties) {
		if foldAddress(p.Email) != from {
			recipients.Addresses = append(recipients.Addresses, p.Email)
		}
	}
	us, err := workspacePartiesTx(ctx, tx, recipients.Addresses...)
	if err != nil {
		return rec, fields, err
	}
	stand, err := s.standInSubject(ctx, tx, recipients, us, connector.DirectionOutbound)
	if err != nil || stand.Email == "" {
		return rec, fields, err
	}
	// The counterparty is stamped as a participant of its own, as for the seat's
	// own alias mail.
	rec.Participants = slices.DeleteFunc(slices.Clone(rec.Participants), func(p connector.MessageParticipant) bool {
		return p.Role != connector.ParticipantRoleBCC && foldAddress(p.Email) == foldAddress(stand.Email)
	})
	rec.Counterparty = stand.WithDeclaredEmailMerge(cp.MayCorroborateByEmail())
	fields.Direction = connector.DirectionOutbound
	fields.SentByColleague = colleague
	rec.Fields = fields
	return rec, fields, nil
}

// mailboxReceipt is the mailbox that received a message. importer is its seat.
// sentAt, when set, is when the message was stored as sent: only a seat that
// held the address then can have sent it. Nil reads the seats as they are now.
type mailboxReceipt struct {
	importer ids.UUID
	sentAt   *time.Time
}

// InvitationSenderTx is the seat capture names as the sender of a received
// invitation (asSentByColleagueTx), for a record parsed again from its stored
// original. importer is the seat whose mailbox captured it, and sentAt the
// row's occurred_at.
func InvitationSenderTx(
	ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, importer ids.UUID, sentAt time.Time,
) (ids.UUID, error) {
	fields, ok := rec.Fields.(ActivityFields)
	if !ok || fields.Kind != kindEmail || !fields.HasCalendarPart {
		return ids.Nil, nil
	}
	return colleagueInvitationTx(ctx, tx, rec, fields, mailboxReceipt{importer: importer, sentAt: &sentAt})
}

// colleagueInvitationTx is the colleague who sent an invitation, or zero. A
// colleague forwarding someone else's invitation is not its sender, so a stated
// organizer must be them.
func colleagueInvitationTx(
	ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields ActivityFields, received mailboxReceipt,
) (ids.UUID, error) {
	colleague, err := colleagueSenderTx(ctx, tx, rec, received)
	if err != nil || colleague.IsZero() {
		return ids.Nil, err
	}
	organised, err := organisedByTx(ctx, tx, statedOrganizer(fields), colleague, received)
	if err != nil || !organised {
		return ids.Nil, err
	}
	return colleague, nil
}

// colleagueSenderTx is the seat that sent a received message, or zero. Its
// From must be that seat's exact login at an own trusted domain (colleagueTx),
// and the receiving server must have authenticated it (fromAuthenticated).
// Group-relayed mail does not count as authenticated for its original sender.
func colleagueSenderTx(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, received mailboxReceipt) (ids.UUID, error) {
	cp := rec.Counterparty
	if cp.Direction != connector.DirectionInbound || rec.SenderAuthentication.GroupRelayed || !SenderAuthenticated(rec, cp.Email) {
		return ids.Nil, nil
	}
	return colleagueTx(ctx, tx, cp.Email, received)
}

// colleagueTx is the seat, other than the importer, whose login address is
// address; zero when there is none. Invited and deactivated seats count. Most
// colleagues are invited and never sign in. Retired and archived seats do not count.
//
// The address must be at one of the workspace's own trusted domains. A seat can
// be invited at any address, and the stamp lets that seat open the copy. A seat
// at a customer's domain must never be read as the sender of its mail.
func colleagueTx(ctx context.Context, tx pgx.Tx, address string, received mailboxReceipt) (ids.UUID, error) {
	own, err := TrustedOwnDomainsTx(ctx, tx)
	if err != nil || !own.Covers(address) {
		return ids.Nil, err
	}
	var colleague ids.UUID
	err = tx.QueryRow(ctx, `SELECT u.id FROM app_user u
		 WHERE `+storekit.SeatLoginIsSQL("u", "$1", "$3")+` AND u.id <> $2 AND `+workforce.CaptureSeatSQL("u")+`
		   AND `+loginHeldAtSQL("u", "$4"),
		foldAddress(address), received.importer, owndomain.OfAddress(address), received.sentAt).Scan(&colleague)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.Nil, nil
	}
	if err != nil {
		return ids.Nil, fmt.Errorf("capture: reading whether a sender is a colleague: %w", err)
	}
	return colleague, nil
}

// stampMessageEnds stamps who wrote and who received a captured message. A
// colleague's mail is from the colleague. The seat whose mailbox held the copy
// received it, and that participant row lets the seat read it.
func stampMessageEnds(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID, seat ids.UUID, fields ActivityFields, rec connector.NormalizedRecord,
) error {
	counterparty := rec.Counterparty
	us, err := workspacePartiesTx(ctx, tx, append([]string{counterparty.Email}, rec.Addresses...)...)
	if err != nil {
		return err
	}
	if err := stampOwnMailRecipient(ctx, tx, id, fields); err != nil {
		return err
	}
	if fields.SentByColleague.IsZero() {
		return stampCaptureParticipants(ctx, tx, id, seat, fields.Kind, fields.Direction, counterparty, us)
	}
	if err := stampCaptureParticipants(ctx, tx, id, fields.SentByColleague, fields.Kind, fields.Direction, counterparty, us); err != nil {
		return err
	}
	if seat.IsZero() {
		return nil
	}
	if err := insertParticipant(ctx, tx, id, roleTo, &seat, nil, "", ""); err != nil {
		return fmt.Errorf("capture: stamping the seat that held a colleague's mail: %w", err)
	}
	return nil
}

// SenderAuthenticated trusts Gmail's topmost authentication result for the From domain.
// Other transports cannot establish that the receiving server wrote their header.
func SenderAuthenticated(rec connector.NormalizedRecord, from string) bool {
	auth := rec.SenderAuthentication
	domain := owndomain.OfAddress(from)
	return rec.CapturedBy == "connector:"+providerGmail && auth.Server == gmailAuthServer &&
		domain != "" && strings.EqualFold(auth.DMARCPassDomain, domain)
}

// inboundSenderAuthenticated is the activity's inbound_sender_authenticated
// stamp: an inbound message whose From the receiving server authenticated.
func inboundSenderAuthenticated(rec connector.NormalizedRecord, fields ActivityFields) bool {
	return fields.Direction == connector.DirectionInbound && SenderAuthenticated(rec, rec.Counterparty.Email)
}

// senderIsMachine is the activity's sender_is_machine stamp: an inbound mail
// whose sender is a sending system, or a chat message the provider sent on its
// own. On inbound mail the counterparty is the From address; an outbound mail's
// sender is the mailbox owner.
func senderIsMachine(rec connector.NormalizedRecord, fields ActivityFields) bool {
	return fields.sentAutomatically || mailidentity.InboundFromSendingSystem(fields.Kind, fields.Direction, rec.Counterparty.Email)
}

// gmailAuthServer is the authserv-id Gmail names in its Authentication-Results.
const gmailAuthServer = connector.GmailAuthServer

// insertCounterpartyParticipant stamps the other end of a message. On mail the
// owner's provider attested as sent, the owner typed that address. So the
// colleague whose exact login it is gets bound, as StampFurtherParticipants
// binds a Cc on such a mail. They may then read their copy even when a
// members_only hold keeps the workspace out. No other seat address is recorded.
// The attendance arm reads only rows with a user_id.
func insertCounterpartyParticipant(
	ctx context.Context, tx pgx.Tx, activityID ids.ActivityID, role, kind string,
	counterparty connector.Counterparty, address, channelUserID string, owner ids.UUID, us workspaceParties,
) error {
	var bound *ids.UUID
	if kind == kindEmail && counterparty.SentByOwner() && address != "" {
		seat, err := recipientColleagueTx(ctx, tx, address, owner)
		if err != nil {
			return err
		}
		if !seat.IsZero() {
			bound = &seat
		}
	}
	if bound == nil && address != "" && us.Covers(address) {
		address = ""
		if channelUserID == "" {
			return nil
		}
	}
	return insertParticipant(ctx, tx, activityID, role, bound, nil, address, channelUserID)
}

// recipientColleagueTx is the seat, other than the owner, whose login is
// address or whose connected mailbox it is; zero when there is none. A mailbox
// counts only when the provider attested it and no other seat did. An archived
// or retired seat does not count.
func recipientColleagueTx(ctx context.Context, tx pgx.Tx, address string, owner ids.UUID) (ids.UUID, error) {
	var seat ids.UUID
	err := tx.QueryRow(ctx, `SELECT u.id FROM app_user u
		 WHERE `+storekit.SeatLoginIsSQL("u", "$1", "$3")+` AND u.id <> $2 AND `+workforce.CaptureSeatSQL("u"),
		address, owner, owndomain.OfAddress(address)).Scan(&seat)
	if err == nil {
		return seat, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ids.Nil, fmt.Errorf("capture: reading whether a recipient is a colleague: %w", err)
	}
	proved, err := UnambiguouslyProvedAddressesTx(ctx, tx)
	if err != nil {
		return ids.Nil, err
	}
	folded := foldAddress(bareAddress(address))
	for _, p := range proved {
		if p.Address != folded || p.Seat == owner {
			continue
		}
		err := tx.QueryRow(ctx, `SELECT u.id FROM app_user u WHERE u.id = $1 AND `+workforce.CaptureSeatSQL("u"), p.Seat).Scan(&seat)
		if errors.Is(err, pgx.ErrNoRows) {
			return ids.Nil, nil
		}
		if err != nil {
			return ids.Nil, fmt.Errorf("capture: reading whether a mailbox holder is a colleague: %w", err)
		}
		return seat, nil
	}
	return ids.Nil, nil
}

// loginHeldAtSQL holds when seat already held its login at the time at, or when
// at is NULL. A seat made later, or whose audited login changed since, did not.
func loginHeldAtSQL(seat, at string) string {
	return `(` + at + `::timestamptz IS NULL OR (` + seat + `.created_at <= ` + at + `
	  AND NOT EXISTS (SELECT 1 FROM audit_log moved
	        WHERE moved.entity_type = 'user' AND moved.action = 'update' AND moved.entity_id = ` + seat + `.id AND moved.occurred_at > ` + at + `
	          AND moved.before->>'email' IS DISTINCT FROM moved.after->>'email')))`
}

// organisedByTx reports whether the seat organised the invitation. The part
// names no organizer, or names the seat's login or a mailbox proved theirs
// (calendarSeatMatch's rule). A declared alias never counts.
func organisedByTx(ctx context.Context, tx pgx.Tx, organizer string, seat ids.UUID, received mailboxReceipt) (bool, error) {
	if organizer == "" {
		return true, nil
	}
	login, err := colleagueTx(ctx, tx, organizer, received)
	if err != nil || login == seat {
		return login == seat, err
	}
	args := []any{seat.String(), organizer}
	bind := func(v any) int { args = append(args, v); return len(args) }
	identities, err := storekit.ProvedMailSeatIdentitiesSQL(ctx, tx, bind)
	if err != nil {
		return false, err
	}
	var proved bool
	if err := tx.QueryRow(ctx, `SELECT coalesce((`+identities+` -> $1::text) ? $2, false)`, args...).Scan(&proved); err != nil {
		return false, fmt.Errorf("capture: reading whether the seat organised the invitation: %w", err)
	}
	return proved, nil
}

// statedOrganizer is the folded ORGANIZER address the calendar part names, or
// "" when it names none.
func statedOrganizer(fields ActivityFields) string {
	if fields.CalendarEvent == nil {
		return ""
	}
	return foldAddress(fields.CalendarEvent.Organizer)
}
