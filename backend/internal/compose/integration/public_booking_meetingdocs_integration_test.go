// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A meeting booked on the public booking page gets the Docs Google attaches to
// its calendar event after the call. A meeting the calendar filed gets them too. The
// booking, its delivery, the calendar sync and the Docs read all run through
// the composed paths; only Google's hosts are fakes.

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/capture/gcal"
	"github.com/margince/margince/backend/internal/modules/capture/gdocs"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	bookedTranscriptFileID = "1BoOkEdTrAnScRiPt0123456789abcdefghij"
	bookedNotesFileID      = "1BoOkEdNoTeS0123456789abcdefghijklmno"
	bookedDocText          = "Summary\nAda will send the offer by Friday.\n"
)

// bookedMeeting is one meeting booked on the host's page and delivered to the
// host's calendar. after is the clock the test reads it on, after the call.
type bookedMeeting struct {
	e          *apptest.AppEnv
	provider   *apptest.BookingProvider
	invitation string
	meeting    ids.UUID
	host       ids.UUID
	start      time.Time
	subject    string
	after      time.Time
}

// bookAndDeliver books a meeting as an anonymous guest and delivers it to the
// host's calendar. The host's company owns example.com, the host's domain.
func bookAndDeliver(t *testing.T) bookedMeeting {
	t.Helper()
	e, provider, deliver := openBookingPage(t)
	return heldBooking(t, e, provider, bookOnPage(t, e, bookingSlug(t, e), deliver))
}

// openBookingPage sets up the host's booking page on the host's Google
// calendar and starts the delivery worker. deliver runs one delivery pass.
func openBookingPage(t *testing.T) (*apptest.AppEnv, *apptest.BookingProvider, func()) {
	t.Helper()
	e, provider := setupBookingProvider(t)
	e.BootstrapWorkspace(t)
	apptest.EnableGoogleBookingPage(t, e)
	claimOwnDomain(t, e, "example.com")
	if err := parkCalendarSyncs(e, clocktest.Now(t)); err != nil {
		t.Fatal(err)
	}
	return e, provider, startMeetingDelivery(t, e, provider)
}

// bookOnPage books the next Monday's ten o'clock on the page with the slug as
// an anonymous guest, delivers it, and answers the invitation's id.
func bookOnPage(t *testing.T, e *apptest.AppEnv, slug string, deliver func()) string {
	t.Helper()
	start := nextMonday().Add(time.Hour)
	booking := AnyMap{
		"start": start, "end": start.Add(30 * time.Minute), "subject": "Intro call",
		"booker":  AnyMap{"name": "Anna Anonymous", "email": "anna@visitor.example"},
		"consent": AnyMap{"policy_version": "2026-01", "wording": "Contact me about this meeting."},
	}
	var booked bookedInvitation
	if status := publicCall(t, e, "POST", "/v1/public/booking/"+slug, booking, nil, &booked); status != http.StatusCreated {
		t.Fatalf("booking → %d", status)
	}
	deliver()
	return booked.Invitation.ID
}

// heldBooking reads the booked meeting and moves it into the past, as the days
// passing would. Notes land only on a meeting that has begun. Its calendar
// event keeps the booked slot.
func heldBooking(t *testing.T, e *apptest.AppEnv, provider *apptest.BookingProvider, invitation string) bookedMeeting {
	t.Helper()
	held := clocktest.Now(t).UTC().Add(-4 * time.Hour).Truncate(time.Minute)
	out := bookedMeeting{e: e, provider: provider, invitation: invitation, start: held, after: held.Add(2 * time.Hour)}
	if err := e.Owner.QueryRow(context.Background(), `
		SELECT a.id, i.host_user_id, coalesce(a.subject, '') FROM activity a JOIN meeting_invitation i ON i.activity_id = a.id
		 WHERE i.activity_id = $1`, invitation).Scan(&out.meeting, &out.host, &out.subject); err != nil {
		t.Fatalf("reading the booked meeting: %v", err)
	}
	if _, err := e.Owner.Exec(context.Background(), `UPDATE activity SET occurred_at = $1 WHERE id = $2`, held, out.meeting); err != nil {
		t.Fatalf("moving the booked meeting into the past: %v", err)
	}
	return out
}

// claimOwnDomain records domain as the installation's own company's, as a human
// confirming it at cold start does. The shipped consumer-mail list holds the
// fixture's example.com, so the admin also takes it off that list.
func claimOwnDomain(t *testing.T, e *apptest.AppEnv, domain string) {
	t.Helper()
	ours := AnyMap{"domain": domain, "kind": "never", "confirm": true}
	if status := e.Call(t, http.MethodPost, "/v1/capture/consumer-mail-domains", ours, nil, nil); status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("keeping %s off the consumer-mail list → %d", domain, status)
	}
	company := ids.NewV7()
	if _, err := e.Owner.Exec(context.Background(), `INSERT INTO company (id, display_name, is_anchor, source, captured_by)
		VALUES ($1, 'Our Company', true, 'manual', 'human:test')`, company); err != nil {
		t.Fatalf("seeding the own company: %v", err)
	}
	if _, err := e.Owner.Exec(context.Background(), `INSERT INTO company_domain (company_id, domain, is_primary, source, captured_by)
		VALUES ($1, $2, true, 'manual', 'human:test')`, company, domain); err != nil {
		t.Fatalf("seeding the own domain: %v", err)
	}
}

// hostCtx acts as the host, as the connect callback does.
func (b bookedMeeting) hostCtx() context.Context {
	return principal.WithCorrelationID(principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + b.host.String(), UserID: b.host, SeatType: principal.SeatFull,
		Scopes:      principal.NewScopeSet(principal.ScopeRead),
		Permissions: principal.Permissions{RowScope: principal.RowScopeAll, Objects: map[string]principal.ObjectGrant{"activity": {Create: true, Read: true}}},
	}), ids.NewV7())
}

// attach makes the delivered event a Meet call carrying the given Docs. It also
// gives the event a title the host typed in Google, which the meeting must not take.
func (b bookedMeeting) attach(t *testing.T, files ...map[string]any) {
	t.Helper()
	b.provider.AmendEvent(t, b.invitation, map[string]any{
		"summary": "Renamed in Google",
		"conferenceData": map[string]any{
			"conferenceSolution": map[string]any{"key": map[string]any{"type": "hangoutsMeet"}},
		},
		"attachments": files,
	})
}

func bookedDriveFile(id, title string) map[string]any {
	return map[string]any{
		"fileId": id, "title": title, "mimeType": "application/vnd.google-apps.document",
		"fileUrl": "https://drive.google.com/open?id=" + id,
	}
}

// syncCalendar runs one capture sync of the host's calendar connection, the one
// the booking page delivered through, after the call.
func (b bookedMeeting) syncCalendar(t *testing.T) {
	t.Helper()
	if err := syncCalendarOf(b.e, b.provider, b.after, b.host, bookingAdminEmail); err != nil {
		t.Fatalf("syncing the host's calendar: %v", err)
	}
}

// syncCalendarOf runs one capture sync of user's Google calendar connection as
// the account's owner reads the calendar, at the time now.
func syncCalendarOf(e *apptest.AppEnv, provider *apptest.BookingProvider, now time.Time, user ids.UUID, account string) error {
	provider.SetCalendar(account)
	defer provider.SetCalendar(bookingAdminEmail)
	registry := compose.NewCaptureRegistry(e.Pool, e.Vault, compose.CaptureConfig{Now: func() time.Time { return now }})
	google := &http.Client{Transport: provider}
	registry.Register(gcal.New(gcal.NewOAuth(gcal.OAuthConfig{ClientID: "calendar-fixture", ClientSecret: "calendar-fixture", HTTPClient: google}), gcal.NewAPI(google, "")))
	var connection ids.UUID
	if err := e.Owner.QueryRow(context.Background(),
		`SELECT id FROM capture_connection WHERE user_id = $1 AND provider = 'gcal'`, user).Scan(&connection); err != nil {
		return fmt.Errorf("reading the calendar connection: %w", err)
	}
	if err := registry.SyncOnce(context.Background(), connection); err != nil {
		return err
	}
	return parkCalendarSyncs(e, now)
}

// parkCalendarSyncs schedules the next background pull of every Google
// calendar a year after from, the frozen time the services read.
// The test worker files an event with a plain sink.
// A pull between a test's own syncs would add a second meeting the product never makes.
func parkCalendarSyncs(e *apptest.AppEnv, from time.Time) error {
	_, err := e.Owner.Exec(context.Background(), `
		INSERT INTO capture_sync_state (connection_id, next_sync_at)
		SELECT id, $1::timestamptz FROM capture_connection WHERE provider = 'gcal'
		ON CONFLICT (connection_id) DO UPDATE SET next_sync_at = EXCLUDED.next_sync_at`, from.AddDate(1, 0, 0))
	if err != nil {
		return fmt.Errorf("parking the background calendar pulls: %w", err)
	}
	return nil
}

// readDocs connects the host's Google Docs on the calendar's account and runs
// one read of the Docs due on the host's meetings.
func (b bookedMeeting) readDocs(t *testing.T) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, map[string]any{
			"access_token": "docs-access", "refresh_token": "docs-refresh", "expires_in": 3599,
			"scope": strings.Join(gdocs.ConsentScopes(), " "),
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, map[string]any{"email": bookingAdminEmail})
	})
	mux.HandleFunc("/v1/documents/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/v1/documents/")
		WriteJSON(w, map[string]any{
			"title": "Intro call - Transcript", "revisionId": "rev-" + id,
			"tabs": []any{map[string]any{"documentTab": map[string]any{"body": map[string]any{"content": []any{
				map[string]any{"paragraph": map[string]any{"elements": []any{
					map[string]any{"textRun": map[string]any{"content": bookedDocText}},
				}}},
			}}}}},
		})
	})
	stub := httptest.NewServer(mux)
	t.Cleanup(stub.Close)
	oauth := gdocs.NewOAuth(gdocs.OAuthConfig{ClientID: "cid", ClientSecret: "sec", TokenURL: stub.URL + "/token"})
	docs := gdocs.New(oauth, gdocs.NewOwner(stub.Client(), stub.URL)).WithDocs(gdocs.NewDocsAPI(stub.Client(), stub.URL))
	registry := compose.NewCaptureRegistry(b.e.Pool, b.e.Vault, compose.CaptureConfig{Now: func() time.Time { return b.after }})
	registry.Register(docs)
	request, err := gdocs.AuthRequestFrom("the-code", "https://app.test/v1/connectors/gdocs/callback")
	if err != nil {
		t.Fatal(err)
	}
	granted, err := docs.Authenticate(context.Background(), request)
	if err != nil {
		t.Fatalf("granting Docs: %v", err)
	}
	connection, err := registry.Connect(b.hostCtx(), "gdocs", granted)
	if err != nil {
		t.Fatalf("connecting Docs: %v", err)
	}
	if err := registry.SyncOnce(context.Background(), connection); err != nil {
		t.Fatalf("reading the Docs: %v", err)
	}
}

func (b bookedMeeting) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := b.e.Owner.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// liveDocLinks counts the meeting's live document links, the rows the Docs
// read starts from.
func (b bookedMeeting) liveDocLinks(t *testing.T) int {
	t.Helper()
	return b.count(t, `SELECT count(*) FROM attachment WHERE entity_type = 'activity' AND entity_id = $1
		AND category = 'link' AND archived_at IS NULL`, b.meeting)
}

// A booked meeting whose event later carries its transcript, or Gemini's
// notes, gets the link and then the transcript, as a calendar meeting does. The
// calendar's own title and start do not replace the booking's.
func TestABookedMeetingGetsTheDocGoogleAttachesToItsEvent(t *testing.T) {
	t.Parallel()
	for name, title := range map[string]string{
		"transcript": "Intro call - Transcript",
		"notes":      "Intro call - 2026/12/14 10:00 UTC - Notes by Gemini",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := bookAndDeliver(t)
			b.attach(t, bookedDriveFile(bookedTranscriptFileID, title))
			b.syncCalendar(t)

			if got := b.liveDocLinks(t); got != 1 {
				t.Fatalf("%d document links on the booked meeting, want 1", got)
			}
			var subject string
			var start time.Time
			if err := b.e.Owner.QueryRow(context.Background(), `SELECT coalesce(subject, ''), occurred_at FROM activity WHERE id = $1`, b.meeting).Scan(&subject, &start); err != nil {
				t.Fatal(err)
			}
			if subject != b.subject || !start.Equal(b.start) {
				t.Errorf("the calendar replay changed the booked meeting to %q at %s, want %q at %s", subject, start, b.subject, b.start)
			}

			b.readDocs(t)
			if got := b.count(t, `SELECT count(*) FROM activity WHERE source_system = 'transcript' AND source_activity_id = $1 AND archived_at IS NULL`, b.meeting); got != 1 {
				t.Errorf("%d transcripts record the booked meeting, want 1", got)
			}
		})
	}
}

// A later sync whose event no longer carries the Doc archives the link, as it
// does on a calendar meeting.
func TestADocDroppedFromABookedMeetingsEventIsArchived(t *testing.T) {
	t.Parallel()
	b := bookAndDeliver(t)
	b.attach(t, bookedDriveFile(bookedNotesFileID, "Intro call - Transcript"))
	b.syncCalendar(t)
	if got := b.liveDocLinks(t); got != 1 {
		t.Fatalf("%d document links before the Doc was dropped, want 1", got)
	}
	b.attach(t)
	b.syncCalendar(t)
	if got := b.liveDocLinks(t); got != 0 {
		t.Errorf("%d live document links after the event dropped the Doc, want 0", got)
	}
}
