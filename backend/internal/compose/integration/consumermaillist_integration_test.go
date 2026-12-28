// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/integrations"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/diffhash"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/provider"
)

// offlineAnswerDomain is the mail domain of the address the offline provider
// sells. The shipped list calls it consumer mail.
const offlineAnswerDomain = "example.com"

// A bought address puts the subject on the domain of two contacts who hold the
// same number. A workspace that carves the domain out of the shipped list makes
// that number a company line.
func TestAProviderFillReadsTheWorkspaceConsumerMailList(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		carvedOut bool
		pairs     bool
	}{
		"the shipped list files the shared number": {pairs: true},
		"a carved-out domain files nothing":        {carvedOut: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := Setup(t)
			if tc.carvedOut {
				e.WsExec(t, `INSERT INTO capture_freemail_domain (domain, kind) VALUES ($1, 'never')`, offlineAnswerDomain)
			}
			const line = "+49305550218"
			for _, colleague := range []struct{ name, local string }{{"Ola Berg", "ola"}, {"Kim Lund", "kim"}} {
				seedPhoneHolder(t, e, colleague.name, line, contacts.ContactEmailInput{
					Email: colleague.local + "@" + offlineAnswerDomain, EmailType: "work", IsPrimary: true,
				})
			}
			subject := ids.NewV7()
			execAsOwner(t, e, `INSERT INTO contact (id, full_name, first_name, last_name, source, captured_by)
				VALUES ($1, 'Zoe Quinn', 'Zoe', 'Quinn', 'manual', 'human:x')`, subject)
			execAsOwner(t, e, `INSERT INTO contact_phone (contact_id, phone, phone_type, is_primary, position, source, captured_by)
				VALUES ($1, $2, 'mobile', true, 0, 'manual', 'human:x')`, subject, line)
			execAsOwner(t, e, `INSERT INTO contact_social (contact_id, platform, handle)
				VALUES ($1, 'linkedin', 'https://www.linkedin.com/in/zoe-quinn')`, subject)

			buyOffline(t, e, subject)

			if got := e.WsCount(t, `SELECT count(*) FROM contact_email WHERE contact_id = $1
				AND email LIKE '%@' || $2`, subject, offlineAnswerDomain); got != 1 {
				t.Fatalf("the purchase filled %d addresses, want one", got)
			}
			if count, _ := openContactPairsOf(t, e, subject); (count > 0) != tc.pairs {
				t.Errorf("open pairs = %d, want some = %v", count, tc.pairs)
			}
		})
	}
}

func seedPhoneHolder(t *testing.T, e *Env, name, phone string, email contacts.ContactEmailInput) ids.ContactID {
	t.Helper()
	holder, err := contacts.NewStore(e.DB()).CreateContact(e.Admin(), contacts.CreateContactInput{
		FullName: name, Source: "manual", Emails: []contacts.ContactEmailInput{email},
		Phones: []contacts.ContactPhoneInput{{Phone: phone, PhoneType: "work", IsPrimary: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids.From[ids.ContactKind](ids.UUID(holder.Id))
}

func listAsConsumerMail(t *testing.T, e *Env, domain string) {
	t.Helper()
	e.WsExec(t, `INSERT INTO capture_freemail_domain (domain, kind) VALUES ($1, 'extra')`, domain)
}

// A colleague's shared number is a company line until the workspace lists the
// domain as consumer mail. An undo that brings an employer back must see that.
func TestAnUndoReadsTheWorkspaceConsumerMailList(t *testing.T) {
	t.Parallel()
	const domain = "undone-line.test"
	for name, remove := range map[string]func(*testing.T, *Env, ids.ContactID) (entity, action string, id ids.UUID){
		"a contact archive": func(t *testing.T, e *Env, contact ids.ContactID) (string, string, ids.UUID) {
			if _, err := e.Contacts.ArchiveContact(e.Admin(), contact, nil); err != nil {
				t.Fatal(err)
			}
			return "contact", "archive", contact.UUID
		},
		"an ended employment": func(t *testing.T, e *Env, contact ids.ContactID) (string, string, ids.UUID) {
			employer, err := e.Contacts.CreateCompany(e.Admin(), contacts.CreateCompanyInput{DisplayName: "Zed Works GmbH", Source: "manual"})
			if err != nil {
				t.Fatal(err)
			}
			company := ids.From[ids.CompanyKind](ids.UUID(employer.Id))
			edge, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{
				Kind: "employment", ContactID: &contact, CompanyID: &company, Source: "manual",
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.Contacts.UpdateRelationship(e.Admin(), edge.ID, contacts.UpdateRelationshipInput{EmploymentStatus: new("former")}); err != nil {
				t.Fatal(err)
			}
			return "relationship", "update", edge.ID
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := Setup(t)
			var last ids.ContactID
			for _, colleague := range []struct{ name, local string }{{"Ola Berg", "ola"}, {"Kim Lund", "kim"}, {"Zoe Quinn", "zoe"}} {
				last = seedPhoneHolder(t, e, colleague.name, "+49305550219", contacts.ContactEmailInput{
					Email: colleague.local + "@" + domain, EmailType: "work", IsPrimary: true,
				})
			}
			entity, action, id := remove(t, e, last)
			if count, _ := openContactPairsOf(t, e, last.UUID); count != 0 {
				t.Fatalf("open pairs before the undo = %d, want none on a company line", count)
			}
			listAsConsumerMail(t, e, domain)
			var audit ids.UUID
			queryAsOwner(t, e, `SELECT id FROM audit_log WHERE entity_type = '`+entity+`' AND action = '`+action+`' AND entity_id = $1`, &audit, id)
			var version int64
			queryAsOwner(t, e, `SELECT version FROM contact WHERE id = $1`, &version, last)

			if _, err := compose.NewRestoreSeam(e.Pool, compose.NewProvider(e.Pool), nil).
				Restore(e.Admin(), "contact", last.UUID, audit, version); err != nil {
				t.Fatalf("undo: %v", err)
			}

			if count, _ := openContactPairsOf(t, e, last.UUID); count == 0 {
				t.Error("no open pair, want the shared number filed: the workspace lists the domain")
			}
		})
	}
}

// A reviewer decides from the preview, so it must judge a domain as the create does.
func TestACreationPreviewReadsTheConsumerMailListTheCreateReads(t *testing.T) {
	t.Parallel()
	const domain = "previewed-list.test"
	e := Setup(t)
	e.GrantRole(t, e.AdminUser, "admin")
	perms := AdminPerms
	perms.Objects = maps.Clone(perms.Objects)
	perms.Objects["custom_field"] = principal.ObjectGrant{Read: true}
	ctx := e.As(e.AdminUser, nil, perms)
	incumbent, twin := "Marlene Wiesinger", "Marlene Wiesingr"
	if _, _, err := e.Contacts.CreateLead(ctx, contacts.CreateLeadInput{FullName: &incumbent, Email: new("m@" + domain), Source: "manual"}); err != nil {
		t.Fatal(err)
	}
	svc := compose.NewApprovalsService(e.DB())
	stage := func(recordType string, fields map[string]any) ids.ApprovalID {
		t.Helper()
		encoded, err := json.Marshal(map[string]any{"record_type": recordType, "fields": fields})
		if err != nil {
			t.Fatal(err)
		}
		raw, hash, err := diffhash.Canonical(encoded)
		if err != nil {
			t.Fatal(err)
		}
		id, err := svc.Stage(ctx, approvals.StageInput{Kind: "create_record", TargetType: recordType, ProposedChange: raw, DiffHash: hash})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	company := stage("company", map[string]any{"display_name": "Previewed Buyer", "source": "manual", "domains": []any{map[string]any{"domain": domain}}})
	lead := stage("lead", map[string]any{"full_name": twin, "email": "w@" + domain, "source": "manual"})
	preview := func(id ids.ApprovalID) (ready, review bool) {
		t.Helper()
		proposal, err := svc.GetWire(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if proposal.Preview == nil {
			t.Fatal("the approval carries no preview")
		}
		shown := proposal.Preview
		return shown.State == "ready", shown.Effects != nil && slices.Contains(*shown.Effects, "queue_duplicate_review")
	}
	if ready, _ := preview(company); !ready {
		t.Fatal("an unlisted domain leaves the company preview unready")
	}
	if ready, review := preview(lead); !ready || !review {
		t.Fatalf("lead preview on an unlisted domain: ready %v, review %v, want both", ready, review)
	}

	listAsConsumerMail(t, e, domain)

	if ready, _ := preview(company); ready {
		t.Error("the company preview is ready for a domain the create refuses")
	}
	if _, err := e.Contacts.CreateCompany(ctx, contacts.CreateCompanyInput{
		DisplayName: "Previewed Buyer", Source: "manual", Domains: []contacts.CompanyDomainInput{{Domain: domain, IsPrimary: true}},
	}); err == nil {
		t.Error("the create took a domain the workspace lists as consumer mail")
	}
	if ready, review := preview(lead); !ready || review {
		t.Errorf("lead preview on a listed domain: ready %v, review %v, want ready with no review", ready, review)
	}
	created, _, err := e.Contacts.CreateLead(ctx, contacts.CreateLeadInput{FullName: &twin, Email: new("w@" + domain), Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM dedupe_candidate WHERE $1 IN (left_lead_id, right_lead_id)`, created.Id); got != 0 {
		t.Errorf("the create filed %d pairs, want none", got)
	}
}

// buyOffline runs one purchase from the queue to the hand-off over the binding
// the api and the worker ship.
func buyOffline(t *testing.T, e *Env, subject ids.UUID) {
	t.Helper()
	connectProvider(t, e)
	now := func() time.Time { return clocktest.Now(t) }
	reg, err := integrations.NewRegistry(integrations.NewOfflineProvider(0, now))
	if err != nil {
		t.Fatal(err)
	}
	vault := keyvault.NewMemory()
	raw, err := integrations.NewStore(e.DB(), vault, reg, now)
	if err != nil {
		t.Fatal(err)
	}
	store := compose.BindProviderDomain(raw).WithSubmitEnqueue(
		func(context.Context, pgx.Tx, string, string) error { return nil })
	ref, err := vault.Put(context.Background(), ids.From[ids.WorkspaceKind](e.WS), []byte("test-key"))
	if err != nil {
		t.Fatal(err)
	}
	e.WsExec(t, `UPDATE provider_connection SET credential_ref = $1, execution_epoch = execution_epoch + 1
		WHERE provider = 'surfe'`, ref)
	run, err := store.QueueRun(e.Admin(), provider.QueueInput{
		ContactID: subject.String(), Provider: "surfe", Trigger: "manual",
		Categories: []provider.Category{"professional_email"},
	})
	if err != nil {
		t.Fatalf("queueing the purchase: %v", err)
	}
	if err := store.ExecuteSubmit(e.Admin(), run.ID); err != nil {
		t.Fatalf("submitting the purchase: %v", err)
	}
	if err := store.RunDueSweep(e.Admin()); err != nil {
		t.Fatalf("landing the purchase: %v", err)
	}
}
