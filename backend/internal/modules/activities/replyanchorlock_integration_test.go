// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

// Both reply writers lock the conversation they answer and then refuse an
// assistant's reply onto a project no approval covers. Each case forces the
// interleaving by acting between the reply's preparation and its write.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// asAgentReading is the assistant acting for the rep, who may read projects.
func (e *sendEnv) asAgentReading() context.Context {
	ctx := e.asAgent(principal.RowScopeAll)
	actor, _ := principal.Actor(ctx)
	actor.Permissions.Objects["project"] = principal.ObjectGrant{Read: true}
	return principal.WithActor(ctx, actor)
}

func (e *sendEnv) fileConversation(t *testing.T, anchor ids.ActivityID, project ids.UUID) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO activity_link (activity_id, entity_type, project_id) VALUES ($1, 'project', $2)`, anchor, project); err != nil {
		t.Fatalf("filing the conversation under the project: %v", err)
	}
}

// sendWhile sends one reply through the named writer on a fresh conversation.
// It runs act between the reply's preparation and its write, as a release or a
// scheduled fire leaves room for. It answers how many deliveries were staged.
func (e *sendEnv) sendWhile(ctx context.Context, t *testing.T, transport string, act func(anchor ids.ActivityID)) (int, error) {
	t.Helper()
	if transport == "chat" {
		anchor := e.seedChannelAnchor(t)
		contact := e.linkContact(t, anchor, "Chat Buyer")
		stager := &recordingChannelStager{}
		store := e.channelStore(reaches(map[ids.UUID]string{contact: testChannelAccount}))
		message, err := store.prepareChannelReply(ctx, anchor, channelInput(), stubConsentGate{}, stager)
		if err != nil {
			t.Fatalf("preparing the chat reply: %v", err)
		}
		act(anchor)
		err = store.tx(ctx, func(tx pgx.Tx) error {
			_, err := store.stageChannelReplyTx(ctx, tx, message, stager)
			return err
		})
		return len(stager.staged), err
	}
	anchor := e.seedAnchor(t, "", "")
	stager := &recordingStager{}
	store := e.store(stubUnsubscribeLinker{})
	origin := FromActivity(anchor)
	prepared, err := store.PrepareSend(ctx, origin, soloSendInput("transactional"), stubConsentGate{}, stager)
	if err != nil {
		t.Fatalf("preparing the mail reply: %v", err)
	}
	act(anchor)
	err = store.tx(ctx, func(tx pgx.Tx) error {
		_, err := store.SendPreparedTx(ctx, tx, origin, prepared, stager)
		return err
	})
	return len(stager.staged), err
}

// asAdmin is a member who may relink onto projects.
func (e *sendEnv) asAdmin() context.Context {
	ctx := e.as(principal.RowScopeAll)
	actor, _ := principal.Actor(ctx)
	actor.Permissions.Objects["project"] = principal.ObjectGrant{Read: true, Update: true}
	actor.Permissions.Objects["contact"] = principal.ObjectGrant{Read: true, Update: true}
	return principal.WithActor(ctx, actor)
}

func TestAReplyIsRefusedWhenAProjectIsLinkedAfterItWasPrepared(t *testing.T) {
	t.Parallel()
	for _, transport := range []string{"mail", "chat"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			e := setupSend(t)
			project := e.seedProject(t, "Migration")
			staged, err := e.sendWhile(e.asAgentReading(), t, transport, func(anchor ids.ActivityID) { e.fileConversation(t, anchor, project) })
			if !errors.Is(err, apperrors.ErrVersionSkew) || !strings.Contains(err.Error(), "nothing was sent") {
				t.Fatalf("a reply onto a project linked after preparation → %v, want a refusal that says nothing was sent", err)
			}
			if staged != 0 || e.outboundCount(t) != 0 {
				t.Fatalf("a refused reply staged %d deliveries and logged %d activities, want none", staged, e.outboundCount(t))
			}
		})
	}
}

func TestAnUnrelatedEditBetweenPreparationAndWriteStillSendsTheReply(t *testing.T) {
	t.Parallel()
	for _, transport := range []string{"mail", "chat"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			e := setupSend(t)
			staged, err := e.sendWhile(e.asAgentReading(), t, transport, func(anchor ids.ActivityID) {
				if _, err := e.owner.Exec(context.Background(),
					`UPDATE activity SET subject = 'Edited meanwhile', version = version + 1 WHERE id = $1`, anchor); err != nil {
					t.Errorf("editing the conversation: %v", err)
				}
			})
			if err != nil || staged != 1 {
				t.Fatalf("an ordinary reply after an unrelated edit → %d staged, %v, want it sent", staged, err)
			}
		})
	}
}

// An archived project answers the caller as a missing one. The probe finds
// nothing, so the reply passes it over.
func TestAProjectTheCallerCannotSeeNeitherBlocksTheReplyNorIsHintedAt(t *testing.T) {
	t.Parallel()
	for _, transport := range []string{"mail", "chat"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			e := setupSend(t)
			project := e.seedProject(t, "Archived migration")
			if _, err := e.owner.Exec(context.Background(), `UPDATE project SET archived_at = now() WHERE id = $1`, project); err != nil {
				t.Fatalf("archiving the project: %v", err)
			}
			staged, err := e.sendWhile(e.asAgentReading(), t, transport, func(anchor ids.ActivityID) { e.fileConversation(t, anchor, project) })
			if err != nil || staged != 1 {
				t.Fatalf("a reply while a project the caller cannot see was linked → %d staged, %v, want it sent", staged, err)
			}
		})
	}
}

// An assistant without project read sees no project on the conversation, so its
// reply is not held for one either.
func TestAProjectTheAssistantMayNotReadDoesNotBlockItsReply(t *testing.T) {
	t.Parallel()
	for _, transport := range []string{"mail", "chat"} {
		t.Run(transport, func(t *testing.T) {
			t.Parallel()
			e := setupSend(t)
			project := e.seedProject(t, "Migration")
			staged, err := e.sendWhile(e.asAgent(principal.RowScopeAll), t, transport, func(anchor ids.ActivityID) { e.fileConversation(t, anchor, project) })
			if err != nil || staged != 1 {
				t.Fatalf("a reply by an assistant without project read → %d staged, %v, want it sent", staged, err)
			}
		})
	}
}

// An approval names the conversation at one version. A relink that moved it
// before the reply took the lock may have changed whom the reply reaches.
func TestAnApprovedReplyIsRefusedWhenTheConversationMovedBeforeItsLock(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	anchor := e.seedAnchor(t, "", "")
	store := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)))
	hold := func() error {
		ctx := approvedBy(e.asAgentReading(), anchor.UUID)
		return store.tx(ctx, func(tx pgx.Tx) error { return FromActivity(anchor).holdReplyAnchor(ctx, tx) })
	}
	if err := hold(); err != nil {
		t.Fatalf("the approved reply at the version it was approved for: %v", err)
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE activity SET version = version + 1 WHERE id = $1`, anchor); err != nil {
		t.Fatalf("moving the conversation: %v", err)
	}
	if err := hold(); !errors.Is(err, apperrors.ErrVersionSkew) {
		t.Fatalf("the approved reply after the conversation moved → %v, want a version skew", err)
	}
}

// The lock the two writers take is the one a relink asks for, so a relink
// cannot commit between the reply's check and its write.
func TestARelinkWaitsForTheReplyThatHoldsTheConversation(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	project := e.seedProject(t, "Migration")
	anchor := e.seedAnchor(t, "", "")
	e.fileConversation(t, anchor, project)
	store := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)))

	err := store.tx(approvedBy(e.asAgentReading(), anchor.UUID, project), func(reply pgx.Tx) error {
		if err := FromActivity(anchor).holdReplyAnchor(approvedBy(e.asAgentReading(), anchor.UUID, project), reply); err != nil {
			t.Errorf("the approved reply could not take the conversation: %v", err)
		}
		return store.tx(e.asAdmin(), func(relink pgx.Tx) error {
			if _, err := relink.Exec(context.Background(), `SET LOCAL lock_timeout = '200ms'`); err != nil {
				return err
			}
			_, _, err := relinkAdmittedRow(e.asAdmin(), relink, anchor, RelinkActivityInput{
				EntityType: linkEntityProject, EntityID: e.seedProject(t, "Renewal"), ReplaceExistingOfType: true,
			}, linkColumn(linkEntityProject))
			return err
		})
	})
	var locked *pgconn.PgError
	if !errors.As(err, &locked) || locked.Code != "55P03" {
		t.Fatalf("a relink while an approved reply holds the conversation → %v, want it to wait on the lock", err)
	}
}
