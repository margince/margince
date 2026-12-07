// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatlinks

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// threadBot is a Slack bot whose linked channel holds the named conversations.
// meanwhile, when set, runs while the bot is being asked.
type threadBot struct {
	confirmationBot
	roots     map[string]bool
	meanwhile func()
}

func (b threadBot) Thread(_ context.Context, _, root, _ string) (chatwire.ThreadPage, error) {
	if b.meanwhile != nil {
		b.meanwhile()
	}
	if !b.roots[root] {
		return chatwire.ThreadPage{}, chatwire.ErrUnreachable
	}
	return chatwire.ThreadPage{Messages: []chatwire.Message{{NativeID: root, RootID: root}}}, nil
}

// wholeSlackChannel links the deal to the whole Acme channel, whose
// conversations R1 and R2 the bot can read, and stages both in the ledger.
func wholeSlackChannel(t *testing.T) (*linkEnv, context.Context, Link) {
	t.Helper()
	e := agentLinkEnv(t)
	chats, ok := e.store.chats.(slackChats)
	if !ok {
		t.Fatalf("the Slack fixture answers through %T", e.store.chats)
	}
	chats.session.Chat = threadBot{fakeChat: e.chat, roots: map[string]bool{"R1": true, "R2": true}}
	e.store.chats = chats
	member := e.editor()
	if _, err := e.store.ConnectMember(member, MemberGrant{Provider: ProviderSlack, Workspace: "team", Member: "REP"}, []byte("fixture-token")); err != nil {
		t.Fatal(err)
	}
	state, err := e.store.Link(member, RecordDeal, e.deal, acmeSlackLink())
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{"R1", "R2"} {
		e.exec(t, `INSERT INTO chat_root(link_id,root_id,revision) VALUES($1,$2,'r1')`, state.Link.ID, root)
	}
	return e, member, *state.Link
}

func chooseConversation(link Link, root string) SyncOptions {
	return SyncOptions{ExpectedLink: &link.ID, Root: &root}
}

// assertAnswer is the wire answer the handlers give for err.
func assertAnswer(t *testing.T, err error, status int, code string) {
	t.Helper()
	rec := httptest.NewRecorder()
	writeErr(rec, httptest.NewRequest(http.MethodPatch, "/", nil), err)
	if rec.Code != status || !strings.Contains(rec.Body.String(), `"`+code+`"`) {
		t.Errorf("answer = %d %s, want %d %s", rec.Code, rec.Body.String(), status, code)
	}
}

func TestChoosingAConversationNarrowsTheLinkAndRetiresTheOthers(t *testing.T) {
	t.Parallel()
	e, member, link := wholeSlackChannel(t)
	pulls := e.flush.pulls[link.ConnectionID]
	state, err := e.store.SetSyncOptions(member, RecordDeal, e.deal, chooseConversation(link, "R1"))
	if err != nil {
		t.Fatal(err)
	}
	if state.Link.ID != link.ID || state.Link.RootID != "R1" {
		t.Fatalf("the link after the choice = %+v, want the same link following R1", state.Link)
	}
	if n := e.count(t, `SELECT count(*) FROM chat_root WHERE link_id=$1 AND root_id='R2'`, link.ID); n != 0 {
		t.Errorf("the conversation the link no longer follows kept %d ledger rows", n)
	}
	if n := e.count(t, `SELECT count(*) FROM chat_root WHERE link_id=$1 AND root_id='R1'`, link.ID); n != 1 {
		t.Errorf("the chosen conversation has %d ledger rows, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM audit_log WHERE entity_type='chat_root' AND action='delete' AND before->>'root_id'='R2'`); n != 1 {
		t.Errorf("the retired ledger row has %d delete audits, want 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM audit_log WHERE entity_type='chat_link' AND entity_id=$1 AND action='update'
		AND before->>'root_id'='' AND after->>'root_id'='R1'`, link.ID); n != 1 {
		t.Errorf("the link has %d audits of the choice, want 1", n)
	}
	if e.flush.pulls[link.ConnectionID] != pulls+1 {
		t.Errorf("the choice queued %d pulls, want one", e.flush.pulls[link.ConnectionID]-pulls)
	}
}

func TestALinkFollowingAConversationCannotChooseAnother(t *testing.T) {
	t.Parallel()
	e, member, link := wholeSlackChannel(t)
	state, err := e.store.SetSyncOptions(member, RecordDeal, e.deal, chooseConversation(link, "R1"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.store.SetSyncOptions(member, RecordDeal, e.deal, chooseConversation(*state.Link, "R2"))
	if !errors.Is(err, ErrConversationAlreadyChosen) {
		t.Fatalf("a second choice = %v, want ErrConversationAlreadyChosen", err)
	}
	assertAnswer(t, err, http.StatusConflict, "channel_conversation_already_chosen")
	if n := e.count(t, `SELECT count(*) FROM chat_link WHERE id=$1 AND root_id='R1'`, link.ID); n != 1 {
		t.Error("the refused choice moved the link off R1")
	}
}

func TestAChatThatCannotReadOneConversationKeepsTheWholeChannel(t *testing.T) {
	t.Parallel()
	e := setupLinks(t)
	ctx := e.seat(e.rep)
	state, err := e.store.Link(ctx, RecordDeal, e.deal, LinkRequest{Mode: ModeCreate})
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.store.SetSyncOptions(ctx, RecordDeal, e.deal, chooseConversation(*state.Link, "R1"))
	if !errors.Is(err, ErrConversationsUnsupported) {
		t.Fatalf("a choice on a chat without single conversations = %v, want ErrConversationsUnsupported", err)
	}
	assertAnswer(t, err, http.StatusUnprocessableEntity, "channel_conversations_unsupported")
	if n := e.count(t, `SELECT count(*) FROM chat_link WHERE id=$1 AND root_id IS NULL`, state.Link.ID); n != 1 {
		t.Error("the refused choice narrowed the link")
	}
}

func TestAChoicePinnedToAReplacedLinkIsRefused(t *testing.T) {
	t.Parallel()
	e, member, link := wholeSlackChannel(t)
	stale := link
	stale.ID = ids.NewV7()
	_, err := e.store.SetSyncOptions(member, RecordDeal, e.deal, chooseConversation(stale, "R1"))
	if !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("a choice for another link = %v, want ErrConflict", err)
	}
	if n := e.count(t, `SELECT count(*) FROM chat_root WHERE link_id=$1`, link.ID); n != 2 {
		t.Errorf("the refused choice left %d ledger rows, want both", n)
	}
	_, err = e.store.SetSyncOptions(member, RecordDeal, e.deal, SyncOptions{Root: new("R1")})
	if !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Fatalf("a choice that names no link = %v, want ErrInvalidArgument", err)
	}
}

func TestALinkThatChangesWhileTheChatIsAskedIsNotNarrowed(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*Store, context.Context, ids.UUID) error{
		"channel gone":          (*Store).MarkChannelGone,
		"identity needs review": (*Store).MarkIdentityNeedsReview,
	} {
		t.Run(name, func(t *testing.T) {
			e, member, link := wholeSlackChannel(t)
			chats, ok := e.store.chats.(slackChats)
			if !ok {
				t.Fatalf("the Slack fixture answers through %T", e.store.chats)
			}
			bot, ok := chats.session.Chat.(threadBot)
			if !ok {
				t.Fatalf("the Slack fixture's bot is %T", chats.session.Chat)
			}
			bot.meanwhile = func() {
				if err := change(e.store, principal.WithCorrelationID(e.system(), ids.NewV7()), link.ID); err != nil {
					t.Error(err)
				}
			}
			chats.session.Chat = bot
			e.store.chats = chats
			_, err := e.store.SetSyncOptions(member, RecordDeal, e.deal, chooseConversation(link, "R1"))
			if !errors.Is(err, apperrors.ErrConflict) {
				t.Fatalf("a choice on a link that changed meanwhile = %v, want ErrConflict", err)
			}
			if n := e.count(t, `SELECT count(*) FROM chat_link WHERE id=$1 AND root_id IS NULL`, link.ID); n != 1 {
				t.Error("a link that changed meanwhile was narrowed")
			}
			if n := e.count(t, `SELECT count(*) FROM chat_root WHERE link_id=$1`, link.ID); n != 2 {
				t.Errorf("the refused choice left %d ledger rows, want both", n)
			}
		})
	}
}

func TestAConversationOutsideTheChannelIsNotChosen(t *testing.T) {
	t.Parallel()
	e, member, link := wholeSlackChannel(t)
	_, err := e.store.SetSyncOptions(member, RecordDeal, e.deal, chooseConversation(link, "R9"))
	if !errors.Is(err, ErrChatUnreachable) {
		t.Fatalf("a conversation the bot cannot read = %v, want ErrChatUnreachable", err)
	}
	if n := e.count(t, `SELECT count(*) FROM chat_link WHERE id=$1 AND root_id IS NULL`, link.ID); n != 1 {
		t.Error("an unreadable conversation narrowed the link")
	}
}

func TestOnlyAMemberWhoMayEditTheDealChoosesItsConversation(t *testing.T) {
	t.Parallel()
	e, _, link := wholeSlackChannel(t)
	_, err := e.store.SetSyncOptions(e.seat(e.other), RecordDeal, e.deal, chooseConversation(link, "R1"))
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a choice by a rep who does not own the deal = %v, want permission denied", err)
	}
	_, err = e.store.SetSyncOptions(e.seat(e.rep), RecordDeal, ids.NewV7(), chooseConversation(link, "R1"))
	if !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a choice for a deal the workspace does not hold = %v, want ErrNotFound", err)
	}
	if n := e.count(t, `SELECT count(*) FROM chat_link WHERE id=$1 AND root_id IS NULL`, link.ID); n != 1 {
		t.Error("a refused member narrowed the link")
	}
}

func TestAnAgentCannotChooseTheConversationALinkFollows(t *testing.T) {
	t.Parallel()
	e, member, link := wholeSlackChannel(t)
	_, err := e.store.SetSyncOptions(agentOf(member, t), RecordDeal, e.deal, chooseConversation(link, "R1"))
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a choice by the member's agent = %v, want permission denied", err)
	}
	if n := e.count(t, `SELECT count(*) FROM chat_link WHERE id=$1 AND root_id IS NULL`, link.ID); n != 1 {
		t.Error("the member's agent narrowed the link")
	}
}
