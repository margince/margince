// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
)

var chatQuery = extension.ChatThreadQuery{Provider: "teams", Channel: "TEAM/CHANNEL"}

// oneRootChat serves a single root, so a door call needs no database.
type oneRootChat struct{ chatlinks.Chat }

func (oneRootChat) Roots(context.Context, string, time.Time, string) (chatwire.RootPage, error) {
	return chatwire.RootPage{Roots: []chatwire.RootRef{{ID: "R1"}}}, nil
}

func (oneRootChat) Thread(context.Context, string, string, string) (chatwire.ThreadPage, error) {
	return chatwire.ThreadPage{}, nil
}

func (oneRootChat) Audience(context.Context, string) (messaging.Conversation, error) {
	return messaging.Conversation{}, nil
}

func chatCore(unit string) extensionCore {
	core := attendedCore(unit)
	core.audit = &readAudit{}
	core.deps.chats = func(context.Context, string) (chatlinks.Session, error) {
		return chatlinks.Session{Chat: oneRootChat{}}, nil
	}
	return core
}

func asSystem() context.Context { return principal.SystemActing(context.Background(), "chat-test") }

func TestChatThreadsRefuseWhatTheDoorChecksBeforeTheChat(t *testing.T) {
	if _, err := (extensionCore{unit: "chat-noauth"}).ChatThreads().List(context.Background(), chatQuery); err == nil {
		t.Error("a core with no authority listed threads")
	}
	paging := extension.ReadPage{Limit: -1}
	negative := extension.ChatThreadQuery{ReadPage: paging}
	if _, err := chatCore("chat-neg").ChatThreads().List(asSystem(), negative); !errors.Is(err, extension.ErrInvalid) {
		t.Errorf("a negative limit answered %v, want ErrInvalid", err)
	}
	if _, err := chatCore("chat-nogrant").ChatThreads().List(context.Background(), chatQuery); err == nil {
		t.Error("a caller with no actor listed threads")
	}
}

func TestChatThreadsMapTheChatsRefusalsAndRecordTheExport(t *testing.T) {
	core := chatCore("chat-ok")
	page, err := core.ChatThreads().List(asSystem(), chatQuery)
	if err != nil || len(page.Items) != 1 || len(core.audit.pending) != 1 {
		t.Fatalf("page = %+v, %v, audit %d; want one thread and one export entry", page, err, len(core.audit.pending))
	}
	core.audit = nil
	if _, err := core.ChatThreads().List(asSystem(), chatQuery); err == nil {
		t.Error("a list with no audit queue succeeded")
	}
	unwired := chatCore("chat-unwired")
	unwired.deps.chats = nil
	if _, err := unwired.ChatThreads().List(asSystem(), chatQuery); err == nil {
		t.Error("a role that bound no chat listed threads")
	}
	if got := chatThreadRefusal(extension.ErrNotFound); !errors.Is(got, extension.ErrNotFound) {
		t.Errorf("a published refusal became %v", got)
	}
}

func TestBindChatsRecordsTheOpener(t *testing.T) {
	x := &Extensions{}
	x.BindChats(func(context.Context, string) (chatlinks.Session, error) { return chatlinks.Session{}, nil })
	if x.runtime.chats == nil {
		t.Error("BindChats kept no opener")
	}
}

func TestAJobTickCannotListChatThreads(t *testing.T) {
	_, err := extensionCore{unit: "chat-unit", unattended: true}.ChatThreads().List(context.Background(), extension.ChatThreadQuery{Provider: "teams", Channel: "TEAM/CHANNEL"})
	if !errors.Is(err, extension.ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
}
