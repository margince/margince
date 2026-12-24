// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package leadwork

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/contactenv"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// leadObjectGrant is what every seat below needs before row scope is even
// asked: the object grant to read and change a lead. The seats differ only in
// RowScope, which is the axis these tests are about.
func leadObjectGrant() map[string]principal.ObjectGrant {
	return map[string]principal.ObjectGrant{
		"lead":    {Create: true, Read: true, Update: true},
		"contact": {Create: true, Read: true, Update: true},
	}
}

func leadRepPerms() principal.Permissions {
	return principal.Permissions{
		RoleKeys: []string{"rep"},
		Objects:  leadObjectGrant(),
		RowScope: principal.RowScopeOwn,
	}
}

func leadManagerPerms() principal.Permissions {
	return principal.Permissions{
		RoleKeys: []string{"manager"},
		Objects:  leadObjectGrant(),
		RowScope: principal.RowScopeTeam,
	}
}

// seedOwnerlessLead mints a lead through the real writer and then clears its
// owner, which is the state an inbound capture or a departed rep leaves
// behind. Seeded through CreateLead rather than an INSERT so the row carries
// everything the production writer puts on it.
func seedOwnerlessLead(t *testing.T, e *contactenv.Env, name string) ids.LeadID {
	t.Helper()
	lead, _, err := e.Contacts.CreateLead(e.Admin(), contacts.CreateLeadInput{
		FullName: &name,
		Source:   "manual",
	})
	if err != nil {
		t.Fatalf("seeding lead %q: %v", name, err)
	}
	id := ids.From[ids.LeadKind](ids.UUID(lead.Id))
	e.WsExec(t, `UPDATE lead SET owner_id = NULL WHERE id = $1`, ids.UUID(lead.Id))
	return id
}

// setupStaffed gives every seat a rep's role, which a colleague needs to be
// handed a lead nobody owns.
func setupStaffed(t *testing.T) *contactenv.Env {
	t.Helper()
	e := contactenv.Setup(t)
	for _, seat := range []ids.UUID{e.Rep1, e.Rep2, e.Rep3} {
		e.WsExec(t, `INSERT INTO role_assignment (role_id, user_id) SELECT id, $1 FROM role WHERE key = 'rep'`, seat)
	}
	return e
}

func assignLead(actor context.Context, e *contactenv.Env, id ids.LeadID, dest ids.UUID) error {
	owner := ids.From[ids.UserKind](dest)
	_, err := e.Contacts.UpdateLead(actor, id, contacts.UpdateLeadInput{OwnerID: &owner})
	return err
}

// Inbound leads land ownerless, and somebody must route them out. Any seat that
// may update leads hands an ownerless lead, or one it may change, to any active
// colleague. A lead the caller may not change stays with its owner.
func TestALeadTheCallerMayChangeIsAssignableToAnyColleague(t *testing.T) {
	t.Parallel()
	e := setupStaffed(t)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, leadRepPerms())
	manager := e.As(e.Rep2, []ids.UUID{e.Team1}, leadManagerPerms())

	t.Run("a rep takes an ownerless lead for themselves", func(t *testing.T) {
		id := seedOwnerlessLead(t, e, "Rep Self Pickup")
		if err := assignLead(rep, e, id, e.Rep1); err != nil {
			t.Fatalf("a rep assigning an ownerless lead to themselves → %v, want allowed", err)
		}
		mustBeOwnedBy(rep, t, e, id, e.Rep1)
	})

	t.Run("a rep hands an ownerless lead to a teammate", func(t *testing.T) {
		id := seedOwnerlessLead(t, e, "Rep Hands Off")
		if err := assignLead(rep, e, id, e.Rep2); err != nil {
			t.Fatalf("a rep assigning an ownerless lead to a teammate → %v, want allowed", err)
		}
		mustBeOwnedBy(rep, t, e, id, e.Rep2)
	})

	t.Run("a rep hands their own lead to a colleague on another team", func(t *testing.T) {
		id := seedOwnerlessLead(t, e, "Rep Passes On")
		e.WsExec(t, `UPDATE lead SET owner_id = $1 WHERE id = $2`, e.Rep1, id.UUID)
		if err := assignLead(rep, e, id, e.Rep3); err != nil {
			t.Fatalf("a rep handing their own lead across teams → %v, want allowed", err)
		}
		mustBeOwnedBy(rep, t, e, id, e.Rep3)
	})

	t.Run("a rep may not take a colleague's lead off them", func(t *testing.T) {
		id := seedOwnerlessLead(t, e, "Rep Overreaches")
		e.WsExec(t, `UPDATE lead SET owner_id = $1 WHERE id = $2`, e.Rep3, id.UUID)
		if err := assignLead(rep, e, id, e.Rep2); !errors.Is(err, apperrors.ErrPermissionDenied) {
			t.Fatalf("a rep reassigning a lead they may not change → %v, want ErrPermissionDenied", err)
		}
		mustBeOwnedBy(rep, t, e, id, e.Rep3)
	})

	t.Run("a Team Lead routes an ownerless lead outside their own team", func(t *testing.T) {
		id := seedOwnerlessLead(t, e, "Manager Routes")
		if err := assignLead(manager, e, id, e.Rep3); err != nil {
			t.Fatalf("a manager assigning an ownerless lead to another team → %v, want allowed", err)
		}
		mustBeOwnedBy(manager, t, e, id, e.Rep3)
	})
}

func mustBeOwnedBy(reader context.Context, t *testing.T, e *contactenv.Env, id ids.LeadID, want ids.UUID) {
	t.Helper()
	got, err := e.Contacts.GetLead(reader, id, 0)
	if err != nil {
		t.Fatalf("reading the lead back: %v", err)
	}
	if got.OwnerId == nil || ids.UUID(*got.OwnerId) != want {
		t.Errorf("owner = %v, want %v", got.OwnerId, want)
	}
}

// The destination is a seat, not a row in app_user. A suspended colleague, an
// archived one and an agent are all present in the table and none of them can
// do lead work, so handing them a lead files it where nobody will answer it.
func TestALeadIsNeverAssignedToASeatThatCannotWorkIt(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	admin := e.Admin()

	cases := []struct {
		name    string
		prepare func(t *testing.T, target ids.UUID)
	}{
		{"suspended", func(t *testing.T, target ids.UUID) {
			e.WsExec(t, `UPDATE app_user SET status = 'suspended' WHERE id = $1`, target)
		}},
		{"archived", func(t *testing.T, target ids.UUID) {
			e.WsExec(t, `UPDATE app_user SET archived_at = now() WHERE id = $1`, target)
		}},
		{"an agent", func(t *testing.T, target ids.UUID) {
			e.WsExec(t, `UPDATE app_user SET is_agent = true WHERE id = $1`, target)
		}},
		{"a read seat", func(t *testing.T, target ids.UUID) {
			e.WsExec(t, `UPDATE app_user SET seat_type = 'read' WHERE id = $1`, target)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name+" is refused as a destination", func(t *testing.T) {
			id := seedOwnerlessLead(t, e, "Dest "+tc.name)
			// Restored after the case so the seats stay shared fixtures.
			before := e.WsCount(t, `SELECT count(*) FROM app_user WHERE id = $1`, e.Rep3)
			if before != 1 {
				t.Fatalf("Rep3 is not a seeded seat, so this case proves nothing")
			}
			tc.prepare(t, e.Rep3)
			defer e.WsExec(t, `UPDATE app_user SET status = 'active', archived_at = NULL,
				is_agent = false, seat_type = 'full' WHERE id = $1`, e.Rep3)

			err := assignLead(admin, e, id, e.Rep3)
			if !errors.As(err, new(*auth.AssigneeNotAllowedError)) {
				t.Fatalf("assigning to a %s seat → %v, want AssigneeNotAllowedError", tc.name, err)
			}
			mustStayUnowned(t, e, id)
		})
	}
}

// The ownerless door is for ASSIGNMENT and nothing else. Without this, a seat
// that may not touch the lead could ride a score or a status change in beside
// the owner and rewrite a record it has no authority over.
func TestTheOwnerlessDoorCarriesOwnershipAndNoOtherField(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	manager := e.As(e.Rep2, []ids.UUID{e.Team1}, leadManagerPerms())
	id := seedOwnerlessLead(t, e, "Mixed Patch")

	owner := ids.From[ids.UserKind](e.Rep1)
	title := "VP Engineering"
	_, err := e.Contacts.UpdateLead(manager, id, contacts.UpdateLeadInput{
		OwnerID: &owner,
		Title:   &title,
	})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("an owner change carrying a title on an ownerless lead → %v, want ErrPermissionDenied", err)
	}
	mustStayUnowned(t, e, id)
	if n := e.WsCount(t, `SELECT count(*) FROM lead WHERE id = $1 AND title = $2`, id.UUID, title); n != 0 {
		t.Errorf("the refused patch wrote the title anyway")
	}
}

// A lead that is already somebody's stays theirs. The ownerless arm widens the
// door for a record nobody owns, and this is the assertion that it widened
// nothing else: a stranger's lead answers the same refusal it always did.
func TestAnotherSeatsLeadIsStillNotAssignableByAStranger(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	stranger := e.As(e.Rep3, []ids.UUID{e.Team2}, leadRepPerms())

	name := "Owned By Rep1"
	ownedBy := ids.From[ids.UserKind](e.Rep1)
	lead, _, err := e.Contacts.CreateLead(e.Admin(), contacts.CreateLeadInput{
		FullName: &name, Source: "manual", OwnerID: &ownedBy,
	})
	if err != nil {
		t.Fatalf("seeding an owned lead: %v", err)
	}
	id := ids.From[ids.LeadKind](ids.UUID(lead.Id))

	if err := assignLead(stranger, e, id, e.Rep3); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a stranger taking a colleague's lead → %v, want ErrPermissionDenied", err)
	}
	got, err := e.Contacts.GetLead(e.Admin(), id, 0)
	if err != nil {
		t.Fatalf("reading the lead back: %v", err)
	}
	if got.OwnerId == nil || ids.UUID(*got.OwnerId) != e.Rep1 {
		t.Errorf("owner after the refused assignment = %v, want Rep1 untouched", got.OwnerId)
	}
}

// The create path is the second way an owner reaches a lead, and it is the one
// a plan that only guarded the update would have missed. CSV and mirror
// imports reach the same body through CreateLeadTx.
func TestACreatedLeadCannotNameAnIneligibleOwner(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	e.WsExec(t, `UPDATE app_user SET status = 'suspended' WHERE id = $1`, e.Rep3)
	defer e.WsExec(t, `UPDATE app_user SET status = 'active' WHERE id = $1`, e.Rep3)

	name := "Created For A Suspended Seat"
	owner := ids.From[ids.UserKind](e.Rep3)
	_, _, err := e.Contacts.CreateLead(e.Admin(), contacts.CreateLeadInput{
		FullName: &name, Source: "manual", OwnerID: &owner,
	})
	if !errors.As(err, new(*auth.AssigneeNotAllowedError)) {
		t.Fatalf("creating a lead owned by a suspended seat → %v, want AssigneeNotAllowedError", err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM lead WHERE full_name = $1`, name); n != 0 {
		t.Errorf("the refused create landed %d lead rows, want 0", n)
	}
}

// An invited colleague may be named as the owner of a NEW lead, as on every
// other record's create: an import creates records on behalf of colleagues who
// have not signed in yet. Handing an EXISTING lead to them is routing, which
// still asks for an active seat.
func TestACreatedLeadMayNameAnInvitedColleague(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	e.WsExec(t, `UPDATE app_user SET status = 'invited' WHERE id = $1`, e.Rep3)
	defer e.WsExec(t, `UPDATE app_user SET status = 'active' WHERE id = $1`, e.Rep3)

	name := "Created For An Invited Seat"
	owner := ids.From[ids.UserKind](e.Rep3)
	lead, _, err := e.Contacts.CreateLead(e.Admin(), contacts.CreateLeadInput{
		FullName: &name, Source: "manual", OwnerID: &owner,
	})
	if err != nil {
		t.Fatalf("creating a lead owned by an invited seat → %v, want it created", err)
	}
	if lead.OwnerId == nil || ids.UUID(*lead.OwnerId) != e.Rep3 {
		t.Errorf("owner = %v, want the invited seat", lead.OwnerId)
	}

	unowned := seedOwnerlessLead(t, e, "Unowned, Then Routed")
	if err := assignLead(e.Admin(), e, unowned, e.Rep3); !errors.As(err, new(*auth.AssigneeNotAllowedError)) {
		t.Fatalf("assigning an existing lead to an invited seat → %v, want AssigneeNotAllowedError", err)
	}
}

func mustStayUnowned(t *testing.T, e *contactenv.Env, id ids.LeadID) {
	t.Helper()
	if n := e.WsCount(t, `SELECT count(*) FROM lead WHERE id = $1 AND owner_id IS NULL`, id.UUID); n != 1 {
		t.Errorf("the lead did not stay unowned after a refused assignment")
	}
}

// Two seats reaching for the same ownerless lead: one gets it, and the other
// does not quietly take it away again.
//
// The gate turns on whether the lead is ownerless, so that fact has to be read
// under the row lock. Read unlocked, both callers see "nobody owns this", both
// pass, and the second write lands on a lead the first had just taken — a
// record the loser could not otherwise have touched at all.
func TestTwoSeatsRacingForOneOwnerlessLeadDoNotBothWin(t *testing.T) {
	t.Parallel()
	e := setupStaffed(t)
	id := seedOwnerlessLead(t, e, "Contested")
	first := e.As(e.Rep1, []ids.UUID{e.Team1}, leadRepPerms())
	second := e.As(e.Rep3, []ids.UUID{e.Team2}, leadRepPerms())

	var running sync.WaitGroup
	errs := make([]error, 2)
	start := make(chan struct{})
	for slot, actor := range []context.Context{first, second} {
		running.Add(1)
		go func(slot int, actor context.Context, dest ids.UUID) {
			defer running.Done()
			<-start
			errs[slot] = assignLead(actor, e, id, dest)
		}(slot, actor, []ids.UUID{e.Rep1, e.Rep3}[slot])
	}
	close(start)
	running.Wait()

	// Whoever the row ended up with, it is one of the two and the OTHER one's
	// call must not have reported success: a refused assignment that answers
	// nil is the shape that loses a lead silently.
	if e.WsCount(t, `SELECT count(*) FROM lead WHERE id = $1 AND owner_id IS NULL`, id.UUID) == 1 {
		t.Fatal("the contested lead ended ownerless: neither racer took it")
	}
	winner := 0
	if e.WsCount(t, `SELECT count(*) FROM lead WHERE id = $1 AND owner_id = $2`, id.UUID, e.Rep3) == 1 {
		winner = 1
	}
	if errs[winner] != nil {
		t.Errorf("the seat that owns the lead reported %v, want success", errs[winner])
	}
	if errs[1-winner] == nil {
		t.Errorf("the seat that did NOT get the lead reported success: " +
			"the other call wrote nothing and said it had")
	}
}

// A manager works the queue a screenful at a time, and the rows answer one at
// a time: a selection where one lead moved under the reader and another is
// somebody else's must still assign the rest.
//
// This is the difference between a bulk verb over a work queue and one over a
// conversation. relinkActivities refuses everything when one row refuses,
// because its rows belong together; these do not.
func TestBulkAssignAnswersForEachLeadSeparately(t *testing.T) {
	t.Parallel()
	e := setupStaffed(t)
	manager := e.As(e.Rep2, []ids.UUID{e.Team1}, leadManagerPerms())

	movable := seedOwnerlessLead(t, e, "Bulk Movable")
	alsoMovable := seedOwnerlessLead(t, e, "Bulk Also Movable")
	stale := seedOwnerlessLead(t, e, "Bulk Stale")

	// A lead owned by somebody outside the manager's team: theirs to see and
	// not theirs to hand on.
	strangerName := "Bulk Stranger's"
	strangerOwner := ids.From[ids.UserKind](e.Rep3)
	strangerLead, _, err := e.Contacts.CreateLead(e.Admin(), contacts.CreateLeadInput{
		FullName: &strangerName, Source: "manual", OwnerID: &strangerOwner,
	})
	if err != nil {
		t.Fatalf("seeding the stranger's lead: %v", err)
	}

	staleVersion := int64(1)
	outcomes, err := e.Contacts.AssignLeads(manager, contacts.AssignLeadsInput{
		OwnerID: new(ids.From[ids.UserKind](e.Rep1)),
		Leads: []contacts.AssignLeadItem{
			{ID: movable},
			{ID: ids.From[ids.LeadKind](ids.UUID(strangerLead.Id))},
			{ID: stale, IfVersion: &staleVersion},
			{ID: alsoMovable},
		},
	})
	if err != nil {
		t.Fatalf("a bulk assign carrying refusable rows failed as a whole: %v", err)
	}
	if len(outcomes) != 4 {
		t.Fatalf("%d outcomes for 4 named leads: every row answers", len(outcomes))
	}
	want := []crmcontracts.AssignLeadOutcomeKind{
		crmcontracts.AssignLeadOutcomeKindAssigned,
		crmcontracts.AssignLeadOutcomeKindForbidden,
		crmcontracts.AssignLeadOutcomeKindConflict,
		crmcontracts.AssignLeadOutcomeKindAssigned,
	}
	for i, got := range outcomes {
		if got.Outcome != want[i] {
			t.Errorf("row %d answered %q, want %q", i, got.Outcome, want[i])
		}
	}
	// The two that could move did, and the two that could not are untouched.
	for _, id := range []ids.LeadID{movable, alsoMovable} {
		if e.WsCount(t, `SELECT count(*) FROM lead WHERE id = $1 AND owner_id = $2`, id.UUID, e.Rep1) != 1 {
			t.Errorf("a lead reported assigned did not move")
		}
	}
	if e.WsCount(t, `SELECT count(*) FROM lead WHERE id = $1 AND owner_id IS NULL`, stale.UUID) != 1 {
		t.Errorf("the stale-version lead moved anyway")
	}
	if e.WsCount(t, `SELECT count(*) FROM lead WHERE id = $1 AND owner_id = $2`,
		ids.UUID(strangerLead.Id), e.Rep3) != 1 {
		t.Errorf("the stranger's lead was taken off them")
	}
}

// An ineligible destination stops the run before it starts. Discovering it on
// row thirty would leave the reader twenty-nine writes to undo by hand.
func TestBulkAssignRefusesAnIneligibleOwnerBeforeWritingAnything(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	first := seedOwnerlessLead(t, e, "Bulk Untouched One")
	second := seedOwnerlessLead(t, e, "Bulk Untouched Two")
	e.WsExec(t, `UPDATE app_user SET status = 'suspended' WHERE id = $1`, e.Rep3)
	defer e.WsExec(t, `UPDATE app_user SET status = 'active' WHERE id = $1`, e.Rep3)

	_, err := e.Contacts.AssignLeads(e.Admin(), contacts.AssignLeadsInput{
		OwnerID: new(ids.From[ids.UserKind](e.Rep3)),
		Leads:   []contacts.AssignLeadItem{{ID: first}, {ID: second}},
	})
	if !errors.As(err, new(*auth.AssigneeNotAllowedError)) {
		t.Fatalf("a bulk assign to a suspended seat → %v, want AssigneeNotAllowedError", err)
	}
	for _, id := range []ids.LeadID{first, second} {
		mustStayUnowned(t, e, id)
	}
}

// A rep hands a lead they may change to a colleague, and keeps off a
// colleague's lead. Bulk answers as one at a time does, because the same
// writer runs.
func TestBulkAssignHoldsTheSameRuleAsTheSingleWrite(t *testing.T) {
	t.Parallel()
	e := setupStaffed(t)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, leadRepPerms())
	ownerless := seedOwnerlessLead(t, e, "Bulk Rep Hands On")
	theirs := seedOwnerlessLead(t, e, "Bulk Rep Reach")
	e.WsExec(t, `UPDATE lead SET owner_id = $1 WHERE id = $2`, e.Rep3, theirs.UUID)

	outcomes, err := e.Contacts.AssignLeads(rep, contacts.AssignLeadsInput{
		OwnerID: new(ids.From[ids.UserKind](e.Rep2)),
		Leads:   []contacts.AssignLeadItem{{ID: ownerless}, {ID: theirs}},
	})
	if err != nil {
		t.Fatalf("a rep bulk-assigning to a teammate: %v", err)
	}
	want := map[ids.LeadID]crmcontracts.AssignLeadOutcomeKind{
		ownerless: crmcontracts.AssignLeadOutcomeKindAssigned,
		theirs:    crmcontracts.AssignLeadOutcomeKindForbidden,
	}
	if len(outcomes) != len(want) {
		t.Fatalf("%d outcomes for %d named leads: every row answers", len(outcomes), len(want))
	}
	for _, outcome := range outcomes {
		if outcome.Outcome != want[outcome.LeadID] {
			t.Errorf("lead %s answered %q, want %q", outcome.LeadID, outcome.Outcome, want[outcome.LeadID])
		}
	}
	mustBeOwnedBy(rep, t, e, ownerless, e.Rep2)
	mustBeOwnedBy(rep, t, e, theirs, e.Rep3)
}

// One lead the colleague may not work never hides what became of the others.
func TestBulkAssignAnswersForEveryLeadWhenTheColleagueMayNotHaveOne(t *testing.T) {
	t.Parallel()
	e := setupStaffed(t)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, leadRepPerms())
	mine, ownerless := seedOwnerlessLead(t, e, "Bulk Mine"), seedOwnerlessLead(t, e, "Bulk Nobody's")
	e.WsExec(t, `UPDATE lead SET owner_id = $1 WHERE id = $2`, e.Rep1, mine.UUID)
	e.WsExec(t, `DELETE FROM role_assignment WHERE user_id = $1`, e.Rep2)

	outcomes, err := e.Contacts.AssignLeads(rep, contacts.AssignLeadsInput{
		OwnerID: new(ids.From[ids.UserKind](e.Rep2)),
		Leads:   []contacts.AssignLeadItem{{ID: mine}, {ID: ownerless}},
	})
	if err != nil {
		t.Fatalf("bulk-assigning to a colleague without a role: %v", err)
	}
	if len(outcomes) != 2 || outcomes[0].Outcome != crmcontracts.AssignLeadOutcomeKindAssigned || outcomes[1].Outcome != crmcontracts.AssignLeadOutcomeKindForbidden {
		t.Fatalf("outcomes = %+v, want the rep's own lead assigned and the other refused", outcomes)
	}
	mustStayUnowned(t, e, ownerless)
}

// A null owner hands a selection back to the unassigned queue. The rule is the
// single clear's: a rep clears their own lead and not a colleague's.
func TestBulkAssignToNobodyReturnsTheLeadsToTheQueue(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	rep := e.As(e.Rep1, []ids.UUID{e.Team1}, leadRepPerms())
	mine := seedOwnerlessLead(t, e, "Bulk Back To Queue")
	theirs := seedOwnerlessLead(t, e, "Bulk Not Mine To Drop")
	e.WsExec(t, `UPDATE lead SET owner_id = $1 WHERE id = $2`, e.Rep1, mine.UUID)
	e.WsExec(t, `UPDATE lead SET owner_id = $1 WHERE id = $2`, e.Rep3, theirs.UUID)

	outcomes, err := e.Contacts.AssignLeads(rep, contacts.AssignLeadsInput{
		Leads: []contacts.AssignLeadItem{{ID: mine}, {ID: theirs}},
	})
	if err != nil {
		t.Fatalf("a rep handing leads back to the queue: %v", err)
	}
	want := map[ids.LeadID]crmcontracts.AssignLeadOutcomeKind{
		mine:   crmcontracts.AssignLeadOutcomeKindAssigned,
		theirs: crmcontracts.AssignLeadOutcomeKindForbidden,
	}
	for _, outcome := range outcomes {
		if outcome.Outcome != want[outcome.LeadID] {
			t.Errorf("lead %s answered %q, want %q", outcome.LeadID, outcome.Outcome, want[outcome.LeadID])
		}
	}
	mustStayUnowned(t, e, mine)
	if e.WsCount(t, `SELECT count(*) FROM lead WHERE id = $1 AND owner_id = $2`, theirs.UUID, e.Rep3) != 1 {
		t.Errorf("a colleague's lead lost its owner to a rep who may not change it")
	}
}

// The contract says 1..500 and nothing between the wire and the store reads
// that: this installation runs no request-validator middleware, so a cap
// declared in the schema alone is a cap on nothing.
func TestBulkAssignEnforcesItsOwnSizeCap(t *testing.T) {
	t.Parallel()
	e := contactenv.Setup(t)
	owner := new(ids.From[ids.UserKind](e.Rep1))

	if _, err := e.Contacts.AssignLeads(e.Admin(), contacts.AssignLeadsInput{
		OwnerID: owner,
	}); err == nil {
		t.Error("a bulk assign naming no leads was accepted, want a refusal")
	}

	tooMany := make([]contacts.AssignLeadItem, 501)
	for i := range tooMany {
		tooMany[i] = contacts.AssignLeadItem{ID: ids.New[ids.LeadKind]()}
	}
	if _, err := e.Contacts.AssignLeads(e.Admin(), contacts.AssignLeadsInput{
		OwnerID: owner, Leads: tooMany,
	}); err == nil {
		t.Error("a bulk assign naming 501 leads was accepted, want a refusal")
	}
}

func TestAssigningALeadToItsCurrentOwnerWritesNothing(t *testing.T) {
	t.Parallel()
	e := setupStaffed(t)
	admin := e.Admin()
	id := seedOwnerlessLead(t, e, "Already Theirs")
	if err := assignLead(admin, e, id, e.Rep1); err != nil {
		t.Fatalf("first assignment: %v", err)
	}
	before, err := e.Contacts.GetLead(admin, id, 0)
	if err != nil {
		t.Fatalf("reading the lead: %v", err)
	}
	// Every write's event rides with its audit row, so an unchanged count proves both.
	const auditRows = `SELECT count(*) FROM audit_log WHERE entity_id = $1`
	auditBefore := e.WsCount(t, auditRows, id)

	got, err := e.Contacts.AssignLeads(admin, contacts.AssignLeadsInput{
		OwnerID: new(ids.From[ids.UserKind](e.Rep1)),
		Leads:   []contacts.AssignLeadItem{{ID: id, IfVersion: before.Version}},
	})
	if err != nil {
		t.Fatalf("bulk assignment to the current owner: %v", err)
	}

	if len(got) != 1 || got[0].Outcome != crmcontracts.AssignLeadOutcomeKindAssigned {
		t.Fatalf("outcomes = %+v, want one assigned", got)
	}
	if got[0].Version == nil || *got[0].Version != *before.Version {
		t.Errorf("version after a no-op assignment = %v, want the unchanged %d", got[0].Version, *before.Version)
	}
	after, err := e.Contacts.GetLead(admin, id, 0)
	if err != nil {
		t.Fatalf("re-reading the lead: %v", err)
	}
	if *after.Version != *before.Version {
		t.Errorf("lead version moved from %d to %d on an assignment that changes nothing", *before.Version, *after.Version)
	}
	if got := e.WsCount(t, auditRows, id); got != auditBefore {
		t.Errorf("an assignment that changes nothing wrote %d audit rows", got-auditBefore)
	}
}
