// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (e *sendEnv) asDealOwner() context.Context {
	ctx := principal.WithCorrelationID(context.Background(), ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep,
		Permissions: principal.Permissions{
			RoleKeys: []string{"rep"},
			Objects: map[string]principal.ObjectGrant{
				"activity": {Create: true, Read: true, Update: true},
				"contact":  {Read: true},
				"deal":     {Read: true, Update: true},
			},
			RowScope: principal.RowScopeOwn,
		},
	})
}

func (e *sendEnv) logWithLinks(ctx context.Context, t *testing.T, kind string, links []ActivityLinkInput) error {
	t.Helper()
	subject := "Attendee " + kind
	in, err := LogActivityInputFrom(activitiesapi.CreateActivityRequest{Kind: activitiesapi.CreateActivityRequestKind(kind), Subject: &subject, Source: "manual"})
	if err != nil {
		t.Fatalf("LogActivityInputFrom: %v", err)
	}
	in.Links, in.LinksFromRequest = links, true
	_, _, err = e.store(nil).LogActivity(ctx, in)
	return err
}

func (e *sendEnv) linkRows(t *testing.T, contact ids.UUID) int {
	t.Helper()
	var n int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM activity_link WHERE contact_id = $1`, contact).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *sendEnv) seedColleagueContact(t *testing.T, name, visibility string) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	e.exec(t, `INSERT INTO contact (id, full_name, owner_id, visibility, source, captured_by) VALUES ($1, $2, $3, $4, 'manual', 'human:x')`, id, name, e.other, visibility)
	return id
}

// An attendee of a call or meeting on an attachable deal needs only to be
// visible, as a mail's contact does under capture. Everything else keeps the
// strict question, and a contact the caller cannot see is a 404 whatever deal
// sits beside it. The pre-check agrees with the write in every case.
func TestAnAttendeeOfACallOnAnAttachableDealNeedsOnlySight(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	owned := e.ownedDeal(t, "Owned deal")
	colleaguesDeal := e.seedDeal(t, "Colleague deal")
	e.exec(t, `UPDATE deal SET owner_id = $2 WHERE id = $1`, colleaguesDeal, e.other)
	archived := e.ownedDeal(t, "Archived deal")
	e.exec(t, `UPDATE deal SET archived_at = now() WHERE id = $1`, archived)
	ctx := e.asDealOwner()
	deal := func(id ids.UUID) ActivityLinkInput { return ActivityLinkInput{EntityType: "deal", EntityID: id} }

	cases := []struct {
		name       string
		kind       string
		visibility string
		deals      []ids.UUID
		saved      bool
		want       func(error) bool
	}{
		{name: "call on an owned deal", kind: "call", visibility: "workspace", deals: []ids.UUID{owned}, saved: true},
		{name: "meeting on an owned deal", kind: "meeting", visibility: "workspace", deals: []ids.UUID{owned}, saved: true},
		{name: "note stays strict", kind: "note", visibility: "workspace", deals: []ids.UUID{owned}, want: isAttachRefusal},
		{name: "call with no deal", kind: "call", visibility: "workspace", want: isAttachRefusal},
		{name: "invisible contact", kind: "call", visibility: "owner", deals: []ids.UUID{owned}, want: isNotFound},
		{name: "one attachable deal and one not", kind: "call", visibility: "workspace", deals: []ids.UUID{owned, colleaguesDeal}, want: isAttachRefusal},
		{name: "only a colleague's deal", kind: "call", visibility: "workspace", deals: []ids.UUID{colleaguesDeal}, want: isAttachRefusal},
		{name: "an archived deal does not unlock", kind: "call", visibility: "workspace", deals: []ids.UUID{archived}, want: func(err error) bool { return err != nil }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			contact := e.seedColleagueContact(t, "Contact "+c.name, c.visibility)
			links := []ActivityLinkInput{{EntityType: "contact", EntityID: contact}}
			for _, id := range c.deals {
				links = append(links, deal(id))
			}
			err := e.logWithLinks(ctx, t, c.kind, links)
			probe := e.store(nil).ProbeLinkWrites(ctx, c.kind, links)
			if c.saved {
				if err != nil || probe != nil {
					t.Fatalf("write = %v, pre-check = %v, want both to pass", err, probe)
				}
				if got := e.linkRows(t, contact); got != 1 {
					t.Fatalf("the contact has %d link rows, want 1", got)
				}
				return
			}
			if !c.want(err) || !c.want(probe) {
				t.Fatalf("write = %v, pre-check = %v, want the refusal the case names", err, probe)
			}
			if got := e.linkRows(t, contact); got != 0 {
				t.Fatalf("a refused write left %d link rows on the contact", got)
			}
		})
	}

	t.Run("identity binding to an existing activity stays strict", func(t *testing.T) {
		contact := e.seedColleagueContact(t, "Bound contact", "workspace")
		in := LogActivityInput{Kind: "call", Links: []ActivityLinkInput{deal(owned), {EntityType: "contact", EntityID: contact}}}
		err := e.store(nil).tx(ctx, func(tx pgx.Tx) error {
			return attachImportedIdentityLinks(ctx, tx, commonapi.Activity{}, in)
		})
		if !isAttachRefusal(err) {
			t.Fatalf("binding a colleague's contact to an existing call → %v, want an attach authority refusal", err)
		}
	})
}

func isAttachRefusal(err error) bool {
	var refusal *auth.AttachAuthorityError
	return errors.As(err, &refusal)
}

func isNotFound(err error) bool { return errors.Is(err, apperrors.ErrNotFound) }
