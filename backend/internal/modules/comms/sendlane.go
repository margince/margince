// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

// The shape both Worklist send-lanes are.
//
// A bounce lane and an undelivered lane ask the same question of the same
// table — which of MY sends went wrong, recently, and who is each one about —
// and differ in three words: which column records that it went wrong, which
// records when, and which sends count. Written twice they drifted in the ways
// that matter least and are hardest to see: one capping the subject line and
// the other not, one carrying the visibility clause on the contact join and the
// other forgetting it.
//
// So the statement is written once with those three words named, and each lane
// supplies its own. Every fragment is still a literal — nothing here is built
// from a value that reached the process at runtime.

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
)

// alwaysVisible is what an UNBOUNDED reader's row scope reduces to. The
// visibility helper answers the empty string for a caller nothing narrows, and
// an empty string spliced into a WHERE is a syntax error — so a read
// substitutes a predicate that is simply true rather than reshaping the
// statement around the gap.
const alwaysVisible = "TRUE"

// subjectLineBound caps the send's subject on the way to the wire, as the
// sibling lanes cap their free text: the column is unbounded and eight
// multi-megabyte headlines would be a self-inflicted flood.
const subjectLineBound = 300

// sendLane names the three things one lane differs from its sibling by. Each
// field is a SQL fragment spelled as a constant at the lane that owns it.
type sendLane struct {
	// reasonColumn holds the words the card shows under the subject line.
	reasonColumn string
	// atColumn is the stamp the lane windows and orders on.
	atColumn string
	// only is what makes a row this lane's business rather than the other's.
	only string
	// recipientColumn names the address the card reports, or is empty where the
	// lane has none to name. A bounce report names ONE failed address and the
	// row records it; a park is about the send as a whole and has no such
	// column, so that lane says nothing about where it was aimed rather than
	// naming a recipient the failure was not about.
	recipientColumn string
	// takesOverDeparted lets the lane also carry a send whose sender has left,
	// when the contact it is filed under is now the caller's. No successor is
	// stored for a seat. The member handover re-owns the departed member's
	// records, so the owner of the contact answers for it. An active
	// colleague's send never qualifies, and a send with no contact stays with
	// its sender alone.
	takesOverDeparted bool
}

// leftSeatSQL is the seats a successor may be shown sends of. That is the
// handover's "departed" (deactivated, not archived) and archived seats too,
// since nobody else holds the mail of an archived seat.
func leftSeatSQL() string {
	return "(" + workforce.DepartedMemberSQL("s") + ") OR s.archived_at IS NOT NULL"
}

// recipientExpr is the column the lane reads its address from, or a literal
// empty string where it has none. A literal rather than a NULL so the scan
// target stays a plain string on both lanes.
func (l sendLane) recipientExpr() string {
	if l.recipientColumn == "" {
		return "''"
	}
	return "COALESCE(o." + l.recipientColumn + ", '')"
}

// laneSend is one send on a lane: the five facts a card is drawn from.
type laneSend struct {
	ID        ids.UUID
	Subject   string
	Reason    string
	At        time.Time
	ContactID ids.UUID
	// Recipient is the address the lane's failure was about, or empty where the
	// lane names none. Never derived from the send's recipient list: a report
	// names ONE address, and a send carrying a CC would otherwise blame the
	// first name on it for a refusal that came from another.
	Recipient string
	// Channel and ChannelRecipient name a send that has no subject line.
	//
	// The channel is the provider's own label from `channel_provider`, where
	// the product spells its name. The identifier stands in when a provider
	// has no row. No map here, because providers are registered rows that an
	// extension may add to, and a map would go stale the day one does.
	//
	// The recipient is the counterparty as that provider knows them. It is the
	// name reported on the participant row, or the handle the contact's
	// channel identity records. Never the CRM record's own name, which a
	// reader of this lane may not be allowed to see.
	Channel          string
	ChannelRecipient string
}

// cardTitle is what a card is headed by. It is the subject line when the send
// has one, and otherwise the channel and the counterparty it was aimed at.
//
// One helper rather than a branch per channel, and no body text in either
// case. The message is unsent, so its words are not shown on a shared queue.
// Which record it was filed under is the card's own subject reference, so
// naming it here would print it twice.
func (s laneSend) cardTitle() string {
	if s.Subject != "" {
		return s.Subject
	}
	if s.Channel == "" {
		return ""
	}
	if s.ChannelRecipient == "" {
		return s.Channel
	}
	return s.Channel + " to " + s.ChannelRecipient
}

// statement joins each send to the contact its activity is filed under.
// activity_link belongs to the activities module; this read joins it directly
// rather than through a port for the same reason consent's verdict read and
// deals' health read do — the link row is shared metadata every module's
// row-level reads resolve in their own statement. The join carries
// auth.LinkTargetReadableClause, as the activities module's link projections
// do. Owning the send says nothing about its contacts' visibility. A contact
// this caller may not read must not
// reach the wire even as a bare id. LATERAL with LIMIT 1 rather than a plain
// join: an activity filed under several contacts must not put the same send on
// the lane twice.
func (l sendLane) statement(ctx context.Context, userID ids.UUID, takenOver []ids.UUID, since time.Time, limit int, args *[]any) (string, error) {
	// Every placeholder is derived from the arg slice — the visibility clause
	// appends its own, and a hand-numbered $N beside a derived one drifts the
	// day the filter gains an argument.
	arg := func(v any) int { *args = append(*args, v); return len(*args) }
	visible, err := auth.LinkTargetReadableClause(ctx, "al", arg)
	if err != nil {
		return "", err
	}
	if visible == "" {
		visible = alwaysVisible
	}
	user := arg(userID)
	senders := "o.user_id = $" + strconv.Itoa(user)
	if l.takesOverDeparted {
		senders = fmt.Sprintf("(%s OR o.id = ANY($%d))", senders, arg(takenOver))
	}
	return fmt.Sprintf(`
SELECT o.id, left(COALESCE(o.subject, ''), %d), COALESCE(o.%s, ''), o.%s, l.contact_id,
       %s, COALESCE(NULLIF(cp.label, ''), o.provider, ''), COALESCE(p.display_name, '')
  FROM comms_outbound o
  LEFT JOIN LATERAL (
    SELECT al.contact_id FROM activity_link al
     WHERE al.activity_id = o.activity_id AND al.entity_type = 'contact' AND `+visible+`
     ORDER BY al.contact_id LIMIT 1
  ) l ON true
  LEFT JOIN channel_provider cp ON cp.provider = o.provider
  LEFT JOIN LATERAL (
    SELECT COALESCE(NULLIF(ap.display_name, ''), NULLIF(cci.username, '')) AS display_name
      FROM (SELECT 1) one
      LEFT JOIN activity_participant ap
        ON ap.activity_id = o.activity_id
       AND ap.channel_user_id IS NOT NULL
       AND ap.channel_user_id = o.channel_user_id
      LEFT JOIN contact_channel_identity cci
        ON cci.provider = o.provider
       AND cci.channel_user_id = o.channel_user_id
       AND cci.account_scope = o.channel_account_scope
       AND cci.archived_at IS NULL
     LIMIT 1
  ) p ON true
 WHERE %s
   AND %s
   AND o.%s >= $%d
 ORDER BY o.%s DESC, o.id DESC
 LIMIT $%d`,
		subjectLineBound, l.reasonColumn, l.atColumn, l.recipientExpr(),
		senders, l.only, l.atColumn, arg(since), l.atColumn, arg(limit)), nil
}

// takenOver is the sends of seats that left which the caller takes over.
// The successor is the owner of the lowest-id contact the send is linked to.
// That contact is chosen without the reader's visibility, so every reader gets
// the same answer and a send with several contacts has one successor.
// The caller must also read that contact and the send's content audience.
// Taking over a seat therefore never widens what the caller may see.
func (l sendLane) takenOver(ctx context.Context, tx pgx.Tx, userID ids.UUID, since time.Time) ([]ids.UUID, error) {
	if !l.takesOverDeparted {
		return nil, nil
	}
	args := []any{userID, since}
	arg := func(v any) int { args = append(args, v); return len(args) }
	visible, err := auth.LinkTargetReadableClause(ctx, "sal", arg)
	if err != nil {
		return nil, err
	}
	if visible == "" {
		visible = alwaysVisible
	}
	// The sender set is a list of ids, so the (user_id, parked_at) partial
	// index still serves each sender.
	rows, err := tx.Query(ctx, `SELECT o.id, o.activity_id FROM comms_outbound o
 WHERE `+l.only+` AND o.`+l.atColumn+` >= $2
   AND EXISTS (
     SELECT 1 FROM activity_link sal
      WHERE sal.id = (SELECT low.id FROM activity_link low
                       WHERE low.activity_id = o.activity_id AND low.entity_type = 'contact'
                       ORDER BY low.contact_id LIMIT 1)
        AND `+visible+`
        AND EXISTS (SELECT 1 FROM contact c WHERE c.id = sal.contact_id AND c.owner_id = $1))
   AND o.user_id IN (SELECT s.id FROM app_user s WHERE `+leftSeatSQL()+`)`, args...)
	if err != nil {
		return nil, err
	}
	activityOf := map[ids.UUID]ids.UUID{}
	var send, activity ids.UUID
	if _, err := pgx.ForEachRow(rows, []any{&send, &activity}, func() error {
		activityOf[send] = activity
		return nil
	}); err != nil {
		return nil, err
	}
	readable, err := auth.ActivityContentSubset(ctx, tx, slices.Collect(maps.Values(activityOf)), false)
	if err != nil {
		return nil, err
	}
	maps.DeleteFunc(activityOf, func(_, activity ids.UUID) bool { return !readable[activity] })
	return slices.Collect(maps.Keys(activityOf)), nil
}

// read answers the calling contact's own sends on this lane since `since`,
// newest first, bounded. The contact comes from the bound principal and is not
// a parameter — another contact's sends cannot be expressed — and a caller with
// no contact behind it is refused with the permission sentinel, which the
// attention feed renders as a withheld lane.
//
// `what` names the lane in the two errors, so a refusal and a query fault say
// which read they came from rather than both saying "sends".
func (s *Store) readSendLane(ctx context.Context, lane sendLane, what string, since time.Time, limit int) ([]laneSend, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return nil, fmt.Errorf("reading your %s needs an authenticated contact: %w", what, apperrors.ErrPermissionDenied)
	}
	// A send is an activity, and reading one back — subject line included —
	// carries the activity read grant like every other timeline read. After
	// the contact check, so a caller with nobody behind it gets the sentinel
	// the lane withholds on rather than a bare unauthenticated error.
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	var sends []laneSend
	// One snapshot, so the sends a successor may see and the sends read agree.
	err := database.WithSnapshot(ctx, s.db.Pool(), func(ctx context.Context) error {
		return s.db.Tx(ctx, func(tx pgx.Tx) (err error) {
			sends, err = lane.readIn(ctx, tx, actor.UserID, since, limit)
			return err
		})
	})
	if err != nil {
		return nil, fmt.Errorf("comms: listing %s: %w", what, err)
	}
	return sends, nil
}

func (l sendLane) readIn(ctx context.Context, tx pgx.Tx, userID ids.UUID, since time.Time, limit int) ([]laneSend, error) {
	takenOver, err := l.takenOver(ctx, tx, userID, since)
	if err != nil {
		return nil, err
	}
	var args []any
	statement, err := l.statement(ctx, userID, takenOver, since, limit, &args)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sends := []laneSend{}
	for rows.Next() {
		var send laneSend
		var contact *ids.UUID
		if err := rows.Scan(&send.ID, &send.Subject, &send.Reason, &send.At, &contact,
			&send.Recipient, &send.Channel, &send.ChannelRecipient); err != nil {
			return nil, err
		}
		if contact != nil {
			send.ContactID = *contact
		}
		sends = append(sends, send)
	}
	return sends, rows.Err()
}
