// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A colleague who may see that an email exists, and not read it, is told whose
// mailbox holds it. They then ask that colleague to share it. Rep1 holds the mail,
// Rep3 owns the contact it is filed under and asks, and the admin is a second
// colleague who may also ask.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/mailshare"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func mailShares(e *integration.Env) mailshare.Engine {
	return mailshare.New(e.DB(), NewApprovalsService(e.DB()), nil)
}

// heldFor is a message Rep1 holds, filed under a contact Rep3 owns.
func heldFor(t *testing.T, e *integration.Env, thread string) ids.UUID {
	t.Helper()
	return seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: thread, status: "held", kind: "legal"})
}

func presentation(t *testing.T, e *integration.Env, seat ids.UUID, id ids.UUID) activitiesapi.EmailPresentation {
	t.Helper()
	got, err := e.Activities.GetEmailPresentation(purgeCtx(e, seat), ids.From[ids.ActivityKind](id), nil)
	if err != nil {
		t.Fatalf("reading the email as %s: %v", seat, err)
	}
	return got
}

func pendingShares(t *testing.T, e *integration.Env) []string {
	t.Helper()
	var out []string
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `SELECT id::text FROM approval
			 WHERE kind = 'mail_share' AND status = 'pending' AND expires_at > now() ORDER BY created_at`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	}); err != nil {
		t.Fatalf("listing the open requests: %v", err)
	}
	return out
}

func decideShare(t *testing.T, e *integration.Env, decider ids.UUID, approval string, approve bool) {
	t.Helper()
	parsed, err := ids.Parse(approval)
	if err != nil {
		t.Fatalf("parsing %q: %v", approval, err)
	}
	if _, err := NewApprovalsServiceWithEffects(e.Pool).Decide(purgeCtx(e, decider), ids.From[ids.ApprovalKind](parsed), approve, nil); err != nil {
		t.Fatalf("%s deciding the request: %v", decider, err)
	}
}

func shareRefusalCode(err error) string {
	if refusal, ok := errors.AsType[*contacts.OwnerAskRefusal](err); ok {
		return refusal.Code
	}
	return ""
}

func TestAWithheldEmailNamesItsHolderAndNothingElseAboutWhyItIsHeld(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := heldFor(t, e, "named-holder")

	got := presentation(t, e, e.Rep3, id)

	if got.Access.ContentState != activitiesapi.EmailAccessContentStateWithheld || got.Access.Holders == nil || len(*got.Access.Holders) != 1 {
		t.Fatalf("access = %+v, want a withheld email naming one holder", got.Access)
	}
	holder := (*got.Access.Holders)[0]
	wantName := e.WsScalar(t, `SELECT display_name FROM app_user WHERE id = $1`, e.Rep1)
	if holder.Kind != activitiesapi.EmailHolderKindMember || holder.Name == nil || *holder.Name != wantName || holder.Left ||
		!holder.CanAsk || holder.AskGoesTo != activitiesapi.EmailHolderAskGoesToHolder || holder.Request != activitiesapi.EmailHolderRequestNone {
		t.Errorf("holder = %+v, want %q who can be asked", holder, wantName)
	}
	wire, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("encoding the read: %v", err)
	}
	for _, leak := range []string{"legal", "pending_verdict", "kunde@example.test", "Betreff", "the message body"} {
		if strings.Contains(string(wire), leak) {
			t.Errorf("the withheld read carries %q, which says why the mail is held or what it says", leak)
		}
	}
}

func TestAskingTheHolderFilesOneRequestForThemAndApprovingOpensTheEmail(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := heldFor(t, e, "ask-and-share")

	out, err := mailShares(e).Ask(purgeCtx(e, e.Rep3), id, mailshare.Source{})
	if err != nil || !out.Filed {
		t.Fatalf("asking: %+v, %v, want a request filed", out, err)
	}
	if again, err := mailShares(e).Ask(purgeCtx(e, e.Rep3), id, mailshare.Source{}); err != nil || again.Filed {
		t.Fatalf("pressing again: %+v, %v, want the same request answered and nothing filed", again, err)
	}
	pending := pendingShares(t, e)
	if len(pending) != 1 {
		t.Fatalf("open requests = %d, want 1 for the one holder", len(pending))
	}
	if owner := e.WsScalar(t, `SELECT proposed_change->>'owner_id' FROM approval WHERE id = $1`, pending[0]); owner != e.Rep1.String() {
		t.Errorf("the request is put to %s, want only the holder %s", owner, e.Rep1)
	}
	if got := presentation(t, e, e.Rep3, id).Access.Holders; got == nil || (*got)[0].Request != activitiesapi.EmailHolderRequestAsked || (*got)[0].AskedAt == nil || (*got)[0].CanAsk {
		t.Errorf("holders after asking = %+v, want asked with a date and no second button", got)
	}

	decideShare(t, e, e.Rep1, pending[0], true)

	if !readsMail(t, e, e.Rep3, id) {
		t.Error("the colleague who asked cannot read the email after the holder approved")
	}
	if n := e.WsCount(t, `SELECT count(*) FROM notice WHERE recipient_user_id = $1 AND kind = 'mail_share_shared'`, e.Rep3); n != 1 {
		t.Errorf("shared notices to the colleague who asked = %d, want 1 (have %s)", n, e.WsScalar(t, `SELECT coalesce(string_agg(kind, ','), '') FROM notice WHERE kind LIKE 'mail_share%'`))
	}
}

func TestASecondColleagueJoinsTheOpenRequestAndTheHolderSeesBothNames(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := heldFor(t, e, "joined")
	if _, err := mailShares(e).Ask(purgeCtx(e, e.Rep3), id, mailshare.Source{}); err != nil {
		t.Fatalf("the first colleague asking: %v", err)
	}
	if _, err := mailShares(e).Ask(purgeCtx(e, e.AdminUser), id, mailshare.Source{}); err != nil {
		t.Fatalf("the second colleague asking: %v", err)
	}

	pending := pendingShares(t, e)
	if len(pending) != 1 {
		t.Fatalf("open requests = %d, want the second colleague to have joined the first", len(pending))
	}
	if n := e.WsCount(t, `SELECT jsonb_array_length(proposed_change->'requesters') FROM approval WHERE id = $1`, pending[0]); n != 2 {
		t.Errorf("names on the request = %d, want 2", n)
	}
	decideShare(t, e, e.Rep1, pending[0], true)
	for _, asker := range []ids.UUID{e.Rep3, e.AdminUser} {
		if n := e.WsCount(t, `SELECT count(*) FROM notice WHERE recipient_user_id = $1 AND kind = 'mail_share_shared'`, asker); n != 1 {
			t.Errorf("shared notices to %s = %d, want 1 each", asker, n)
		}
	}
}

func TestADeclineIsFinalForEveryColleague(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := heldFor(t, e, "declined")
	if _, err := mailShares(e).Ask(purgeCtx(e, e.Rep3), id, mailshare.Source{}); err != nil {
		t.Fatalf("asking: %v", err)
	}
	decideShare(t, e, e.Rep1, pendingShares(t, e)[0], false)

	if n := e.WsCount(t, `SELECT count(*) FROM notice WHERE recipient_user_id = $1 AND kind = 'mail_share_declined'`, e.Rep3); n != 1 {
		t.Errorf("decline notices to the colleague who asked = %d, want 1", n)
	}
	for _, asker := range []ids.UUID{e.Rep3, e.AdminUser} {
		if _, err := mailShares(e).Ask(purgeCtx(e, asker), id, mailshare.Source{}); shareRefusalCode(err) != "declined" {
			t.Errorf("%s asking after a decline: %v, want declined", asker, err)
		}
	}
	holders := presentation(t, e, e.AdminUser, id).Access.Holders
	if holders == nil || (*holders)[0].Request != activitiesapi.EmailHolderRequestDeclined || (*holders)[0].CanAsk {
		t.Errorf("holders after a decline = %+v, want declined with no button for a colleague who never asked", holders)
	}
	if got := pendingShares(t, e); len(got) != 0 {
		t.Errorf("open requests after a decline = %d, want none", len(got))
	}
}

func TestWithdrawingTakesOnlyTheCallersNameOffTheRequest(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := heldFor(t, e, "withdrawn")
	for _, asker := range []ids.UUID{e.Rep3, e.AdminUser} {
		if _, err := mailShares(e).Ask(purgeCtx(e, asker), id, mailshare.Source{}); err != nil {
			t.Fatalf("%s asking: %v", asker, err)
		}
	}
	if err := mailShares(e).Withdraw(purgeCtx(e, e.Rep3), id); err != nil {
		t.Fatalf("withdrawing: %v", err)
	}
	pending := pendingShares(t, e)
	if len(pending) != 1 || e.WsCount(t, `SELECT jsonb_array_length(proposed_change->'requesters') FROM approval WHERE id = $1`, pending[0]) != 1 {
		t.Fatalf("open requests = %v, want one request left with one name", pending)
	}
	if err := mailShares(e).Withdraw(purgeCtx(e, e.AdminUser), id); err != nil {
		t.Fatalf("the last colleague withdrawing: %v", err)
	}
	if got := pendingShares(t, e); len(got) != 0 {
		t.Errorf("open requests after the last name left = %d, want none", len(got))
	}
	if err := mailShares(e).Withdraw(purgeCtx(e, e.Rep3), id); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("withdrawing with nothing open: %v, want not found", err)
	}
}

func TestTwoHoldersAreAskedByOnePressAndTheEmailOpensWithTheSecondApproval(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := heldFor(t, e, "two-holders")
	addImportRowFor(t, e, id, e.Rep2)

	if got := presentation(t, e, e.Rep3, id).Access.Holders; got == nil || len(*got) != 2 {
		t.Fatalf("holders = %+v, want both mailboxes named", got)
	}
	if _, err := mailShares(e).Ask(purgeCtx(e, e.Rep3), id, mailshare.Source{}); err != nil {
		t.Fatalf("asking: %v", err)
	}
	pending := pendingShares(t, e)
	if len(pending) != 2 {
		t.Fatalf("open requests = %d, want one per holder", len(pending))
	}
	byHolder := map[string]string{}
	for _, approval := range pending {
		byHolder[e.WsScalar(t, `SELECT proposed_change->>'holder_id' FROM approval WHERE id = $1`, approval)] = approval
	}

	decideShare(t, e, e.Rep1, byHolder[e.Rep1.String()], true)
	if readsMail(t, e, e.Rep3, id) {
		t.Fatal("the email opened while the second holder still holds it")
	}
	if n := e.WsCount(t, `SELECT count(*) FROM notice WHERE recipient_user_id = $1 AND kind = 'mail_share_closed'`, e.Rep3); n != 1 {
		t.Errorf("still-closed notices after the first approval = %d, want 1", n)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM notice WHERE recipient_user_id = $1 AND kind = 'mail_share_shared'`, e.Rep3); n != 0 {
		t.Errorf("shared notices after the first approval = %d, want none while the email is closed", n)
	}

	decideShare(t, e, e.Rep2, byHolder[e.Rep2.String()], true)
	if !readsMail(t, e, e.Rep3, id) {
		t.Error("the email stays closed after the last holder approved")
	}
	if n := e.WsCount(t, `SELECT count(*) FROM notice WHERE recipient_user_id = $1 AND kind = 'mail_share_shared'`, e.Rep3); n != 1 {
		t.Errorf("shared notices after the last approval = %d, want 1", n)
	}
}

func TestAHolderWhoLeftIsAskedThroughTheirStandIn(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := heldFor(t, e, "left-standin")
	deactivate(t, e, e.Rep1)

	before := presentation(t, e, e.Rep3, id).Access.Holders
	if before == nil || (*before)[0].Left != true || (*before)[0].AskGoesTo != activitiesapi.EmailHolderAskGoesToNobody || (*before)[0].CanAsk {
		t.Fatalf("holders before a hand-over = %+v, want a departed holder nobody answers for", before)
	}
	if _, err := mailShares(e).Ask(purgeCtx(e, e.Rep3), id, mailshare.Source{}); shareRefusalCode(err) != "owner_unavailable" {
		t.Fatalf("asking with nobody to answer: %v, want owner_unavailable", err)
	}

	handOverTo(t, e, e.Rep1, e.Rep2)
	if _, err := mailShares(e).Ask(purgeCtx(e, e.Rep3), id, mailshare.Source{}); err != nil {
		t.Fatalf("asking after the hand-over: %v", err)
	}
	pending := pendingShares(t, e)
	if len(pending) != 1 || e.WsScalar(t, `SELECT proposed_change->>'owner_id' FROM approval WHERE id = $1`, pending[0]) != e.Rep2.String() {
		t.Fatalf("open requests = %v, want one put to the stand-in", pending)
	}
	decideShare(t, e, e.Rep2, pending[0], true)
	if !readsMail(t, e, e.Rep3, id) {
		t.Error("the email stays closed after the stand-in shared it")
	}
}

func TestASeatThatCannotDiscoverTheEmailGetsNotFoundFromEveryOperation(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := seedDepartedMail(t, e, standInContact(t, e), heldMail{thread: "undiscoverable", status: "held", kind: "legal", unlinked: true})
	private := e.SeedContact(t, "Privat Kunde", &e.Rep1)
	ownerOnly := "owner"
	if _, err := e.Contacts.UpdateContact(e.Admin(), ids.From[ids.ContactKind](private), contacts.UpdateContactInput{Visibility: &ownerOnly}); err != nil {
		t.Fatalf("making the contact private: %v", err)
	}
	e.WsExec(t, `INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1, 'contact', $2)`, id, private)
	stranger := integration.OnSeat(e.As(e.Rep2, nil, principal.Permissions{
		Objects:  map[string]principal.ObjectGrant{"activity": {Read: true, Update: true}, "contact": {Read: true}},
		RowScope: principal.RowScopeOwn,
	}), principal.SeatFull)

	if _, err := mailShares(e).Ask(stranger, id, mailshare.Source{}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("asking about an email the seat cannot discover: %v, want not found", err)
	}
	if err := mailShares(e).Withdraw(stranger, id); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("withdrawing about an email the seat cannot discover: %v, want not found", err)
	}
	if _, err := e.Activities.GetEmailPresentation(stranger, ids.From[ids.ActivityKind](id), nil); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("reading an email the seat cannot discover: %v, want not found", err)
	}
	if n := len(pendingShares(t, e)); n != 0 {
		t.Errorf("open requests = %d, want none", n)
	}
}

func TestAnAgentNeitherAsksNorApprovesForItsUser(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := heldFor(t, e, "agent")
	agentFor := func(user ids.UUID) context.Context {
		p, _ := principal.Actor(purgeCtx(e, user))
		p.Type, p.OnBehalfOf, p.PassportID = principal.PrincipalAgent, user, ids.NewV7()
		p.Scopes = principal.NewScopeSet(principal.ScopeRead, principal.ScopeWrite)
		return principal.WithActor(context.Background(), p)
	}
	if _, err := mailShares(e).Ask(agentFor(e.Rep3), id, mailshare.Source{}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("an agent asking for its user: %v, want permission denied", err)
	}
	if _, err := mailShares(e).Ask(purgeCtx(e, e.Rep3), id, mailshare.Source{}); err != nil {
		t.Fatalf("asking: %v", err)
	}
	approval, err := ids.Parse(pendingShares(t, e)[0])
	if err != nil {
		t.Fatalf("parsing the request id: %v", err)
	}
	if _, err := NewApprovalsServiceWithEffects(e.Pool).Decide(agentFor(e.Rep1), ids.From[ids.ApprovalKind](approval), true, nil); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("an agent approving for the holder: %v, want permission denied", err)
	}
	if readsMail(t, e, e.Rep3, id) {
		t.Error("the email opened on an agent's approval")
	}
}

func TestAReadSeatSeesTheHolderAndHasNoButton(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	id := heldFor(t, e, "read-seat")
	reader := integration.OnSeat(purgeCtx(e, e.Rep3), principal.SeatRead)

	got, err := e.Activities.GetEmailPresentation(reader, ids.From[ids.ActivityKind](id), nil)
	if err != nil || got.Access.Holders == nil || len(*got.Access.Holders) != 1 || (*got.Access.Holders)[0].CanAsk {
		t.Fatalf("a read seat reads %+v (err %v), want the holder named and no button", got.Access.Holders, err)
	}
	if _, err := mailShares(e).Ask(reader, id, mailshare.Source{}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a read seat asking: %v, want permission denied", err)
	}
}
