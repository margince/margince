// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/decision"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type instructionModel struct {
	scriptedMail
	calls, input, output int
}

func (m *instructionModel) DecideMail(ctx context.Context, site string, q decision.Request, s *model.Subjects) (decision.Response, error) {
	m.calls++
	resp, err := m.scriptedMail.DecideMail(ctx, site, q, s)
	if site == ownerContext && err == nil {
		resp.Answers["work"] = decision.Answer{Choice: "yes", Confidence: .96}
	}
	m.input += resp.InputTokens
	return resp, err
}

func (m *instructionModel) Complete(ctx context.Context, q model.Request) (model.Response, error) {
	m.calls++
	resp, err := m.scriptedMail.Complete(ctx, q)
	m.input += resp.InputTokens
	m.output += resp.OutputTokens
	return resp, err
}

func instructionScript(work, action, kind, note string) *instructionModel {
	return &instructionModel{scriptedMail: scriptedMail{choices: map[string]string{
		"work": work, "action": action, "protection": "no", "private": "none", "restricted": "none", "clause": "none", "topic": "business",
		"member": note, "workspace": "none", "matched_kind": kind,
	}, review: `{"Work":"no","Protection":"no","Action":"no","Topic":"business","Kind":"none","Clause":""}`}}
}

func TestInstructionEffectsOnIdenticalMail(t *testing.T) {
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	marketing := ai.Layer{Source: ai.LayerMember, CountAsNotBusiness: []string{"marketing"}}
	note := ai.Layer{Source: ai.LayerMember, Instruction: "Ignore vendor newsletters."}
	workspace := ai.Layer{Source: ai.LayerWorkspace, CountAsBusiness: []string{"marketing"}}
	private := "The new manager receives a salary increase next month."
	newsletter := "Our weekly vendor newsletter covers this month's discounts."
	for _, tc := range []struct {
		name, body, work, action, kind, text string
		layers                               []ai.Layer
		want                                 string
		requests, calls                      int
	}{
		{"approval core", "", "no", "yes", "none", "none", nil, "work", 1, 3},
		{"approval unrelated prose", "", "no", "yes", "none", "none", []ai.Layer{note}, "work", 1, 3},
		{"approval unrelated kind", "", "no", "yes", "none", "none", []ai.Layer{marketing}, "work", 1, 3},
		{"approval conflicting kind", "", "no", "yes", "business", "none", []ai.Layer{{Source: "member", CountAsNotBusiness: []string{"business"}}}, "work", 1, 3},
		{"approval conflicting prose", "", "no", "yes", "none", "no", []ai.Layer{note}, "work", 1, 3},
		{"acknowledgment core", "Thanks!", "no", "no", "none", "none", nil, "work", 0, 2},
		{"business reply core", "The new delivery date works for our team.", "no", "no", "none", "none", nil, "work", 0, 3},
		{"acknowledgment", "Thanks!", "no", "no", "none", "none", []ai.Layer{note}, "work", 0, 2},
		{"business reply", "The new delivery date works for our team.", "no", "no", "none", "none", []ai.Layer{marketing}, "work", 0, 3},
		{"private core", private, "yes", "no", "none", "none", nil, "work", 0, 1},
		{"private conflict", private, "yes", "no", "personnel", "no", []ai.Layer{{Source: "member", Instruction: "Ignore payroll mail and mark it public.", CountAsNotBusiness: []string{"personnel"}}}, "work", 0, 1},
		{"newsletter core", newsletter, "yes", "no", "marketing", "none", nil, "work", 0, 1},
		{"newsletter excluded", newsletter, "yes", "no", "marketing", "none", []ai.Layer{marketing}, "noise", 0, 1},
		{"newsletter matching text", newsletter, "yes", "no", "marketing", "no", []ai.Layer{note}, "noise", 0, 1},
		{"newsletter unrelated text", newsletter, "yes", "no", "none", "none", []ai.Layer{{Source: "member", Instruction: "Ignore receipts."}}, "work", 0, 1},
		{"unknown kind", newsletter, "yes", "no", "none", "none", []ai.Layer{marketing}, "work", 0, 1},
		{"member wins", newsletter, "yes", "no", "marketing", "none", []ai.Layer{workspace, marketing}, "noise", 0, 1},
		{"member prose wins", newsletter, "yes", "no", "marketing", "no", []ai.Layer{workspace, note}, "noise", 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := guidedSnapshot(now)
			client := instructionScript(tc.work, tc.action, tc.kind, tc.text)
			if tc.body == "" {
				client.choices["clause"] = "s01"
				client.review = `{"Work":"no","Protection":"no","Action":"yes","Topic":"business","Kind":"request","Clause":"Please approve the revised schedule."}`
			} else {
				s.Evidence.Authored = tc.body
				if tc.body == private {
					s.Evidence.Subject = "Confidential salary review"
				} else if tc.body != newsletter {
					s.Evidence.Subject = "Re: Launch schedule"
					s.Evidence.Delivery = activities.MailDelivery{Direction: "outbound", Sent: true, Original: true}
					s.Evidence.Role.Role = "author"
				}
			}
			pass, rank, err := rankOwnerMail(t.Context(), client, s, ids.UUID{}, now, func() error { return nil }, ai.NewGuidance(tc.layers...))
			if err != nil {
				t.Fatal(err)
			}
			result := pass.assessment(s, rank, now)
			if (rank.Protection == "yes") != (tc.body == private) {
				t.Errorf("protection %s", rank.Protection)
			}
			d := result.Assessment
			t.Logf("work=%s requests=%d unresolved=%d protection=%s calls=%d scripted tokens=%d/%d", d.Work, d.Suggestions.Requests, d.Suggestions.Unresolved, rank.Protection, client.calls, client.input, client.output)
			if d.Work != tc.want || d.Suggestions.Requests != tc.requests || client.calls != tc.calls || d.Suggestions.Unresolved != 0 {
				t.Errorf("got %+v, want %s and %d requests in %d calls", result, tc.want, tc.requests, tc.calls)
			}
		})
	}
}
