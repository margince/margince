// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type nameColumns struct{ full, first, last string }

// nameColumnsOf spells a NULL column as "NULL", so it differs from an empty one.
func nameColumnsOf(t *testing.T, e *integration.Env, id ids.ContactID) nameColumns {
	t.Helper()
	column := func(name string) string {
		return e.WsScalar(t, `SELECT coalesce(to_jsonb(c) ->> $2, 'NULL') FROM contact c WHERE id = $1`, id, name)
	}
	return nameColumns{full: column("full_name"), first: column("first_name"), last: column("last_name")}
}

// plantTitleName writes the columns directly, because no current writer stores a
// title as a first name. Without an audit row the name stays capture's guess.
func plantTitleName(t *testing.T, e *integration.Env, id ids.ContactID, title string) nameColumns {
	t.Helper()
	e.WsExec(t, `UPDATE contact SET full_name = $2::text || ' Weiss', first_name = $2, last_name = 'Weiss' WHERE id = $1`, id, title)
	return nameColumnsOf(t, e, id)
}

func runTitleTask(t *testing.T, e *integration.Env) {
	t.Helper()
	runMachineAddressTask(datatask.Acting(e.Admin(), titleNamesDataTask().ID), t, e, titleNamesDataTask())
}

// The name guards in contacts name the actor by its text, and the executor binds
// it from the task's id.
func TestTheTitleTaskBindsTheActorTheNameGuardsAdmit(t *testing.T) {
	t.Parallel()
	actor, ok := principal.Actor(datatask.Acting(context.Background(), titleNamesDataTask().ID))
	if !ok || actor.ID != contacts.TitleRepairActor {
		t.Errorf("the task's batches act as %q, want contacts.TitleRepairActor %q", actor.ID, contacts.TitleRepairActor)
	}
}

func TestTheTitleTaskReadsANameAsCaptureReadsItToday(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	type repaired struct {
		id              ids.ContactID
		captured, stale nameColumns
	}
	var all []repaired
	for _, tc := range []struct{ display, email, title string }{
		{"Prof Dr Weiss", "w@title-a.test", "Dr"},
		{"Dr med Weiss", "w@title-b.test", "med"},
		{"", "dr.weiss@title-c.test", "Dr"},
		{"", "herr.weiss@title-d.test", "Herr"},
	} {
		from := tc.email
		if tc.display != "" {
			from = tc.display + " <" + tc.email + ">"
		}
		id := captureFromStoredMail(t, e, from, tc.display, tc.email)
		captured := nameColumnsOf(t, e, id)
		if captured != (nameColumns{"Weiss", "NULL", "NULL"}) {
			t.Fatalf("capture stores %+v for %q, want the surname alone", captured, from)
		}
		all = append(all, repaired{id, captured, plantTitleName(t, e, id, tc.title)})
	}

	runTitleTask(t, e)

	for _, c := range all {
		if got := nameColumnsOf(t, e, c.id); got != c.captured {
			t.Errorf("%+v became %+v, want %+v", c.stale, got, c.captured)
		}
		if got := e.WsCount(t, `SELECT count(*) FROM audit_log a JOIN event_outbox o ON (o.envelope->'trace'->>'audit_log_id')::uuid = a.id
			WHERE a.entity_id = $1 AND a.actor_id = $2 AND o.envelope->>'type' = 'contact.updated'
			  AND o.envelope->'payload'->'changed_fields' = a.after
			  AND a.before = jsonb_build_object('full_name', $3::text, 'first_name', $4::text, 'last_name', 'Weiss')
			  AND a.after = '{"full_name": "Weiss", "first_name": null, "last_name": null}'`,
			c.id, contacts.TitleRepairActor, c.stale.full, c.stale.first); got != 1 {
			t.Errorf("%+v left %d audit rows with an event, want one", c.stale, got)
		}
	}
}

func TestTheTitleTaskKeepsANameItCannotProveCaptureGuessed(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	titled := func(display, email string) ids.ContactID {
		return captureFromStoredMail(t, e, display+" <"+email+">", display, email)
	}
	stamp := func(column, value string) func(ids.ContactID) {
		return func(id ids.ContactID) { e.WsExec(t, `UPDATE contact SET `+column+` = $2 WHERE id = $1`, id, value) }
	}
	kept := map[ids.ContactID]string{}
	want := map[ids.ContactID]nameColumns{}
	keep := func(why string, id ids.ContactID, title string, then func(ids.ContactID)) {
		planted := plantTitleName(t, e, id, title)
		if then != nil {
			then(id)
		}
		kept[id], want[id] = why, planted
	}
	keep("a user created it", titled("Prof Dr Weiss", "w@kept-a.test"), "Dr", stamp("captured_by", "human:x"))
	keep("an agent created it", titled("Prof Dr Weiss", "w@kept-b.test"), "Dr", stamp("captured_by", "agent:overnight"))
	keep("an import created it", titled("Prof Dr Weiss", "w@kept-c.test"), "Dr", stamp("source_system", "crm_import"))
	keep("Mag is a first name", titled("Dr Mag Weiss", "w@kept-d.test"), "Mag", nil)
	keep("Ing is a first name", titled("Dr Ing Weiss", "w@kept-e.test"), "Ing", nil)
	keep("the header names somebody else", titled("Prof Dr Schwarz", "w@kept-f.test"), "Dr", nil)
	keep("the mails disagree", verdictCreatesFromStoredMails(t, e, "w@kept-g.test",
		"Prof Dr Weiss <w@kept-g.test>", "Anna Weiss <w@kept-g.test>"), "Dr", nil)
	keep("its originals are gone", titled("Prof Dr Weiss", "w@kept-h.test"), "Dr", func(id ids.ContactID) {
		e.WsExec(t, `DELETE FROM raw_capture rc USING activity a, activity_link l
			WHERE l.contact_id = $1 AND a.id = l.activity_id AND rc.source_id = a.source_id`, id)
	})
	edited := titled("Prof Dr Weiss", "w@kept-i.test")
	typed := "Weiss-Kern"
	if _, err := e.Contacts.UpdateContact(e.Admin(), edited, contacts.UpdateContactInput{LastName: &typed}); err != nil {
		t.Fatalf("a user editing the name: %v", err)
	}
	keep("a user edited it", edited, "Dr", nil)

	runTitleTask(t, e)

	for id, why := range kept {
		if got := nameColumnsOf(t, e, id); got != want[id] {
			t.Errorf("%s: %+v became %+v", why, want[id], got)
		}
	}
}

func TestANameLearnedAfterTheTitleTaskReplacesItsRewrite(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := titleNamedContact(t, e)
	runTitleTask(t, e)

	if again := captureFromStoredMail(t, e, "Anna Weiss <w@title-named.test>", "Anna Weiss", "w@title-named.test"); again != id {
		t.Fatalf("the later mail landed on contact %s, want %s", again, id)
	}
	if got := nameColumnsOf(t, e, id); got != (nameColumns{"Anna Weiss", "Anna", "Weiss"}) {
		t.Errorf("name = %+v, want the one the later mail spelled", got)
	}
}

func titleNamedContact(t *testing.T, e *integration.Env) ids.ContactID {
	t.Helper()
	id := captureFromStoredMail(t, e, "Prof Dr Weiss <w@title-named.test>", "Prof Dr Weiss", "w@title-named.test")
	plantTitleName(t, e, id, "Dr")
	return id
}

func TestTheTitleTaskRollsItsRewriteBackWithItsProgress(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := titleNamedContact(t, e)
	task := titleNamesDataTask()
	original, reached := task.Steps[0].Batch, 0
	task.Steps[0].Batch = func(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
		out, err := original(ctx, tx, in)
		if err != nil {
			return out, err
		}
		reached += out.Changed
		return out, errors.New("transaction interrupted after domain writes")
	}
	runMachineAddressTask(datatask.Acting(e.Admin(), task.ID), t, e, task)

	if reached == 0 {
		t.Fatal("no batch rewrote the name, so nothing was rolled back")
	}
	if got := nameColumnsOf(t, e, id); got != (nameColumns{"Dr Weiss", "Dr", "Weiss"}) {
		t.Errorf("name = %+v, want the stored one: the rewrite rolled back with its batch", got)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_id = $1 AND actor_id = $2`,
		id, contacts.TitleRepairActor); got != 0 {
		t.Errorf("%d rewrite audit rows escaped the rollback", got)
	}
}

func TestTheTitleTaskReplaysFromTheStartWithoutChangingAnything(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := titleNamedContact(t, e)
	runTitleTask(t, e)
	if got := shownName(t, e, id); got != "Weiss" {
		t.Fatalf("full_name = %q after the first run, want Weiss", got)
	}
	ctx := datatask.Acting(e.Admin(), titleNamesDataTask().ID)
	in := datatask.BatchIn{Limit: 1, RunID: ids.NewV7()}
	for range 200 {
		var out datatask.BatchOut
		if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) (err error) {
			out, err = titleNamesDataTask().Steps[0].Batch(ctx, tx, in)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if out.Changed != 0 || out.Scanned > in.Limit {
			t.Fatalf("a replay batch inspected %d contacts and changed %d, want at most %d and none", out.Scanned, out.Changed, in.Limit)
		}
		if out.Done {
			return
		}
		in.Cursor = out.Cursor
	}
	t.Fatal("the replay never finished its walk")
}

func TestTheTitleTaskRefusesAMalformedCursor(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := datatask.Acting(e.Admin(), titleNamesDataTask().ID)
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		_, err := titleNamesDataTask().Steps[0].Batch(ctx, tx, datatask.BatchIn{Cursor: []byte(`"not an id"`), Limit: 10})
		return err
	}); err == nil {
		t.Fatal("a batch accepted a cursor that names no contact")
	}
}
