// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package accountviews

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/viewfixture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A called-off meeting does not move a contact's direction clocks either.
//
// The twin of the company-side case: contact360.LastTouchFor feeds the same
// pair, and the attention lanes read them to decide who has gone quiet. A
// meeting nobody attended is not a message in either direction.
func TestACalledOffMeetingDoesNotMoveAContactsDirectionClocks(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	owner := integration.OwnerConn(t)
	mine := e.SeedContact(t, "Anna Weber", &e.Rep1)

	wrote := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by)
		VALUES ($1, 'email', 'Re: pricing', '2026-08-01T09:00:00Z', 'inbound', 'manual', 'human:x')`)
	integration.LinkActivity(t, owner, wrote, "contact", mine)
	// The inbound clock asks who SENT it, not who the row is linked to
	// (relstrength.SenderSQL), so the fixture records the sender too.
	integration.LinkActivitySender(t, owner, wrote, mine)
	// Newer than the mail, and called off in each direction.
	for _, dir := range []string{"inbound", "outbound"} {
		off := integration.SeedIDRow(t, owner, `INSERT INTO activity
			(id, kind, subject, occurred_at, direction, meeting_status, source, captured_by)
			VALUES ($1, 'meeting', 'the meeting nobody took', '2026-08-20T09:00:00Z',
			        '`+dir+`', 'canceled', 'manual', 'human:x')`)
		integration.LinkActivity(t, owner, off, "contact", mine)
		if dir == "inbound" {
			integration.LinkActivitySender(t, owner, off, mine)
		}
	}

	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AccountRepPerms)
	page, err := viewfixture.Contact(&e.Env).Assemble(rep, ids.From[ids.ContactKind](mine))
	if err != nil {
		t.Fatalf("assembling the contact: %v", err)
	}
	wantInbound := time.Date(2026, 8, 1, 9, 0, 0, 0, time.UTC)
	if page.LastInboundAt == nil || !page.LastInboundAt.Equal(wantInbound) {
		t.Errorf("last_inbound_at = %v, want the mail at %v: a canceled meeting moved the clock",
			page.LastInboundAt, wantInbound)
	}
	if page.LastOutboundAt != nil {
		t.Errorf("last_outbound_at = %v, though the only outbound row is a meeting nobody took",
			page.LastOutboundAt)
	}
}

// Imported mail is engagement but not a reply: the page keeps it in
// last_inbound_at, leaves it out of last_live_inbound_at, and so raises no
// re-engaged suggestion.
func TestImportedInboundCountsAsEngagementButNotAsAReply(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	owner := integration.OwnerConn(t)
	mine := e.SeedContact(t, "Anna Weber", &e.Rep1)
	// The page reads by its own clock, so the seeds are dated from it.
	now := viewfixture.FixedNow

	seed := func(subject, direction, sourceSystem string, ago time.Duration) {
		id := integration.SeedIDRow(t, owner, `INSERT INTO activity
			(id, kind, subject, occurred_at, direction, source, source_system, captured_by)
			VALUES ($1, 'email', $2, $3, $4, 'manual', NULLIF($5, ''), 'human:x')`,
			subject, now.Add(-ago), direction, sourceSystem)
		integration.LinkActivity(t, owner, id, "contact", mine)
		if direction == "inbound" {
			integration.LinkActivitySender(t, owner, id, mine)
		}
	}
	seed("we wrote", "outbound", "", 60*24*time.Hour)
	seed("imported reply", "inbound", "mirror:csv-upload", 3*24*time.Hour)

	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AccountRepPerms)
	page, err := viewfixture.Contact(&e.Env).Assemble(rep, ids.From[ids.ContactKind](mine))
	if err != nil {
		t.Fatalf("assembling the contact: %v", err)
	}
	if page.LastInboundAt == nil {
		t.Fatal("last_inbound_at is empty: imported mail must still count as engagement")
	}
	if page.LastLiveInboundAt != nil {
		t.Errorf("last_live_inbound_at = %v, want none: the only inbound was imported", page.LastLiveInboundAt)
	}
	if page.Moment != nil && page.Moment.Rule == "re_engaged" {
		t.Errorf("an imported inbound raised the re-engaged suggestion")
	}

	seed("live reply", "inbound", "", 2*24*time.Hour)
	page, err = viewfixture.Contact(&e.Env).Assemble(rep, ids.From[ids.ContactKind](mine))
	if err != nil {
		t.Fatalf("assembling the contact: %v", err)
	}
	if page.LastLiveInboundAt == nil {
		t.Fatal("last_live_inbound_at is empty after a live inbound")
	}
	if page.Moment == nil || page.Moment.Rule != "re_engaged" {
		t.Errorf("a live inbound after 58 quiet days gave %+v, want re_engaged", page.Moment)
	}
}
