// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The two reads every strength fold is made of. The recency read takes plain
// maxima over the whole history; only the window read counts, and it reads
// only the 90 days. The dates a contact row stores are the recency read
// rendered for one contact at now(), so a gate holds the migration to this text.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/snapshotreads"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// strengthAdmittedSQL admits a fold row `a` at the instant now: an interaction
// that has happened by then, not archived, that every member may read.
func strengthAdmittedSQL(now string) string {
	return relstrength.InteractionCountsAtSQL("a", now) + " AND a.archived_at IS NULL" + auth.AudienceWorkspaceOnly("a")
}

// strengthRecencySQL is the history-wide aggregates for contact, in the order
// recencyDates scans them. They are the last interaction, the last engaged, and
// each direction's date with the precision of the activity it names.
func strengthRecencySQL(contact string) string {
	theyWrote, weWrote := relstrength.TheyWroteSQL(contact, "a"), relstrength.WeWroteSQL("a")
	return aggregateDates(relstrength.ContactTookPartSQL(contact, "a"), theyWrote, weWrote)
}

func aggregateDates(participated, theyWrote, weWrote string) string {
	return `max(a.occurred_at),
		       max(a.occurred_at) FILTER (WHERE ` + participated + `),
		       max(a.occurred_at) FILTER (WHERE ` + theyWrote + `),
		       ` + occurredday.LatestPrecisionSQL("a", theyWrote) + `,
		       max(a.occurred_at) FILTER (WHERE ` + weWrote + `),
		       ` + occurredday.LatestAnswerPrecisionSQL("a", weWrote)
}

// StoredStrengthDatesSQL is the body of contact_strength_dates(cid) and, with
// among, of contact_strength_dates_among(cid, aids). It is the recency read for
// one contact at now(), over its whole history or over the activities in aids.
// The statement triggers that keep the stored dates call them.
func StoredStrengthDatesSQL(among bool) string {
	only := ""
	if among {
		only = " AND a.id = ANY (aids)"
	}
	return `
  SELECT ` + strengthRecencySQL("cid") + `
    FROM activity a
    JOIN activity_link l ON l.activity_id = a.id AND l.contact_id = cid
   WHERE ` + strengthAdmittedSQL("now()") + only + `
`
}

// strengthWindowSQL is a lateral read of one contact's interactions inside the
// window, from the expression from to now. engaged is when the contact last
// took part, which the late counts start after. gate, when set, skips the read
// for a row whose dates show nothing in the window. The cited message is the
// newest inbound the window holds, so it agrees with the counts beside it.
func strengthWindowSQL(contact, engaged, from, now, gate, within string) string {
	if gate != "" {
		gate += " AND "
	}
	unit := `count(DISTINCT ` + strengthInteractionUnit + `)`
	theyWrote, weWrote := relstrength.TheyWroteSQL(contact, "a"), relstrength.WeWroteSQL("a")
	return `SELECT ` + unit + `,
		       ` + unit + ` FILTER (WHERE ` + theyWrote + `),
		       ` + unit + ` FILTER (WHERE ` + weWrote + `),
		       ` + unit + ` FILTER (WHERE ` + afterEngaged + `),
		       ` + unit + ` FILTER (WHERE ` + afterEngaged + ` AND ` + weWrote + `),
		       (array_agg(a.id ORDER BY a.occurred_at DESC, a.id DESC) FILTER (WHERE ` + theyWrote + `))[1]
		  FROM (SELECT ` + foldColumns + `, ` + engaged + ` AS engaged_at
		          FROM activity a
		          JOIN activity_link l ON l.activity_id = a.id AND l.contact_id = ` + contact + `
		         WHERE ` + gate + strengthAdmittedSQL(now) + ` AND ` + occurredday.FromSQL("a", from) + within + `) a`
}

// windowCounts are the columns strengthWindowSQL returns, scanned in its order.
func (r *RelationshipStrength) windowCounts() []any {
	return []any{&r.InteractionCount90d, &r.Inbound90d, &r.Outbound90d, &r.lateCount90d, &r.lateOutbound90d, &r.LastInboundActivity}
}

// takeWindow copies the window counts of c onto r, leaving r's dates.
func (r *RelationshipStrength) takeWindow(c RelationshipStrength) {
	r.InteractionCount90d, r.Inbound90d, r.Outbound90d = c.InteractionCount90d, c.Inbound90d, c.Outbound90d
	r.lateCount90d, r.lateOutbound90d, r.LastInboundActivity = c.lateCount90d, c.lateOutbound90d, c.LastInboundActivity
}

// recencyDates are the columns strengthRecencySQL returns. The precisions
// arrive nullable and are kept as "" where their date is nil.
type recencyDates struct {
	inboundPrecision, outboundPrecision *string
}

func (d *recencyDates) targets(r *RelationshipStrength) []any {
	return []any{&r.LastInteraction, &r.LastEngaged, &r.LastInbound, &d.inboundPrecision, &r.LastOutbound, &d.outboundPrecision}
}

func (d *recencyDates) apply(r *RelationshipStrength) {
	r.LastInboundPrecision, r.LastOutboundPrecision = optional.OrEmpty(d.inboundPrecision), optional.OrEmpty(d.outboundPrecision)
}

// foldScope is what a fold reads: the rows admitted at admit, narrowed to one
// project by within when set. With before set it reads only rows dated before
// it, and its window ends there. The comparison fold reads the past that way.
type foldScope struct {
	admit  time.Time
	before *time.Time
	within *ids.ProjectID
}

// windowStart is where the scope's 90-day window begins.
func (f foldScope) windowStart() time.Time {
	end := f.admit
	if f.before != nil {
		end = *f.before
	}
	return end.AddDate(0, 0, -relStrengthWindowDays)
}

// narrowSQL is the scope's filters beyond admission, for rows aliased a.
func (f foldScope) narrowSQL(arg func(any) int) string {
	narrow := ""
	if f.within != nil {
		narrow += " AND " + activityWithinProject("a", arg(*f.within))
	}
	if f.before != nil {
		narrow += " AND " + occurredday.BeforeSQL("a", fmt.Sprintf("$%d", arg(*f.before)))
	}
	return narrow
}

// liveStrengths folds the contacts from their history in scope: the recency
// read, then the window read for those whose last interaction falls in the
// window. A contact with nothing qualifying, or outside the caller's row
// scope, is absent.
func liveStrengths(
	ctx context.Context, tx pgx.Tx, contacts []ids.ContactID, scope foldScope,
) (map[ids.ContactID]*RelationshipStrength, error) {
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	contactsPos, admitPos := arg(contacts), arg(scope.admit)
	visible, err := contactScopePredicate(ctx, arg)
	if err != nil {
		return nil, err
	}
	narrow := scope.narrowSQL(arg)
	// Evaluate sender and participation once before taking maxima over both precisions.
	query := fmt.Sprintf(`
 SELECT contact_id,`+aggregateDates("participated", "theirs", "ours")+`
 FROM (SELECT l.contact_id,a.occurred_at,a.occurred_precision,
 `+relstrength.ContactTookPartSQL("l.contact_id", "a")+` AS participated,
 `+relstrength.TheyWroteSQL("l.contact_id", "a")+` AS theirs,`+relstrength.WeWroteSQL("a")+` AS ours
 FROM activity a JOIN activity_link l ON l.activity_id=a.id
 WHERE l.contact_id IN (SELECT p.id FROM contact p WHERE p.id = ANY($%d) AND (`+visible+`))
 AND `+strengthAdmittedSQL(fmt.Sprintf("$%d::timestamptz", admitPos))+narrow+`
 OFFSET 0) a GROUP BY contact_id`, contactsPos)
	read := func() (map[ids.ContactID]*RelationshipStrength, error) {
		return readLiveStrengths(ctx, tx, scope, query, args)
	}
	if len(contacts) != 1 || scope.before != nil || !snapshotreads.Active(ctx, tx) {
		return read()
	}
	type strengthKey struct{ rule, values string }
	cached, err := snapshotreads.Read(ctx, tx, strengthKey{query, fmt.Sprint(args)}, read)
	if err != nil {
		return nil, err
	}
	// A caller may attach citations or finish the score on its own result.
	out := map[ids.ContactID]*RelationshipStrength{}
	for id, row := range cached {
		copyOf := *row
		out[id] = &copyOf
	}
	return out, nil
}

func readLiveStrengths(ctx context.Context, tx pgx.Tx, scope foldScope, query string, args []any) (map[ids.ContactID]*RelationshipStrength, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	byContact := map[ids.ContactID]*RelationshipStrength{}
	windowStart := scope.windowStart()
	var warm []ids.ContactID
	var engaged []*time.Time
	for rows.Next() {
		var contactID ids.ContactID
		var dates recencyDates
		rs := &RelationshipStrength{}
		if err := rows.Scan(append([]any{&contactID}, dates.targets(rs)...)...); err != nil {
			rows.Close()
			return nil, err
		}
		dates.apply(rs)
		byContact[contactID] = rs
		if rs.LastInteraction != nil && !rs.LastInteraction.Before(windowStart) {
			warm, engaged = append(warm, contactID), append(engaged, rs.LastEngaged)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(warm) == 0 {
		return byContact, nil
	}
	return byContact, windowRead(ctx, tx, warm, engaged, scope, byContact)
}

// windowRead fills the window counts of each warm contact, paired with when
// it last took part.
func windowRead(
	ctx context.Context, tx pgx.Tx, warm []ids.ContactID, engaged []*time.Time,
	scope foldScope, byContact map[ids.ContactID]*RelationshipStrength,
) error {
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	contactsPos, engagedPos := arg(warm), arg(engaged)
	from, at := fmt.Sprintf("$%d", arg(scope.windowStart())), fmt.Sprintf("$%d::timestamptz", arg(scope.admit))
	visible, err := contactScopePredicate(ctx, arg)
	if err != nil {
		return err
	}
	narrow := scope.narrowSQL(arg)
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT w.contact_id, c.*
		  FROM unnest($%d::uuid[], $%d::timestamptz[]) AS w(contact_id, engaged_at)
		  JOIN contact p ON p.id = w.contact_id AND (`+visible+`)
		 CROSS JOIN LATERAL (`+strengthWindowSQL("w.contact_id", "w.engaged_at", from, at, "", narrow)+`) c`,
		contactsPos, engagedPos), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var contactID ids.ContactID
		var counts RelationshipStrength
		if err := rows.Scan(append([]any{&contactID}, counts.windowCounts()...)...); err != nil {
			return err
		}
		if rs, ok := byContact[contactID]; ok {
			rs.takeWindow(counts)
		}
	}
	return rows.Err()
}
