// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A member's approval of an assistant's reply on a project conversation also
// files the reply under that project. Without it the reply waits, and nothing is
// sent or filed. A conversation that moved to another project since the approval
// is not filed anywhere new. Both doors, the MCP registry and the REST agent
// gate, run over the real composition.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// fileConversationUnder files the captured conversation under a new project,
// in place of any project it was filed under before.
func (c *channelSendEnv) fileConversationUnder(t *testing.T, name string) string {
	t.Helper()
	company := createdID(t, c.AppEnv, "/v1/companies", AnyMap{"display_name": name + " Customer", "source": "manual"})
	project := createdID(t, c.AppEnv, "/v1/projects", AnyMap{"name": name, "company_id": company, "source": "manual"})
	if status := c.Call(t, "POST", "/v1/activities/"+c.ActivityID+"/relink",
		AnyMap{"entity_type": "project", "entity_id": project, "replace_existing_of_type": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("filing the conversation under %s → %d", name, status)
	}
	return project
}

// repliesFiledUnder counts the outbound activities filed under the project.
func (c *channelSendEnv) repliesFiledUnder(t *testing.T, project string) int {
	t.Helper()
	var n int
	if err := apptest.InWorkspace(c.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			SELECT count(*) FROM activity a JOIN activity_link l ON l.activity_id = a.id
			 WHERE a.direction = 'outbound' AND l.entity_type = 'project' AND l.project_id = $1`, project).Scan(&n)
	}); err != nil {
		t.Fatalf("counting the replies filed under the project: %v", err)
	}
	return n
}

func (c *channelSendEnv) projectReplyArgs() string {
	return fmt.Sprintf(`{"activity_id":%q,"body":"Yes — shipping Monday.","consent_purpose":"transactional"}`, c.ActivityID)
}

func (c *channelSendEnv) approve(t *testing.T, approvalID string) {
	t.Helper()
	var problem AnyMap
	if status := c.Call(t, "POST", "/v1/approvals/"+approvalID+"/approve", AnyMap{}, nil, &problem); status != http.StatusOK {
		t.Fatalf("human approve → %d %v", status, problem)
	}
}

func TestAnApprovedChatReplyOnAProjectConversationIsSentAndFiledUnderTheProjectOverMCP(t *testing.T) {
	t.Parallel()
	c := setupChannelSend(t)
	project := c.fileConversationUnder(t, "Rollout")
	invoke := c.sendMessageInvoker(t, c.mintPassport(t, []string{"read", "send"}))

	staged := c.stagedApproval(t, invoke, c.projectReplyArgs())
	c.assertNoOutboundEffect(t, "a reply held for approval")
	if n := c.repliesFiledUnder(t, project); n != 0 {
		t.Fatalf("%d replies filed under the project before anyone approved", n)
	}

	if text := staged.Error(); strings.Contains(text, "confirm_code") || strings.Contains(text, "Rollout") {
		t.Fatalf("the answer to a held reply offers a chat confirmation or names the project: %q", text)
	}
	c.approve(t, staged.ApprovalID.String())
	retry := strings.TrimSuffix(c.projectReplyArgs(), "}") + fmt.Sprintf(`,"approval_id":%q}`, staged.ApprovalID)
	if _, err := invoke(retry); err != nil {
		t.Fatalf("the approved retry → %v, want the reply sent", err)
	}
	if n := c.outboundActivities(t); n != 1 {
		t.Fatalf("%d outbound activities after the approved retry, want 1", n)
	}
	if n := c.repliesFiledUnder(t, project); n != 1 {
		t.Fatalf("%d replies filed under the project after the approved retry, want 1", n)
	}
}

func TestAChatReplyIsRefusedWhenTheConversationMovedToAnotherProjectAfterTheApproval(t *testing.T) {
	t.Parallel()
	c := setupChannelSend(t)
	first := c.fileConversationUnder(t, "Rollout")
	invoke := c.sendMessageInvoker(t, c.mintPassport(t, []string{"read", "send"}))

	staged := c.stagedApproval(t, invoke, c.projectReplyArgs())
	c.approve(t, staged.ApprovalID.String())
	second := c.fileConversationUnder(t, "Renewal")

	retry := strings.TrimSuffix(c.projectReplyArgs(), "}") + fmt.Sprintf(`,"approval_id":%q}`, staged.ApprovalID)
	if _, err := invoke(retry); err == nil {
		t.Fatal("the approved retry after the conversation changed project was sent")
	}
	c.assertNoOutboundEffect(t, "an approval the conversation outgrew")
	for _, project := range []string{first, second} {
		if n := c.repliesFiledUnder(t, project); n != 0 {
			t.Fatalf("%d replies filed under project %s though the member approved another set", n, project)
		}
	}
}

func TestAChatReplyOnAConversationWithNoProjectRunsAtOnceOverMCP(t *testing.T) {
	t.Parallel()
	c := setupChannelSend(t)
	invoke := c.sendMessageInvoker(t, c.mintPassport(t, []string{"read", "send"}))

	if _, err := invoke(c.projectReplyArgs()); err != nil {
		if _, staged := errors.AsType[*workflow.StagedApprovalError](err); staged {
			t.Fatal("a reply on a conversation with no project was held for approval")
		}
		t.Fatalf("the reply → %v, want it sent", err)
	}
	if n := c.outboundActivities(t); n != 1 {
		t.Fatalf("%d outbound activities, want 1", n)
	}
}

func TestAnApprovedChatReplyOnAProjectConversationIsFiledOverRESTAndHeldWithoutApproval(t *testing.T) {
	t.Parallel()
	c := setupChannelSend(t)
	project := c.fileConversationUnder(t, "Rollout")
	bearer := map[string]string{"Authorization": "Bearer " + c.mintPassport(t, []string{"read", "send"})}
	path := "/v1/activities/" + c.ActivityID + "/send-message"
	payload := AnyMap{"body": "Yes — shipping Monday.", "consent_purpose": "transactional"}

	var held struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if status := c.Call(t, "POST", path, payload, bearer, &held); status != http.StatusForbidden || held.Code != "approval_required" {
		t.Fatalf("an assistant's reply on a project conversation → %d %q, want 403 approval_required", status, held.Code)
	}
	c.assertNoOutboundEffect(t, "a reply held for approval")

	approvalID := ExtractStagedApprovalID(t, held.Detail)
	c.approve(t, approvalID)
	withToken := map[string]string{"Authorization": bearer["Authorization"], "X-Approval-Token": approvalID}
	if status := c.Call(t, "POST", path, payload, withToken, nil); status != http.StatusAccepted {
		t.Fatalf("the approved retry → %d, want 202", status)
	}
	if n := c.repliesFiledUnder(t, project); n != 1 {
		t.Fatalf("%d replies filed under the project after the approved retry, want 1", n)
	}
}

func TestAChatReplyOnAConversationWithNoProjectRunsAtOnceOverREST(t *testing.T) {
	t.Parallel()
	c := setupChannelSend(t)
	bearer := map[string]string{"Authorization": "Bearer " + c.mintPassport(t, []string{"read", "send"})}
	status := c.Call(t, "POST", "/v1/activities/"+c.ActivityID+"/send-message",
		AnyMap{"body": "Yes — shipping Monday.", "consent_purpose": "transactional"}, bearer, nil)
	if status != http.StatusAccepted {
		t.Fatalf("a reply with no project → %d, want 202", status)
	}
}

func TestAScheduledAgentsReplyOnAProjectConversationIsHeldAtOnceAndNothingIsFiled(t *testing.T) {
	t.Parallel()
	c := setupChannelSend(t)
	project := c.fileConversationUnder(t, "Rollout")
	invoke := c.verbInvokerAs(t, c.mintPassport(t, []string{"read", "send"}), "send_message", principal.WithUnattended)

	staged := c.stagedApproval(t, invoke, c.projectReplyArgs())
	if staged.ReleasableByCaller {
		t.Fatal("a scheduled agent was offered the release of its own reply")
	}
	c.assertNoOutboundEffect(t, "a scheduled agent's reply")
	if n := c.repliesFiledUnder(t, project); n != 0 {
		t.Fatalf("%d replies filed under the project by a scheduled agent without a release", n)
	}
}
