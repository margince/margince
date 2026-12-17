// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture/gcal"
	"github.com/margince/margince/backend/internal/modules/capture/gmail"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	guestColleagueA = "dana@myco.example"
	guestColleagueB = "eli@myco.example"
	guestKnown      = "known@client-co.example"
	guestLater      = "later@client-co.example"
	guestUnread     = "unread@client-co.example"
	guestOptional   = "optional@client-co.example"
	guestAddedLater = "added@client-co.example"
	guestRoom       = "room-4@resource.calendar.google.com"
)

// calendarFeed is a stubbed Google Calendar whose event list a test may change
// between syncs, as an organizer editing the guest list does.
type calendarFeed struct {
	mu    sync.Mutex
	items []map[string]any
}

func (f *calendarFeed) set(items ...map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.items = items
}

func (f *calendarFeed) serve(t *testing.T, owner string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		integration.WriteJSON(w, map[string]any{"access_token": "access-tok", "refresh_token": "refresh-tok", "expires_in": 3599})
	})
	mux.HandleFunc("/calendars/primary", func(w http.ResponseWriter, _ *http.Request) {
		integration.WriteJSON(w, map[string]any{"id": owner})
	})
	mux.HandleFunc("/calendars/primary/events", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		integration.WriteJSON(w, map[string]any{"items": f.items, "nextSyncToken": "synctok"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// connectFeed connects the owner's calendar over the production registry and
// answers a sync of it.
func connectFeed(t *testing.T, env captureEnv, feed *calendarFeed) func() {
	t.Helper()
	return connectFeedAs(t, env, feed, captureOwner)
}

// connectFeedAs is connectFeed for a calendar on the account owner.
func connectFeedAs(t *testing.T, env captureEnv, feed *calendarFeed, owner string) func() {
	t.Helper()
	return connectFeedWith(t, env, feed, owner, func(c *gcal.Connector) *gcal.Connector { return c })
}

// connectFeedAt is connectFeed with the connector's clock fixed at now, for a
// test about the capture horizon the connector dates from it.
func connectFeedAt(t *testing.T, env captureEnv, feed *calendarFeed, now time.Time) func() {
	t.Helper()
	return connectFeedWith(t, env, feed, captureOwner, func(c *gcal.Connector) *gcal.Connector {
		return c.WithClock(func() time.Time { return now })
	})
}

func connectFeedWith(
	t *testing.T, env captureEnv, feed *calendarFeed, owner string, configure func(*gcal.Connector) *gcal.Connector,
) func() {
	t.Helper()
	stub := feed.serve(t, owner)
	oauth := gmail.NewOAuth(gmail.OAuthConfig{ClientID: "cid", ClientSecret: "sec", TokenURL: stub.URL + "/token"})
	api := gcal.NewAPI(stub.Client(), stub.URL)
	env.registry.Register(configure(gcal.New(oauth, api)))
	authReq, err := gcal.AuthRequestFrom("the-code", "https://app.test/v1/connectors/gcal/callback")
	if err != nil {
		t.Fatal(err)
	}
	granted, err := gcal.New(oauth, api).Authenticate(context.Background(), authReq)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	connID, err := env.registry.Connect(humanWithScopes(env.e, env.e.Rep1, []principal.Scope{principal.ScopeRead}), "gcal", granted)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	return func() {
		t.Helper()
		if err := env.registry.SyncOnce(context.Background(), connID); err != nil {
			t.Fatalf("SyncOnce: %v", err)
		}
	}
}

func seatFor(t *testing.T, e *testworkspace.TwoTeams, address string) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	if _, err := e.Owner.Exec(context.Background(),
		`INSERT INTO app_user (id, email, display_name) VALUES ($1, $2, 'Colleague')`, id, address); err != nil {
		t.Fatal(err)
	}
	return id
}

func ensureGuestContact(t *testing.T, e *testworkspace.TwoTeams, address string) ids.ContactID {
	t.Helper()
	contact, err := contacts.NewStore(e.DB()).WithSenderStamp(activities.StampProvenSendersTx).EnsureContactByEmail(contactCreator(e), "", address, "manual", storekit.RefuseErased)
	if err != nil {
		t.Fatalf("creating the contact %s: %v", address, err)
	}
	return ids.From[ids.ContactKind](contact)
}

// guestList is the invitation the organizer sends: two colleagues, four outside
// guests in every answer state, and a booked room.
func guestList(extra ...map[string]any) []map[string]any {
	optional := guestEntry(guestOptional, "needsAction")
	optional["optional"] = true
	list := []map[string]any{
		ownerEntry("accepted"),
		guestEntry(guestColleagueA, "accepted"),
		guestEntry(guestColleagueB, "tentative"),
		guestEntry(guestKnown, "accepted"),
		guestEntry(guestLater, "declined"),
		guestEntry(guestUnread, "needsAction"),
		optional,
		{"email": guestRoom, "resource": true, "responseStatus": "accepted"},
	}
	return append(list, extra...)
}

type guestRow struct {
	userID, contactID *ids.UUID
}

// guestRows answers each address's participant rows on one meeting, with the
// seat or contact each resolved to.
func guestRows(t *testing.T, e *testworkspace.TwoTeams, meeting ids.UUID) map[string][]guestRow {
	t.Helper()
	out := map[string][]guestRow{}
	err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `
			SELECT coalesce(ap.address, u.email), ap.user_id, ap.contact_id
			  FROM activity_participant ap LEFT JOIN app_user u ON u.id = ap.user_id
			 WHERE ap.activity_id = $1 AND ap.role IN ('organizer', 'attendee')`, meeting)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var address string
			var row guestRow
			if err := rows.Scan(&address, &row.userID, &row.contactID); err != nil {
				return err
			}
			out[address] = append(out[address], row)
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func meetingLinkedTo(t *testing.T, e *testworkspace.TwoTeams, meeting ids.UUID, contact ids.ContactID) bool {
	t.Helper()
	return countRows(t, e, `SELECT count(*) FROM activity_link WHERE activity_id = '`+meeting.String()+
		`' AND contact_id = '`+contact.String()+`'`) == 1
}

// gcalMeeting is the meeting captured from the event every test here calls "review".
func gcalMeeting(t *testing.T, e *testworkspace.TwoTeams) ids.UUID {
	t.Helper()
	var id ids.UUID
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			`SELECT id FROM activity WHERE source_system = 'gcal' AND source_id = 'review'`).Scan(&id)
	}); err != nil {
		t.Fatalf("no gcal meeting with source_id 'review' was captured: %v", err)
	}
	return id
}

// Every human on an ordinary invitation is on the meeting, whatever they
// answered and whether or not they are a contact yet. A room is not a guest.
func TestEveryGuestOnAnInvitationIsOnTheMeeting(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	colleagueA, colleagueB := seatFor(t, e, guestColleagueA), seatFor(t, e, guestColleagueB)
	known := ensureGuestContact(t, e, guestKnown)
	feed := &calendarFeed{}
	feed.set(lateGuestEvent("review", "confirmed", captureNow.AddDate(0, 0, -3), guestColleagueA, guestList()...))
	sync := connectFeed(t, env, feed)

	sync()
	meeting := gcalMeeting(t, e)
	rows := guestRows(t, e, meeting)
	for address, seat := range map[string]ids.UUID{guestColleagueA: colleagueA, guestColleagueB: colleagueB} {
		if len(rows[address]) != 1 || rows[address][0].userID == nil || *rows[address][0].userID != seat {
			t.Errorf("colleague %s: rows %+v, want one naming their seat", address, rows[address])
		}
	}
	for _, address := range []string{guestLater} {
		if len(rows[address]) != 1 || rows[address][0].contactID != nil || rows[address][0].userID != nil {
			t.Errorf("outside guest %s: rows %+v, want one by address", address, rows[address])
		}
	}
	for _, address := range []string{guestUnread, guestOptional} {
		if len(rows[address]) != 1 || rows[address][0].contactID == nil || rows[address][0].userID != nil {
			t.Fatalf("eligible guest %s: rows %+v, want one contact", address, rows[address])
		}
		if !meetingLinkedTo(t, e, meeting, ids.From[ids.ContactKind](*rows[address][0].contactID)) {
			t.Errorf("meeting is not filed under eligible guest %s", address)
		}
	}
	if len(rows[guestKnown]) != 1 || rows[guestKnown][0].contactID == nil || *rows[guestKnown][0].contactID != known.UUID {
		t.Errorf("the guest who is a contact: rows %+v, want one naming the contact", rows[guestKnown])
	}
	if !meetingLinkedTo(t, e, meeting, known) {
		t.Error("the meeting is not filed under the guest who is a contact")
	}
	if len(rows[guestRoom]) != 0 {
		t.Errorf("the booked room is on the meeting as %+v", rows[guestRoom])
	}
	read, err := activities.NewStore(e.DB()).GetActivity(importerCtx(e), ids.From[ids.ActivityKind](meeting), storekit.LiveOnly)
	if err != nil {
		t.Fatalf("reading the meeting: %v", err)
	}
	var shown []string
	for _, guest := range deref(read.Guests) {
		shown = append(shown, deref1(guest.Address))
	}
	if want := []string{guestLater}; !slices.Equal(shown, want) {
		t.Errorf("the meeting shows the guests %v, want the outside guests who are not contacts %v", shown, want)
	}

	later := ensureGuestContact(t, e, guestLater)
	store := contacts.NewStore(e.DB()).WithSenderStamp(activities.StampProvenSendersTx)
	if _, err := store.RepairContactCohort(contactCreator(e), later); err != nil {
		t.Fatal(err)
	}
	if !meetingLinkedTo(t, e, meeting, later) {
		t.Error("the meeting is not filed under the guest who became a contact after it")
	}
}

// A link a member moved off a guest outlives the organiser dropping that
// guest. A roster never retires a row a member relinked, so the next sync
// cannot undo what the member chose.
func TestTheRosterDoesNotRetireALinkAMemberMoved(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	seatFor(t, e, guestColleagueA)
	ensureGuestContact(t, e, guestKnown)
	feed := &calendarFeed{}
	start := captureNow.AddDate(0, 0, -3)
	feed.set(lateGuestEvent("review", "confirmed", start, guestColleagueA, guestList()...))
	sync := connectFeed(t, env, feed)
	sync()
	meeting := gcalMeeting(t, e)

	// Read the row while the roster still lists the guest, so a later zero is
	// the retirement and not a fixture that seeded nothing.
	if got := len(guestRows(t, e, meeting)[guestKnown]); got != 1 {
		t.Fatalf("the guest holds %d rows before the move, want 1", got)
	}

	elsewhere := ensureGuestContact(t, e, "elsewhere@other-co.example")
	if _, err := activities.NewStore(e.DB()).RelinkActivity(importerCtx(e),
		ids.From[ids.ActivityKind](meeting), activities.RelinkActivityInput{
			EntityType: "contact", EntityID: elsewhere.UUID, ReplaceExistingOfType: true,
		}); err != nil {
		t.Fatalf("moving the meeting off the known guest: %v", err)
	}

	feed.set(lateGuestEvent("review", "confirmed", start, guestColleagueA, rosterWithout(guestKnown)...))
	sync()

	if got := len(guestRows(t, e, meeting)[guestKnown]); got != 1 {
		t.Errorf("the moved row holds %d rows once the organiser dropped the guest, want 1", got)
	}
}

// A link a member moved still follows the guest's answer on the calendar. The
// move keeps the row out of the roster's reach, not out of its answers.
func TestAMovedLinkStillTakesTheGuestsAnswer(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	seatFor(t, e, guestColleagueA)
	ensureGuestContact(t, e, guestKnown)
	feed := &calendarFeed{}
	start := captureNow.AddDate(0, 0, -3)
	feed.set(lateGuestEvent("review", "confirmed", start, guestColleagueA, guestList()...))
	sync := connectFeed(t, env, feed)
	sync()
	meeting := gcalMeeting(t, e)
	if rows := answeredRows(t, e, meeting)[guestKnown]; len(rows) != 1 || rows[0].response == nil || *rows[0].response != "accepted" {
		t.Fatalf("the guest's row before the move: %+v, want one that accepted", rows)
	}

	elsewhere := ensureGuestContact(t, e, "elsewhere@other-co.example")
	if _, err := activities.NewStore(e.DB()).RelinkActivity(importerCtx(e),
		ids.From[ids.ActivityKind](meeting), activities.RelinkActivityInput{
			EntityType: "contact", EntityID: elsewhere.UUID, ReplaceExistingOfType: true,
		}); err != nil {
		t.Fatalf("moving the meeting off the known guest: %v", err)
	}
	answers := guestList()
	for _, guest := range answers {
		if guest["email"] == guestKnown {
			guest["responseStatus"] = "tentative"
		}
	}
	feed.set(lateGuestEvent("review", "confirmed", start, guestColleagueA, answers...))
	sync()

	rows := answeredRows(t, e, meeting)[guestKnown]
	if len(rows) != 1 || rows[0].contactID == nil || *rows[0].contactID != elsewhere.UUID {
		t.Fatalf("the guest's rows after the sync: %+v, want the one moved to the other contact", rows)
	}
	if rows[0].response == nil || *rows[0].response != "tentative" {
		t.Errorf("the moved row after the guest changed their answer: %v, want tentative", rows[0].response)
	}
}

// rosterWithout is the standard roster less one address, which is how an
// organiser dropping a guest reaches the sync.
func rosterWithout(address string) []map[string]any {
	return slices.DeleteFunc(guestList(), func(g map[string]any) bool {
		return g["email"] == address
	})
}

// A guest the organizer adds after the first sync joins the meeting once, and
// a sync that finds no change adds nothing. A guest already on the meeting keeps
// one row, and a link a member moved away stays moved.
func TestAGuestAddedToAnEventJoinsTheMeetingOnce(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	seatFor(t, e, guestColleagueA)
	known := ensureGuestContact(t, e, guestKnown)
	feed := &calendarFeed{}
	start := captureNow.AddDate(0, 0, -3)
	feed.set(lateGuestEvent("review", "confirmed", start, guestColleagueA, guestList()...))
	sync := connectFeed(t, env, feed)
	sync()
	meeting := gcalMeeting(t, e)
	added := ensureGuestContact(t, e, guestAddedLater)
	ensureGuestContact(t, e, guestUnread)
	elsewhere := ensureGuestContact(t, e, "elsewhere@other-co.example")
	if _, err := activities.NewStore(e.DB()).RelinkActivity(importerCtx(e), ids.From[ids.ActivityKind](meeting),
		activities.RelinkActivityInput{EntityType: "contact", EntityID: elsewhere.UUID, ReplaceExistingOfType: true}); err != nil {
		t.Fatalf("moving the meeting off the known guest: %v", err)
	}

	feed.set(lateGuestEvent("review", "confirmed", start, guestColleagueA, guestList(guestEntry(guestAddedLater, "needsAction"))...))
	sync()
	sync()

	rows := guestRows(t, e, meeting)
	if len(rows[guestAddedLater]) != 1 || rows[guestAddedLater][0].contactID == nil {
		t.Fatalf("the added guest: rows %+v, want one naming their contact", rows[guestAddedLater])
	}
	for _, address := range []string{guestKnown, guestLater, guestUnread, guestOptional} {
		if len(rows[address]) != 1 {
			t.Errorf("guest %s holds %d rows after the update, want 1", address, len(rows[address]))
		}
	}
	if !meetingLinkedTo(t, e, meeting, added) {
		t.Error("the meeting is not filed under the guest added later")
	}
	if meetingLinkedTo(t, e, meeting, known) {
		t.Error("the update filed the meeting again under a guest a member had moved it off")
	}
	if got := countRows(t, e, `SELECT count(*) FROM audit_log WHERE entity_id = '`+meeting.String()+
		`' AND action = 'update' AND after ? 'guests_added'`); got != 1 {
		t.Errorf("%d audit rows record the added guest, want 1", got)
	}
	if got := countRows(t, e, `SELECT count(*) FROM activity WHERE source_system = 'gcal'`); got != 1 {
		t.Errorf("%d meetings after the update, want the one", got)
	}
}

// An event that resolves onto a meeting an import filed brings its guests to
// that meeting. The import named one contact; the calendar names everybody.
func TestACalendarEventMatchedOntoAnImportBringsItsGuests(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	colleague := seatFor(t, e, guestColleagueA)
	known := ensureGuestContact(t, e, guestKnown)
	start := captureNow.AddDate(0, 0, -3).Truncate(time.Hour)
	imported := importMeetingFor(t, e, known, "review@google.com", start)
	feed := &calendarFeed{}
	feed.set(lateGuestEvent("review", "confirmed", start, guestColleagueA, guestList()...))
	sync := connectFeed(t, env, feed)

	sync()

	if got := countRows(t, e, `SELECT count(*) FROM activity WHERE source_system = 'gcal'`); got != 0 {
		t.Fatalf("%d meetings under the calendar's own key, want the event matched onto the import", got)
	}
	rows := guestRows(t, e, imported)
	if len(rows[guestColleagueA]) != 1 || rows[guestColleagueA][0].userID == nil || *rows[guestColleagueA][0].userID != colleague {
		t.Errorf("colleague on the imported meeting: rows %+v, want their seat", rows[guestColleagueA])
	}
	for _, address := range []string{guestLater, guestUnread, guestOptional} {
		if len(rows[address]) != 1 {
			t.Errorf("outside guest %s holds %d rows on the imported meeting, want 1", address, len(rows[address]))
		}
	}
	if len(rows[guestRoom]) != 0 {
		t.Errorf("the booked room is on the imported meeting as %+v", rows[guestRoom])
	}
	sync()
	if again := guestRows(t, e, imported); len(again[guestUnread]) != 1 || len(again[guestKnown]) != 1 {
		t.Errorf("a second sync changed the guests: %+v", again)
	}
}

// importMeetingFor files a meeting through the import door, as another CRM's
// export states it: one contact, and the calendar's identity for the meeting.
func importMeetingFor(t *testing.T, e *testworkspace.TwoTeams, contact ids.ContactID, uid string, start time.Time) ids.UUID {
	t.Helper()
	return importMeetingUnder(t, e, e.Rep1, "meeting-1", contact, uid, start)
}

// importMeetingUnder is importMeetingFor by the importer seat, under the
// export's own record id.
func importMeetingUnder(
	t *testing.T, e *testworkspace.TwoTeams, importer ids.UUID, sourceID string, contact ids.ContactID, uid string, start time.Time,
) ids.UUID {
	t.Helper()
	instance := start.UTC().Format(time.RFC3339)
	system, subject := "hubspot", "Quarterly review"
	req := crmcontracts.CreateActivityRequest{
		Kind:         crmcontracts.CreateActivityRequestKindCreateActivityRequestKindMeeting,
		Subject:      &subject,
		OccurredAt:   &start,
		SourceSystem: &system,
		SourceId:     &sourceID,
		Source:       "import",
		IcalUid:      &uid,
		IcalInstance: &instance,
	}
	// The link list is an anonymous contract struct, so it is filled the way a client sends it.
	if err := json.Unmarshal([]byte(`[{"entity_type":"contact","entity_id":"`+contact.String()+`"}]`), &req.Links); err != nil {
		t.Fatal(err)
	}
	in, err := activities.LogActivityInputFrom(req)
	if err != nil {
		t.Fatalf("mapping the import: %v", err)
	}
	created, _, err := activities.NewStore(e.DB()).LogActivity(importerCtxFor(e, importer), in)
	if err != nil {
		t.Fatalf("importing the meeting: %v", err)
	}
	return ids.UUID(created.Id)
}

func importerCtx(e *testworkspace.TwoTeams) context.Context {
	return importerCtxFor(e, e.Rep1)
}

func importerCtxFor(e *testworkspace.TwoTeams, seat ids.UUID) context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + seat.String(), UserID: seat, OnBehalfOf: seat, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			Objects: map[string]principal.ObjectGrant{
				"activity": {Create: true, Read: true, Update: true},
				"contact":  {Create: true, Read: true, Update: true},
			},
			RowScope: principal.RowScopeAll,
		},
	})
}

func deref[T any](list *[]T) []T {
	if list == nil {
		return nil
	}
	return *list
}

func deref1(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// guestReaderCtx is a seat reading activities, and contacts unless told not to.
func guestReaderCtx(e *testworkspace.TwoTeams, seat ids.UUID, readsContacts bool) context.Context {
	objects := map[string]principal.ObjectGrant{"activity": {Read: true}}
	if readsContacts {
		objects["contact"] = principal.ObjectGrant{Read: true}
	}
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + seat.String(), UserID: seat, OnBehalfOf: seat,
		Permissions: principal.Permissions{
			Objects:  objects,
			RowScope: principal.RowScopeAll,
		},
	})
}

func seatReads(t *testing.T, e *testworkspace.TwoTeams, seat, meeting ids.UUID) bool {
	t.Helper()
	_, err := activities.NewStore(e.DB()).GetActivityContent(guestReaderCtx(e, seat, true),
		ids.From[ids.ActivityKind](meeting), storekit.LiveOnly)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false
	}
	if err != nil {
		t.Fatalf("reading the meeting as %s: %v", seat, err)
	}
	return true
}

// A colleague who declined is on the meeting by address, and reads nothing.
func TestADeclinedColleagueIsShownAndGrantedNothing(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	declined := seatFor(t, e, guestColleagueA)
	feed := &calendarFeed{}
	feed.set(lateGuestEvent("review", "confirmed", captureNow.AddDate(0, 0, -3), guestUnread,
		ownerEntry("accepted"), guestEntry(guestColleagueA, "declined"), guestEntry(guestUnread, "accepted")))
	connectFeed(t, env, feed)()
	meeting := gcalMeeting(t, e)

	rows := guestRows(t, e, meeting)
	if len(rows[guestColleagueA]) != 1 || rows[guestColleagueA][0].userID != nil {
		t.Errorf("the declined colleague: rows %+v, want one by address alone", rows[guestColleagueA])
	}
	if seatReads(t, e, declined, meeting) {
		t.Error("a colleague who declined reads the meeting")
	}
}

// A colleague the organizer takes off the event loses what the roster gave them.
func TestAColleagueRemovedFromTheEventLosesTheMeeting(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	colleague := seatFor(t, e, guestColleagueA)
	feed := &calendarFeed{}
	start := captureNow.AddDate(0, 0, -3)
	feed.set(lateGuestEvent("review", "confirmed", start, guestUnread,
		ownerEntry("accepted"), guestEntry(guestColleagueA, "accepted"), guestEntry(guestUnread, "accepted")))
	sync := connectFeed(t, env, feed)
	sync()
	meeting := gcalMeeting(t, e)
	if !seatReads(t, e, colleague, meeting) {
		t.Fatal("the invited colleague cannot read the meeting")
	}

	feed.set(lateGuestEvent("review", "confirmed", start, guestUnread, ownerEntry("accepted"), guestEntry(guestUnread, "accepted")))
	sync()

	if rows := guestRows(t, e, meeting); len(rows[guestColleagueA]) != 0 {
		t.Errorf("the removed colleague still holds %+v", rows[guestColleagueA])
	}
	if seatReads(t, e, colleague, meeting) {
		t.Error("a colleague taken off the event still reads the meeting")
	}
	if rows := guestRows(t, e, meeting); len(rows[guestUnread]) != 1 || len(rows[captureOwner]) != 1 {
		t.Errorf("the update took off guests it still lists: %+v", rows)
	}
}

// A member's narrowing of the audience wins over a colleague the calendar adds.
func TestAMembersNarrowingWinsOverALaterColleague(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	colleague := seatFor(t, e, guestColleagueA)
	known := ensureGuestContact(t, e, guestKnown)
	start := captureNow.AddDate(0, 0, -3).Truncate(time.Hour)
	imported := importMeetingFor(t, e, known, "review@google.com", start)
	if _, err := activities.NewStore(e.DB()).SetAudience(importerCtx(e), ids.From[ids.ActivityKind](imported),
		activities.SetAudienceInput{Audience: "selected", Members: []activities.AudienceMember{{SubjectType: "user", SubjectID: e.Rep1}}}); err != nil {
		t.Fatalf("narrowing the meeting: %v", err)
	}
	feed := &calendarFeed{}
	feed.set(lateGuestEvent("review", "confirmed", start, guestKnown, guestList()...))
	connectFeed(t, env, feed)()

	rows := guestRows(t, e, imported)
	if len(rows[guestColleagueA]) != 1 || rows[guestColleagueA][0].userID != nil {
		t.Errorf("the colleague added after the narrowing: rows %+v, want one by address alone", rows[guestColleagueA])
	}
	if seatReads(t, e, colleague, imported) {
		t.Error("the calendar opened a meeting a member had narrowed")
	}
}

// A guest's contact the reader cannot see, or one past the link ceiling, is
// still on the meeting's guest list.
func TestAGuestNoVisibleLinkShowsIsStillListed(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	e := env.e
	var guests []map[string]any
	guests = append(guests, ownerEntry("accepted"))
	for i := range 26 {
		address := fmt.Sprintf("guest%02d@client-co.example", i)
		ensureGuestContact(t, e, address)
		guests = append(guests, guestEntry(address, "accepted"))
	}
	feed := &calendarFeed{}
	feed.set(lateGuestEvent("review", "confirmed", captureNow.AddDate(0, 0, -3), "guest00@client-co.example", guests...))
	connectFeed(t, env, feed)()
	meeting := gcalMeeting(t, e)
	store := activities.NewStore(e.DB())
	// The contacts a mailbox sync invents stay their capturing seat's alone.
	if _, err := e.Owner.Exec(context.Background(),
		`UPDATE contact SET visibility = 'owner', owner_id = $1 WHERE id IN (SELECT contact_id FROM contact_email WHERE email LIKE 'guest%' AND email <> 'guest00@client-co.example')`,
		e.Rep1); err != nil {
		t.Fatal(err)
	}

	all, err := store.GetActivity(guestReaderCtx(e, e.Rep1, true), ids.From[ids.ActivityKind](meeting), storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	if links, listed := len(deref(all.Links)), deref(all.Guests); links+len(listed) != 26 {
		t.Errorf("%d links and %d listed guests, want all 26 contacts shown once", links, len(listed))
	} else {
		for _, guest := range listed {
			if guest.ContactId == nil {
				t.Errorf("a contact past the link ceiling is listed without its contact: %+v", guest)
			}
		}
	}

	own, err := store.GetActivity(guestReaderCtx(e, e.Rep3, true), ids.From[ids.ActivityKind](meeting), storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	if listed := deref(own.Guests); len(listed) != 25 {
		t.Errorf("a reader who may see one of the contacts is shown %d guests, want the other 25", len(listed))
	} else if listed[0].ContactId != nil || deref1(listed[0].Address) == "" {
		t.Errorf("a contact the reader may not see is shown as %+v, want the invitation's address alone", listed[0])
	}
}
