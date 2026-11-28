// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

// An address that changed hands carries none of its former holder's meetings.
//
// activity_participant.address records what the INVITATION said, and nothing
// rewrites it when a contact_email is archived — so the bare-address arm of the
// met-in-person question would go on reading a meeting the previous holder
// attended as evidence about whoever holds the address now. The consequence is
// a contact minted for a stranger, and — since a meeting is a qualifying event
// on the consent side — a lawful basis to mail them.
//
// Against real Postgres because the whole of the rule is one SQL predicate over
// three tables, and because it has to hold under the same row-scope clause the
// production query carries.

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// recycledAddress is one an employer reassigns — the shape this is about.
const recycledAddress = "first.last@company.example"

// meetingTenureEnv is one workspace and the context capture's own reads run
// under: a connector principal, because that is who is syncing when the ladder
// asks this question.
func meetingTenureEnv(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	appDSN := os.Getenv("MARGINCE_TEST_APP_DSN")
	if appDSN == "" {
		t.Fatal("MARGINCE_TEST_APP_DSN not set — run `make db-up` " +
			"(integration tests fail loudly, they never skip)")
	}
	owner := ownerConn(t)
	ctx := context.Background()
	if err := testdb.EnsureSchema(ctx, owner); err != nil {
		t.Fatal(err)
	}
	ws := ids.NewV7()
	if _, err := owner.Exec(ctx, `INSERT INTO installation_state (key, value) VALUES ('installation_company', jsonb_build_object('id', $1::uuid)) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, ws); err != nil {
		t.Fatalf("seeding workspace: %v", err)
	}
	pool, err := testdb.Pool(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	testdb.AssertPoolsQuiesced(t)
	wsCtx := ctx
	wsCtx = principal.WithActor(wsCtx, principal.Principal{
		Type: principal.PrincipalConnector,
		ID:   "connector:imap",
		Permissions: principal.Permissions{
			RoleKeys: []string{"capture"},
			RowScope: principal.RowScopeAll,
		},
	})
	return principal.WithCorrelationID(withTenant(wsCtx, ws), ids.NewV7()), pool
}

// tenantKey carries the workspace a fixture seeded. The suites that seed one of
// their own per test share a database with many live workspaces, so the fixture
// names its own. Production code never reads it.
type tenantKey struct{}

func withTenant(ctx context.Context, ws ids.UUID) context.Context {
	return context.WithValue(ctx, tenantKey{}, ws)
}

func tenantOf(ctx context.Context, t *testing.T) ids.UUID {
	t.Helper()
	ws, ok := ctx.Value(tenantKey{}).(ids.UUID)
	if !ok {
		t.Fatal("the fixture context names no workspace")
	}
	return ws
}

// seedMeetingWith records one connector-captured meeting the address was
// invited to, at a given age, with no contact behind the participant row —
// which is the state the bare-address arm exists to read.
func seedMeetingWith(ctx context.Context, tx pgx.Tx, address string, ago time.Duration) error {
	return seedMeetingAt(ctx, tx, address, "now() - @age::interval", "instant", ago)
}

// seedDayMeetingWith is seedMeetingWith for a meeting known only by its UTC
// date, daysAgo days before today, stored at that date's noon anchor.
func seedDayMeetingWith(ctx context.Context, tx pgx.Tx, address string, daysAgo int) error {
	return seedMeetingAt(ctx, tx, address,
		"date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' + interval '12 hours' - @age::interval",
		"day", time.Duration(daysAgo)*24*time.Hour)
}

// seedMeetingAt records the meeting at the SQL time at, which may read @age.
func seedMeetingAt(ctx context.Context, tx pgx.Tx, address, at, precision string, ago time.Duration) error {
	ownerID := ids.NewV7()
	if _, err := tx.Exec(ctx, `INSERT INTO app_user (id,email,display_name,status)
 VALUES (@owner,@email,'Meeting Owner','active')`, pgx.NamedArgs{"owner": ownerID, "email": "owner-" + ownerID.String() + "@example.test"}); err != nil {
		return err
	}
	var activityID ids.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO activity (kind, occurred_at, occurred_precision, direction, source, captured_by, counterparty_email)
		VALUES ('meeting', `+at+`, @precision, 'inbound', 'imap', @stamp, @address)
		RETURNING id`, pgx.NamedArgs{
		"address": address, "age": ago.String(), "precision": precision,
		"stamp": "connector:imap:" + ownerID.String(),
	}).Scan(&activityID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO activity_participant (activity_id,address,role,user_id,roster_seats,response)
 VALUES (@activity,@address,'attendee',NULL,ARRAY[@owner::uuid],'accepted'),
 (@activity,@owner_address,'organizer',@owner,ARRAY[@owner::uuid],'accepted')`, pgx.NamedArgs{
		"activity": activityID, "address": address, "owner": ownerID, "owner_address": "owner-" + ownerID.String() + "@example.test"})
	return err
}

// archiveAddressAt retires a contact_email for the address, which is the only
// mark a hand-over leaves.
func archiveAddressAt(ctx context.Context, tx pgx.Tx, address string, ago time.Duration) error {
	var contactID ids.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO contact (full_name, source, captured_by)
		VALUES ('The Former Holder', 'manual', 'human:test') RETURNING id`).Scan(&contactID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO contact_email (contact_id, email, archived_at, source, captured_by)
		VALUES ($1, $2, now() - $3::interval, 'manual', 'human:test')`,
		contactID, address, ago.String())
	return err
}

func TestAMeetingBeforeAnAddressChangedHandsIsNotEvidenceAboutItsNewHolder(t *testing.T) {
	ctx, pool := meetingTenureEnv(t)

	var met bool
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		// The former holder's meeting, then the hand-over: the address is
		// retired AFTER that meeting, so the meeting is not the new holder's.
		if err := seedMeetingWith(ctx, tx, recycledAddress, 60*24*time.Hour); err != nil {
			return err
		}
		if err := archiveAddressAt(ctx, tx, recycledAddress, 30*24*time.Hour); err != nil {
			return err
		}
		var err error
		met, _, err = metInPersonTx(ctx, tx, recycledAddress, ids.NewV7())
		return err
	}); err != nil {
		t.Fatalf("reading whether the workspace has met the address: %v", err)
	}
	if met {
		t.Error("a meeting the FORMER holder attended counted as having met the address's " +
			"new holder — the invitation row is never rewritten when an address is " +
			"retired, so it would mint a contact for a stranger and a basis to mail them")
	}
}

func TestAMeetingAfterAnAddressChangedHandsIsEvidence(t *testing.T) {
	ctx, pool := meetingTenureEnv(t)

	var met bool
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if err := archiveAddressAt(ctx, tx, recycledAddress, 60*24*time.Hour); err != nil {
			return err
		}
		if err := seedMeetingWith(ctx, tx, recycledAddress, 30*24*time.Hour); err != nil {
			return err
		}
		var err error
		met, _, err = metInPersonTx(ctx, tx, recycledAddress, ids.NewV7())
		return err
	}); err != nil {
		t.Fatalf("reading whether the workspace has met the address: %v", err)
	}
	if !met {
		t.Error("a meeting held AFTER the address changed hands was refused as evidence — " +
			"the bound is the hand-over, not the existence of one")
	}
}

// The control. The bound must narrow the arm for a recycled address and for
// nothing else: without this, dropping the bare-address arm altogether would
// pass the case above and silently end the only path by which a guest with no
// record yet becomes a contact.
func TestAMeetingWithAnAddressThatNeverChangedHandsIsStillEvidence(t *testing.T) {
	ctx, pool := meetingTenureEnv(t)

	var met bool
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if err := seedMeetingWith(ctx, tx, "steady@company.example", 30*24*time.Hour); err != nil {
			return err
		}
		var err error
		met, _, err = metInPersonTx(ctx, tx, "steady@company.example", ids.NewV7())
		return err
	}); err != nil {
		t.Fatalf("reading whether the workspace has met the address: %v", err)
	}
	if !met {
		t.Error("a meeting with an address nobody ever retired was refused as evidence — " +
			"the tenure bound has narrowed the arm to nothing")
	}
}

// A captured meeting is evidence only once its time has passed. A booking still
// in the diary mints no contact and lifts no suppression; the same meeting
// counts once it is over.
func TestAMeetingStillInTheDiaryIsNotEvidenceUntilItsTimePasses(t *testing.T) {
	ctx, pool := meetingTenureEnv(t)

	for name, tc := range map[string]struct {
		address string
		ago     time.Duration
		want    bool
	}{
		"booked for next week": {"ahead@company.example", -7 * 24 * time.Hour, false},
		"held an hour ago":     {"behind@company.example", time.Hour, true},
	} {
		var met bool
		if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
			if err := seedMeetingWith(ctx, tx, tc.address, tc.ago); err != nil {
				return err
			}
			var err error
			met, _, err = metInPersonTx(ctx, tx, tc.address, ids.NewV7())
			return err
		}); err != nil {
			t.Fatalf("%s: reading whether the workspace has met the address: %v", name, err)
		}
		if met != tc.want {
			t.Errorf("a captured meeting %s counted as met: %v, want %v", name, met, tc.want)
		}
	}
}

// A captured meeting known only by today's date has not taken place until the
// date ends. Yesterday's has.
func TestADayMeetingDatedTodayIsNotEvidenceUntilItsDateEnds(t *testing.T) {
	ctx, pool := meetingTenureEnv(t)

	for name, tc := range map[string]struct {
		address string
		daysAgo int
		want    bool
	}{
		"dated today":     {"today@company.example", 0, false},
		"dated yesterday": {"yesterday@company.example", 1, true},
	} {
		var met bool
		if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
			if err := seedDayMeetingWith(ctx, tx, tc.address, tc.daysAgo); err != nil {
				return err
			}
			var err error
			met, _, err = metInPersonTx(ctx, tx, tc.address, ids.NewV7())
			return err
		}); err != nil {
			t.Fatalf("%s: reading whether the workspace has met the address: %v", name, err)
		}
		if met != tc.want {
			t.Errorf("a day meeting %s counted as met: %v, want %v", name, met, tc.want)
		}
	}
}

// A row a member relinked names the contact the member chose, not one the
// calendar listed. The same row is evidence while the calendar named that
// contact, and stops being evidence once relinked_at marks it as the member's.
// The columns set here are the ones the activities relink writes.
func TestARelinkedGuestIsNoEvidenceOfMeetingTheContactItNowNames(t *testing.T) {
	ctx, pool := meetingTenureEnv(t)

	// Each case seeds its own meeting, guest and contact under a fresh name.
	// Neither the other case nor an earlier run can then answer for it.
	read := func(name string, relinked bool) bool {
		t.Helper()
		run := ids.NewV7().String()
		guest, judged := "guest-"+name+"-"+run+"@partner.example", "judged-"+name+"-"+run+"@chosen.example"
		var met bool
		if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
			if err := seedMeetingWith(ctx, tx, guest, 30*24*time.Hour); err != nil {
				return err
			}
			var contactID ids.UUID
			if err := tx.QueryRow(ctx, `INSERT INTO contact (full_name, source, captured_by)
 VALUES ('The Chosen Contact', 'manual', 'human:test') RETURNING id`).Scan(&contactID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO contact_email (contact_id, email, source, captured_by)
 VALUES ($1, $2, 'manual', 'human:test')`, contactID, judged); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE activity_participant SET contact_id = $1,
 relinked_at = CASE WHEN $2 THEN now() END
 WHERE address = $3`, contactID, relinked, guest); err != nil {
				return err
			}
			var err error
			met, _, err = metInPersonTx(ctx, tx, judged, ids.NewV7())
			return err
		}); err != nil {
			t.Fatalf("reading whether the workspace has met %s: %v", judged, err)
		}
		return met
	}

	if !read("calendar", false) {
		t.Fatal("a calendar row naming the contact is not evidence; the relinked case below would prove nothing")
	}
	if read("relinked", true) {
		t.Error("a row a member relinked counts as meeting the contact the member chose")
	}
}
