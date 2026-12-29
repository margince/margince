// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func evalSamples(count int) []ai.VoiceSample {
	samples := make([]ai.VoiceSample, 0, count)
	registers := []string{"email", "spoken", "long_form"}
	for i := range count {
		text := strings.Repeat("useful sentence about the work. ", 100)
		samples = append(samples, ai.VoiceSample{
			ID: fmt.Sprintf("s-%d", i), Kind: "email", Register: registers[i%len(registers)],
			Text: text, WordCount: len(strings.Fields(text)),
		})
	}
	return samples
}

func TestSplitVoiceHeldOutIsDeterministicAndFloorSafe(t *testing.T) {
	samples := evalSamples(12)
	heldA, buildA := splitVoiceHeldOut(samples, "hash-x")
	heldB, buildB := splitVoiceHeldOut(samples, "hash-x")
	if len(heldA) != len(heldB) || len(buildA) != len(buildB) {
		t.Fatal("the split must be stable for one snapshot hash")
	}
	for i := range heldA {
		if heldA[i].ID != heldB[i].ID {
			t.Fatal("the split must pick identical held-out samples on rerun")
		}
	}
	if len(heldA) == 0 || len(heldA) > voiceEvalHeldOutPrompts {
		t.Fatalf("held-out = %d, want 1..%d", len(heldA), voiceEvalHeldOutPrompts)
	}
	held := map[string]bool{}
	buildWords := 0
	for _, sample := range heldA {
		held[sample.ID] = true
	}
	for _, sample := range buildA {
		if held[sample.ID] {
			t.Fatalf("sample %s is in both halves", sample.ID)
		}
		buildWords += sample.WordCount
	}
	if buildWords < ai.StarterVoiceWords {
		t.Fatalf("the split left %d build words, below the %d floor", buildWords, ai.StarterVoiceWords)
	}
	if heldOnly, build := splitVoiceHeldOut(samples[:1], "h"); len(heldOnly) != 0 || len(build) != 1 {
		t.Fatal("a single-sample corpus reserves nothing")
	}
}

func TestScoreVoiceCandidateActivationPolicy(t *testing.T) {
	artifact := ai.VoiceArtifact{Inference: ai.VoiceInference{
		IdentitySummary: "direct operator", Vocabulary: []string{"ship", "honest", "operational"},
		SignatureMoves: []ai.VoiceSignatureMove{{Move: "verdict first"}},
		Avoid:          []string{"filler"}, RegisterNotes: []string{"spoken blunter"},
	}}
	goodDrafts := func(score float64) []voiceEvalDraft {
		drafts := make([]voiceEvalDraft, 6)
		for i := range drafts {
			drafts[i] = voiceEvalDraft{body: "text", score: score}
		}
		return drafts
	}

	t.Run("routine pass auto-activates", func(t *testing.T) {
		result := voiceCopyFor("en").scoreVoiceCandidate(artifact, goodDrafts(0.8), 0, true, nil)
		if result.Action != "auto_activated" || result.StatusCode != "" || result.Classification != "routine" {
			t.Fatalf("result = %+v", result)
		}
		if passed, ok := result.Evaluation["passed"].(bool); !ok || !passed {
			t.Fatal("evaluation must record passed=true")
		}
	})

	t.Run("material drift passes into review", func(t *testing.T) {
		predecessor := &ai.VoiceProfileVersion{
			ProfileJSON: map[string]any{"inference": map[string]any{
				"identity_summary": "completely different persona of florid prose",
				"vocabulary":       []any{"florid", "elaborate", "ornate", "baroque"},
				"signature_moves":  []any{map[string]any{"move": "long wandering openings"}},
			}},
			Evaluation: map[string]any{"candidate_median_voice_score": 0.7},
		}
		result := voiceCopyFor("en").scoreVoiceCandidate(artifact, goodDrafts(0.8), 0, true, predecessor)
		if result.Action != "review_required" || result.Classification != "material" || result.StatusCode != "" {
			t.Fatalf("result = %+v", result)
		}
		if len(result.Reasons) == 0 {
			t.Fatal("a material candidate must say why it needs review")
		}
	})

	t.Run("hard failures are a quality regression", func(t *testing.T) {
		result := voiceCopyFor("en").scoreVoiceCandidate(artifact, goodDrafts(0.8), 3, true, nil)
		if result.Action != "review_required" || result.StatusCode != "quality_regression" {
			t.Fatalf("result = %+v", result)
		}
	})

	t.Run("scoring below the active version regresses", func(t *testing.T) {
		predecessor := &ai.VoiceProfileVersion{
			ProfileJSON: map[string]any{"inference": map[string]any{
				"identity_summary": "direct operator",
				"vocabulary":       []any{"ship", "honest", "operational"},
				"signature_moves":  []any{map[string]any{"move": "verdict first"}},
				"avoid":            []any{"filler"},
				"register_notes":   []any{"spoken blunter"},
			}},
			Evaluation: map[string]any{"candidate_median_voice_score": 0.9},
		}
		result := voiceCopyFor("en").scoreVoiceCandidate(artifact, goodDrafts(0.7), 0, true, predecessor)
		if result.Action != "review_required" || result.StatusCode != "quality_regression" {
			t.Fatalf("result = %+v", result)
		}
	})

	t.Run("low median never activates", func(t *testing.T) {
		result := voiceCopyFor("en").scoreVoiceCandidate(artifact, goodDrafts(0.3), 0, true, nil)
		if result.Action != "review_required" || result.StatusCode != "quality_regression" {
			t.Fatalf("result = %+v", result)
		}
	})
}

func TestVoiceGuidanceNamesTheNextBestAddition(t *testing.T) {
	spokenGap := voiceGuidance(ai.VoiceStats{WordCount: 9000, RegisterWords: map[string]int{"email": 9000}})
	if next, ok := spokenGap["next_best"].(string); !ok || !strings.Contains(next, "transcript") {
		t.Fatalf("spoken gap guidance = %v", spokenGap)
	}
	wordGap := voiceGuidance(ai.VoiceStats{WordCount: 25000, RegisterWords: map[string]int{"email": 12000, "spoken": 13000}})
	if next, ok := wordGap["next_best"].(string); !ok || !strings.Contains(next, "5000") {
		t.Fatalf("word gap guidance = %v", wordGap)
	}
	atTarget := voiceGuidance(ai.VoiceStats{WordCount: 31000, RegisterWords: map[string]int{"email": 15000, "spoken": 16000}})
	if gaps, ok := atTarget["register_gaps"].([]string); !ok || len(gaps) != 0 {
		t.Fatalf("at-target guidance = %v", atTarget)
	}
}

func TestStylometricProximityOrdersByCloseness(t *testing.T) {
	corpus := ai.AnalyzeVoice(evalSamples(4))
	near := stylometricProximity(corpus, "Useful sentence about the work. Another useful sentence about the work.")
	far := stylometricProximity(corpus, "Why?! Really?! No way! Stop! Now! Go! Yes! What?! How?! Never!")
	if near <= far {
		t.Fatalf("proximity near=%f far=%f; a corpus-like draft must score closer", near, far)
	}
	if near < 0 || near > 1 || far < 0 || far > 1 {
		t.Fatalf("proximity out of [0,1]: %f / %f", near, far)
	}
}

// scriptedEvalBrain serves the evaluation's draft and judge calls.
type scriptedEvalBrain struct {
	judgeScore float64
	draftCalls int
	judgeCalls int
	budgetAt   int // fail with budget exhaustion on the Nth draft call (0 = never)
}

func (s *scriptedEvalBrain) Complete(_ context.Context, req model.Request) (model.Response, error) {
	if strings.Contains(req.System, "compare drafts") {
		s.judgeCalls++
		count := strings.Count(req.Messages[0].Content, "\nDraft ")
		scores := make([]float64, count)
		for i := range scores {
			scores[i] = s.judgeScore
		}
		payload, err := json.Marshal(map[string]any{"scores": scores})
		if err != nil {
			return model.Response{}, err
		}
		return model.Response{Text: string(payload)}, nil
	}
	s.draftCalls++
	if s.budgetAt > 0 && s.draftCalls >= s.budgetAt {
		return model.Response{}, ai.ErrBudgetDeferred
	}
	payload, err := json.Marshal(map[string]string{
		"subject": "Re: the work",
		"body":    "Useful sentence about the work. We ship Monday and the plan holds.",
	})
	if err != nil {
		return model.Response{}, err
	}
	return model.Response{Text: string(payload)}, nil
}

func TestEvaluateVoiceCandidateScoresHeldOutDrafts(t *testing.T) {
	samples := evalSamples(8)
	heldOut, buildSamples := splitVoiceHeldOut(samples, "hash-e")
	artifact := ai.VoiceArtifact{
		Markdown: "# Voice DNA\n\n## Identity\n\ndirect", Stats: ai.AnalyzeVoice(buildSamples),
		Inference: ai.VoiceInference{IdentitySummary: "direct"},
	}
	brain := &scriptedEvalBrain{judgeScore: 0.9}
	result, err := voiceCopyFor("en").evaluateVoiceCandidate(context.Background(), brain, artifact, "", heldOut, nil)
	if err != nil {
		t.Fatal(err)
	}
	if brain.draftCalls != len(heldOut)*voiceEvalRepeatsPerPrompt {
		t.Fatalf("draft calls = %d, want %d", brain.draftCalls, len(heldOut)*voiceEvalRepeatsPerPrompt)
	}
	if brain.judgeCalls != len(heldOut) {
		t.Fatalf("judge calls = %d, want one per held-out prompt (%d)", brain.judgeCalls, len(heldOut))
	}
	if result.Action != "auto_activated" {
		t.Fatalf("a clean high-scoring first build must auto-activate, got %+v", result)
	}
	if len(result.SampleDrafts) != 2 {
		t.Fatalf("sample drafts = %d, want the 2 best kept", len(result.SampleDrafts))
	}
	median, ok := result.Evaluation["candidate_median_voice_score"].(float64)
	if !ok || median <= 0 || median > 1 {
		t.Fatalf("median = %v", result.Evaluation["candidate_median_voice_score"])
	}
}

// A single-source corpus reserves nothing, so no evaluation runs — and the
// voice step would otherwise show the reader their profile with not one line
// of their own voice on it. The demonstration draft fills exactly that gap,
// and is careful not to look like the scoring that did not happen.
func TestADemonstrationDraftStandsInWhereNothingCouldBeHeldOut(t *testing.T) {
	samples := evalSamples(1)
	heldOut, _ := splitVoiceHeldOut(samples, "hash-d")
	if len(heldOut) != 0 {
		t.Fatalf("held out = %d, want a single-source corpus to reserve nothing", len(heldOut))
	}
	artifact := ai.VoiceArtifact{
		Markdown: "# Voice DNA\n\n## Identity\n\ndirect", Stats: ai.AnalyzeVoice(samples),
		Inference: ai.VoiceInference{IdentitySummary: "direct"},
	}
	brain := &scriptedEvalBrain{judgeScore: 0.9}

	result, err := voiceCopyFor("en").evaluateVoiceCandidate(context.Background(), brain, artifact, "", heldOut, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.SampleDrafts) != 0 {
		t.Fatalf("sample drafts = %d, want none from a build that scored nothing", len(result.SampleDrafts))
	}
	if median := result.Evaluation["candidate_median_voice_score"]; median != nil {
		t.Fatalf("median = %v, want null on an unevaluated build", median)
	}

	drafts, err := demonstrationDraft(context.Background(), brain, artifact, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(drafts) != 1 {
		t.Fatalf("drafts = %d, want exactly one", len(drafts))
	}
	if body, _ := drafts[0][voiceDraftFieldBody].(string); body == "" {
		t.Fatalf("draft = %v, want a body to read", drafts[0])
	}
	// The whole point of the distinction: an unscored draft must not arrive
	// carrying a number, which would report an evaluation this build refused
	// to fake. Zero is what a FAILED draft scores, so absent is not enough.
	score, present := drafts[0]["voice_score"]
	if !present || score != nil {
		t.Fatalf("voice_score = %v (present=%v), want null — nothing held this out to score it against", score, present)
	}
	if brain.judgeCalls != 0 {
		t.Fatalf("judge calls = %d, want none: a demonstration is never judged", brain.judgeCalls)
	}
}

func TestEvaluateVoiceCandidatePropagatesBudgetExhaustion(t *testing.T) {
	samples := evalSamples(8)
	heldOut, buildSamples := splitVoiceHeldOut(samples, "hash-b")
	artifact := ai.VoiceArtifact{Markdown: "# Voice DNA", Stats: ai.AnalyzeVoice(buildSamples)}
	_, err := voiceCopyFor("en").evaluateVoiceCandidate(context.Background(), &scriptedEvalBrain{judgeScore: 0.9, budgetAt: 2},
		artifact, "", heldOut, nil)
	if !errors.Is(err, ai.ErrBudgetDeferred) {
		t.Fatalf("err = %v, want the budget sentinel to survive wrapping", err)
	}
}

// A draft carries its author's own vocabulary, and BOTH prompts that write one
// say so: the evaluation's held-out drafts and the reply drafts a member
// actually sends share this block, so a rule added to one is a rule the other
// must not miss.
//
// Reported from a German build: "Das Angebot liegt seit drei Wochen im
// Datenmeer… ihr seid die Verzögerungsmaschine". Both compounds are English
// metaphors translated word for word into German words nobody says; German
// business mail keeps the English (Pipeline, Bottleneck).
func TestADraftPromptKeepsTheAuthorsOwnVocabulary(t *testing.T) {
	fence := promptfence.New()
	block := voiceDraftPromptBlock(
		"",
		"# Voice DNA\n\n## How you think\n\nVerdict first.",
		nil,
		ai.VoiceStats{MeanSentenceWords: 12, EmDashPer100Words: 0},
		fence,
	)

	if !strings.Contains(block, draftVocabularyRule) {
		t.Fatalf("the draft prompt states the vocabulary rule:\n%s", block)
	}
	// The rule has to forbid the INVENTION, not name one language: nothing here
	// knows which language the corpus is in.
	for _, required := range []string{"borrowed term", "never translate a metaphor"} {
		if !strings.Contains(draftVocabularyRule, required) {
			t.Fatalf("the rule must say %q, or a model still coins a compound: %q", required, draftVocabularyRule)
		}
	}
	// NO language is named — not the corpus's, and not the one terms are
	// borrowed from. "Keep the English term" is advice about a foreign
	// language to an author who already writes in English.
	for _, language := range []string{"German", "Deutsch", "English", "Englisch"} {
		if strings.Contains(draftVocabularyRule, language) {
			t.Fatalf("the rule names %q, but the author's samples decide the language: %q", language, draftVocabularyRule)
		}
	}

	// The same block reaches the reply drafts a member sends, so the rule
	// cannot be an evaluation-only nicety.
	sample := ai.VoiceSample{Register: "email", Text: "Moin, kurz zum Angebot."}
	request := voiceEvalDraftRequest("", ai.VoiceArtifact{Markdown: "# Voice DNA"}, sample, 0)
	if len(request.Messages) == 0 || !strings.Contains(request.Messages[0].Content, draftVocabularyRule) {
		t.Fatal("the held-out drafting call carries the vocabulary rule")
	}
}

func TestVoiceTranslationDoesNotChangeIdentity(t *testing.T) {
	prior := ai.VoiceInference{DescriptionLanguage: "en", IdentitySummary: "Writes plainly", Vocabulary: []string{"yes", "today"}}
	next := prior
	next.DescriptionLanguage = "vi"
	next.IdentitySummary = "Viết rõ ràng"
	version := &ai.VoiceProfileVersion{ProfileJSON: map[string]any{"inference": prior}}
	if got := voiceDriftAgainst(next, version); got.identity != 1 {
		t.Fatalf("translated identity: %v", got.identity)
	}
	next.Vocabulary = []string{"tomorrow"}
	if got := voiceDriftAgainst(next, version); got.identity != 0 {
		t.Fatalf("different vocabulary: %v", got.identity)
	}
}
