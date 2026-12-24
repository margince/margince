// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A departed member's stand-in reads through the gates every reader meets.
// Those are the records their role opens, the member's own judgement of a
// sender, and the passport an agent acts under.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// seatActingAs is a context for user with the given row scope, as a human or as an
// agent on a passport minted by that user.
func seatActingAs(user ids.UUID, scope principal.RowScope, agent bool) context.Context {
	p := principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user,
		SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			Objects: map[string]principal.ObjectGrant{
				"activity": {Read: true, Update: true},
				"contact":  {Read: true},
			},
			RowScope: scope,
		},
	}
	if agent {
		p.Type, p.ID, p.PassportID, p.OnBehalfOf = principal.PrincipalAgent, "agent:"+user.String(), ids.NewV7(), user
	}
	return principal.WithActor(principal.WithCorrelationID(context.Background(), ids.NewV7()), p)
}

func readsMailIn(ctx context.Context, t *testing.T, e *integration.Env, activity ids.UUID) bool {
	t.Helper()
	got, err := e.Activities.GetActivity(ctx, ids.From[ids.ActivityKind](activity), storekit.LiveOnly)
	if errors.Is(err, apperrors.ErrNotFound) {
		return false
	}
	if err != nil {
		t.Fatalf("reading the message: %v", err)
	}
	return got.ContentState != nil && *got.ContentState == commonapi.ActivityContentStateAvailable
}

func TestMailJudgedAboutItsSenderStaysClosedToTheStandInHoweverItIsFiled(t *testing.T) {
	t.Parallel()
	judged := map[string]func(*testing.T, *integration.Env, ids.UUID, ids.UUID){
		"a standing no-record hold": func(t *testing.T, e *integration.Env, id, _ ids.UUID) {
			e.WsExec(t, `UPDATE activity SET audience_reason = 'no_record' WHERE id = $1`, id)
		},
		"a sender the member judged personal": func(t *testing.T, e *integration.Env, _, contact ids.UUID) {
			e.WsExec(t, `INSERT INTO contact_email (contact_id, email, email_type, is_primary, source, captured_by)
				VALUES ($1, 'privat@example.test', 'work', true, 'test', 'test')`, contact)
			e.WsExec(t, `INSERT INTO capture_sender_override (user_id, address, decision, captured_by)
				VALUES ($1, 'privat@example.test', 'personal', 'test')`, e.Rep1)
		},
	}
	for name, judge := range judged {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := integration.Setup(t)
			contact := standInContact(t, e)
			id := seedDepartedMail(t, e, contact, heldMail{thread: "judged-sender", status: "held", kind: "ordinary"})
			judge(t, e, id, contact)
			deactivate(t, e, e.Rep1)
			handOverTo(t, e, e.Rep1, e.Rep2)

			if readsMail(t, e, e.Rep2, id) {
				t.Fatal("the stand-in reads mail whose sender was judged, because it is linked to a contact")
			}
			if _, err := NewThreadAudienceSetter(e.Pool).DecideFor(purgeCtx(e, e.Rep2), "judged-sender", true, e.Rep1); !errors.Is(err, apperrors.ErrNotFound) {
				t.Fatalf("the stand-in deciding about it: %v, want not found", err)
			}
			page, err := capture.HeldThreadsFor(purgeCtx(e, e.Rep2), e.DB(), capture.HeldThreadQuery{})
			if err != nil || len(page.Threads) != 0 {
				t.Fatalf("the stand-in lists %d threads (%v), want none", len(page.Threads), err)
			}
			if owned, err := handoverSeamFor(e).Owned(adminWithWebhooks(e), e.Rep1); err != nil || owned.HeldMail != 0 {
				t.Fatalf("held conversations = %d (%v), want 0", owned.HeldMail, err)
			}
		})
	}
}

func TestRetiringTheStandInHandsTheDepartedMailboxesOn(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "held-retire", status: "held", kind: "legal"})
	deactivate(t, e, e.Rep1)
	handOverTo(t, e, e.Rep1, e.Rep2)
	deactivate(t, e, e.Rep2)
	manager := memberManagerFor(t, e)
	ctx := e.As(e.AdminUser, nil, integration.AdminWithSignals)
	actor := identity.Identity{UserID: ids.From[ids.UserKind](e.AdminUser), Roles: []string{"admin"}, SeatType: "full", Permissions: integration.AdminWithSignals}
	preview, err := manager.Preview(ctx, e.Rep2, &e.Rep3, false)
	if err != nil {
		t.Fatal(err)
	}

	if err := manager.service.RetireMember(ctx, actor, ids.From[ids.UserKind](e.Rep2), &e.Rep3, preview.Token, false); err != nil {
		t.Fatalf("retiring the stand-in: %v", err)
	}

	if got := standInOf(t, e, e.Rep1); got != e.Rep3.String() {
		t.Fatalf("the departed member's stand-in is %q, want the colleague the stand-in was retired to", got)
	}
	if !readsMail(t, e, e.Rep3, id) {
		t.Fatal("the colleague the stand-in was retired to cannot read the mail")
	}
}

func TestAStandInReadsOnlyMailOnRecordsTheirRoleLetsThemOpen(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	theirs := e.SeedContact(t, "Eigener Kunde", &e.Rep2)
	closed := standInContact(t, e)
	e.WsExec(t, `UPDATE contact SET visibility = 'owner' WHERE id = $1`, closed)
	elsewhere := seedDepartedMail(t, e, closed, heldMail{thread: "on-a-closed-record", status: "held", kind: "legal"})
	reachable := seedDepartedMail(t, e, theirs, heldMail{thread: "on-an-open-record", status: "held", kind: "legal"})
	deactivate(t, e, e.Rep1)
	handOverTo(t, e, e.Rep1, e.Rep2)
	own := seatActingAs(e.Rep2, principal.RowScopeOwn, false)

	if !readsMailIn(own, t, e, reachable) {
		t.Fatal("the stand-in cannot read mail filed under their own contact, so the case below proves nothing")
	}
	if readsMailIn(own, t, e, elsewhere) {
		t.Fatal("a stand-in reads mail filed only under a record they cannot open")
	}
	if _, err := NewThreadAudienceSetter(e.Pool).DecideFor(own, "on-a-closed-record", true, e.Rep1); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("deciding about a thread on a record they cannot open: %v, want not found", err)
	}
	page, err := capture.HeldThreadsFor(own, e.DB(), capture.HeldThreadQuery{})
	if err != nil || len(page.Threads) != 1 || page.Threads[0].ThreadKey != "on-an-open-record" {
		t.Fatalf("the own-scope stand-in lists %+v (%v), want only the thread on their own contact", page.Threads, err)
	}
}

func TestAnAgentActsAsStandInOnlyForTheMemberItsPassportNames(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "held-agent", status: "held", kind: "legal"})
	deactivate(t, e, e.Rep1)
	handOverTo(t, e, e.Rep1, e.Rep2)

	if !readsMailIn(seatActingAs(e.Rep2, principal.RowScopeAll, true), t, e, id) {
		t.Fatal("an agent on the stand-in's passport cannot read the mail")
	}
	if readsMailIn(seatActingAs(e.Rep3, principal.RowScopeAll, true), t, e, id) {
		t.Fatal("an agent on another member's passport reads the departed member's mail")
	}
	if _, err := NewThreadAudienceSetter(e.Pool).DecideFor(seatActingAs(e.Rep3, principal.RowScopeAll, true), "held-agent", true, e.Rep1); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("the other member's agent deciding for the member: %v, want not found", err)
	}
}

func TestOnlyTheCurrentStandInReads(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "held-current", status: "held", kind: "legal"})
	deactivate(t, e, e.Rep1)
	handOverTo(t, e, e.Rep1, e.Rep2)
	handOverTo(t, e, e.Rep1, e.Rep3)

	if readsMail(t, e, e.Rep2, id) {
		t.Fatal("the former receiver still reads after the mail was handed to someone else")
	}
	if _, err := NewThreadAudienceSetter(e.Pool).DecideFor(purgeCtx(e, e.Rep2), "held-current", true, e.Rep1); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("the former receiver deciding: %v, want not found", err)
	}
	deactivate(t, e, e.Rep3)
	if readsMail(t, e, e.Rep3, id) {
		t.Fatal("a stand-in who has themselves left still reads")
	}
}

func TestAnOnBehalfOfNamingAMemberTheCallerDoesNotStandInForIsRefused(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "held-wire", status: "held", kind: "legal"})
	deactivate(t, e, e.Rep1)
	handOverTo(t, e, e.Rep1, e.Rep2)
	srv := Server{threadAudience: NewThreadAudienceSetter(e.Pool)}
	post := func(ctx context.Context, thread, onBehalfOf string) int {
		req := httptest.NewRequest(http.MethodPost, "/v1/activities/threads/"+thread+"/audience",
			strings.NewReader(`{"share":true,"on_behalf_of":"`+onBehalfOf+`"}`)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.SetThreadAudience(rec, req, thread)
		return rec.Code
	}

	if code := post(purgeCtx(e, e.Rep3), "held-wire", e.Rep1.String()); code != http.StatusNotFound {
		t.Fatalf("a colleague who is not the stand-in got %d, want 404", code)
	}
	if code := post(purgeCtx(e, e.Rep2), "held-wire", e.Rep3.String()); code != http.StatusNotFound {
		t.Fatalf("naming an active member got %d, want 404", code)
	}
	read := purgeCtx(e, e.Rep2)
	p, _ := principal.Actor(read)
	p.SeatType = principal.SeatRead
	if code := post(principal.WithActor(read, p), "held-wire", e.Rep1.String()); code != http.StatusForbidden {
		t.Fatalf("a read seat deciding for the member got %d, want 403", code)
	}
	if code := post(purgeCtx(e, e.Rep2), "held-wire", e.Rep1.String()); code != http.StatusOK {
		t.Fatalf("the stand-in got %d, want 200", code)
	}
}
