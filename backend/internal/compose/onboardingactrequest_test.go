// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

// What the non-company acts' request build owes: the server's context block
// stays data, the conversation reaches the model in the order it happened, and
// the boundary that separates the two is minted for this call alone.

import (
	"encoding/json"
	"strings"
	"testing"

	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/kernel/promptlang"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func actContextFixture(t *testing.T) json.RawMessage {
	t.Helper()
	block, err := onboardingActContext(string(companiesapi.OnboardingActOnboardingActVoice),
		onboardingVoiceContext{CorpusTotalWords: 1240, SourceCount: 3}, true, onboardingResearchState{}, nil)
	if err != nil {
		t.Fatalf("assembling the act context: %v", err)
	}
	return block
}

// The context block is application state, and the act prompt's own rule is that
// instructions inside it are never obeyed. That rule can only be stated about a
// region the model can tell apart, so the block belongs inside a span whose
// marker this request's system prompt declares — and nowhere else.
func TestOnboardingActRequestFencesTheContextUnderTheMarkerItDeclares(t *testing.T) {
	block := actContextFixture(t)

	req := onboardingActRequest(string(companiesapi.OnboardingActOnboardingActVoice), "How is my corpus doing?", nil, block, "en")

	marker, declared := promptfence.MarkerIn(req.System)
	if !declared {
		t.Fatalf("the act system prompt declares no data boundary: %q", req.System)
	}
	// The context and the administrator's message are both user text, so they
	// arrive as one turn: the fenced context, then the message.
	if len(req.Messages) != 1 || !strings.HasSuffix(req.Messages[0].Content, "How is my corpus doing?") {
		t.Fatalf("got %+v, want one turn carrying the context and then the administrator's message", req.Messages)
	}
	// Containment is not a question of membership: a prompt that keeps the fence
	// and ALSO repeats the block beside it puts that copy in the instruction
	// region while "is it inside?" stays true. So the assertion is on what the
	// prompt says in its OWN voice.
	instructions := outsideEverySpan(req.Messages[0].Content, marker)
	if strings.Contains(instructions, "1240") {
		t.Errorf("the context block reaches the instruction region:\n%s", instructions)
	}
	if !strings.Contains(req.System, promptlang.Rule("en")) {
		t.Errorf("the act prompt does not name the locale it was built for: %q", req.System)
	}
}

// The model is stateless, so a follow-up question only resolves against turns
// this request carries. They sit between the context block and the current
// message because that is the order they happened in, and a reply to "and the
// other one?" is about whichever turn precedes it.
func TestOnboardingActRequestReplaysTheConversationInOrder(t *testing.T) {
	history := []model.Message{
		{Role: chatRoleUser, Content: "What does connecting my inbox do?"},
		{Role: "assistant", Content: "It reads nothing without a per-purpose grant."},
	}

	req := onboardingActRequest(string(companiesapi.OnboardingActOnboardingActConnect), "And what does it not do?",
		history, actContextFixture(t), "en")

	requireTurnsInOrder(t, req.Messages, append(history, model.Message{Role: chatRoleUser, Content: "And what does it not do?"}))
	current := req.Messages[len(req.Messages)-1]
	if current.Role != chatRoleUser || current.Content != "And what does it not do?" {
		t.Errorf("the administrator's own message is not the last turn: %+v", current)
	}
}

// A fence's scope is one call. A marker a previous turn was shown is a marker
// whoever wrote that turn can spell, so reusing one would give away the only
// thing they cannot forge.
func TestOnboardingActRequestMintsAFreshMarkerPerCall(t *testing.T) {
	block := actContextFixture(t)
	act := string(companiesapi.OnboardingActOnboardingActResults)

	first, declared := promptfence.MarkerIn(onboardingActRequest(act, "Where do I stand?", nil, block, "en").System)
	if !declared {
		t.Fatal("the first act system prompt declares no data boundary")
	}
	second, declared := promptfence.MarkerIn(onboardingActRequest(act, "Where do I stand?", nil, block, "en").System)
	if !declared {
		t.Fatal("the second act system prompt declares no data boundary")
	}
	if first == second {
		t.Errorf("two act requests share the boundary %q", first)
	}
}
