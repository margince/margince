// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// mailWith seeds a mail with the given participants and a workspace audience,
// the state a mailbox owner's share leaves a members-only mail in.
func (e *loadEnv) mailWith(t *testing.T, direction string, parties ...participantRow) ids.UUID {
	t.Helper()
	mail := ids.NewV7()
	e.exec(t, `INSERT INTO activity (id, kind, direction, subject, occurred_at, audience, source, captured_by)
		VALUES ($1, 'email', $2, 'the price', now(), 'workspace', 'seed', 'system')`, mail, direction)
	for _, p := range parties {
		e.exec(t, `INSERT INTO activity_participant (id, activity_id, role, user_id, contact_id, address)
			VALUES ($1, $2, $3, $4, $5, $6)`, ids.NewV7(), mail, p.role, p.user, p.contact, p.address)
	}
	return mail
}

// A mail is internal when a seat sent it and every party to it is a seat. The
// participant rows decide, not the audience, which a share of the thread
// widens. A header address that repeats a seat in its role is that seat.
func TestOnlyMailEveryPartyOfWhichIsASeatIsMembersOnly(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	buyer, address := e.buyer(t), "colleague@ourco.test"
	colleagueLogin := "rep-" + e.other.String() + "@load.test"
	from, colleague := participantRow{role: "from", user: &e.rep}, participantRow{role: "to", user: &e.other}
	cases := map[string]struct {
		mail ids.UUID
		want bool
	}{
		"to a colleague":                     {e.mailWith(t, "outbound", from, colleague), true},
		"from a colleague":                   {e.mailWith(t, "inbound", participantRow{role: "from", user: &e.other}, participantRow{role: "to", user: &e.rep}), true},
		"to a colleague, copying the buyer":  {e.mailWith(t, "outbound", from, colleague, participantRow{role: "cc", contact: &buyer}), false},
		"to a colleague, blind to the buyer": {e.mailWith(t, "outbound", from, colleague, participantRow{role: "bcc", contact: &buyer}), false},
		"to the buyer":                       {e.mailWith(t, "outbound", from, participantRow{role: "to", contact: &buyer}), false},
		"to an address no seat stands for":   {e.mailWith(t, "outbound", from, participantRow{role: "to", address: &address}), false},
		"from the buyer to the reader":       {e.mailWith(t, "inbound", participantRow{role: "from", contact: &buyer}, participantRow{role: "to", user: &e.rep}), false},
		"to nobody":                          {e.mailWith(t, "outbound", from), false},
		"logged with no sender":              {e.mailWith(t, "inbound", participantRow{role: "to", user: &e.rep}), false},
		"to a colleague, header repeating the colleague's login": {
			e.mailWith(t, "outbound", from, colleague, participantRow{role: "to", address: &colleagueLogin}), true,
		},
		"to a colleague, the colleague's login only in copy": {
			e.mailWith(t, "outbound", from, colleague, participantRow{role: "cc", address: &colleagueLogin}), false,
		},
	}
	var page []crmcontracts.Activity
	for _, c := range cases {
		page = append(page, crmcontracts.Activity{Id: openapi_types.UUID(c.mail), Kind: crmcontracts.ActivityKindEmail})
	}
	tx, err := e.owner.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	membersOnly, err := MembersOnlyMailTx(e.followUpReader(), tx, page)
	if rollback := tx.Rollback(context.Background()); err != nil || rollback != nil {
		t.Fatalf("reading members-only mail: %v, rolling back: %v", err, rollback)
	}
	for name, c := range cases {
		if membersOnly[c.mail] != c.want {
			t.Errorf("a mail %s: members only = %t, want %t", name, membersOnly[c.mail], c.want)
		}
	}
}
