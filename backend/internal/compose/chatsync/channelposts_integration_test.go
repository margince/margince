// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatsync

import (
	"context"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// whatsapp files a workspace-visible WhatsApp message on the rig's deal.
func (r *materialRig) whatsapp(t *testing.T, body string) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	r.e.exec(t, `INSERT INTO activity (id, kind, body, channel_provider, audience, source, captured_by) VALUES ($1, 'message', $2, 'whatsapp', 'workspace', 'manual', 'human:x')`, id, body)
	r.e.exec(t, `INSERT INTO activity_link (activity_id, entity_type, deal_id) VALUES ($1, 'deal', $2)`, id, r.e.deal)
	r.e.handle(t, "activity.captured", "activity", id, `{"kind":"message"}`)
	return id
}

// A WhatsApp message on the deal is judged like an email. A customer decision
// posts once as a short summary with a link to its History entry. A routine
// one posts nothing in Important changes.
func TestImportantChangesJudgesAWhatsAppMessageLikeAnEmail(t *testing.T) {
	t.Parallel()
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	material := r.whatsapp(t, deadlineAsk)
	r.whatsapp(t, routineAsk)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	got := r.updatesPosted()
	if len(got) != 1 || !strings.HasPrefix(strings.TrimPrefix(got[0], "• "), "WhatsApp update: ") || !strings.Contains(got[0], "14 March") || strings.Contains(got[0], "Carla Customer") {
		t.Fatalf("the WhatsApp decision did not post once as a summary: %q", got)
	}
	if want := "?entry=" + material.String(); !strings.Contains(got[0], want) {
		t.Fatalf("the post does not link its History entry: %q", got)
	}
}

// An email filed only on a contact, not on the deal, posts nothing in the
// deal's channel.
func TestAnEmailNotFiledOnTheDealPostsNothing(t *testing.T) {
	t.Parallel()
	r := newMaterialRig(t, "slack", chatlinks.VerbosityEverything)
	id := ids.NewV7()
	r.e.exec(t, `INSERT INTO activity (id, kind, subject, body, audience, source, captured_by) VALUES ($1, 'email', 'Re: Proposal', $2, 'workspace', 'manual', 'human:x')`, id, deadlineAsk)
	r.captured(t, id)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 0 || r.lane.count() != 0 {
		t.Fatalf("an email not on the deal reached its channel: %q", got)
	}
}

// A deal rename reads as a sentence naming who renamed the deal and from what
// to what, in both levels, and links the change in the deal's History.
func TestADealRenameReadsAsASentence(t *testing.T) {
	t.Parallel()
	for _, level := range []string{chatlinks.VerbosityImportant, chatlinks.VerbosityEverything} {
		t.Run(level, func(t *testing.T) {
			r := newMaterialRig(t, "slack", level)
			renamed := "Acme rollout"
			if _, err := deals.NewStore(r.e.db(), deals.Installation{}).UpdateDeal(r.e.member(), ids.From[ids.DealKind](r.e.deal), deals.UpdateDealInput{Name: &renamed}); err != nil {
				t.Fatal(err)
			}
			r.e.handleOutboxed(t, "deal.updated", r.e.deal)
			if err := r.flush(t); err != nil {
				t.Fatal(err)
			}
			got := r.updatesPosted()
			if len(got) != 1 || !strings.Contains(got[0], "Rita Rep renamed the deal from ‘Acme renewal’ to ‘Acme rollout’.") {
				t.Fatalf("the rename did not read as a sentence: %q", got)
			}
			var audit ids.UUID
			if err := r.e.owner.QueryRow(context.Background(), `SELECT id FROM audit_log WHERE entity_type = 'deal' AND entity_id = $1 AND action = 'update' ORDER BY occurred_at DESC LIMIT 1`, r.e.deal).Scan(&audit); err != nil {
				t.Fatal(err)
			}
			if want := "/#/deals/" + r.e.deal.String() + "?change=" + audit.String(); !strings.Contains(got[0], want) {
				t.Fatalf("the rename does not link its change %s: %q", want, got)
			}
		})
	}
}

// In All updates an email posts once as its summary. Marking it done, filing it
// again and a second capture after the post add no second post.
func TestAllUpdatesPostsAnEmailOnceWhateverEventsFollow(t *testing.T) {
	t.Parallel()
	r := newMaterialRig(t, "slack", chatlinks.VerbosityEverything)
	id := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, id)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 1 || !strings.Contains(got[0], "Email update: ") {
		t.Fatalf("the email did not post once as its summary: %q", got)
	}
	r.done(t, id)
	r.e.handle(t, "activity.updated", "activity", id, `{"changed_fields":{"relinked":true}}`)
	r.captured(t, id)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 1 {
		t.Fatalf("a later event about a posted email posted again: %q", got)
	}
}
