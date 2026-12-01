// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A relationship edge as a first-class resource on the tool surface: created,
// read, patched and archived through compose.NewRegistry, the same constructor
// the api role uses.
//
// A new entity reaching records through the datasource seam is where visibility
// goes wrong, so that is what most of this file is about. An edge's visibility
// derives from its ENDPOINTS — every non-null one must be visible to the caller
// — and the failure mode is specific: an edge that answered would name two
// records, so an edge readable by someone who cannot read its company
// leaks that company's existence and its link to a contact. Unit tests
// cannot reach that rule; it is rendered as SQL against the caller's row scope.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// edgeFields is the read-back shape a caller sees. Only what the contract
// declares is decoded, so a field the wire mapping drops fails here — which is
// the whole point for project_id, which it used to drop.
type edgeFields struct {
	Kind             string    `json:"kind"`
	ContactID        *ids.UUID `json:"contact_id"`
	CompanyID        *ids.UUID `json:"company_id"`
	DealID           *ids.UUID `json:"deal_id"`
	ProjectID        *ids.UUID `json:"project_id"`
	Role             *string   `json:"role"`
	IsCurrentPrimary *bool     `json:"is_current_primary"`
	StartedAt        *string   `json:"started_at"`
}

// wireEdge decodes a create/update/read answer into the record envelope plus
// the edge's own fields.
func wireEdge(t *testing.T, raw json.RawMessage) (ids.UUID, edgeFields) {
	t.Helper()
	var record struct {
		RecordType string          `json:"record_type"`
		ID         ids.UUID        `json:"id"`
		Fields     json.RawMessage `json:"fields"`
	}
	if err := json.Unmarshal(ToolPayload(t, raw), &record); err != nil {
		t.Fatalf("unreadable answer %s: %v", raw, err)
	}
	if record.RecordType != "relationship" {
		t.Fatalf("record_type = %q, want relationship (answer %s)", record.RecordType, raw)
	}
	var fields edgeFields
	if err := json.Unmarshal(record.Fields, &fields); err != nil {
		t.Fatalf("unreadable edge fields %s: %v", record.Fields, err)
	}
	return record.ID, fields
}

// relationshipReaderPerms is a row-scoped caller: they may read and write edges
// and their endpoints, but only over rows they own. RowScopeOwn is what makes
// the endpoint-conjunction clause render at all — an unbounded caller carries no
// clause, so a suite that only used AdminPerms would assert nothing about it.
func relationshipReaderPerms() principal.Permissions {
	return principal.Permissions{
		RoleKeys: []string{"rep"},
		Objects: map[string]principal.ObjectGrant{
			"contact":               {Create: true, Read: true, Update: true, Delete: true},
			"company":               {Create: true, Read: true, Update: true, Delete: true},
			"relationship":          {Create: true, Read: true, Update: true, Delete: true},
			"installation_settings": {Read: true},
		},
		RowScope: principal.RowScopeOwn,
	}
}

// seedEndpointPair creates a contact and a company under the caller's own
// context, so both are visible to it whatever row scope it carries.
func seedEndpointPair(ctx context.Context, t *testing.T, e *Env, who, where string) (contact, company ids.UUID) {
	t.Helper()
	p, err := e.Contacts.CreateContact(ctx, contacts.CreateContactInput{FullName: who, Source: "manual"})
	if err != nil {
		t.Fatalf("seeding the contact %q: %v", who, err)
	}
	o, err := e.Contacts.CreateCompany(ctx, contacts.CreateCompanyInput{DisplayName: where, Source: "manual"})
	if err != nil {
		t.Fatalf("seeding the company %q: %v", where, err)
	}
	return ids.UUID(p.Id), ids.UUID(o.Id)
}

// createEmployment writes one employment edge through create_record and returns
// the edge as the caller reads it back.
func createEmployment(ctx context.Context, t *testing.T, r *agents.Registry, contact, company ids.UUID, extra string) (ids.UUID, edgeFields) {
	t.Helper()
	created, err := r.Invoke(ctx, "create_record", json.RawMessage(fmt.Sprintf(
		`{"record_type":"relationship","fields":{"kind":"employment","contact_id":%q,"company_id":%q,"source":"manual"%s}}`,
		contact, company, extra)))
	if err != nil {
		t.Fatalf("create_record relationship: %v", err)
	}
	return wireEdge(t, created)
}

func TestAnEmploymentEdgeLivesItsWholeLifeThroughTheToolSurface(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	registry := compose.NewRegistry(e.Pool, compose.SendPath{})
	ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, AdminPerms)
	contact, company := seedEndpointPair(ctx, t, e, "Ada Employed", "Employer GmbH")

	// CREATE. The read-back is what proves the write landed: create_record
	// answers with the record it made, and for an edge that means the seam had
	// to serve a relationship Read too — without it the row would commit and the
	// tool would report a read-back failure.
	edgeID, fields := createEmployment(ctx, t, registry, contact, company, `,"role":"cto","is_current_primary":true`)
	if fields.Kind != "employment" || fields.ContactID == nil || *fields.ContactID != contact ||
		fields.CompanyID == nil || *fields.CompanyID != company {
		t.Fatalf("the edge read back as %+v, want an employment between the seeded pair", fields)
	}
	if fields.Role == nil || *fields.Role != "cto" {
		t.Errorf("role = %v, want cto", fields.Role)
	}

	// UPDATE. A patch reaches the dates and role, never the endpoints. Filling
	// a field the edge does not hold yet stays auto-execute — there is no human
	// value to undo — which is what makes this the case that proves the patch
	// path serves an edge at all.
	updated, err := registry.Invoke(ctx, "update_record", json.RawMessage(fmt.Sprintf(
		`{"why":"A test asks for this change.","record_type":"relationship","id":%q,"fields":{"started_at":"2026-02-01"}}`, edgeID)))
	if err != nil {
		t.Fatalf("update_record relationship: %v", err)
	}
	_, patched := wireEdge(t, updated)
	if patched.StartedAt == nil || *patched.StartedAt != "2026-02-01" {
		t.Errorf("started_at after patch = %v, want 2026-02-01", patched.StartedAt)
	}
	// The endpoints survived the patch: coalesce-style updates that lost a
	// nullable column would silently detach the edge from one of its ends.
	if patched.ContactID == nil || patched.CompanyID == nil {
		t.Errorf("the patch dropped an endpoint: %+v", patched)
	}
	if patched.Role == nil || *patched.Role != "cto" {
		t.Errorf("role = %v after an unrelated patch, want the human's own cto", patched.Role)
	}

	// A field a human wrote applies at once, for an edge as for any record.
	// The audit row and Undo put a wrong edit back, so nothing waits.
	overwritten, err := registry.Invoke(ctx, "update_record", json.RawMessage(fmt.Sprintf(
		`{"why":"A test asks for this change.","record_type":"relationship","id":%q,"fields":{"role":"vp_sales"}}`, edgeID)))
	if err != nil {
		t.Fatalf("overwriting a human-written role: %v", err)
	}
	if _, edge := wireEdge(t, overwritten); edge.Role == nil || *edge.Role != "vp_sales" {
		t.Errorf("role after the overwrite = %v, want vp_sales", edge.Role)
	}

	// ARCHIVE. The caller here is a HUMAN in their own seat, so the 🟡 tier does
	// not stage. That gate binds agents, and
	// TestAFlooredEdgeArchiveFromAutomaticWorkWaitsForTheColleague covers the agent half.
	if _, err := registry.Invoke(ctx, "archive_record", json.RawMessage(fmt.Sprintf(
		`{"record_type":"relationship","id":%q}`, edgeID))); err != nil {
		t.Fatalf("archive_record relationship: %v", err)
	}
	// And it is GONE from the read, like every other archived record: a Read
	// that went on serving it would report an employment that had been ended.
	if _, err := e.Contacts.GetRelationship(ctx, edgeID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("reading the archived edge = %v, want ErrNotFound", err)
	}
	if _, err := registry.Invoke(ctx, "update_record", json.RawMessage(fmt.Sprintf(
		`{"why":"A test asks for this change.","record_type":"relationship","id":%q,"fields":{"started_at":"2026-04-01"}}`, edgeID))); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("patching the archived edge = %v, want ErrNotFound", err)
	}
}

// The tri-state reaches the tool surface, or it is a rule only REST has. An
// agent calling create_record sends `fields` as JSON, and an omitted key has to
// survive StrictDecode into a nil *bool — a seam that defaulted it to false
// would make a contact's only employer unmarked over MCP while REST marked it,
// and both halves would look correct in isolation.
//
// Sending it explicitly is the other half: the store decides only for a caller
// who said nothing, and a tool that could not say false would have no way to
// record a job somebody holds without claiming it is their main one.
func TestTheToolSurfaceCanBothOmitAndStateTheCurrentPrimaryFlag(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	registry := compose.NewRegistry(e.Pool, compose.SendPath{})
	ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, AdminPerms)
	contact, company := seedEndpointPair(ctx, t, e, "Ida Omitted", "Only Employer GmbH")

	_, derived := createEmployment(ctx, t, registry, contact, company, "")
	if !primaryFlag(t, derived) {
		t.Error("is_current_primary came back false with the key omitted — their only employment is their primary one")
	}

	other, secondCompany := seedEndpointPair(ctx, t, e, "Ida Stated", "Side Job GmbH")
	_, stated := createEmployment(ctx, t, registry, other, secondCompany, `,"is_current_primary":false`)
	if primaryFlag(t, stated) {
		t.Error("is_current_primary came back true with false sent explicitly — the store overrode what the caller stated")
	}
}

// primaryFlag reads the flag the surface answered with. Absent is a failure of
// its own: the contract declares the field on every relationship, so a missing
// one is a wire-mapping fault, not a false.
func primaryFlag(t *testing.T, fields edgeFields) bool {
	t.Helper()
	if fields.IsCurrentPrimary == nil {
		t.Fatalf("the edge answered without is_current_primary at all: %+v", fields)
	}
	return *fields.IsCurrentPrimary
}

func TestAnEdgeIsInvisibleWhenEitherEndpointIsOutOfTheCallersRowScope(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	registry := compose.NewRegistry(e.Pool, compose.SendPath{})
	admin := e.As(e.Rep1, nil, AdminPerms)

	// Both endpoints captured privately by Rep2 — ownership alone leaves a
	// contact or a company readable by every seat with the grant. The
	// edge is created by the admin, so its existence owes nothing to Rep1.
	owner := ids.From[ids.UserKind](e.Rep2)
	contact, err := e.Contacts.CreateContact(admin, contacts.CreateContactInput{
		FullName: "Rep2 Contact", OwnerID: &owner, Source: "manual",
	})
	if err != nil {
		t.Fatalf("seeding the contact: %v", err)
	}
	company, err := e.Contacts.CreateCompany(admin, contacts.CreateCompanyInput{
		DisplayName: "Rep2 Account", OwnerID: &owner, Source: "manual",
	})
	if err != nil {
		t.Fatalf("seeding the company: %v", err)
	}
	created, err := registry.Invoke(admin, "create_record", json.RawMessage(fmt.Sprintf(
		`{"record_type":"relationship","fields":{"kind":"employment","contact_id":%q,"company_id":%q,"source":"manual"}}`,
		contact.Id, company.Id)))
	if err != nil {
		t.Fatalf("create_record relationship as admin: %v", err)
	}
	edgeID, _ := wireEdge(t, created)
	// Made private once the edge exists: the admin who seeded it is not the
	// captor and could not create an edge over a private endpoint.
	e.MakeCapturePrivate(t, "contact", ids.UUID(contact.Id), e.Rep2)
	e.MakeCapturePrivate(t, "company", ids.UUID(company.Id), e.Rep2)

	// Rep3 can read neither endpoint. Every verb that
	// returns or touches the row must answer NOT FOUND — not permission-denied,
	// which would confirm the edge exists.
	stranger := e.As(e.Rep3, []ids.UUID{e.Team2}, relationshipReaderPerms())
	for _, call := range []struct{ tool, args string }{
		{"update_record", fmt.Sprintf(`{"why":"A test asks for this change.","record_type":"relationship","id":%q,"fields":{"role":"cto"}}`, edgeID)},
		{"archive_record", fmt.Sprintf(`{"record_type":"relationship","id":%q}`, edgeID)},
	} {
		_, err := registry.Invoke(stranger, call.tool, json.RawMessage(call.args))
		if !errors.Is(err, apperrors.ErrNotFound) {
			t.Errorf("%s on an out-of-scope edge = %v, want ErrNotFound — an edge whose endpoints the "+
				"caller cannot read must not answer that it exists", call.tool, err)
		}
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			t.Errorf("%s answered permission-denied, which confirms the edge exists", call.tool)
		}
	}

	// And the same caller CAN reach an edge over endpoints they do own, so the
	// refusals above are the scope rule and not a blanket denial. Without this
	// control the whole test would pass against a provider that refused every
	// relationship.
	ownContact, ownCompany := seedEndpointPair(stranger, t, e, "Rep3 Own", "Rep3 Account")
	ownEdge, _ := createEmployment(stranger, t, registry, ownContact, ownCompany, "")
	// started_at, not role: role carries a human's audited write from the create,
	// so patching it would stage for precedence and say nothing about row scope.
	if _, err := registry.Invoke(stranger, "update_record", json.RawMessage(fmt.Sprintf(
		`{"why":"A test asks for this change.","record_type":"relationship","id":%q,"fields":{"started_at":"2026-03-01"}}`, ownEdge))); err != nil {
		t.Errorf("Rep3 patching their own edge: %v — the refusals above are a blanket denial, not row scope", err)
	}
}

// An edge may not be created OVER an endpoint the caller cannot see either: a
// write that succeeded would tell the caller the record on the other end exists,
// and would attach one of their own records to it.
func TestAnEdgeCannotBeCreatedOverAnEndpointTheCallerCannotSee(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	registry := compose.NewRegistry(e.Pool, compose.SendPath{})
	admin := e.As(e.Rep1, nil, AdminPerms)

	owner := ids.From[ids.UserKind](e.Rep2)
	hidden, err := e.Contacts.CreateCompany(admin, contacts.CreateCompanyInput{
		DisplayName: "Not Yours", OwnerID: &owner, Source: "manual",
	})
	if err != nil {
		t.Fatalf("seeding the hidden company: %v", err)
	}
	e.MakeCapturePrivate(t, "company", ids.UUID(hidden.Id), e.Rep2)
	stranger := e.As(e.Rep3, []ids.UUID{e.Team2}, relationshipReaderPerms())
	mine, err := e.Contacts.CreateContact(stranger, contacts.CreateContactInput{FullName: "Rep3 Contact", Source: "manual"})
	if err != nil {
		t.Fatalf("Rep3 creating their own contact: %v", err)
	}

	_, err = registry.Invoke(stranger, "create_record", json.RawMessage(fmt.Sprintf(
		`{"record_type":"relationship","fields":{"kind":"employment","contact_id":%q,"company_id":%q,"source":"manual"}}`,
		mine.Id, hidden.Id)))

	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound — an edge onto an invisible company would disclose it", err)
	}
}

// The refusals a caller can act on. The shape and date rules carry their own
// fault verdicts, and this is the check that those verdicts reach the TOOL
// surface — which never runs the HTTP mapper, so a verdict that lived only in a
// transport branch would arrive as an internal fault with advice to retry.
func TestAMisshapenEdgeIsRefusedWithSomethingTheCallerCanAct(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	registry := compose.NewRegistry(e.Pool, compose.SendPath{})
	ctx := e.As(e.Rep1, nil, AdminPerms)

	contact, err := e.Contacts.CreateContact(ctx, contacts.CreateContactInput{FullName: "Shape Probe", Source: "manual"})
	if err != nil {
		t.Fatalf("seeding the contact: %v", err)
	}
	company, err := e.Contacts.CreateCompany(ctx, contacts.CreateCompanyInput{DisplayName: "Shape Company", Source: "manual"})
	if err != nil {
		t.Fatalf("seeding the company: %v", err)
	}

	for _, tc := range []struct {
		name, args, wants string
	}{
		{
			// The kind/endpoint mismatch: employment wants contact + company,
			// so a counterparty company is the wrong pair. The refusal is a
			// MessageFault, because the fault is in the PAIR — no single
			// argument is wrong on its own.
			name: "wrong endpoint pair for the kind",
			args: fmt.Sprintf(`{"record_type":"relationship","fields":{"kind":"employment","contact_id":%q,`+
				`"counterparty_company_id":%q,"source":"manual"}}`, contact.Id, company.Id),
			wants: "employment",
		},
		{
			name: "a kind the vocabulary does not have",
			args: fmt.Sprintf(`{"record_type":"relationship","fields":{"kind":"drinking_buddy","contact_id":%q,`+
				`"company_id":%q,"source":"manual"}}`, contact.Id, company.Id),
			wants: "kind",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := registry.Invoke(ctx, "create_record", json.RawMessage(tc.args))
			if err == nil {
				t.Fatal("the write was accepted")
			}
			// Classified, which is what decides whether the agent reads a
			// sentence it can act on or "the tool failed for an internal reason".
			fault, ok := httperr.Classify(err)
			if !ok {
				t.Fatalf("err = %v is outside the taxonomy, so the tool surface reports it as an "+
					"internal fault with advice to retry a call the server has already settled", err)
			}
			if fault.Status < 400 || fault.Status >= 500 {
				t.Errorf("status = %d, want a 4xx — this is the caller's mistake", fault.Status)
			}
			if !strings.Contains(strings.ToLower(err.Error()), tc.wants) {
				t.Errorf("refusal %q names nothing the caller can change; expected it to mention %q",
					err.Error(), tc.wants)
			}
		})
	}
}

// A date range that runs backwards names the field at fault, on this surface as
// on the other one.
func TestAnEdgeEndingBeforeItBeganNamesTheDateField(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	registry := compose.NewRegistry(e.Pool, compose.SendPath{})
	ctx := e.As(e.Rep1, nil, AdminPerms)

	contact, err := e.Contacts.CreateContact(ctx, contacts.CreateContactInput{FullName: "Date Probe", Source: "manual"})
	if err != nil {
		t.Fatalf("seeding the contact: %v", err)
	}
	company, err := e.Contacts.CreateCompany(ctx, contacts.CreateCompanyInput{DisplayName: "Date Company", Source: "manual"})
	if err != nil {
		t.Fatalf("seeding the company: %v", err)
	}

	_, err = registry.Invoke(ctx, "create_record", json.RawMessage(fmt.Sprintf(
		`{"record_type":"relationship","fields":{"kind":"employment","contact_id":%q,"company_id":%q,`+
			`"started_at":"2026-06-01","ended_at":"2026-01-01","source":"manual"}}`, contact.Id, company.Id)))
	if err == nil {
		t.Fatal("an edge that ended before it began was accepted")
	}
	fault, ok := httperr.Classify(err)
	if !ok {
		t.Fatalf("err = %v is outside the taxonomy", err)
	}
	named := false
	for _, field := range fault.Fields {
		if field.Field == "ended_at" {
			named = true
		}
	}
	if !named {
		t.Errorf("the refusal's fields are %+v, want one naming ended_at — the field a caller changes",
			fault.Fields)
	}
}

// project_id, which the create mapping used to drop and the wire mapping never
// rendered. A project_stakeholder edge is the kind that cannot exist without it:
// unguarded, its project endpoint vanished on the way in and the database
// refused the edge for a pair the caller HAD supplied.
func TestAProjectStakeholderEdgeKeepsTheProjectItNames(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	registry := compose.NewRegistry(e.Pool, compose.SendPath{})
	ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, AdminPerms)

	contact, err := e.Contacts.CreateContact(ctx, contacts.CreateContactInput{FullName: "Stakeholder", Source: "manual"})
	if err != nil {
		t.Fatalf("seeding the contact: %v", err)
	}
	company := e.SeedCompany(t, "Project Owner GmbH", nil)
	project := seedProject(ctx, t, e, "Edge project", company, nil)
	projectID := project.ID.UUID

	created, err := registry.Invoke(ctx, "create_record", json.RawMessage(fmt.Sprintf(
		`{"record_type":"relationship","fields":{"kind":"project_stakeholder","project_id":%q,"contact_id":%q,`+
			`"role":"sponsor","source":"manual"}}`, projectID, contact.Id)))
	if err != nil {
		t.Fatalf("create_record project_stakeholder: %v — this is the shape that fails when project_id "+
			"is dropped between the body and the store", err)
	}
	_, fields := wireEdge(t, created)
	if fields.ProjectID == nil || *fields.ProjectID != projectID {
		t.Errorf("project_id read back as %v, want %s — the endpoint that defines this kind",
			fields.ProjectID, projectID)
	}
}

// ONE hidden endpoint is enough, which is the rule the conjunction exists for and
// the case the both-hidden test above cannot reach.
//
// This file's premise is that an edge readable by someone who cannot read its
// COMPANY discloses that company's existence and its link to a contact
// they can read. With both ends hidden, an edge would also be refused by a
// provider that only ever checked the contact — so the both-hidden case passes
// against a weaker rule than the one claimed. Only this case separates a
// CONJUNCTION from a check of whichever endpoint happens to be looked at first.
func TestOneHiddenEndpointIsEnoughToHideTheEdge(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	registry := compose.NewRegistry(e.Pool, compose.SendPath{})
	admin := e.As(e.Rep1, nil, AdminPerms)
	stranger := e.As(e.Rep3, []ids.UUID{e.Team2}, relationshipReaderPerms())

	// The contact is the STRANGER's own, so their row scope admits it. The
	// company is Rep2's private capture, so it does not.
	mine, err := e.Contacts.CreateContact(stranger, contacts.CreateContactInput{FullName: "Rep3 Visible", Source: "manual"})
	if err != nil {
		t.Fatalf("Rep3 creating their own contact: %v", err)
	}
	owner := ids.From[ids.UserKind](e.Rep2)
	hidden, err := e.Contacts.CreateCompany(admin, contacts.CreateCompanyInput{
		DisplayName: "Rep2 Only", OwnerID: &owner, Source: "manual",
	})
	if err != nil {
		t.Fatalf("seeding the hidden company: %v", err)
	}

	// Created by the admin, so the edge's existence owes nothing to the stranger.
	created, err := registry.Invoke(admin, "create_record", json.RawMessage(fmt.Sprintf(
		`{"record_type":"relationship","fields":{"kind":"employment","contact_id":%q,"company_id":%q,"source":"manual"}}`,
		mine.Id, hidden.Id)))
	if err != nil {
		t.Fatalf("create_record as admin over a mixed pair: %v", err)
	}
	edgeID, _ := wireEdge(t, created)
	// Made private once the edge exists: the admin who seeded it is not the
	// captor and could not create an edge over a private endpoint.
	e.MakeCapturePrivate(t, "company", ids.UUID(hidden.Id), e.Rep2)

	// The stranger can read the contact. They must still not reach the edge — and
	// the answer must be NOT FOUND, because a permission-denied would confirm it.
	if _, err := e.Contacts.GetContact(stranger, ids.From[ids.ContactKind](ids.UUID(mine.Id)), storekit.LiveOnly); err != nil {
		t.Fatalf("the stranger cannot read their OWN contact, so this case proves nothing: %v", err)
	}
	for _, call := range []struct{ tool, args string }{
		{"update_record", fmt.Sprintf(`{"why":"A test asks for this change.","record_type":"relationship","id":%q,"fields":{"started_at":"2026-05-01"}}`, edgeID)},
		{"archive_record", fmt.Sprintf(`{"record_type":"relationship","id":%q}`, edgeID)},
	} {
		_, err := registry.Invoke(stranger, call.tool, json.RawMessage(call.args))
		if !errors.Is(err, apperrors.ErrNotFound) {
			t.Errorf("%s on an edge with ONE hidden endpoint = %v, want ErrNotFound — the visible contact "+
				"is not enough, or the rule is a check of one end rather than a conjunction of all of them",
				call.tool, err)
		}
	}

	// And the edge is absent from the contact-filtered LIST, which is how a list
	// hides: by omission, not by refusing.
	edges, _, err := e.Contacts.ListRelationships(stranger, contacts.ListRelationshipsInput{
		ContactID: new(ids.From[ids.ContactKind](ids.UUID(mine.Id))),
	})
	if err != nil {
		t.Fatalf("listing the stranger's own contact's edges: %v", err)
	}
	if len(edges) != 0 {
		t.Errorf("the list returned %d edge(s) for a contact whose only edge points at a company the "+
			"caller cannot read — the company's existence and its link to this contact both leak",
			len(edges))
	}
}
