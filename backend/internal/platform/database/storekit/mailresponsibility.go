// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/mailidentity"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
)

// MailSeatIdentitiesSQL binds private identities for matching readable mail only.
// Callers receive an expression, never aliases to return as another seat's profile.
func MailSeatIdentitiesSQL(ctx context.Context, tx pgx.Tx, bind func(any) int) (string, error) {
	identities, err := UnambiguousMailSeatIdentities(ctx, tx)
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(identities)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("$%d::jsonb", bind(encoded)), nil
}

type mailSeatSnapshotKey struct{}

type mailSeatSnapshot struct {
	tx         pgx.Tx
	actorID    string
	identities map[string][]string
	records    []mailSeatIdentity
}

// WithMailSeatIdentitySnapshot shares one identity read inside this caller's read transaction.
func WithMailSeatIdentitySnapshot(ctx context.Context, tx pgx.Tx) (context.Context, error) {
	records, err := readMailSeatIdentities(ctx, tx)
	if err != nil {
		return ctx, err
	}
	actor, _ := principal.Actor(ctx)
	return context.WithValue(ctx, mailSeatSnapshotKey{}, mailSeatSnapshot{tx: tx, actorID: actor.ID, identities: foldMailSeatIdentities(records), records: records}), nil
}

// PreparedMailSeatIdentitiesSQL refuses sorting projections without their prepared read snapshot.
func PreparedMailSeatIdentitiesSQL(ctx context.Context, bind func(any) int) (string, error) {
	snapshot, ok := ctx.Value(mailSeatSnapshotKey{}).(mailSeatSnapshot)
	actor, _ := principal.Actor(ctx)
	if !ok || snapshot.actorID != actor.ID {
		return "", errors.New("mail identities were not loaded for this reader's transaction")
	}
	return SQLf("$%d::jsonb", bind(snapshot.identities)), nil
}

// UnambiguousMailSeatIdentities gives proven holders precedence over self-declared aliases.
func UnambiguousMailSeatIdentities(ctx context.Context, tx pgx.Tx) (map[string][]string, error) {
	actor, _ := principal.Actor(ctx)
	if snapshot, ok := ctx.Value(mailSeatSnapshotKey{}).(mailSeatSnapshot); ok && snapshot.tx == tx && snapshot.actorID == actor.ID {
		return snapshot.identities, nil
	}
	records, err := readMailSeatIdentities(ctx, tx)
	if err != nil {
		return nil, err
	}
	return foldMailSeatIdentities(records), nil
}

func foldMailSeatIdentities(records []mailSeatIdentity) map[string][]string {
	return seatSpellings(mailSeatClaims(records))
}

// mailSeatClaims names the seat that holds each folded address. An empty seat
// is an address reserved for an invited login, or one two seats tie for.
func mailSeatClaims(records []mailSeatIdentity) map[string]string {
	owners, strengths := map[string]string{}, map[string]int{}
	// Keyed by the folded address, so a Unicode and a punycode spelling of one
	// mailbox are one claim, and two seats holding them collide.
	claim := func(seat, label string, strength int) {
		address := mailidentity.SeatAddressKey(label, "")
		if address == "" {
			return
		}
		if strength > strengths[address] {
			owners[address], strengths[address] = seat, strength
		} else if strength == strengths[address] && owners[address] != seat {
			owners[address] = ""
		}
	}
	for _, record := range records {
		switch record.source {
		case loginSource, provedMailboxSource:
			claim(record.seat, record.label, 2)
		case invitedLoginSource:
			// An invited login reserves its address at login strength, so no
			// other seat's alias takes it, and owes no answer until redeemed.
			claim("", record.label, 2)
		case "user":
			claim(record.seat, record.label, 1)
		default:
			// A provider or discovered alias, or a mailbox not proven, names
			// no seat that owes an answer.
		}
	}
	return owners
}

func seatSpellings(owners map[string]string) map[string][]string {
	out := map[string][]string{}
	for address, seat := range owners {
		if seat != "" {
			// Every spelling a header may carry: Postgres cannot fold IDNA, so
			// the SQL side matches stored addresses against each.
			out[seat] = append(out[seat], mailidentity.AddressSpellings(address)...)
		}
	}
	return out
}

// MailSeatIdentities reads live mailbox identities for restoring factual
// recipient evidence. It keeps a withdrawn mailbox's label, because stored
// mail that mailbox received was the seat's when it arrived.
func MailSeatIdentities(ctx context.Context, tx pgx.Tx) (map[string][]string, error) {
	records, err := readMailSeatIdentities(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, record := range records {
		if record.source == invitedLoginSource {
			// An invited seat reads no stored mail until it redeems the invite.
			continue
		}
		if address := mailidentity.ReaderAddress(record.label, record.source); address != "" {
			out[record.seat] = append(out[record.seat], mailidentity.AddressSpellings(address)...)
		}
	}
	return out, nil
}

const (
	loginSource            = "login"
	invitedLoginSource     = "invited_login"
	provedMailboxSource    = "proved_mailbox"
	withdrawnMailboxSource = "withdrawn_mailbox"
)

type mailSeatIdentity struct {
	seat, label, source string
	provedMailbox       bool
	validFrom           *time.Time
	mailbox             string
}

// decidesNew is the lifecycle of a withdrawn mailbox: its label is no evidence
// for a decision made now. Only a disconnect withdraws; a mailbox in error or
// awaiting reauth keeps its label as the seat's own. UnambiguousMailSeatIdentities claims no such source,
// and MailSeatIdentities reads it for stored history.
func (r mailSeatIdentity) decidesNew() bool { return r.source != withdrawnMailboxSource }

func readMailSeatIdentities(ctx context.Context, tx pgx.Tx) ([]mailSeatIdentity, error) {
	actor, _ := principal.Actor(ctx)
	if snapshot, ok := ctx.Value(mailSeatSnapshotKey{}).(mailSeatSnapshot); ok && snapshot.tx == tx && snapshot.actorID == actor.ID {
		return snapshot.records, nil
	}
	return RememberCaptureFact(ctx, tx, mailSeatIdentitiesMemo, func() ([]mailSeatIdentity, error) {
		return queryMailSeatIdentities(ctx, tx, workspaceMailSeats)
	})
}

const mailSeatIdentitiesMemo = CaptureFactsMemo + "mail_seat_identities"

// mailSeatFilter picks whose records the identity query reads: logins names
// the seats whose login counts, claims the seats whose aliases and mailboxes do.
type mailSeatFilter struct {
	logins, claims string
	args           []any
}

var workspaceMailSeats = mailSeatFilter{logins: workforce.ActivatableMemberSQL("u"), claims: workforce.LiveMemberSQL("u")}

func queryMailSeatIdentities(ctx context.Context, tx pgx.Tx, seats mailSeatFilter) ([]mailSeatIdentity, error) {
	rows, err := tx.Query(ctx, `SELECT u.id::text, u.email,
 CASE WHEN u.status = 'invited' THEN '`+invitedLoginSource+`' ELSE '`+loginSource+`' END, false, NULL::timestamptz, ''::text
 FROM app_user u WHERE `+seats.logins+`
 UNION SELECT i.user_id::text, i.value, i.source, false, i.created_at, '' FROM capture_owner_identity i
 JOIN app_user u ON u.id = i.user_id WHERE i.kind = 'address' AND `+seats.claims+`
 UNION SELECT c.user_id::text, c.account_label, CASE WHEN `+provedMailboxClause("c")+` THEN '`+provedMailboxSource+`'
   WHEN c.status = 'disconnected' THEN '`+withdrawnMailboxSource+`' ELSE '' END, `+provedMailboxClause("c")+`, coalesce(c.account_bound_at, c.created_at), c.id::text FROM capture_connection c
 JOIN app_user u ON u.id = c.user_id WHERE `+seats.claims+` AND coalesce(c.account_label, '') <> ''`, seats.args...)
	if err != nil {
		return nil, fmt.Errorf("reading mail identities: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (mailSeatIdentity, error) {
		var value mailSeatIdentity
		err := row.Scan(&value.seat, &value.label, &value.source, &value.provedMailbox, &value.validFrom, &value.mailbox)
		return value, err
	})
}

// directRecipientMatch is one parsed To participant naming one of the given
// addresses. The per-mail test and the set of a seat's mail share it.
const directRecipientMatch = `recipient.role = 'to'
 AND lower(recipient.address) = ANY(ADDRESS_LIST)`

// DirectMailRecipientSQL matches parsed To evidence, never editable body text.
func DirectMailRecipientSQL(activity, addresses string) string {
	clause := `EXISTS (SELECT 1 FROM activity_participant recipient
 WHERE recipient.activity_id = a.id AND ` + directRecipientMatch + `)`
	return strings.ReplaceAll(strings.ReplaceAll(clause, "a.", activity+"."), "ADDRESS_LIST", addresses)
}

// RecentDirectMailSQL includes mail still awaiting the participant time backfill.
func RecentDirectMailSQL(identities, seat, cutoff string) string {
	match := strings.ReplaceAll(directRecipientMatch, "ADDRESS_LIST", MailSeatAddressesSQL(identities, seat))
	live := `mail.direction = 'inbound' AND mail.archived_at IS NULL`
	return ` SELECT recipient.activity_id FROM activity_participant recipient
 JOIN activity mail ON mail.id = recipient.activity_id
 WHERE ` + match + ` AND ` + live + `
 AND recipient.domain_evidence_at >= -- domain evidence raw: waiting age superset bound
 ` + cutoff + ` AND mail.occurred_at >= -- occurred_at raw: waiting age superset bound
 ` + cutoff + `
 UNION
 SELECT recipient.activity_id FROM activity_participant recipient
 JOIN activity mail ON mail.id = recipient.activity_id
 WHERE ` + match + ` AND ` + live + `
 AND recipient.domain_evidence_at IS NULL
 AND mail.occurred_at >= -- occurred_at raw: waiting age superset bound
 ` + cutoff + `
`
}

// DirectMailActivitiesSQL builds a seat's waiting-mail candidates from recent
// recipients, recent shared-mailbox mail it holds, and human-held requests. Null evidence uses an index probe so
// backfill state never changes which mail a seat can read.
func DirectMailActivitiesSQL(identities, seat, cutoff, heldIDs string) string {
	match := strings.ReplaceAll(directRecipientMatch, "ADDRESS_LIST", MailSeatAddressesSQL(identities, seat))
	live := `mail.direction = 'inbound' AND mail.archived_at IS NULL`
	return `ARRAY(WITH held_mail AS MATERIALIZED (SELECT unnest(` + heldIDs + `) AS activity_id)
 SELECT activity_id FROM (
` + RecentDirectMailSQL(identities, seat, cutoff) + `
 UNION
 SELECT shared_mail.activity_id FROM capture_import shared_mail
 JOIN activity mail ON mail.id = shared_mail.activity_id
 WHERE shared_mail.user_id IS NULL AND ` + live + `
 AND mail.occurred_at >= -- occurred_at raw: waiting age superset bound
 ` + cutoff + ` AND ` + SharedMailWorkOwnerSQL("mail") + ` = ` + seat + `
 UNION
 SELECT recipient.activity_id FROM held_mail held
 CROSS JOIN LATERAL (SELECT activity_id, role, address FROM activity_participant
  WHERE activity_id = held.activity_id OFFSET 0) recipient
 JOIN activity mail ON mail.id = recipient.activity_id
 WHERE ` + match + ` AND ` + live + `
 ) candidate)`
}

// DirectMailSeatsSQL lists every seat the mail's parsed To line names. It is
// directRecipientMatch with each seat's addresses left a jsonb array, which `?`
// tests in place instead of unpacking it once per recipient.
func DirectMailSeatsSQL(activity, identities string) string {
	return "ARRAY(SELECT mail_seat.key::uuid FROM jsonb_each(" + identities + ") mail_seat WHERE EXISTS (SELECT 1 FROM activity_participant recipient\n WHERE recipient.activity_id = " +
		activity + ".id AND recipient.role = 'to'\n AND mail_seat.value ? lower(recipient.address)))"
}

// MailAnswerersSQL lists the seats that answer a mail: every seat its parsed
// To line names. When it names none, the answerer is the work owner of mail
// only a shared mailbox captured (SharedMailWorkOwnerSQL).
func MailAnswerersSQL(activity, identities string) string {
	return "(SELECT CASE WHEN cardinality(direct.seats) = 0 THEN array_remove(ARRAY[" + SharedMailWorkOwnerSQL(activity) +
		"], NULL) ELSE direct.seats END FROM (SELECT " + DirectMailSeatsSQL(activity, identities) + " AS seats OFFSET 0) direct)"
}

// SoleDirectMailSeatSQL decides who answers an inbound mail: the seat in its
// To line when it is the only seat there, else NULL. Two addressed seats make
// no automatic duty for either, and no shared one. Mail addressed to no seat
// is answered by its shared-mailbox work owner. OFFSET 0 keeps the planner
// from inlining the seat list into both of its uses, which built it twice.
func SoleDirectMailSeatSQL(activity, identities string) string {
	return soleSeatSQL(MailAnswerersSQL(activity, identities))
}

// SoleToLineSeatSQL is SoleDirectMailSeatSQL without the shared-mailbox step:
// the one seat the parsed To line names, else NULL. A question about a
// colleague's own correspondence, such as who decides a vendor, asks it.
func SoleToLineSeatSQL(activity, identities string) string {
	return soleSeatSQL(DirectMailSeatsSQL(activity, identities))
}

func soleSeatSQL(seats string) string {
	return "(SELECT CASE WHEN cardinality(direct.seats) = 1 THEN direct.seats[1] END FROM (SELECT " +
		seats + " AS seats OFFSET 0) direct)"
}

// MailSeatAddressesSQL selects one seat's unambiguous addresses from a bound identity map.
func MailSeatAddressesSQL(identities, seat string) string {
	return "ARRAY(SELECT jsonb_array_elements_text(COALESCE(" + identities + " -> (" + seat + ")::text, '[]'::jsonb)))"
}
