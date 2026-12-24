// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package leadwork

// A call a rep logs by hand, as the lead sees it. Each case writes through the
// real activities store. The lead handlers then get the events that write left
// in the outbox, so the payloads are the ones production reads.

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/integration/contactenv"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/compose/qualifytasks"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

type callDesk struct {
	e      *contactenv.Env
	owner  *pgx.Conn
	rep    context.Context
	system context.Context
	now    time.Time
}

func newCallDesk(t *testing.T) *callDesk {
	t.Helper()
	e := contactenv.Setup(t)
	return &callDesk{
		e: e, owner: testworkspace.OwnerConn(t), now: clocktest.Now(t).UTC().Truncate(time.Microsecond),
		rep: e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects: map[string]principal.ObjectGrant{
				"activity": {Create: true, Read: true, Update: true, Delete: true},
				"lead":     {Read: true, Update: true},
			},
			RowScope: principal.RowScopeTeam,
		}),
		system: principal.SystemActing(e.Admin(), "system:lead-handlers-test"),
	}
}

func (d *callDesk) newLead(t *testing.T) ids.UUID {
	t.Helper()
	lead := ids.NewV7()
	if _, err := d.owner.Exec(context.Background(),
		`INSERT INTO lead (id, full_name, status, source, captured_by, owner_id, created_at)
		 VALUES ($1, 'Petra Example', 'new', 'inbound', 'human:x', $2, $3)`, lead, d.e.Rep1, d.now.AddDate(0, 0, -3)); err != nil {
		t.Fatal(err)
	}
	return lead
}

// logCall files a call the way the composer sends it. outcome "" is No outcome.
func (d *callDesk) logCall(ctx context.Context, t *testing.T, lead ids.UUID, outcome string, at time.Time) ids.ActivityID {
	t.Helper()
	req := activitiesapi.CreateActivityRequest{
		Kind:    activitiesapi.CreateActivityRequestKindCreateActivityRequestKindCall,
		Subject: new("Talked about the vans"), OccurredAt: &at, Source: "manual",
		Links: &[]struct {
			EntityId   openapi_types.UUID                                 `json:"entity_id"` //nolint:staticcheck // mirrors the generated inline struct, whose field is spelled EntityId
			EntityType activitiesapi.CreateActivityRequestLinksEntityType `json:"entity_type"`
		}{{EntityId: openapi_types.UUID(lead), EntityType: activitiesapi.CreateActivityRequestLinksEntityTypeLead}},
	}
	if outcome != "" {
		req.CallOutcome = new(activitiesapi.CreateActivityRequestCallOutcome(outcome))
	}
	in, err := activities.LogActivityInputFrom(req)
	if err != nil {
		t.Fatal(err)
	}
	act, _, err := d.e.Activities.LogActivity(ctx, in)
	if err != nil {
		t.Fatalf("log the call: %v", err)
	}
	return ids.From[ids.ActivityKind](ids.UUID(act.Id))
}

func (d *callDesk) correct(t *testing.T, call ids.ActivityID, in activities.UpdateActivityInput) {
	t.Helper()
	if _, err := d.e.Activities.UpdateActivity(d.rep, call, in); err != nil {
		t.Fatalf("correct the call: %v", err)
	}
}

func (d *callDesk) remove(t *testing.T, call ids.ActivityID) {
	t.Helper()
	if _, err := d.e.Activities.ArchiveActivity(d.rep, call, nil); err != nil {
		t.Fatalf("delete the call: %v", err)
	}
}

// deliver hands each event about call to every lead handler that asks for it.
// It does so twice, because the bus may deliver one event more than once.
func (d *callDesk) deliver(t *testing.T, call ids.ActivityID) {
	t.Helper()
	rows, err := d.owner.Query(context.Background(),
		`SELECT envelope->>'type', envelope->'payload' FROM event_outbox
		  WHERE envelope->'entity'->>'id' = $1::text ORDER BY seq`, call.UUID)
	if err != nil {
		t.Fatal(err)
	}
	type written struct {
		Type    string
		Payload json.RawMessage
	}
	events, err := pgx.CollectRows(rows, pgx.RowToStructByPos[written])
	if err != nil || len(events) == 0 {
		t.Fatalf("the write left no event to deliver: %v", err)
	}
	for _, event := range events {
		ev := workflow.Event{
			ID: ids.NewV7(), Type: event.Type, WorkspaceID: d.e.WS, OccurredAt: d.now, Payload: event.Payload,
			Entity: datasource.EntityRef{Type: datasource.EntityActivity, ID: call.UUID},
		}
		for _, h := range contacts.LeadSLAWorkflows(d.e.Contacts) {
			d.run(t, h, ev)
			d.run(t, h, ev)
		}
	}
}

func (d *callDesk) run(t *testing.T, h workflow.Handler, ev workflow.Event) {
	t.Helper()
	trigger := h.Spec().Trigger
	listens := trigger.EventType == ev.Type
	for _, also := range trigger.AdditionalEventTypes {
		listens = listens || also == ev.Type
	}
	if !listens {
		return
	}
	matched, err := h.Match(d.system, ev)
	if err != nil {
		t.Fatalf("%s: match %s: %v", h.Spec().Name, ev.Type, err)
	}
	if !matched {
		return
	}
	eff, err := h.Plan(d.system, ev)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Apply(d.system, ev, eff, nil); err != nil {
		t.Fatalf("%s: apply %s: %v", h.Spec().Name, ev.Type, err)
	}
}

// requireLead checks when the lead was first answered, nil for a reply still
// due, and the step it stands on.
func (d *callDesk) requireLead(t *testing.T, when string, lead ids.UUID, answered *time.Time, status string) {
	t.Helper()
	var at *time.Time
	var stands string
	if err := d.owner.QueryRow(context.Background(),
		`SELECT first_response_at, status FROM lead WHERE id = $1`, lead).Scan(&at, &stands); err != nil {
		t.Fatal(err)
	}
	if (at == nil) != (answered == nil) || (at != nil && !at.Equal(*answered)) {
		t.Errorf("%s: first reply = %v, want %v", when, at, answered)
	}
	if stands != status {
		t.Errorf("%s: status = %q, want %q", when, stands, status)
	}
}

func TestALoggedCallAnswersTheLeadWhenItReachedSomebody(t *testing.T) {
	t.Parallel()
	d := newCallDesk(t)
	at := d.now.Add(-time.Hour)
	for _, tc := range []struct {
		outcome  string
		answered *time.Time
		status   string
	}{
		{"reached", &at, "contacted"},
		{"put_through", &at, "contacted"},
		{"not_reached", nil, "contacted"},
		{"voicemail", nil, "contacted"},
		{"call_back_later", nil, "contacted"},
		{"", nil, "new"},
	} {
		lead := d.newLead(t)
		d.deliver(t, d.logCall(d.rep, t, lead, tc.outcome, at))
		d.requireLead(t, "outcome "+tc.outcome, lead, tc.answered, tc.status)
	}
}

// An agent's call and an import's carry no direction either. Neither is a
// colleague saying in the composer that they spoke to the lead.
func TestAnAgentsCallAndAnImportedCallAnswerNoLead(t *testing.T) {
	t.Parallel()
	d := newCallDesk(t)
	at := d.now.Add(-time.Hour)
	for author, set := range map[string]string{
		"an agent":  `captured_by = 'agent:sdr'`,
		"an import": `source = 'mirror:legacy_crm:a1'`,
	} {
		lead := d.newLead(t)
		call := d.logCall(d.rep, t, lead, "reached", at)
		if _, err := d.owner.Exec(context.Background(), `UPDATE activity SET `+set+` WHERE id = $1`, call); err != nil {
			t.Fatal(err)
		}
		d.deliver(t, call)
		d.requireLead(t, author, lead, nil, "new")
	}
}

func TestACorrectedCallMovesTheFirstReply(t *testing.T) {
	t.Parallel()
	d := newCallDesk(t)
	at := d.now.Add(-2 * time.Hour)

	lead := d.newLead(t)
	call := d.logCall(d.rep, t, lead, "reached", at)
	d.deliver(t, call)
	d.correct(t, call, activities.UpdateActivityInput{CallOutcome: new("voicemail")})
	d.deliver(t, call)
	d.requireLead(t, "reached corrected to voicemail", lead, nil, "contacted")
	d.correct(t, call, activities.UpdateActivityInput{CallOutcome: new("reached")})
	d.deliver(t, call)
	d.requireLead(t, "voicemail corrected to reached", lead, &at, "contacted")
	d.correct(t, call, activities.UpdateActivityInput{Clear: []string{"call_outcome"}})
	d.deliver(t, call)
	d.requireLead(t, "outcome taken off", lead, nil, "contacted")

	unsaid := d.newLead(t)
	later := d.logCall(d.rep, t, unsaid, "", at)
	d.deliver(t, later)
	d.correct(t, later, activities.UpdateActivityInput{CallOutcome: new("put_through")})
	d.deliver(t, later)
	d.requireLead(t, "outcome added afterwards", unsaid, &at, "contacted")
}

func TestADeletedCallTakesItsFirstReplyBack(t *testing.T) {
	t.Parallel()
	d := newCallDesk(t)
	first, second := d.now.Add(-3*time.Hour), d.now.Add(-time.Hour)

	alone := d.newLead(t)
	call := d.logCall(d.rep, t, alone, "reached", first)
	d.deliver(t, call)
	d.remove(t, call)
	d.deliver(t, call)
	d.requireLead(t, "the only call deleted", alone, nil, "contacted")

	followed := d.newLead(t)
	early := d.logCall(d.rep, t, followed, "reached", first)
	d.deliver(t, early)
	d.deliver(t, d.logCall(d.rep, t, followed, "reached", second))
	d.remove(t, early)
	d.deliver(t, early)
	d.requireLead(t, "a later call still answers", followed, &second, "contacted")

	unrelated := d.newLead(t)
	answered := d.logCall(d.rep, t, unrelated, "reached", first)
	d.deliver(t, answered)
	missed := d.logCall(d.rep, t, unrelated, "voicemail", second)
	d.deliver(t, missed)
	d.remove(t, missed)
	d.deliver(t, missed)
	d.requireLead(t, "a call that never answered deleted", unrelated, &first, "contacted")
}

// The stamp holds the time the call had when it was read. An edit can move the
// call before anyone corrects or deletes it.
func TestACallMovedInTimeStillTakesItsFirstReplyBack(t *testing.T) {
	t.Parallel()
	d := newCallDesk(t)
	at, moved := d.now.Add(-3*time.Hour), d.now.Add(-2*time.Hour)

	together := d.newLead(t)
	call := d.logCall(d.rep, t, together, "reached", at)
	d.deliver(t, call)
	d.correct(t, call, activities.UpdateActivityInput{OccurredAt: &moved, CallOutcome: new("not_reached")})
	d.deliver(t, call)
	d.requireLead(t, "time and outcome corrected at once", together, nil, "contacted")

	apart := d.newLead(t)
	call = d.logCall(d.rep, t, apart, "reached", at)
	d.deliver(t, call)
	d.correct(t, call, activities.UpdateActivityInput{OccurredAt: &moved})
	d.remove(t, call)
	d.deliver(t, call)
	d.requireLead(t, "moved, then deleted", apart, nil, "contacted")
}

// A colleague who moved the lead off New answered it by hand. No call takes that back.
func TestADeletedCallKeepsAReplyAColleagueMarked(t *testing.T) {
	t.Parallel()
	d := newCallDesk(t)
	lead := d.newLead(t)
	if _, err := d.e.Contacts.UpdateLead(d.rep, ids.From[ids.LeadKind](lead), contacts.UpdateLeadInput{Status: new("contacted")}); err != nil {
		t.Fatal(err)
	}
	var marked time.Time
	if err := d.owner.QueryRow(context.Background(), `SELECT first_response_at FROM lead WHERE id = $1`, lead).Scan(&marked); err != nil {
		t.Fatal(err)
	}
	call := d.logCall(d.rep, t, lead, "reached", marked)
	d.deliver(t, call)
	d.remove(t, call)
	d.deliver(t, call)
	d.requireLead(t, "marked by hand", lead, &marked, "contacted")
}

// Calls logged before they counted have no event left to deliver. The data task
// reads them, and it leaves a step a colleague chose and a closed lead alone.
func TestTheLoggedCallsTaskCountsEarlierCalls(t *testing.T) {
	t.Parallel()
	d := newCallDesk(t)
	at := d.now.Add(-time.Hour)
	reached, voicemail, unsaid, putBack, closed := d.newLead(t), d.newLead(t), d.newLead(t), d.newLead(t), d.newLead(t)
	d.logCall(d.rep, t, reached, "reached", at)
	d.logCall(d.rep, t, voicemail, "voicemail", at)
	d.logCall(d.rep, t, unsaid, "", at)
	d.logCall(d.rep, t, putBack, "voicemail", at)
	d.logCall(d.rep, t, closed, "reached", at)
	if _, err := d.owner.Exec(context.Background(), `UPDATE lead SET status_set_by = 'human' WHERE id = $1`, putBack); err != nil {
		t.Fatal(err)
	}
	if _, err := d.owner.Exec(context.Background(), `UPDATE lead SET status = 'disqualified', archived_at = now() WHERE id = $1`, closed); err != nil {
		t.Fatal(err)
	}

	task := qualifytasks.LoggedCallsDataTask(func() time.Time { return d.now })
	d.e.RunDataTask(d.system, t, task)
	check := func(when string) {
		d.requireLead(t, when+": reached", reached, &at, "contacted")
		d.requireLead(t, when+": voicemail", voicemail, nil, "contacted")
		d.requireLead(t, when+": no outcome", unsaid, nil, "new")
		d.requireLead(t, when+": put back to New by a colleague", putBack, nil, "new")
		d.requireLead(t, when+": closed", closed, nil, "disqualified")
	}
	check("after the task")
	if err := database.WithTx(d.system, d.e.Pool, func(tx pgx.Tx) error {
		out, err := task.Steps[0].Batch(d.system, tx, datatask.BatchIn{Limit: task.Steps[0].Limit})
		if out.Changed != 0 || out.Scanned != 4 {
			t.Errorf("replay changed %d of %d leads, want 0 of the 4 open ones", out.Changed, out.Scanned)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	check("after a replay")
}
