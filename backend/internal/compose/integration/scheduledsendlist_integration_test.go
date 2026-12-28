// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// listedSend is what the scheduled-message screen reads of one row.
type listedSend struct {
	ID         string     `json:"id"`
	Status     string     `json:"status"`
	ActivityID string     `json:"activity_id"`
	SentAt     *time.Time `json:"sent_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	Named      []struct {
		Address string `json:"address"`
		Contact struct {
			ID          string  `json:"id"`
			Name        string  `json:"name"`
			CompanyName *string `json:"company_name"`
		} `json:"contact"`
	} `json:"recipient_contacts"`
}

func (l listedSend) closed() time.Time {
	if l.SentAt != nil {
		return *l.SentAt
	}
	return l.UpdatedAt
}

func (p *preflightEnv) listScheduled(t *testing.T, query string) []listedSend {
	t.Helper()
	var rows []listedSend
	if status := p.Call(t, http.MethodGet, "/v1/scheduled-sends"+query, nil, nil, &rows); status != http.StatusOK {
		t.Fatalf("listing scheduled sends%s → %d", query, status)
	}
	return rows
}

type finishedPage struct {
	Data []listedSend `json:"data"`
	Page struct {
		HasMore    bool    `json:"has_more"`
		NextCursor *string `json:"next_cursor"`
	} `json:"page"`
}

func (p *preflightEnv) scheduledHistory(t *testing.T, query string) finishedPage {
	t.Helper()
	var page finishedPage
	if status := p.Call(t, http.MethodGet, "/v1/scheduled-sends/history"+query, nil, nil, &page); status != http.StatusOK {
		t.Fatalf("reading the history%s → %d", query, status)
	}
	return page
}

// cloneScheduled copies a scheduled row n times, four closing in each minute.
func (p *preflightEnv) cloneScheduled(t *testing.T, id ids.UUID, n int, status, by string, bornHeld bool) {
	t.Helper()
	if _, err := p.Owner.Exec(t.Context(), `
		INSERT INTO scheduled_send (status, scheduled_at, scheduled_tz, origin_kind, anchor_activity_id, origin_links,
		       payload, payload_version, scheduled_by, principal_kind, born_held, updated_at)
		SELECT $2, scheduled_at + i * interval '1 minute', scheduled_tz, origin_kind, anchor_activity_id, origin_links,
		       payload, payload_version, $3, principal_kind, $4, now() - (i / 4) * interval '1 minute'
		  FROM scheduled_send, generate_series(1, $5::int) i WHERE id = $1`, id, status, by, bornHeld, n); err != nil {
		t.Fatalf("copying a scheduled message: %v", err)
	}
}

func (p *preflightEnv) newContact(t *testing.T, name, address string) string {
	t.Helper()
	var contact struct {
		ID string `json:"id"`
	}
	if status := p.Call(t, http.MethodPost, "/v1/contacts", AnyMap{
		"source": "manual", "full_name": name, "emails": []AnyMap{{"email": address}},
	}, nil, &contact); status != http.StatusCreated {
		t.Fatalf("creating %s → %d", name, status)
	}
	return contact.ID
}

func TestAScheduledMessageNamesTheContactsOnItsToLine(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.stakeADeal(t)
	cc, bcc := p.newContact(t, "Copied Colleague", "cc@preflight.test"), p.newContact(t, "Blind Copy", "bcc@preflight.test")
	company := createCompanyReturningID(t, p.AppEnv, map[string]any{"display_name": "Preflight GmbH"})
	linkEdge(t, p.AppEnv, AnyMap{"kind": "employment", "contact_id": p.contactID, "company_id": company, "source": "manual"})
	id := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	// The payload keeps the consent superset, so every address reaches the lookup.
	if _, err := p.Owner.Exec(t.Context(), `UPDATE scheduled_send SET payload = payload || '{
		"recipients": ["Buyer@Preflight.test", "cc@preflight.test", "bcc@preflight.test", "nobody@preflight.test"],
		"cc": ["cc@preflight.test"], "bcc": ["bcc@preflight.test"]}' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}

	named := func(where string, row listedSend) {
		t.Helper()
		if len(row.Named) != 1 || row.Named[0].Address != "Buyer@Preflight.test" || row.Named[0].Contact.ID != p.contactID ||
			row.Named[0].Contact.Name != "Consented Buyer" || row.Named[0].Contact.CompanyName == nil || *row.Named[0].Contact.CompanyName != "Preflight GmbH" {
			t.Errorf("the %s names %+v, want the buyer at Preflight GmbH alone (cc %s, bcc %s)", where, row.Named, cc, bcc)
		}
	}
	named("list", p.listScheduled(t, "")[0])
	var detail listedSend
	mustCall(t, p.AppEnv, http.MethodGet, "/v1/scheduled-sends/"+id.String(), nil, http.StatusOK, &detail)
	named("detail", detail)

	p.assertNamedWithinReach(t, company)

	mustCall(t, p.AppEnv, http.MethodPost, "/v1/scheduled-sends/"+id.String()+"/cancel", nil, http.StatusNoContent, nil)
	named("history", p.scheduledHistory(t, "").Data[0])
	mustCall(t, p.AppEnv, http.MethodDelete, "/v1/contacts/"+p.contactID, nil, http.StatusOK, nil)
	if row := p.listScheduled(t, "")[0]; len(row.Named) != 0 {
		t.Errorf("an archived contact is still named: %+v", row.Named)
	}
}

// assertNamedWithinReach reads the one listed message as its author with less
// and less reach over the buyer and their company.
func (p *preflightEnv) assertNamedWithinReach(t *testing.T, company string) {
	t.Helper()
	store := activities.NewStore(p.DB())
	author, other := uuidOf(t, p.user), ids.NewV7()
	if _, err := p.Owner.Exec(t.Context(), `INSERT INTO app_user (id, email, display_name) VALUES ($1, 'other@preflight.test', 'Other')`, other); err != nil {
		t.Fatal(err)
	}
	read := func(ctx context.Context) (contact, employer bool) {
		t.Helper()
		rows, err := store.ListScheduledSends(ctx, activities.ScheduledSendFilter{})
		if err != nil || len(rows) != 1 {
			t.Fatalf("the author reads %d messages: %v", len(rows), err)
		}
		contacts := activities.ScheduledSendResponse(rows[0]).RecipientContacts
		return contacts != nil, contacts != nil && (*contacts)[0].Contact.CompanyName != nil
	}
	expect := func(ctx context.Context, name string, wantContact, wantEmployer bool) {
		t.Helper()
		if contact, employer := read(ctx); contact != wantContact || employer != wantEmployer {
			t.Errorf("%s: contact named %t, employer named %t; want %t, %t", name, contact, employer, wantContact, wantEmployer)
		}
	}
	expect(p.scheduledReader(t, author, nil, "contact"), "no contact read", false, false)
	expect(p.scheduledReader(t, author, nil, "company"), "no company read", true, false)
	expect(p.scheduledReader(t, author, nil, "relationship"), "no relationship read", true, false)

	// A record capture filed privately is its owner's alone.
	for _, step := range []struct {
		name, table, id           string
		wantContact, wantEmployer bool
	}{
		{"the company is private to a colleague", "company", company, true, false},
		{"the contact is private to a colleague", "contact", p.contactID, false, false},
	} {
		if _, err := p.Owner.Exec(t.Context(), `UPDATE `+step.table+` SET visibility = 'owner', owner_id = $1 WHERE id = $2`, other, step.id); err != nil {
			t.Fatal(err)
		}
		expect(p.scheduledReader(t, author, nil), step.name, step.wantContact, step.wantEmployer)
	}
	for _, table := range []string{"company", "contact"} {
		if _, err := p.Owner.Exec(t.Context(), `UPDATE `+table+` SET visibility = 'workspace', owner_id = $1 WHERE owner_id = $2`, author, other); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTheScheduledListReadsAPageInOneStatement(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	id := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	store := activities.NewStore(p.DB())
	reader := p.scheduledReader(t, uuidOf(t, p.user), nil)
	list := func(ctx context.Context) error {
		rows, err := store.ListScheduledSends(ctx, activities.ScheduledSendFilter{})
		if err == nil && activities.ScheduledSendResponse(rows[0]).RecipientContacts == nil {
			t.Fatal("the row names no contact, so the count leaves the lookup out")
		}
		return err
	}
	history := func(ctx context.Context) error {
		_, _, err := store.ScheduledSendHistory(ctx, nil, nil)
		return err
	}
	for _, copies := range []int{0, 30} {
		p.cloneScheduled(t, id, copies, activities.ScheduledStatusScheduled, p.user, false)
		p.cloneScheduled(t, id, copies, activities.ScheduledStatusCancelled, p.user, false)
		if listed, paged := statementsOf(reader, t, list), statementsOf(reader, t, history); listed != scheduledReadStatements || paged != scheduledReadStatements {
			t.Errorf("with %d copies the list costs %d statements and a history page %d, want %d each", copies, listed, paged, scheduledReadStatements)
		}
	}
}

// statementsOf is the lowest count of three runs. The handle looks up the
// installation again now and then, and one run may pay for that lookup.
func statementsOf(reader context.Context, t *testing.T, read func(context.Context) error) int64 {
	t.Helper()
	var counts []int64
	for range 3 {
		ctx, meter := database.WithStatementMeter(reader)
		if err := read(ctx); err != nil {
			t.Fatal(err)
		}
		counts = append(counts, meter.Cost().Statements)
	}
	return slices.Min(counts)
}

// scheduledReadStatements is one read between the transaction's begin and commit.
const scheduledReadStatements = 3

func TestTheScheduledHistoryPagesFinishedMessagesLastClosedFirst(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	waiting := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	fired := p.scheduleFor(t, clocktest.Now(t).Add(3*time.Hour))
	other := ids.NewV7()
	if _, err := p.Owner.Exec(t.Context(), `INSERT INTO app_user (id, email, display_name) VALUES ($1, 'other@preflight.test', 'Other')`, other); err != nil {
		t.Fatal(err)
	}
	p.cloneScheduled(t, waiting, 200, activities.ScheduledStatusCancelled, p.user, false)
	p.cloneScheduled(t, waiting, 3, activities.ScheduledStatusCancelled, p.user, true)
	p.cloneScheduled(t, waiting, 3, activities.ScheduledStatusCancelled, other.String(), false)
	p.makeDue(t, fired)
	p.fire(t, fired)
	if open := p.listScheduled(t, "?open=true"); len(open) != 2 {
		t.Fatalf("%d open messages, want the waiting one and the one still being delivered", len(open))
	}
	sentCopy := p.releasedActivity(t, fired).String()
	if _, err := p.Owner.Exec(t.Context(), `UPDATE comms_outbound SET status = 'sent', sent_at = now() - interval '25 minutes' WHERE activity_id = $1`, sentCopy); err != nil {
		t.Fatal(err)
	}

	first := p.scheduledHistory(t, "")
	if len(first.Data) != 50 || !first.Page.HasMore || first.Page.NextCursor == nil {
		t.Fatalf("the first page holds %d rows, more %t; want 50 of more", len(first.Data), first.Page.HasMore)
	}
	rows := first.Data
	for page := first; page.Page.HasMore; rows = append(rows, page.Data...) {
		page = p.scheduledHistory(t, "?limit=33&cursor="+url.QueryEscape(*page.Page.NextCursor))
	}
	seen := map[string]bool{}
	sentPlace := -1
	for i, row := range rows {
		if seen[row.ID] {
			t.Fatalf("%s is on two pages", row.ID)
		}
		seen[row.ID] = true
		if i > 0 && row.closed().After(rows[i-1].closed()) {
			t.Fatalf("row %d closed %s, after the row above it (%s)", i, row.closed(), rows[i-1].closed())
		}
		if row.ID == fired.String() {
			sentPlace = i
		}
	}
	if len(rows) != 201 || sentPlace <= 0 || sentPlace >= 200 {
		t.Fatalf("the history holds %d rows with the sent one at %d, want 201 with it among the deleted ones", len(rows), sentPlace)
	}

	p.assertScheduledFilters(t, waiting, fired, sentCopy)
	for _, cursor := range []string{"nonsense", "e30"} {
		if status := p.Call(t, http.MethodGet, "/v1/scheduled-sends/history?cursor="+cursor, nil, nil, nil); status != http.StatusUnprocessableEntity && status != http.StatusBadRequest {
			t.Errorf("cursor %q → %d, want a 4xx refusal", cursor, status)
		}
	}
}

// A message sent anyway was never given a time. Its sender still finds it in
// the history when its delivery gave up and they discarded it.
func TestTheHistoryListsAnUntimedMessageOnlyWhenItsDeliveryGaveUp(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	gaveUp := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	sent := p.scheduleFor(t, clocktest.Now(t).Add(3*time.Hour))
	p.cloneScheduled(t, gaveUp, 1, activities.ScheduledStatusCancelled, p.user, true)
	for id, outcome := range map[ids.UUID]string{
		gaveUp: `status = 'parked', parked_at = now(), reason = 'consent_withdrawn'`,
		sent:   `status = 'sent', sent_at = now()`,
	} {
		p.makeDue(t, id)
		p.fire(t, id)
		if _, err := p.Owner.Exec(t.Context(), `UPDATE comms_outbound SET `+outcome+` WHERE activity_id = $1`, p.releasedActivity(t, id)); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Owner.Exec(t.Context(), `UPDATE scheduled_send SET born_held = true WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
	}
	if rows := p.scheduledHistory(t, "").Data; len(rows) != 0 {
		t.Fatalf("the history lists %+v before the failed message is discarded, want nothing", rows)
	}
	mustCall(t, p.AppEnv, http.MethodPost, "/v1/scheduled-sends/"+gaveUp.String()+"/cancel", nil, http.StatusNoContent, nil)
	rows := p.scheduledHistory(t, "").Data
	if len(rows) != 1 || rows[0].ID != gaveUp.String() || rows[0].Status != activities.ScheduledStatusCancelled {
		t.Fatalf("the history lists %+v, want the discarded message whose delivery gave up and neither other untimed one", rows)
	}
}

// An erasure stops a delivery for good, and nobody can act on it any more.
func TestAPrivacyStoppedMessageMovesFromTheOpenListToTheHistory(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	timed := p.scheduleFor(t, clocktest.Now(t).Add(2*time.Hour))
	untimed := p.scheduleFor(t, clocktest.Now(t).Add(3*time.Hour))
	for _, id := range []ids.UUID{timed, untimed} {
		p.makeDue(t, id)
		p.fire(t, id)
	}
	if _, err := p.Owner.Exec(t.Context(), `UPDATE scheduled_send SET born_held = true WHERE id = $1`, untimed); err != nil {
		t.Fatal(err)
	}
	if open, closed := p.listScheduled(t, "?open=true"), p.scheduledHistory(t, "").Data; len(open) != 2 || len(closed) != 0 {
		t.Fatalf("%d messages are open and %d closed while both are being delivered, want 2 and 0", len(open), len(closed))
	}
	sentCopy := p.releasedActivity(t, timed).String()
	eraser := privacy.NewEraser(compose.InstallationDB(p.Pool)).WithEdgeInvalidator(search.RecomputeEdgesForActivities)
	if err := eraser.EraseContact(p.privacyAdmin(t), uuidOf(t, p.contactID), "art-17"); err != nil {
		t.Fatal(err)
	}
	if row := p.readScheduled(t, timed); row.DeliveryStatus != "privacy_stopped" {
		t.Fatalf("the erasure left the delivery %q, so this proves nothing", row.DeliveryStatus)
	}
	if open := p.listScheduled(t, "?open=true"); len(open) != 0 {
		t.Errorf("the open list still holds %+v", open)
	}
	if closed := p.scheduledHistory(t, "").Data; len(closed) != 1 || closed[0].ID != timed.String() {
		t.Errorf("the history lists %+v, want the message that had a send time", closed)
	}
	if found := p.listScheduled(t, "?activity_id="+sentCopy); len(found) != 1 || found[0].ID != timed.String() {
		t.Errorf("the saved copy leads to %+v, want its message", found)
	}
	if checks := p.sendChecks(t); len(checks) != 0 {
		t.Errorf("the send checks ask about %+v, which will not send", checks)
	}
}

func (p *preflightEnv) assertScheduledFilters(t *testing.T, waiting, fired ids.UUID, sentCopy string) {
	t.Helper()
	idsOf := func(query string) []string {
		t.Helper()
		var out []string
		for _, row := range p.listScheduled(t, query) {
			out = append(out, row.ID)
		}
		return out
	}
	for query, want := range map[string][]string{
		"?open=true":                                    {waiting.String()},
		"?open=true&status=sent":                        nil,
		"?activity_id=" + sentCopy:                      {fired.String()},
		"?activity_id=" + sentCopy + "&open=true":       nil,
		"?activity_id=" + ids.NewV7().String():          nil,
		"?activity_id=" + ids.Nil.String():              nil,
		"?activity_id=" + sentCopy + "&status=sent":     {fired.String()},
		"?activity_id=" + sentCopy + "&status=released": nil,
	} {
		if got := idsOf(query); !slices.Equal(got, want) {
			t.Errorf("%s lists %v, want %v", query, got, want)
		}
	}
	if all, closed := len(idsOf("")), len(idsOf("?open=false")); all != 205 || closed != all {
		t.Errorf("the list holds %d messages and %d with open=false, want all 205", all, closed)
	}
}
