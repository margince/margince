// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

// A member's "known personally" mark: what it allows, for whom, and what still
// beats it. Every case goes through MarkKnownPersonally, the writer the
// endpoint calls, and asks the verdict the composer and the send check share.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const knownReason = "We sat next to each other at university"

// as is the environment's actor, replaced by a colleague (another human) or by
// an agent working for the given member.
func (e *qualifyingEnv) as(t *testing.T, mutate func(p *principal.Principal)) context.Context {
	t.Helper()
	actor, ok := principal.Actor(e.ctx)
	if !ok {
		t.Fatal("the test context carries no actor")
	}
	mutate(&actor)
	return principal.WithActor(e.ctx, actor)
}

func (e *qualifyingEnv) colleague(t *testing.T) context.Context {
	t.Helper()
	other := ids.NewV7()
	return e.as(t, func(p *principal.Principal) { p.UserID, p.ID = other, principal.HumanIDPrefix+other.String() })
}

func (e *qualifyingEnv) agentFor(t *testing.T, member ids.UUID) context.Context {
	t.Helper()
	return e.as(t, func(p *principal.Principal) {
		p.Type, p.ID, p.UserID, p.OnBehalfOf = principal.PrincipalAgent, "agent:assistant", member, member
		p.PassportID = ids.NewV7()
	})
}

func (e *qualifyingEnv) verdictFor(ctx context.Context, t *testing.T, purpose PurposeRow) Verdict {
	t.Helper()
	now := clocktest.Now(t)
	var out Verdict
	if err := e.store.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = GuardVerdictForContact(ctx, tx, e.contact.String(), purpose, now.Add(-defaultReplyWindow), now, MarketingContext{}.sentBy(storekit.SenderOf(ctx), true))
		return err
	}); err != nil {
		t.Fatalf("reading the verdict: %v", err)
	}
	return out
}

func (e *qualifyingEnv) mark(t *testing.T) {
	t.Helper()
	if _, err := e.store.MarkKnownPersonally(e.ctx, e.contact, knownReason); err != nil {
		t.Fatalf("marking the contact: %v", err)
	}
}

func (e *qualifyingEnv) auditCount(t *testing.T, key string) int {
	t.Helper()
	var n int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_log WHERE entity_id = $1 AND after ? $2`, e.contact, key).Scan(&n); err != nil {
		t.Fatalf("counting audit rows: %v", err)
	}
	return n
}

func (e *qualifyingEnv) marketingPurpose(t *testing.T) PurposeRow {
	t.Helper()
	id := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO consent_purpose (id, key, label, class, requires_double_opt_in)
		VALUES ($1, 'newsletter', 'Newsletter', 'marketing', false)`, id); err != nil {
		t.Fatal(err)
	}
	return PurposeRow{ID: id.String(), Key: "newsletter", Label: "Newsletter", Class: ClassMarketing}
}

func TestAMarkAllowsTheMembersOwnMailWithTheirReason(t *testing.T) {
	t.Parallel()
	e := setupQualifying(t)
	if before := e.verdict(t); before.State != VerdictUnknown {
		t.Fatalf("before the mark: %q, want unknown", before.State)
	}
	e.mark(t)

	got := e.verdict(t)
	if got.State != VerdictAllowed || got.ReasonCode != ReasonKnownPersonally {
		t.Fatalf("after the mark: %q %q, want allowed known_personally", got.State, got.ReasonCode)
	}
	if want := "you know them personally: " + knownReason; got.Reason != want {
		t.Errorf("reason = %q, want %q", got.Reason, want)
	}
	if got.QualifyingDerived {
		t.Error("the mark is a recorded row; nothing is left to stamp")
	}
	if batch := e.batchGuard(t); batch.Verdict != VerdictAllowed || batch.ReasonCode != ReasonKnownPersonally {
		t.Errorf("the list guard answers %+v, want allowed known_personally", batch)
	}
}

func TestAMarkHasNoTimeWindow(t *testing.T) {
	t.Parallel()
	e := setupQualifying(t)
	e.mark(t)
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE consent_qualifying_event SET occurred_at = now() - interval '5 years' WHERE contact_id = $1`, e.contact); err != nil {
		t.Fatal(err)
	}
	if got := e.verdict(t); got.State != VerdictAllowed || got.ReasonCode != ReasonKnownPersonally {
		t.Errorf("a five-year-old mark answers %q %q, want allowed known_personally", got.State, got.ReasonCode)
	}
}

func TestAColleagueStillSeesUnknown(t *testing.T) {
	t.Parallel()
	e := setupQualifying(t)
	e.mark(t)
	colleague := e.colleague(t)

	got := e.verdictFor(colleague, t, e.correspondence)
	if got.State != VerdictUnknown || got.ReasonCode != ReasonNoConnection {
		t.Errorf("a colleague's check answers %q %q, want unknown no_connection", got.State, got.ReasonCode)
	}
	if err := e.store.UnmarkKnownPersonally(colleague, e.contact); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("a colleague removing the member's mark: err = %v, want not found", err)
	}
	if got := e.verdict(t); got.State != VerdictAllowed {
		t.Errorf("the colleague's attempt changed the member's answer to %q", got.State)
	}
}

func TestAnAgentForAnotherMemberDoesNotSeeTheMark(t *testing.T) {
	t.Parallel()
	e := setupQualifying(t)
	e.mark(t)

	other := e.verdictFor(e.agentFor(t, ids.NewV7()), t, e.correspondence)
	if other.State != VerdictUnknown {
		t.Errorf("an agent for another member answers %q (%s), want unknown", other.State, other.ReasonCode)
	}
	same := e.verdictFor(e.agentFor(t, e.user), t, e.correspondence)
	if same.State != VerdictAllowed || same.ReasonCode != ReasonKnownPersonally {
		t.Errorf("the member's own agent answers %q %q, want allowed known_personally", same.State, same.ReasonCode)
	}
}

func TestAnAutomationDoesNotSeeTheMark(t *testing.T) {
	t.Parallel()
	e := setupQualifying(t)
	e.mark(t)
	system := e.as(t, func(p *principal.Principal) {
		p.Type, p.ID, p.UserID, p.OnBehalfOf = principal.PrincipalSystem, "system:comms-send", ids.Nil, ids.Nil
	})
	if got := e.verdictFor(system, t, e.correspondence); got.State != VerdictUnknown {
		t.Errorf("an automation answers %q (%s), want unknown", got.State, got.ReasonCode)
	}
}

func TestAMarkNeverAllowsMarketing(t *testing.T) {
	t.Parallel()
	e := setupQualifying(t)
	e.mark(t)
	if got := e.verdictFor(e.ctx, t, e.marketingPurpose(t)); got.State == VerdictAllowed {
		t.Errorf("a newsletter to a marked contact answers %q (%s), want it not allowed", got.State, got.ReasonCode)
	}
}

func TestAnObjectionBeatsTheMark(t *testing.T) {
	t.Parallel()
	e := setupQualifying(t)
	e.mark(t)
	e.grant(t, "withdrawn")
	if got := e.verdict(t); got.State != VerdictBlocked || got.ReasonCode != ReasonObjection {
		t.Errorf("after an objection: %q %q, want blocked objection", got.State, got.ReasonCode)
	}
	e2 := setupQualifying(t)
	e2.mark(t)
	e2.suppress(t, "subject_request")
	if got := e2.verdict(t); got.State != VerdictBlocked {
		t.Errorf("after a subject request: %q %q, want blocked", got.State, got.ReasonCode)
	}
}

func TestRemovingTheMarkGoesBackToWhatTheRecordShows(t *testing.T) {
	t.Parallel()
	e := setupQualifying(t)
	e.mark(t)
	if err := e.store.UnmarkKnownPersonally(e.ctx, e.contact); err != nil {
		t.Fatalf("removing the mark: %v", err)
	}
	if got := e.verdict(t); got.State != VerdictUnknown || got.ReasonCode != ReasonNoConnection {
		t.Errorf("after removal: %q %q, want unknown no_connection", got.State, got.ReasonCode)
	}
	if err := e.store.UnmarkKnownPersonally(e.ctx, e.contact); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("removing twice: err = %v, want not found", err)
	}
}

func TestSettingAndRemovingEachLeaveOneAuditRow(t *testing.T) {
	t.Parallel()
	e := setupQualifying(t)
	e.mark(t)
	e.mark(t)
	if n := e.auditCount(t, "qualifying_event"); n != 1 {
		t.Errorf("marking twice left %d audit rows, want 1", n)
	}
	if err := e.store.UnmarkKnownPersonally(e.ctx, e.contact); err != nil {
		t.Fatal(err)
	}
	if n := e.auditCount(t, "qualifying_event_retracted"); n != 1 {
		t.Errorf("removing left %d audit rows, want 1", n)
	}
	var actor, note string
	if err := e.owner.QueryRow(context.Background(), `
		SELECT actor_id, after->>'note' FROM audit_log
		WHERE entity_id = $1 AND after ? 'qualifying_event'`, e.contact).Scan(&actor, &note); err != nil {
		t.Fatal(err)
	}
	if actor != principal.HumanIDPrefix+e.user.String() || note != knownReason {
		t.Errorf("the set audit row names %q and %q, want the member and the reason", actor, note)
	}
}

func TestTheMarkNeedsAReasonAndStaysWithinTheLimit(t *testing.T) {
	t.Parallel()
	e := setupQualifying(t)
	for name, reason := range map[string]string{"blank": "  ", "long": strings.Repeat("x", noteMaxRunes+1)} {
		var invalid *InvalidQualifyingEventError
		if _, err := e.store.MarkKnownPersonally(e.ctx, e.contact, reason); !errors.As(err, &invalid) || invalid.Field != fieldNote {
			t.Errorf("a %s reason: err = %v, want a refusal naming the note", name, err)
		}
	}
}

func TestAMarkIsKeptOutOfTheGenericExchangeRoutes(t *testing.T) {
	t.Parallel()
	e := setupQualifying(t)
	e.mark(t)
	var id ids.UUID
	if err := e.owner.QueryRow(context.Background(),
		`SELECT id FROM consent_qualifying_event WHERE contact_id = $1`, e.contact).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := e.store.RetractQualifyingEvent(e.colleague(t), e.contact, id); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("a colleague retracting the mark through the generic route: err = %v, want not found", err)
	}
	if got := e.verdictFor(e.colleague(t), t, e.correspondence); got.State != VerdictUnknown {
		t.Errorf("a colleague sees %q on a marked contact", got.State)
	}
}
