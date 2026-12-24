// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A colleague creates a contact that capture is keeping to its mailbox
// owner. Each test captures the mail through the real sink, so the contact is
// owner-scoped as production leaves it. Then it drives a create door the
// server mounts.

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/mailcapture"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/migration"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/companytypes"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

const heldAddress = "pat@company-a.example"

// heldByRep1 captures one exchange with the address into Rep1's mailbox and
// returns the contact it left private to Rep1.
func heldByRep1(t *testing.T) (*integration.Env, ids.ContactID) {
	t.Helper()
	e := setupWithOwnMailbox(t)
	seedAttestedOutbound(t, e, "held-out", heldAddress, "thr-held-address")
	captureInboundThroughRealSink(t, e, e.Rep1, "held-in", heldAddress, "thr-held-address")
	requireNarrowed(t, e, heldAddress, contacts.NarrowedAwaitingVerdict)
	return e, contactIDFor(t, e, heldAddress)
}

func rep2(e *integration.Env) context.Context {
	return e.As(e.Rep2, []ids.UUID{e.Team1}, integration.RepPerms)
}

// createAsRep2 posts the issue's create through the handlers the server mounts
// and returns the status and the problem body.
func createAsRep2(t *testing.T, e *integration.Env) (int, map[string]any) {
	t.Helper()
	body := `{"full_name":"Pat Example","source":"manual","emails":[{"email":"` + heldAddress + `","email_type":"work","is_primary":true}]}`
	req := httptest.NewRequest(http.MethodPost, "/v1/contacts", strings.NewReader(body)).WithContext(rep2(e))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	newContactsHandlers(e.Pool, companytypes.Registry{}).CreateContact(rec, req, contactsapi.CreateContactParams{})
	var problem map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("reading the answer %q: %v", rec.Body.String(), err)
	}
	return rec.Code, problem
}

// requireHeldAnswer checks the 409 names no record and says whether Rep1 was
// asked.
func requireHeldAnswer(t *testing.T, e *integration.Env, held ids.ContactID, status int, problem map[string]any, asked bool) {
	t.Helper()
	if status != http.StatusConflict || problem["code"] != "contact_held_by_colleague" {
		t.Fatalf("the create answered %d %v, want 409 contact_held_by_colleague", status, problem["code"])
	}
	details, _ := problem["details"].(map[string]any)
	if details["share_requested"] != asked {
		t.Errorf("share_requested = %v, want %v", details["share_requested"], asked)
	}
	raw, err := json.Marshal(problem)
	if err != nil {
		t.Fatal(err)
	}
	for _, leaked := range []string{held.String(), e.Rep1.String(), "existing_id"} {
		if strings.Contains(string(raw), leaked) {
			t.Errorf("the refusal carries %q: %s", leaked, raw)
		}
	}
}

// shareRequests counts the requests filed for the held contact, by status.
func shareRequests(t *testing.T, e *integration.Env, held ids.ContactID, status string) int {
	t.Helper()
	return countIn(t, e, `SELECT count(*) FROM approval
		WHERE kind = 'contact_share' AND target_entity_id = $1 AND status = '`+status+`'
		  AND proposed_change->>'owner_id' = '`+e.Rep1.String()+`'
		  AND proposed_change->>'requester_id' = '`+e.Rep2.String()+`'`, held)
}

func openShareRequest(t *testing.T, e *integration.Env, held ids.ContactID) ids.ApprovalID {
	t.Helper()
	var id ids.UUID
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT id FROM approval
			WHERE kind = 'contact_share' AND target_entity_id = $1 AND status = 'pending'`, held).Scan(&id)
	}); err != nil {
		t.Fatalf("reading the open share request: %v", err)
	}
	return ids.From[ids.ApprovalKind](id)
}

func shareRequestsInInbox(reader context.Context, t *testing.T, e *integration.Env) int {
	t.Helper()
	kind := contactShareKind
	rows, _, err := NewApprovalsServiceWithEffects(e.Pool).ListWire(reader, approvals.ListInput{Kind: &kind})
	if err != nil {
		t.Fatalf("reading the Review queue: %v", err)
	}
	return len(rows)
}

func decideAsRep1(t *testing.T, e *integration.Env, request ids.ApprovalID, approve bool) {
	t.Helper()
	rep1 := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.RepPerms)
	if _, err := NewApprovalsServiceWithEffects(e.Pool).Decide(rep1, request, approve, nil); err != nil {
		t.Fatalf("Rep1 deciding the share request (approve=%v): %v", approve, err)
	}
}

func TestACreateOfAColleaguesCapturedContactAsksThemOnce(t *testing.T) {
	t.Parallel()
	e, held := heldByRep1(t)

	status, problem := createAsRep2(t, e)
	requireHeldAnswer(t, e, held, status, problem, true)
	if n := shareRequests(t, e, held, "pending"); n != 1 {
		t.Fatalf("%d open share requests for Rep1, want 1", n)
	}
	if n := shareRequestsInInbox(e.As(e.Rep1, []ids.UUID{e.Team1}, integration.RepPerms), t, e); n != 1 {
		t.Errorf("Rep1's Review queue shows %d share requests, want 1", n)
	}
	if n := shareRequestsInInbox(rep2(e), t, e); n != 0 {
		t.Errorf("Rep2's Review queue shows %d share requests about a contact they cannot see", n)
	}

	status, problem = createAsRep2(t, e)
	requireHeldAnswer(t, e, held, status, problem, true)
	if n := countIn(t, e, `SELECT count(*) FROM approval WHERE kind = 'contact_share'`); n != 1 {
		t.Errorf("a second attempt left %d share requests, want 1", n)
	}
	if n := countIn(t, e, `SELECT count(*) FROM contact_email WHERE email = $1`, heldAddress); n != 1 {
		t.Errorf("%d contacts hold the address, want the one Rep1 holds", n)
	}
}

func TestADeclinedShareRequestIsNotFiledAgain(t *testing.T) {
	t.Parallel()
	e, held := heldByRep1(t)
	createAsRep2(t, e)
	decideAsRep1(t, e, openShareRequest(t, e, held), false)

	status, problem := createAsRep2(t, e)

	requireHeldAnswer(t, e, held, status, problem, false)
	if n := countIn(t, e, `SELECT count(*) FROM approval WHERE kind = 'contact_share'`); n != 1 {
		t.Errorf("after the decline %d share requests exist, want the declined one", n)
	}
}

func TestAnAcceptedShareRequestLetsTheColleagueEditTheContact(t *testing.T) {
	t.Parallel()
	e, held := heldByRep1(t)
	e.GrantRoleToEach(t, "rep", e.Rep2)
	createAsRep2(t, e)

	decideAsRep1(t, e, openShareRequest(t, e, held), true)

	title := "Head of Purchasing"
	if _, err := e.Contacts.UpdateContact(rep2(e), held, contacts.UpdateContactInput{Title: &title}); err != nil {
		t.Errorf("Rep2 editing the shared contact: %v", err)
	}
	rep3 := e.As(e.Rep3, []ids.UUID{e.Team2}, integration.RepPerms)
	if _, err := e.Contacts.GetContact(rep3, held, storekit.LiveOnly); err == nil {
		t.Error("a third seat can read a contact shared with Rep2 alone")
	}
	if visibility, _ := contactVisibility(t, e, heldAddress); visibility != "owner" {
		t.Errorf("accepting a share changed the contact's visibility to %q", visibility)
	}
}

// The request was filed while Rep2 could edit; by the accept, the seat or the role may only read.
func TestAShareAcceptedForAColleagueWhoCannotEditGrantsRead(t *testing.T) {
	t.Parallel()
	for cause, demote := range map[string]func(*integration.Env){
		"limited_by_seat": func(e *integration.Env) { e.WsExec(t, `UPDATE app_user SET seat_type = 'read' WHERE id = $1`, e.Rep2) },
		"limited_by_role": func(e *integration.Env) { e.MoveToRole(t, e.Rep2, "read_only") },
	} {
		t.Run(cause, func(t *testing.T) {
			e, held := heldByRep1(t)
			createAsRep2(t, e)
			demote(e)
			decideAsRep1(t, e, openShareRequest(t, e, held), true)
			if n := e.CutShareAudits(t, held.UUID, e.Rep2, cause); n != 1 {
				t.Errorf("%d read grants audited as %s, want 1", n, cause)
			}
		})
	}
}

// Every other door that creates a contact gives the same refusal and asks the
// same way.
func TestEveryCreateDoorAsksTheColleagueWhoHoldsTheAddress(t *testing.T) {
	t.Parallel()
	doors := map[string]func(t *testing.T, e *integration.Env) error{
		"quick capture": func(t *testing.T, e *integration.Env) error {
			req := httptest.NewRequest(http.MethodPost, "/v1/contacts/quick-capture",
				strings.NewReader(`{"full_name":"Pat Example","email":"`+heldAddress+`"}`)).WithContext(rep2(e))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			newContactsHandlers(e.Pool, companytypes.Registry{}).QuickCaptureContact(rec, req, contactsapi.QuickCaptureContactParams{})
			if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "contact_held_by_colleague") {
				t.Errorf("quick capture answered %d %s, want 409 contact_held_by_colleague", rec.Code, rec.Body.String())
			}
			return nil
		},
		"agent": func(t *testing.T, e *integration.Env) error {
			agent := e.AgentFor(t, e.Rep2, []ids.UUID{e.Team1}, integration.RepPerms)
			_, err := NewProviderFor(e.DB()).Create(agent, datasource.CreateInput{
				EntityType: datasource.EntityContact, Source: "manual",
				Fields: map[string]any{"full_name": "Pat Example", "emails": []map[string]any{
					{"email": heldAddress, "email_type": "work", "is_primary": true},
				}},
			})
			return err
		},
		"vcard import": func(t *testing.T, e *integration.Env) error {
			var body bytes.Buffer
			form := multipart.NewWriter(&body)
			part, err := form.CreateFormFile("file", "cards.vcf")
			if err != nil {
				return err
			}
			card := "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Pat Example\r\nEMAIL;TYPE=work:" + heldAddress + "\r\nEND:VCARD\r\n"
			if _, err := part.Write([]byte(card)); err != nil {
				return err
			}
			if err := form.Close(); err != nil {
				return err
			}
			req := httptest.NewRequest(http.MethodPost, "/v1/contacts/vcard-import", &body).WithContext(rep2(e))
			req.Header.Set("Content-Type", form.FormDataContentType())
			rec := httptest.NewRecorder()
			newContactsHandlers(e.Pool, companytypes.Registry{}).ImportVCards(rec, req, contactsapi.ImportVCardsParams{})
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "a colleague already has this contact") {
				t.Errorf("the vCard import answered %d %s, want the card skipped as held", rec.Code, rec.Body.String())
			}
			return nil
		},
		"vcard review accept": func(t *testing.T, e *integration.Env) error {
			reviewer := e.As(e.Rep2, []ids.UUID{e.Team1}, vcardReviewerPerms())
			card := contacts.VCardEntry{FullName: "Pat Example", Emails: []contacts.VCardChannel{{Value: heldAddress, Kind: "work"}}}
			if err := VCardCreateStager(e.Pool)(reviewer, card, nil); err != nil {
				return err
			}
			svc := NewApprovalsServiceWithEffects(e.Pool)
			status, kind := "pending", vcardCreateKind
			rows, _, err := svc.ListWire(reviewer, approvals.ListInput{Status: &status, Kind: &kind, Limit: 10})
			if err != nil || len(rows) != 1 {
				t.Fatalf("the staged card review: %d rows, %v", len(rows), err)
			}
			_, err = svc.Decide(reviewer, ids.From[ids.ApprovalKind](ids.UUID(rows[0].Id)), true, nil)
			if !strings.Contains(errorText(err), "a colleague already has this contact") {
				t.Errorf("approving the card answered %v, want the held refusal", err)
			}
			return nil
		},
		"csv import": func(t *testing.T, e *integration.Env) error {
			w := newCSVWriters(e.DB(), ids.NewV7(), migration.PartMapping{Object: migration.ObjectContact},
				runOptions{}, &linkResolver{sourceSystem: "csv:held"}, importColumns{})
			row := migration.Row{
				ExternalID: "row-1",
				Fields:     map[string]any{"full_name": "Pat Example", fieldEmail: heldAddress},
			}
			result, err := w.createContact(rep2(e), row, nil)
			if err == nil && (!result.Skipped || result.SkipWhy.Code != migration.ReasonContactEmailHeld) {
				t.Errorf("the import landed %+v, want the row skipped as held", result)
			}
			return err
		},
	}
	for name, door := range doors {
		t.Run(name, func(t *testing.T) {
			e, held := heldByRep1(t)
			err := door(t, e)
			if name != "agent" && err != nil {
				t.Fatalf("the %s door failed: %v", name, err)
			}
			if name == "agent" && !strings.Contains(errorText(err), "a colleague already has this contact") {
				t.Errorf("the %s door answered %v, want the held refusal", name, err)
			}
			if n := shareRequests(t, e, held, "pending"); n != 1 {
				t.Errorf("the %s door filed %d share requests, want 1", name, n)
			}
		})
	}
}

// A connector creating for its mailbox is automatic work, and asks nobody.
func TestAutomaticWorkFilesNoShareRequest(t *testing.T) {
	t.Parallel()
	e, held := heldByRep1(t)
	store := contacts.NewStore(e.DB()).WithShareRequests(contactShareRequests(e.Pool))

	_, err := store.CreateContact(mailcapture.MailboxOwnerCtx(e.Rep2), contacts.CreateContactInput{
		FullName: "Pat Example",
		Emails:   []contacts.ContactEmailInput{{Email: heldAddress, EmailType: "work", IsPrimary: true}},
	})
	if !strings.Contains(errorText(err), "a colleague already has this contact") {
		t.Fatalf("a connector create answered %v, want the held refusal", err)
	}
	if n := countIn(t, e, `SELECT count(*) FROM approval WHERE kind = 'contact_share' AND target_entity_id = $1`, held); n != 0 {
		t.Errorf("a connector create filed %d share requests, want none", n)
	}
}

// vcardReviewerPerms is a rep who may decide a card review: its release can
// create the employer and the employment edge as well as the contact.
func vcardReviewerPerms() principal.Permissions {
	perms := integration.RepPerms
	perms.Objects = maps.Clone(integration.RepPerms.Objects)
	perms.Objects["company"] = principal.ObjectGrant{Create: true, Read: true, Update: true}
	return perms
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
