// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The mail twin of replyprojectfiling_integration_test.go, through the REST
// agent gate. An assistant's reply on a project conversation waits for a member.
// The approval files it there.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

func (p *preflightEnv) fileAnchorUnderProject(t *testing.T, name string) string {
	t.Helper()
	company := createdID(t, p.AppEnv, "/v1/companies", AnyMap{"display_name": name + " Customer", "source": "manual"})
	project := createdID(t, p.AppEnv, "/v1/projects", AnyMap{"name": name, "company_id": company, "source": "manual"})
	if status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/relink",
		AnyMap{"entity_type": "project", "entity_id": project, "replace_existing_of_type": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("filing the anchor under %s → %d", name, status)
	}
	return project
}

func (p *preflightEnv) agentBearer(t *testing.T) map[string]string {
	t.Helper()
	var minted struct {
		Token string `json:"token"`
	}
	if status := p.Call(t, "POST", "/v1/passports", AnyMap{"label": "mail agent", "scopes": []string{"read", "send"}}, nil, &minted); status != http.StatusCreated {
		t.Fatalf("issue passport → %d", status)
	}
	return map[string]string{"Authorization": "Bearer " + minted.Token}
}

func (p *preflightEnv) agentReply(t *testing.T, headers map[string]string, extra AnyMap) (int, string, string) {
	t.Helper()
	body := AnyMap{
		"subject": "Re: Inbound question", "body": "Your order shipped.",
		"to": []string{"buyer@preflight.test"}, "consent_purpose": "transactional",
	}
	for key, value := range extra {
		body[key] = value
	}
	var problem struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email", body, headers, &problem)
	return status, problem.Code, problem.Detail
}

func (p *preflightEnv) outboundMailFiledUnder(t *testing.T, project string) int {
	t.Helper()
	var n int
	if err := apptest.InWorkspace(p.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			SELECT count(*) FROM activity a JOIN activity_link l ON l.activity_id = a.id
			 WHERE a.id <> $2 AND a.direction = 'outbound' AND l.entity_type = 'project' AND l.project_id = $1`,
			project, p.activityID).Scan(&n)
	}); err != nil {
		t.Fatalf("counting the replies filed under the project: %v", err)
	}
	return n
}

func (p *preflightEnv) outboundMail(t *testing.T) int {
	t.Helper()
	var n int
	if err := apptest.InWorkspace(p.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			`SELECT count(*) FROM activity WHERE direction = 'outbound' AND id <> $1`, p.activityID).Scan(&n)
	}); err != nil {
		t.Fatalf("counting the outbound mail: %v", err)
	}
	return n
}

func TestAnApprovedMailReplyOnAProjectConversationIsFiledUnderTheProjectOverREST(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.stakeADeal(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	project := p.fileAnchorUnderProject(t, "Rollout")
	bearer := p.agentBearer(t)

	status, code, detail := p.agentReply(t, bearer, nil)
	if status != http.StatusForbidden || code != "approval_required" {
		t.Fatalf("an assistant's reply on a project conversation → %d %q, want 403 approval_required", status, code)
	}
	if n := p.outboundMail(t); n != 0 {
		t.Fatalf("%d replies logged behind a reply held for approval, want 0", n)
	}
	approvalID := ExtractStagedApprovalID(t, detail)
	if status := p.Call(t, "POST", "/v1/approvals/"+approvalID+"/approve", AnyMap{}, nil, nil); status != http.StatusOK {
		t.Fatalf("human approve → %d", status)
	}
	withToken := map[string]string{"Authorization": bearer["Authorization"], "X-Approval-Token": approvalID}
	if status, code, _ := p.agentReply(t, withToken, nil); status != http.StatusAccepted {
		t.Fatalf("the approved retry → %d %q, want 202", status, code)
	}
	if n := p.outboundMailFiledUnder(t, project); n != 1 {
		t.Fatalf("%d replies filed under the project after the approved retry, want 1", n)
	}
}

func TestAMailReplyIsRefusedWhenTheConversationMovedToAnotherProjectAfterTheApproval(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.stakeADeal(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	first := p.fileAnchorUnderProject(t, "Rollout")
	bearer := p.agentBearer(t)

	_, _, detail := p.agentReply(t, bearer, nil)
	approvalID := ExtractStagedApprovalID(t, detail)
	if status := p.Call(t, "POST", "/v1/approvals/"+approvalID+"/approve", AnyMap{}, nil, nil); status != http.StatusOK {
		t.Fatalf("human approve → %d", status)
	}
	second := p.fileAnchorUnderProject(t, "Renewal")

	withToken := map[string]string{"Authorization": bearer["Authorization"], "X-Approval-Token": approvalID}
	if status, _, _ := p.agentReply(t, withToken, nil); status < 400 {
		t.Fatalf("the approved retry after the conversation changed project → %d, want a refusal", status)
	}
	if n := p.outboundMail(t); n != 0 {
		t.Fatalf("%d replies logged after a refused retry, want 0", n)
	}
	for _, project := range []string{first, second} {
		if n := p.outboundMailFiledUnder(t, project); n != 0 {
			t.Fatalf("%d replies filed under project %s though the member approved another set", n, project)
		}
	}
}

func TestAnAssistantCannotScheduleAMailReplyOnAProjectConversation(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.stakeADeal(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.fileAnchorUnderProject(t, "Rollout")

	status, code, _ := p.agentReply(t, p.agentBearer(t), AnyMap{"scheduled_at": clocktest.Now(t).Add(48 * time.Hour).UTC().Format(time.RFC3339), "scheduled_tz": "UTC"})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("a scheduled assistant reply on a project conversation → %d %q, want 422 naming scheduled_at", status, code)
	}
	var staged int
	if err := apptest.InWorkspace(p.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT count(*) FROM approval WHERE kind = 'send_email'`).Scan(&staged)
	}); err != nil {
		t.Fatal(err)
	}
	if staged != 0 {
		t.Fatalf("%d approvals staged for a send nobody could ever release, want 0", staged)
	}
}

func TestAMailReplyOnAConversationWithNoProjectRunsAtOnceOverREST(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.stakeADeal(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)

	if status, code, _ := p.agentReply(t, p.agentBearer(t), nil); status != http.StatusAccepted {
		t.Fatalf("an assistant's reply with no project → %d %q, want 202", status, code)
	}
}

func TestAnApprovedMailReplyOnAProjectConversationIsFiledUnderTheProjectOverMCP(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.stakeADeal(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	project := p.fileAnchorUnderProject(t, "Rollout")
	token := strings.TrimPrefix(p.agentBearer(t)["Authorization"], "Bearer ")
	invoke := registryInvoker(t, p.AppEnv, token, "send_email", func(ctx context.Context) context.Context { return ctx })
	args := fmt.Sprintf(`{"activity_id":%q,"to":["buyer@preflight.test"],"subject":"Re: Inbound question","body":"Your order shipped.","consent_purpose":"transactional"`, p.activityID)

	_, err := invoke(args + "}")
	var staged *workflow.StagedApprovalError
	if !errors.As(err, &staged) || staged.ApprovalID.IsZero() {
		t.Fatalf("an assistant's reply on a project conversation → %v, want it held for approval", err)
	}
	if n := p.outboundMail(t); n != 0 {
		t.Fatalf("%d replies logged behind a reply held for approval, want 0", n)
	}
	if status := p.Call(t, "POST", "/v1/approvals/"+staged.ApprovalID.String()+"/approve", AnyMap{}, nil, nil); status != http.StatusOK {
		t.Fatalf("human approve → %d", status)
	}
	if _, err := invoke(args + fmt.Sprintf(`,"approval_id":%q}`, staged.ApprovalID)); err != nil {
		t.Fatalf("the approved retry → %v, want the reply sent", err)
	}
	if n := p.outboundMailFiledUnder(t, project); n != 1 {
		t.Fatalf("%d replies filed under the project after the approved retry, want 1", n)
	}
}
