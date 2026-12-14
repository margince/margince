// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

// The write files an assistant's reply under a project only for the projects a
// member approved: the ones the conversation held when they read it.

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (e *sendEnv) conversationFiledUnder(t *testing.T, projects ...ids.UUID) ids.UUID {
	t.Helper()
	anchor := ids.New[ids.ActivityKind]()
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO activity (id, kind, subject, occurred_at, direction, source, captured_by)
		VALUES ($1, 'email', 'Inbound question', now(), 'inbound', 'manual', 'human:x')`, anchor); err != nil {
		t.Fatalf("seeding the conversation: %v", err)
	}
	for _, project := range projects {
		if _, err := e.owner.Exec(context.Background(),
			`INSERT INTO activity_link (activity_id, entity_type, project_id) VALUES ($1, 'project', $2)`, anchor, project); err != nil {
			t.Fatalf("filing the conversation under a project: %v", err)
		}
	}
	return anchor.UUID
}

// approvedBy is the context a redeemed approval hands the write: the digest of
// the projects the conversation held when the member read it.
func approvedBy(ctx context.Context, anchor ids.UUID, approved ...ids.UUID) context.Context {
	return auth.WithReleasedRecordPins(ctx, auth.ReleasedRecordPins{Target: &auth.ReleasedRecordPin{
		EntityType: "activity", EntityID: anchor, Version: 1, ContextDigest: digestOfProjects(approved),
	}})
}

func (e *sendEnv) replyUnder(t *testing.T, ctx context.Context, anchor ids.UUID, projects ...ids.UUID) error {
	t.Helper()
	subject := "Reply " + ids.NewV7().String()
	links := make([]ActivityLinkInput, 0, len(projects))
	for _, project := range projects {
		links = append(links, ActivityLinkInput{EntityType: "project", EntityID: project})
	}
	store := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)))
	_, _, err := store.LogActivity(ctx, LogActivityInput{Kind: "note", Subject: &subject, Links: links, answers: &anchor})
	return err
}

func (e *sendEnv) filedUnder(t *testing.T, project ids.UUID) int {
	t.Helper()
	var n int
	if err := e.owner.QueryRow(context.Background(), `
		SELECT count(*) FROM activity a JOIN activity_link l ON l.activity_id = a.id
		 WHERE a.subject LIKE 'Reply %' AND l.project_id = $1`, project).Scan(&n); err != nil {
		t.Fatalf("counting what is filed under the project: %v", err)
	}
	return n
}

func TestAnApprovedReplyIsFiledUnderTheProjectsTheMemberRead(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	project := e.seedProject(t, "Migration")
	anchor := e.conversationFiledUnder(t, project)
	agent := e.asAgent(principal.RowScopeAll)

	if err := e.replyUnder(t, approvedBy(agent, anchor, project), anchor, project); err != nil {
		t.Fatalf("the approved reply: %v", err)
	}
	if n := e.filedUnder(t, project); n != 1 {
		t.Errorf("%d replies filed under the project, want 1", n)
	}
}

func TestAReplyIsRefusedWhenTheConversationHoldsAnotherProjectThanTheOneApproved(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	approved, moved := e.seedProject(t, "Migration"), e.seedProject(t, "Renewal")
	anchor := e.conversationFiledUnder(t, moved)
	agent := e.asAgent(principal.RowScopeAll)

	err := e.replyUnder(t, approvedBy(agent, anchor, approved), anchor, moved)
	if _, refused := errors.AsType[*UnattendedProjectFilingError](err); !refused {
		t.Fatalf("a reply filed under a project the member never saw: %v, want UnattendedProjectFilingError", err)
	}
	if n := e.filedUnder(t, moved); n != 0 {
		t.Errorf("%d replies filed under the project the conversation moved to, want 0", n)
	}
}

func TestAnApprovalDoesNotCoverAProjectTheCallerNamedBesideTheConversations(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	project, other := e.seedProject(t, "Migration"), e.seedProject(t, "Renewal")
	anchor := e.conversationFiledUnder(t, project)
	agent := e.asAgent(principal.RowScopeAll)

	err := e.replyUnder(t, approvedBy(agent, anchor, project), anchor, project, other)
	if _, refused := errors.AsType[*UnattendedProjectFilingError](err); !refused {
		t.Fatalf("a reply that also names a project the approval did not cover: %v, want UnattendedProjectFilingError", err)
	}
	if n := e.filedUnder(t, project); n != 0 {
		t.Errorf("%d replies filed under the approved project though the write was refused, want 0", n)
	}
}

func TestAnApprovalOfAnotherConversationCoversNothingHere(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	project := e.seedProject(t, "Migration")
	anchor, elsewhere := e.conversationFiledUnder(t, project), e.conversationFiledUnder(t, project)
	agent := e.asAgent(principal.RowScopeAll)

	err := e.replyUnder(t, approvedBy(agent, elsewhere, project), anchor, project)
	if _, refused := errors.AsType[*UnattendedProjectFilingError](err); !refused {
		t.Fatalf("a reply released for another conversation: %v, want UnattendedProjectFilingError", err)
	}
}
