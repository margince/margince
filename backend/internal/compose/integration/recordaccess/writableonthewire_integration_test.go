// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package recordaccess

// The `writable` flag a record carries must mean what it says.
//
// A client draws its edit affordances from it, so a flag that is merely PRESENT
// is worse than none: it would put a save button on a row the server then
// refuses, which is the guess this field exists to replace. The test is
// therefore not "the flag is set" but "the flag agrees with the mutation" —
// writable is true exactly when the write is admitted.
//
// It is UX honesty and never enforcement. The server's own gate is asserted
// separately, in writeauthority_integration_test.go and the agent parity suite;
// nothing here would change if a client ignored the flag entirely.

import (
	"context"
	"maps"
	"strconv"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestARecordSaysWhetherItIsThisCallersToChange(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	svc := identity.NewService(e.Pool)
	pipeline, open, _ := recordfixture.DealFixture(t, e)
	title := "Changed by the writable suite"

	mine := e.SeedContact(t, "My contact", &e.Rep1)
	theirs := e.SeedContact(t, "Their contact", &e.Rep3)
	shared := e.SeedContact(t, "Shared contact", &e.Rep3)
	e.GrantRole(t, e.Rep1, "rep")
	if _, err := svc.CreateRecordGrant(e.Admin(), identity.CreateGrantInput{
		RecordType: "contact", RecordID: shared,
		SubjectType: "user", SubjectID: e.Rep1, Access: "write",
	}); err != nil {
		t.Fatalf("sharing the contact at write: %v", err)
	}
	myDeal := e.SeedDeal(t, "My deal", pipeline, open, &e.Rep1)
	theirDeal := e.SeedDeal(t, "Their deal", pipeline, open, &e.Rep3)

	rep := asFullSeat(e, testworkspace.AccountRepPerms)

	// contact
	for _, row := range []struct {
		name string
		id   ids.UUID
		want bool
	}{
		{"a contact they own", mine, true},
		{"a colleague's contact", theirs, false},
		{"a contact shared with them at write", shared, true},
	} {
		got, err := e.Contacts.GetContact(rep, ids.From[ids.ContactKind](row.id), storekit.LiveOnly)
		if err != nil {
			t.Fatalf("reading %s: %v", row.name, err)
		}
		if got.Writable == nil {
			t.Fatalf("%s came back with no writable flag at all — absent means not writable to a "+
				"client, so a row that IS writable would lose its edit affordances", row.name)
		}
		if *got.Writable != row.want {
			t.Errorf("%s reports writable=%v, want %v", row.name, *got.Writable, row.want)
		}
		// The flag is only worth anything if it agrees with the gate. Drive the
		// mutation and compare: a flag that said yes to a write the server
		// refuses is the defect this field was added to prevent.
		_, err = e.Contacts.UpdateContact(rep, ids.From[ids.ContactKind](row.id),
			contacts.UpdateContactInput{Title: &title})
		if admitted := err == nil; admitted != row.want {
			t.Errorf("%s says writable=%v but the update was admitted=%v — the flag and the gate "+
				"disagree, and the flag is what a client draws its buttons from",
				row.name, row.want, admitted)
		}
	}

	// deal
	for _, row := range []struct {
		name string
		id   ids.UUID
		want bool
	}{
		{"a deal they own", myDeal, true},
		{"a colleague's deal", theirDeal, false},
	} {
		got, err := e.Deals.GetDeal(rep, ids.From[ids.DealKind](row.id), storekit.LiveOnly)
		if err != nil {
			t.Fatalf("reading %s: %v", row.name, err)
		}
		if got.Writable == nil {
			t.Fatalf("%s came back with no writable flag at all", row.name)
		}
		if *got.Writable != row.want {
			t.Errorf("%s reports writable=%v, want %v", row.name, *got.Writable, row.want)
		}
		_, err = e.Deals.UpdateDeal(rep, ids.From[ids.DealKind](row.id),
			deals.UpdateDealInput{Name: &title})
		if admitted := err == nil; admitted != row.want {
			t.Errorf("%s says writable=%v but the update was admitted=%v",
				row.name, row.want, admitted)
		}
	}
}

// TestAMutationEchoCarriesWritabilityToo guards the case a single GET does not:
// the row a PATCH or a create hands back is a different code path, and absent
// reads as NOT writable — so a missing stamp takes the edit buttons away from
// the owner in the moment right after they saved.
func TestAMutationEchoCarriesWritabilityToo(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	rep := asFullSeat(e, companyWriterPermsFor(t))
	name := "Echo Test GmbH"

	created, err := e.Contacts.CreateCompany(rep, contacts.CreateCompanyInput{
		DisplayName: name, Source: "manual",
	})
	if err != nil {
		t.Fatalf("creating the company: %v", err)
	}
	if created.Writable == nil || !*created.Writable {
		t.Errorf("the CREATE echo reports writable=%s for the row its own caller just made and owns",
			flagText(created.Writable))
	}

	changed := "Echo Test GmbH II"
	updated, err := e.Contacts.UpdateCompany(rep, ids.From[ids.CompanyKind](ids.UUID(created.Id)),
		contacts.UpdateCompanyInput{DisplayName: &changed})
	if err != nil {
		t.Fatalf("updating the company: %v", err)
	}
	if updated.Writable == nil || !*updated.Writable {
		t.Errorf("the UPDATE echo reports writable=%s for a row the same caller just wrote",
			flagText(updated.Writable))
	}
}

// TestAnArchivedRecordIsNotWritableOnTheWire holds the state half. The write
// gate's own probes are LIVE-only, so a row the caller owns but has archived is
// refused by every mutation — and a flag that ignored that would offer an edit
// the server declines.
func TestAnArchivedRecordIsNotWritableOnTheWire(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	rep := asFullSeat(e, companyWriterPermsFor(t))
	created, err := e.Contacts.CreateCompany(rep, contacts.CreateCompanyInput{
		DisplayName: "Archived Co", Source: "manual",
	})
	if err != nil {
		t.Fatalf("creating the company: %v", err)
	}
	companyID := ids.From[ids.CompanyKind](ids.UUID(created.Id))
	if _, err := e.Contacts.ArchiveCompany(rep, companyID, nil); err != nil {
		t.Fatalf("archiving: %v", err)
	}
	got, err := e.Contacts.GetCompany(rep, companyID, storekit.IncludeArchived)
	if err != nil {
		t.Fatalf("reading the archived company: %v", err)
	}
	if got.Writable != nil && *got.Writable {
		t.Error("an archived company reports writable=true, but every mutation takes the LIVE " +
			"probe and refuses it — the flag is promising an edit the server declines")
	}
}

// TestAListPageCarriesWritabilityOnEveryRow guards the half a single read
// cannot: the list is a different code path, and a page that reported every row
// writable would put an edit affordance on every colleague's record at once.
func TestAListPageCarriesWritabilityOnEveryRow(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	mine := e.SeedContact(t, "Mine on the page", &e.Rep1)
	theirs := e.SeedContact(t, "Theirs on the page", &e.Rep3)

	rep := asFullSeat(e, testworkspace.AccountRepPerms)
	page, _, err := e.Contacts.ListContacts(rep, contacts.ListContactsInput{})
	if err != nil {
		t.Fatal(err)
	}
	want := map[ids.UUID]bool{mine: true, theirs: false}
	seen := 0
	for _, p := range page {
		expect, named := want[ids.UUID(p.Id)]
		if !named {
			continue
		}
		seen++
		if p.Writable == nil {
			t.Errorf("%s came back from the LIST with no writable flag", p.FullName)
			continue
		}
		if *p.Writable != expect {
			t.Errorf("the list reports %s writable=%v, want %v", p.FullName, *p.Writable, expect)
		}
	}
	if seen != len(want) {
		t.Fatalf("the list returned %d of the %d seeded rows — the fixture is not what this asserts on",
			seen, len(want))
	}
}

// asFullSeat binds Rep1 on a full seat. A seatless context reads as a read seat,
// which is offered no write, so every row would report writable=false.
func asFullSeat(e *recordfixture.Env, perms principal.Permissions) context.Context {
	return testworkspace.OnSeat(e.As(e.Rep1, []ids.UUID{e.Team1}, perms), principal.SeatFull)
}

func flagText(flag *bool) string {
	if flag == nil {
		return "absent"
	}
	return strconv.FormatBool(*flag)
}

// companyWriterPermsFor is AccountRepPerms plus company.update. No shipped rep
// fixture grants it, and several suites read those fixtures as a rep who cannot
// write a company, so widening one there would make them pass while proving
// nothing.
func companyWriterPermsFor(t *testing.T) principal.Permissions {
	t.Helper()
	perms := testworkspace.AccountRepPerms
	perms.Objects = map[string]principal.ObjectGrant{}
	maps.Copy(perms.Objects, testworkspace.AccountRepPerms.Objects)
	perms.Objects["company"] = principal.ObjectGrant{Create: true, Read: true, Update: true, Delete: true}
	return perms
}
