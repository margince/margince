// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"errors"
	"testing"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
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
	in, err := LogActivityInputFrom(crmcontracts.CreateActivityRequest{Kind: crmcontracts.CreateActivityRequestKind(kind), Subject: &subject, Source: "manual"})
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

// An attendee of a call on the caller's own deal needs only to be visible, as
// a mail's contact does under capture. A note, or a call with no deal the
// caller may attach to, keeps the strict question, and an invisible contact
// is a 404 whatever deal sits beside it.
func TestAnAttendeeOfACallOnAnOwnedDealNeedsOnlySight(t *testing.T) {
	e := setupSend(t)
	deal := e.ownedDeal(t, "Owned deal")
	colleague, hidden := ids.NewV7(), ids.NewV7()
	e.exec(t, `INSERT INTO contact (id, full_name, owner_id, source, captured_by) VALUES ($1, 'Colleague contact', $2, 'manual', 'human:x')`, colleague, e.other)
	e.exec(t, `INSERT INTO contact (id, full_name, owner_id, visibility, source, captured_by) VALUES ($1, 'Private contact', $2, 'owner', 'manual', 'human:x')`, hidden, e.other)
	ctx := e.asDealOwner()
	onDeal := ActivityLinkInput{EntityType: "deal", EntityID: deal}
	attendee := ActivityLinkInput{EntityType: "contact", EntityID: colleague}

	if err := e.logWithLinks(ctx, t, "call", []ActivityLinkInput{onDeal, attendee}); err != nil {
		t.Fatalf("a call on an owned deal naming a visible colleague's contact → %v, want saved", err)
	}
	if got := e.linkRows(t, colleague); got != 1 {
		t.Errorf("the colleague's contact has %d link rows, want 1", got)
	}

	var refusal *auth.AttachAuthorityError
	if err := e.logWithLinks(ctx, t, "note", []ActivityLinkInput{onDeal, attendee}); !errors.As(err, &refusal) {
		t.Errorf("a note naming the same contact → %v, want an attach authority refusal", err)
	}
	if err := e.logWithLinks(ctx, t, "call", []ActivityLinkInput{attendee}); !errors.As(err, &refusal) {
		t.Errorf("a call with no deal link → %v, want an attach authority refusal", err)
	}
	if err := e.logWithLinks(ctx, t, "call", []ActivityLinkInput{onDeal, {EntityType: "contact", EntityID: hidden}}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("a call naming an invisible contact → %v, want not found", err)
	}
	if got := e.linkRows(t, colleague); got != 1 {
		t.Errorf("a refused write left %d link rows on the colleague's contact, want 1", got)
	}
	if err := e.store(nil).ProbeLinkWrites(ctx, "call", []ActivityLinkInput{onDeal, attendee}); err != nil {
		t.Errorf("the pre-check refuses what the write saves: %v", err)
	}
	if err := e.store(nil).ProbeLinkWrites(ctx, "note", []ActivityLinkInput{onDeal, attendee}); !errors.As(err, &refusal) {
		t.Errorf("the pre-check for a note → %v, want the write's refusal", err)
	}
}
