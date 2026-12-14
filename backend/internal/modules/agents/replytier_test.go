// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// conversationProvider serves one activity whose links are the given types.
type conversationProvider struct {
	datasource.SystemOfRecordProvider
	linkTypes []string
	version   int64
}

func (p conversationProvider) Read(_ context.Context, ref datasource.EntityRef) (datasource.Record, error) {
	links := make([]map[string]string, 0, len(p.linkTypes))
	for _, linkType := range p.linkTypes {
		links = append(links, map[string]string{"entity_type": linkType, "entity_id": ids.NewV7().String()})
	}
	fields, err := json.Marshal(map[string]any{"kind": "message", "channel_provider": "telegram", "links": links})
	if err != nil {
		return datasource.Record{}, err
	}
	return nativeRecord(datasource.Record{Ref: ref, Version: p.version, Fields: fields}), nil
}

func resolvedReplyTier(t *testing.T, tool interface {
	Spec() mcp.ToolSpec
	ResolverInput(context.Context, json.RawMessage) (mcp.TierResolverInput, error)
}, args string,
) (mcp.RiskTier, *int64) {
	t.Helper()
	in, err := tool.ResolverInput(context.Background(), json.RawMessage(args))
	if err != nil {
		t.Fatalf("ResolverInput(%s) = %v", args, err)
	}
	return tool.Spec().TierResolver(in), in.ObservedVersion
}

func TestAReplyOnAProjectConversationResolvesConfirmFirstOnBothSendTools(t *testing.T) {
	anchor := ids.NewV7()
	mail := fmt.Sprintf(`{"activity_id":%q,"to":["a@example.test"],"subject":"s","body":"b"}`, anchor)
	chat := fmt.Sprintf(`{"activity_id":%q,"body":"b"}`, anchor)
	for _, tc := range []struct {
		name  string
		links []string
		want  mcp.RiskTier
	}{
		{"filed under a project", []string{"contact", "project"}, mcp.TierConfirmationRequired},
		{"filed under a contact and a deal", []string{"contact", "deal"}, mcp.TierAutoExecute},
		{"filed under nothing", nil, mcp.TierAutoExecute},
	} {
		p := conversationProvider{linkTypes: tc.links, version: 7}
		for name, tool := range map[string]interface {
			Spec() mcp.ToolSpec
			ResolverInput(context.Context, json.RawMessage) (mcp.TierResolverInput, error)
		}{
			"send_email":   sendEmailTool{comms: &recordingComms{}, p: p},
			"send_message": sendMessageTool{comms: &recordingComms{}, p: p},
		} {
			args := mail
			if name == "send_message" {
				args = chat
			}
			got, version := resolvedReplyTier(t, tool, args)
			if got != tc.want {
				t.Errorf("%s, %s: tier = %v, want %v", name, tc.name, got, tc.want)
			}
			if version == nil || *version != 7 {
				t.Errorf("%s, %s: observed version = %v, want 7, so an auto-executed reply is pinned", name, tc.name, version)
			}
		}
	}
}

func TestTheSendToolsAreDynamicAndWaitForTheirOwnUser(t *testing.T) {
	for _, spec := range []mcp.ToolSpec{sendEmailTool{}.Spec(), sendMessageTool{}.Spec()} {
		if spec.Tier != mcp.TierDynamic || spec.TierResolver == nil || !spec.WaitsEvenForItsUser {
			t.Errorf("%s: tier %v, resolver %v, waits for its user %v; a project reply must wait even when the agent acts as its user",
				spec.Name, spec.Tier, spec.TierResolver != nil, spec.WaitsEvenForItsUser)
		}
	}
}

func TestAReplyTierItCannotReadResolvesConfirmFirst(t *testing.T) {
	for _, in := range []json.RawMessage{nil, json.RawMessage(`not json`)} {
		if got := sendReplyTier(mcp.TierResolverInput{Args: in}); got != mcp.TierConfirmationRequired {
			t.Errorf("sendReplyTier(%q) = %v, want confirm-first: the resolver may only raise", in, got)
		}
	}
}

func TestTheRestDoorAnswersTheSameReplyTier(t *testing.T) {
	anchor := ids.NewV7()
	p := conversationProvider{linkTypes: []string{"project"}, version: 3}
	call := NewSendEmailCall(p, nil, SendEmailCommand{ActivityID: anchor, To: []string{"a@example.test"}})
	in, err := DynamicTierInput(context.Background(), call, nil)
	if err != nil {
		t.Fatalf("DynamicTierInput = %v", err)
	}
	if got := sendReplyTier(in); got != mcp.TierConfirmationRequired {
		t.Errorf("REST tier = %v, want confirm-first for a project conversation", got)
	}
}

func TestAReplyOnAProjectConversationCannotBeScheduled(t *testing.T) {
	anchor := ids.NewV7()
	cmd := SendEmailCommand{ActivityID: anchor, To: []string{"a@example.test"}, ScheduledAt: "2030-01-01T10:00:00Z"}
	err := NewSendEmailCall(conversationProvider{linkTypes: []string{"project"}, version: 1}, nil, cmd).Guards(context.Background())
	var refused *BadArgsError
	if !errors.As(err, &refused) || refused.Field != "scheduled_at" {
		t.Fatalf("Guards = %v, want a refusal naming scheduled_at", err)
	}
	cmd.ScheduledAt = ""
	if err := NewSendEmailCall(conversationProvider{linkTypes: []string{"project"}, version: 1}, nil, cmd).Guards(context.Background()); err != nil {
		t.Errorf("an immediate reply is staged for approval, got %v", err)
	}
	cmd.ScheduledAt = "2030-01-01T10:00:00Z"
	if err := NewSendEmailCall(conversationProvider{version: 1}, nil, cmd).Guards(context.Background()); err != nil {
		t.Errorf("a scheduled reply on a conversation with no project is not refused here, got %v", err)
	}
}

// A wall-clock intent schedules the send as scheduled_at does, so the staged
// call is refused the same way before anyone approves it.
func TestAReplyOnAProjectConversationCannotBeScheduledByIntent(t *testing.T) {
	tool := sendEmailTool{p: conversationProvider{linkTypes: []string{"project"}, version: 1}}
	args := fmt.Sprintf(`{"activity_id":%q,"to":["a@example.test"],"subject":"s","body":"b",`+
		`"scheduled_intent":{"wall_clock":"2030-01-01T10:00","timezone":"Europe/Berlin"}}`, ids.NewV7())
	_, err := tool.StageInfo(context.Background(), json.RawMessage(args))
	var refused *BadArgsError
	if !errors.As(err, &refused) || refused.Field != "scheduled_intent" {
		t.Fatalf("StageInfo = %v, want a refusal naming scheduled_intent", err)
	}
}

// A reply admitted or approved at one version of the conversation is sent only
// at that version.
func TestAReplyIsSentOnlyAtTheConversationVersionItWasReleasedFor(t *testing.T) {
	anchor := ids.NewV7()
	const released = 7
	for name, args := range map[string]string{
		"send_email":   fmt.Sprintf(`{"activity_id":%q,"to":["a@example.test"],"subject":"s","body":"b"}`, anchor),
		"send_message": fmt.Sprintf(`{"activity_id":%q,"body":"b"}`, anchor),
	} {
		for _, now := range []int64{released, released + 1} {
			comms := &recordingComms{}
			p := conversationProvider{version: now}
			handle := sendEmailTool{comms: comms, p: p}.Handle
			if name == "send_message" {
				handle = sendMessageTool{comms: comms, p: p}.Handle
			}
			_, err := handle(withApprovalRedeemed(context.Background(), released, true), json.RawMessage(args))
			if now == released {
				if err != nil || comms.anchor != anchor {
					t.Errorf("%s at the released version: err %v, sent to %s; want it sent", name, err, comms.anchor)
				}
				continue
			}
			if _, skew := errors.AsType[*apperrors.VersionSkewError](err); !skew || !comms.anchor.IsZero() {
				t.Errorf("%s after the conversation changed: err %v, sent to %s; want a version skew and nothing sent", name, err, comms.anchor)
			}
		}
	}
}
