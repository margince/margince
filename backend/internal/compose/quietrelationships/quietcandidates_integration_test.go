// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package quietrelationships

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// quietCandidates reads the candidates as one reader, through the given read.
func quietCandidates(t *testing.T, e *integration.Env, read search.QuietRead) []ids.UUID {
	t.Helper()
	reader := e.As(e.Rep1, nil, integration.AdminPerms)
	var got []ids.UUID
	if err := database.WithTx(reader, e.Pool, func(tx pgx.Tx) error {
		quiet, err := search.QuietContacts(reader, tx, read)
		for _, c := range quiet {
			got = append(got, c.Edge.ContactID)
		}
		return err
	}); err != nil {
		t.Fatalf("reading the quiet candidates: %v", err)
	}
	return got
}

// The limit keeps the strongest quiet relationships. An excluded contact and a
// recently touched one spend no slot, however strong. A tie goes to the older
// silence, and the owner's read and the unnarrowed read agree.
func TestTheQuietLimitKeepsTheStrongestRelationshipsThatAreReallyQuiet(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	excluded := e.SeedContact(t, "Strongest but set aside", &e.Rep1)
	touched := e.SeedContact(t, "Strong but written to last week", &e.Rep1)
	strong := e.SeedContact(t, "Strong and quiet", &e.Rep1)
	newer := e.SeedContact(t, "Weaker, quiet eighty days", &e.Rep1)
	older := e.SeedContact(t, "Weaker, quiet ninety days", &e.Rep1)
	for _, days := range []int{60, 61, 62} {
		integration.SeedQuietExchange(t, e, e.Rep1, ids.UUID{}, excluded, days)
	}
	integration.SeedQuietExchange(t, e, e.Rep1, ids.UUID{}, touched, 70)
	integration.SeedQuietExchange(t, e, e.Rep1, ids.UUID{}, touched, 7)
	integration.SeedQuietExchange(t, e, e.Rep1, ids.UUID{}, strong, 70)
	integration.SeedQuietExchange(t, e, e.Rep1, ids.UUID{}, strong, 71)
	integration.SeedQuietExchange(t, e, e.Rep1, ids.UUID{}, newer, 80)
	integration.SeedQuietExchange(t, e, e.Rep1, ids.UUID{}, older, 90)

	read := search.QuietRead{
		Owner:        e.Rep1,
		QuietBefore:  integration.QuietLaneNow.AddDate(0, 0, -(relstrength.QuietDays - 1)),
		TouchedAfter: quietCeilingFrom(integration.QuietLaneNow),
		AsOf:         integration.QuietLaneNow,
		Limit:        2,
		Exclude: func(arg func(any) int) (string, error) {
			return fmt.Sprintf("e.contact_id <> $%d", arg(excluded)), nil
		},
	}
	if got, want := quietCandidates(t, e, read), []ids.UUID{strong, older}; !slices.Equal(got, want) {
		t.Errorf("the owner's two strongest quiet relationships = %v, want %v (strong, then the older of the tie)", got, want)
	}
	read.Owner, read.Limit = ids.UUID{}, 10
	if got, want := quietCandidates(t, e, read), []ids.UUID{strong, older, newer}; !slices.Equal(got, want) {
		t.Errorf("the unnarrowed read = %v, want %v, the owner's read in the same order", got, want)
	}
}

// A deactivated colleague's exchange does not keep a relationship current. The
// contact went quiet for every live seat, so it stays a candidate.
func TestAnExchangeOnlyADeactivatedColleagueHadLeavesTheContactQuiet(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	contact := e.SeedContact(t, "Quiet but for a departed colleague", &e.Rep1)
	integration.SeedQuietExchange(t, e, e.Rep1, ids.UUID{}, contact, 70)
	integration.SeedQuietExchange(t, e, e.Rep2, ids.UUID{}, contact, 7)
	read := search.QuietRead{
		Owner:        e.Rep1,
		QuietBefore:  integration.QuietLaneNow.AddDate(0, 0, -(relstrength.QuietDays - 1)),
		TouchedAfter: quietCeilingFrom(integration.QuietLaneNow),
		AsOf:         integration.QuietLaneNow,
		Limit:        10,
	}
	if got := quietCandidates(t, e, read); slices.Contains(got, contact) {
		t.Fatalf("a contact a live colleague wrote to last week is a quiet candidate: %v", got)
	}
	owner := integration.OwnerConn(t)
	if _, err := owner.Exec(context.Background(), `UPDATE app_user SET status = 'deactivated' WHERE id = $1`, e.Rep2); err != nil {
		t.Fatal(err)
	}
	if got := quietCandidates(t, e, read); !slices.Contains(got, contact) {
		t.Errorf("the contact is not quiet once the only colleague who wrote last week is deactivated: %v", got)
	}
}
