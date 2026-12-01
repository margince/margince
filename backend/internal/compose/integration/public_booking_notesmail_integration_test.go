// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A meeting made through the public booking link, as the anonymous booker makes
// it, is the meeting a Gemini notes mail names. The mail is read through the
// composed Gmail capture path, so the meeting carries the audience and
// provenance the booking gave it.

import (
	"context"
	"fmt"
	"mime"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// bookingAdminEmail is the address BootstrapWorkspace gives the host.
const bookingAdminEmail = "ada@example.com"

// notesMailReplay hands the registry one fixed batch of raw mails, parsed as
// the host's mailbox, through the production mail mapping.
type notesMailReplay struct{ raws [][]byte }

func (*notesMailReplay) Descriptor() connector.Descriptor {
	return connector.Descriptor{
		Name: "gmail", Version: "1", Scopes: []principal.Scope{principal.ScopeRead},
		RiskTier: mcp.TierAutoExecute, Produces: []datasource.EntityType{datasource.EntityActivity},
	}
}

func (*notesMailReplay) Authenticate(context.Context, connector.AuthRequest) (connector.Auth, error) {
	return connector.Auth("token"), nil
}

func (m *notesMailReplay) Sync(ctx context.Context, _ connector.Auth, _ connector.Cursor, sink connector.Sink) (connector.Cursor, error) {
	for _, raw := range m.raws {
		msg, err := mailmap.Parse(raw, bookingAdminEmail)
		if err != nil {
			return nil, err
		}
		if _, err := sink.Upsert(ctx, msg.ToRecord("gmail", raw)); err != nil {
			return nil, err
		}
	}
	return connector.Cursor(fmt.Sprintf(`{"email":%q}`, bookingAdminEmail)), nil
}

// AccountLabel is the mailbox address the grant records, which the notes mail's
// direct delivery is judged against.
func (*notesMailReplay) AccountLabel(connector.Auth) (string, error) { return bookingAdminEmail, nil }

func (*notesMailReplay) Normalize(context.Context, connector.RawRecord) ([]connector.NormalizedRecord, error) {
	return nil, connector.ErrSkip
}

func (*notesMailReplay) HealthCheck(context.Context, connector.Auth) error { return nil }

// geminiNotesMailFor is a notes mail as Gmail delivers it: Google's sender and
// Gmail's DMARC pass, the subject encoded as a real mail's is.
func geminiNotesMailFor(msgID, subject string, sent time.Time) []byte {
	return []byte(strings.Join([]string{
		"Authentication-Results: mx.google.com; dmarc=pass header.from=google.com",
		"From: Gemini Notes <gemini-notes@google.com>",
		"To: " + bookingAdminEmail,
		"Subject: " + mime.QEncoding.Encode("utf-8", subject),
		"Date: " + sent.UTC().Format(time.RFC1123Z),
		"Message-ID: <" + msgID + ">",
		"Content-Type: text/plain", "", "Summary\nAda will send the offer by Friday.\n",
	}, "\r\n"))
}

func TestANotesMailInAnyLanguageLandsOnAPublicBookingMeeting(t *testing.T) {
	t.Parallel()
	subjects := map[string]func(title string, day time.Time) string{
		"English": func(title string, day time.Time) string {
			return fmt.Sprintf("Notes: “%s” %s", title, day.Format("Jan 2, 2006"))
		},
		"German": func(title string, day time.Time) string {
			return fmt.Sprintf("Notizen: „%s“ %s", title, day.Format("02.01.2006"))
		},
	}
	for language, subject := range subjects {
		t.Run(language, func(t *testing.T) {
			e := setupBookingApp(t)
			e.BootstrapWorkspace(t)
			apptest.EnableGoogleBookingPage(t, e)
			base := "/v1/public/booking/" + bookingSlug(t, e)
			monday := nextMonday()
			consent := AnyMap{
				"purpose_id": seededTransactionalPurposeID(t, e), "policy_version": "pp-2026-01",
				"wording": "You agree we may contact you about this meeting.",
			}
			booking := AnyMap{
				"start": monday.Add(time.Hour), "end": monday.Add(90 * time.Minute), "subject": "Intro call",
				"booker": AnyMap{"name": "Anna Anonymous", "email": "anna@visitor.example"}, "consent": consent,
			}
			if status := publicCall(t, e, "POST", base, booking, nil, nil); status != 201 {
				t.Fatalf("booking → %d", status)
			}
			var meeting, host ids.UUID
			if err := e.Owner.QueryRow(context.Background(),
				`SELECT a.id, i.host_user_id FROM activity a JOIN meeting_invitation i ON i.activity_id = a.id WHERE a.kind = 'meeting'`).Scan(&meeting, &host); err != nil {
				t.Fatalf("reading the booked meeting: %v", err)
			}
			// A booking names its meeting by the product, so the title is read, not chosen.
			var stored string
			if err := e.Owner.QueryRow(context.Background(), `SELECT coalesce(subject, '') FROM activity WHERE id = $1`, meeting).Scan(&stored); err != nil {
				t.Fatal(err)
			}

			// A booking is for a future slot, and notes land only on a meeting that
			// has begun. So the booked meeting is moved into the past, as the days
			// passing would.
			held := clocktest.Now(t).UTC().Add(-4 * time.Hour).Truncate(time.Minute)
			if _, err := e.Owner.Exec(context.Background(), `UPDATE activity SET occurred_at = $1 WHERE id = $2`, held, meeting); err != nil {
				t.Fatalf("moving the booked meeting into the past: %v", err)
			}
			sent := held.Add(2 * time.Hour)
			registry := compose.NewCaptureRegistry(e.Pool, e.Vault, compose.CaptureConfig{Now: func() time.Time { return sent.Add(time.Hour) }})
			replay := &notesMailReplay{}
			registry.Register(replay)
			ctx := principal.WithCorrelationID(principal.WithActor(context.Background(), principal.Principal{
				Type: principal.PrincipalHuman, ID: "human:" + host.String(), UserID: host, SeatType: principal.SeatFull,
				Scopes:      principal.NewScopeSet(principal.ScopeRead),
				Permissions: principal.Permissions{RowScope: principal.RowScopeAll, Objects: map[string]principal.ObjectGrant{"activity": {Create: true, Read: true}}},
			}), ids.NewV7())
			connection, err := registry.Connect(ctx, "gmail", connector.Auth("refresh"))
			if err != nil {
				t.Fatalf("connecting the mailbox: %v", err)
			}
			replay.raws = [][]byte{geminiNotesMailFor("booked-notes@google.com", subject(stored, held), sent)}
			if err := registry.SyncOnce(context.Background(), connection); err != nil {
				t.Fatalf("syncing the notes mail: %v", err)
			}

			var landed int
			if err := e.Owner.QueryRow(context.Background(), `SELECT count(*) FROM activity
				WHERE source_system = 'transcript' AND source = 'capture' AND starts_with(source_id, 'mail:') AND source_activity_id = $1`, meeting).Scan(&landed); err != nil {
				t.Fatal(err)
			}
			if landed != 1 {
				t.Errorf("%d notes mail transcripts on the booked meeting, want 1", landed)
			}
		})
	}
}
