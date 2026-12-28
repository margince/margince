// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

// Setting a lapsed contact aside, against a real database.
//
// Every promise here is one only Postgres can answer: the row's own CHECK, the
// upsert that replaces a moment rather than colliding, the expiry applied in
// the read, and the audit and outbox rows the write shape owes.

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// aContact is one contact for a dismissal to be about. The name is fixed because
// no case here turns on it — what varies between cases is who dismissed whom.
func aContact(t *testing.T, e *dedupeEnv) ids.ContactID {
	t.Helper()
	contact, err := e.store.CreateContact(e.as(),
		CreateContactInput{FullName: "Dana Weiss", Source: "test"})
	if err != nil {
		t.Fatalf("creating the contact: %v", err)
	}
	return ids.From[ids.ContactKind](ids.UUID(contact.Id))
}

// dismissedNow asks the exclusion the way the decay lane does: through the
// predicate the projection embeds, run over the contact table.
//
// Asserted through NotDismissedClause rather than through a read written for
// the test, because that clause IS the read side — a helper that queried the
// table directly would agree with itself while the lane used something else.
func dismissedNow(
	ctx context.Context, t *testing.T, e *dedupeEnv, contacts []ids.ContactID, at time.Time,
) map[ids.UUID]bool {
	t.Helper()
	out := map[ids.UUID]bool{}
	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		var args []any
		arg := func(v any) int { args = append(args, v); return len(args) }
		// The clause names `e.contact_id`, so the subject is aliased `e` here
		// too — the projection's own alias for an edge row.
		keep, err := NotDismissedClause(ctx, "e", at, arg)
		if err != nil {
			return err
		}
		ids_ := make([]ids.UUID, 0, len(contacts))
		for _, c := range contacts {
			ids_ = append(ids_, c.UUID)
		}
		query := fmt.Sprintf(
			`SELECT e.contact_id FROM (SELECT unnest($%d::uuid[]) AS contact_id) e
			  WHERE NOT (%s)`, arg(ids_), keep)
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id ids.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			out[id] = true
		}
		return rows.Err()
	}); err != nil {
		t.Fatalf("reading dismissals: %v", err)
	}
	return out
}

// The whole point: a contact the rep put down is off their lane.
func TestADismissedContactIsOffTheReadersLane(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	contact := aContact(t, e)

	if err := e.store.DismissRelationshipNudge(e.as(), contact, 30); err != nil {
		t.Fatalf("dismissing: %v", err)
	}

	if !dismissedNow(e.as(), t, e, []ids.ContactID{contact}, time.Now())[contact.UUID] {
		t.Fatal("a contact the rep set aside is still on their lane")
	}
}

// And comes back on the moment the rep chose, without any sweep having run.
//
// Expiry lives in the read's own predicate: a dismissal that has run out is
// simply not returned. A job would put a contact's return at the mercy of when
// that job last ran, which is not the moment the rep picked.
func TestADismissedContactReturnsWhenItsMomentPasses(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	contact := aContact(t, e)

	if err := e.store.DismissRelationshipNudge(e.as(), contact, 7); err != nil {
		t.Fatalf("dismissing: %v", err)
	}

	// Read as of a moment past the span, rather than by waiting or by moving a
	// clock: the read takes the instant, so the passage of time is an argument.
	past := time.Now().AddDate(0, 0, 8)
	if dismissedNow(e.as(), t, e, []ids.ContactID{contact}, past)[contact.UUID] {
		t.Fatal("a dismissal outlived the moment the rep chose")
	}
	// And is still down before it, so the case above is the expiry rather than
	// a read that never finds anything.
	soon := time.Now().AddDate(0, 0, 6)
	if !dismissedNow(e.as(), t, e, []ids.ContactID{contact}, soon)[contact.UUID] {
		t.Fatal("the dismissal lapsed before the moment the rep chose")
	}
}

// It binds ONE reader. A rep deciding not to chase somebody is judging their
// own morning, and taking that contact off a colleague's lane would remove work
// from a queue whose owner never made the call.
func TestADismissalBindsOnlyTheReaderWhoMadeIt(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	contact := aContact(t, e)

	if err := e.store.DismissRelationshipNudge(e.as(), contact, 30); err != nil {
		t.Fatalf("dismissing: %v", err)
	}

	if dismissedNow(e.asOther(), t, e, []ids.ContactID{contact}, time.Now())[contact.UUID] {
		t.Fatal("one rep's decision took the contact off a colleague's lane")
	}
}

// Restoring puts them back, and does so now rather than at the moment the
// dismissal named.
func TestRestoringPutsTheContactBackImmediately(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	contact := aContact(t, e)
	if err := e.store.DismissRelationshipNudge(e.as(), contact, 30); err != nil {
		t.Fatalf("dismissing: %v", err)
	}

	if err := e.store.RestoreRelationshipNudge(e.as(), contact); err != nil {
		t.Fatalf("restoring: %v", err)
	}

	if dismissedNow(e.as(), t, e, []ids.ContactID{contact}, time.Now())[contact.UUID] {
		t.Fatal("a restored contact is still off the lane")
	}
}

// Restoring somebody nobody dismissed is the same success: the reader's goal
// state already holds.
func TestRestoringAContactNobodyDismissedSucceeds(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	contact := aContact(t, e)

	if err := e.store.RestoreRelationshipNudge(e.as(), contact); err != nil {
		t.Fatalf("restoring a contact who was never set aside: %v", err)
	}
}

// Dismissing again replaces the moment. A rep who set somebody aside for a week
// and then wants a month is saying one thing, not colliding with themselves.
func TestDismissingAgainReplacesTheMoment(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	contact := aContact(t, e)
	if err := e.store.DismissRelationshipNudge(e.as(), contact, 3); err != nil {
		t.Fatalf("dismissing: %v", err)
	}

	if err := e.store.DismissRelationshipNudge(e.as(), contact, 30); err != nil {
		t.Fatalf("re-dismissing: %v", err)
	}

	// Past the FIRST span and inside the second, which is where the two answers
	// differ: a write that collided or was ignored leaves the contact back.
	between := time.Now().AddDate(0, 0, 10)
	if !dismissedNow(e.as(), t, e, []ids.ContactID{contact}, between)[contact.UUID] {
		t.Fatal("the second dismissal did not extend the first")
	}
}

// A span outside the published range is refused rather than clamped: a caller
// asking for a year has made a mistake, and quietly storing a quarter hands
// them a moment they will read as the one they asked for.
func TestASpanOutsideTheRangeIsRefused(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	contact := aContact(t, e)

	for _, days := range []int{0, -1, nudgeDismissalMaxDays + 1} {
		if err := e.store.DismissRelationshipNudge(e.as(), contact, days); err == nil {
			t.Errorf("a %d-day dismissal was accepted", days)
		}
	}
	// And the boundary itself is admitted, without which the refusals above
	// pass against a range that refuses everything.
	if err := e.store.DismissRelationshipNudge(e.as(), contact, nudgeDismissalMaxDays); err != nil {
		t.Fatalf("the longest published span was refused: %v", err)
	}
}

// A RE-dismissal images the deadline it displaced.
//
// This is the one case that genuinely replaces something: the first dismissal
// recorded an occurrence, and the second overwrites a moment that was still
// standing. Without the before-image the trail would name the new deadline and
// leave nobody able to say what it replaced — a rep who quietly extended a
// week to a quarter would look the same as one who set the contact aside once.
func TestARedismissalNamesTheDeadlineItReplaced(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	contact := aContact(t, e)
	if err := e.store.DismissRelationshipNudge(e.as(), contact, 3); err != nil {
		t.Fatalf("dismissing: %v", err)
	}
	first := latestContactAudit(t, e, contact)["dismissed_until"]

	if err := e.store.DismissRelationshipNudge(e.as(), contact, 30); err != nil {
		t.Fatalf("re-dismissing: %v", err)
	}

	before, after := latestContactAuditPair(t, e, contact)
	if before["dismissed_until"] != first {
		t.Errorf("the before image says %v, want the deadline that was standing (%v)",
			before["dismissed_until"], first)
	}
	if after["dismissed_until"] == before["dismissed_until"] {
		t.Error("the images agree, so the row records a replacement of nothing")
	}
	// And the image is one the COLUMN could hold. The assertion above binds only
	// where time.Now() carries nanoseconds — Linux, and so CI — while on Darwin
	// it is microseconds already and a nanosecond image would pass here and fail
	// there. This asks the question directly, so the answer does not depend on
	// whose machine is asking.
	stamped, isText := after["dismissed_until"].(string)
	if !isText {
		t.Fatalf("the image holds %T, want the instant as a string", after["dismissed_until"])
	}
	assertMicrosecondAligned(t, stamped)
}

// assertMicrosecondAligned refuses an audit image carrying precision timestamptz
// cannot store. An instant the row never held is one no later before-image can
// be compared against, which is the whole use of the trail here.
func assertMicrosecondAligned(t *testing.T, stamped string) {
	t.Helper()
	moment, err := time.Parse(time.RFC3339Nano, stamped)
	if err != nil {
		t.Fatalf("the image holds %q, which is not an instant: %v", stamped, err)
	}
	if sub := moment.Nanosecond() % int(time.Microsecond); sub != 0 {
		t.Errorf("the image says %s, %dns finer than the column can hold — "+
			"the next dismissal reads the column back and would image a different instant", stamped, sub)
	}
}

// latestContactAuditPair reads BOTH images of the newest update on one contact.
func latestContactAuditPair(t *testing.T, e *dedupeEnv, contact ids.ContactID) (before, after map[string]any) {
	t.Helper()
	var beforeJSON, afterJSON []byte
	if err := e.store.db.Pool().QueryRow(e.as(),
		`SELECT before, after FROM audit_log
		  WHERE entity_type = 'contact' AND entity_id = $1 AND action = 'update'
		  ORDER BY occurred_at DESC, id DESC LIMIT 1`, contact.UUID,
	).Scan(&beforeJSON, &afterJSON); err != nil {
		t.Fatalf("reading the audit row: %v", err)
	}
	if beforeJSON == nil {
		t.Fatal("the row carries no before image, so it cannot say what it replaced")
	}
	if err := json.Unmarshal(beforeJSON, &before); err != nil {
		t.Fatalf("the before image is not an object: %v", err)
	}
	if err := json.Unmarshal(afterJSON, &after); err != nil {
		t.Fatalf("the after image is not an object: %v", err)
	}
	return before, after
}

// The database refuses a dismissal that would already have lapsed.
//
// The store's own range check answers first for every caller, and returns
// before SQL runs — so nothing above reaches the CHECK, and removing it from
// the migration would leave every test green. This writes the row the store
// would never build, which is the only way to ask the constraint anything.
//
// It matters because the read side reads `dismissed_until > now()` and never
// wonders whether a row was meant to apply. A row that expired before it was
// written is one nobody can act on and nobody can see.
func TestTheDatabaseRefusesADismissalThatHasAlreadyLapsed(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	contact := aContact(t, e)

	_, err := e.store.db.Pool().Exec(e.as(), `
		INSERT INTO relationship_nudge_dismissal
		       (contact_id, reader_id, dismissed_until, set_by)
		VALUES ($1, $2, now() - interval '1 day', 'test')`,
		contact.UUID, e.rep)

	if err == nil {
		t.Fatal("a dismissal expiring before it was written was stored — the read " +
			"would never return it, so nothing else would notice")
	}
	// And the honest row IS accepted, without which the refusal above would pass
	// against a constraint that refused everything.
	if _, err := e.store.db.Pool().Exec(e.as(), `
		INSERT INTO relationship_nudge_dismissal
		       (contact_id, reader_id, dismissed_until, set_by)
		VALUES ($1, $2, now() + interval '1 day', 'test')`,
		contact.UUID, e.rep); err != nil {
		t.Fatalf("a dismissal ending tomorrow was refused: %v", err)
	}
}

// The write shape: domain row, audit row and outbox row in ONE transaction.
func TestADismissalWritesTheAuditAndTheAnnouncement(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	contact := aContact(t, e)

	if err := e.store.DismissRelationshipNudge(e.as(), contact, 14); err != nil {
		t.Fatalf("dismissing: %v", err)
	}

	after := latestContactAudit(t, e, contact)
	if after["nudge_dismissal"] != "dismissed" {
		t.Errorf("the audit row says %v, want the judgement that was made", after["nudge_dismissal"])
	}
	if after["dismissed_until"] == nil {
		t.Error("the audit row names no moment, so nothing says when the contact returns")
	}
	typ, action := latestContactEvent(t, e, contact)
	if typ != "relationship_nudge.decided" {
		t.Errorf("the announcement is %q, want relationship_nudge.decided", typ)
	}
	if action != "dismissed" {
		t.Errorf("the announcement carries action %q, want dismissed", action)
	}
}

// The undo is itself a decision, carried rather than left to be inferred from a
// row going quiet.
func TestARestoreIsAnnouncedRatherThanInferred(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	contact := aContact(t, e)
	if err := e.store.DismissRelationshipNudge(e.as(), contact, 14); err != nil {
		t.Fatalf("dismissing: %v", err)
	}

	if err := e.store.RestoreRelationshipNudge(e.as(), contact); err != nil {
		t.Fatalf("restoring: %v", err)
	}

	after := latestContactAudit(t, e, contact)
	if after["nudge_dismissal"] != "restored" {
		t.Errorf("the audit row says %v, want the restore", after["nudge_dismissal"])
	}
	// A restore takes effect now, so it names no moment.
	if after["dismissed_until"] != nil {
		t.Errorf("the restore named a moment: %v", after["dismissed_until"])
	}
	// The ANNOUNCEMENT too, and its action. The audit row alone would stay green
	// over a restore that emitted nothing, or one that emitted the dismissal's
	// action — and a consumer counting how often reps put relationships down
	// would then count this as another one.
	typ, action := latestContactEvent(t, e, contact)
	if typ != "relationship_nudge.decided" {
		t.Errorf("the announcement is %q, want relationship_nudge.decided", typ)
	}
	if action != "restored" {
		t.Errorf("the announcement carries action %q, want restored", action)
	}
}

// Restoring a dismissal that had already LAPSED announces nothing.
//
// There is no sweep, so an expired row sits in the table until somebody
// restores. Deleting it is right; calling it a judgement is not — the contact
// was already back on the lane, nothing a reader can see changed, and an event
// would report a decision nobody made.
func TestRestoringALapsedDismissalAnnouncesNothing(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	contact := aContact(t, e)
	if err := e.store.DismissRelationshipNudge(e.as(), contact, 1); err != nil {
		t.Fatalf("dismissing: %v", err)
	}
	// Age the whole row into the past, which is what the passage of a day does.
	// BOTH columns move: the CHECK holds dismissed_until after set_at, so a row
	// whose end moved back while its start stayed put is one the table refuses
	// — a shape the passage of time never produces.
	if _, err := e.store.db.Pool().Exec(e.as(), `
		UPDATE relationship_nudge_dismissal
		   SET set_at = now() - interval '2 days',
		       dismissed_until = now() - interval '1 hour'
		 WHERE contact_id = $1`, contact.UUID); err != nil {
		t.Fatalf("ageing the dismissal: %v", err)
	}
	before := countContactEvents(t, e, contact)

	if err := e.store.RestoreRelationshipNudge(e.as(), contact); err != nil {
		t.Fatalf("restoring: %v", err)
	}

	if got := countContactEvents(t, e, contact); got != before {
		t.Errorf("restoring a lapsed dismissal announced %d event(s) — the contact "+
			"was already back on the lane, so nothing was decided", got-before)
	}
	// And the row is gone, because nothing else would ever remove it.
	var left int
	if err := e.store.db.Pool().QueryRow(e.as(),
		`SELECT count(*) FROM relationship_nudge_dismissal WHERE contact_id = $1`,
		contact.UUID).Scan(&left); err != nil {
		t.Fatalf("counting what is left: %v", err)
	}
	if left != 0 {
		t.Errorf("the lapsed row survived the restore, and no sweep will take it")
	}
}

// countContactEvents is how many announcements this contact has drawn.
func countContactEvents(t *testing.T, e *dedupeEnv, contact ids.ContactID) int {
	t.Helper()
	var n int
	if err := e.store.db.Pool().QueryRow(e.as(),
		`SELECT count(*) FROM event_outbox WHERE envelope->'entity'->>'id' = $1`,
		contact.UUID.String()).Scan(&n); err != nil {
		t.Fatalf("counting outbox rows: %v", err)
	}
	return n
}

// latestContactAudit reads the after-image of the newest update on one contact.
func latestContactAudit(t *testing.T, e *dedupeEnv, contact ids.ContactID) map[string]any {
	t.Helper()
	var raw []byte
	if err := e.store.db.Pool().QueryRow(e.as(),
		`SELECT after FROM audit_log
		  WHERE entity_type = 'contact' AND entity_id = $1 AND action = 'update'
		  ORDER BY occurred_at DESC, id DESC LIMIT 1`, contact.UUID,
	).Scan(&raw); err != nil {
		t.Fatalf("reading the audit row: %v", err)
	}
	var after map[string]any
	if err := json.Unmarshal(raw, &after); err != nil {
		t.Fatalf("the after image is not an object: %v", err)
	}
	return after
}

// latestContactEvent reads the type and action of the newest outbox row.
func latestContactEvent(t *testing.T, e *dedupeEnv, contact ids.ContactID) (string, string) {
	t.Helper()
	// The type rides INSIDE the envelope; the outbox row itself carries only a
	// stream, a payload and its ordering columns.
	var eventType, action string
	if err := e.store.db.Pool().QueryRow(e.as(),
		`SELECT envelope->>'type', envelope->'payload'->>'action' FROM event_outbox
		  WHERE envelope->'entity'->>'id' = $1 ORDER BY seq DESC LIMIT 1`,
		contact.UUID.String(),
	).Scan(&eventType, &action); err != nil {
		t.Fatalf("reading the outbox row: %v", err)
	}
	return eventType, action
}

func TestARepeatedContactIsDismissedOnce(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	contact := aContact(t, e)

	if err := e.store.DismissRelationshipNudges(e.as(), []ids.ContactID{contact, contact}, NudgeSpan{Days: 3}); err != nil {
		t.Fatalf("dismissing: %v", err)
	}
	var n int
	if err := e.store.db.Pool().QueryRow(e.as(), `SELECT count(*) FROM audit_log
		WHERE entity_type = 'contact' AND entity_id = $1 AND action = 'update'
		  AND after ? 'nudge_dismissal'`, contact.UUID).Scan(&n); err != nil {
		t.Fatalf("counting the audit rows: %v", err)
	}
	if n != 1 {
		t.Errorf("one repeated contact wrote %d dismissal audit rows, want 1", n)
	}
}
