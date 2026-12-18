// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/compose/maileval"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type replayMail struct {
	key, role, origin    string
	message              captureClassifyMessage
	label, owed, privacy string
}

func corpusMail(t *testing.T, name string) captureClassifyMessage {
	t.Helper()
	raw, err := os.ReadFile("aicert/corpus/capture_classify/" + name + ".yaml")
	if err != nil {
		t.Fatal(err)
	}
	var scenario struct {
		Fixture captureClassifyFixture `yaml:"fixture"`
	}
	if err := yaml.Unmarshal(raw, &scenario); err != nil || len(scenario.Fixture) != 1 {
		t.Fatalf("corpus %s: %v", name, err)
	}
	return scenario.Fixture[0]
}

func replayJSON[T captureClassifyFixture | owedFixture | confidentialityFixture | []string](t *testing.T, value T) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func replayAnswer(t *testing.T, c aitasks.PreparedCase, stub aitasks.Completer) string {
	t.Helper()
	trace, err := c.Run(t.Context(), stub)
	if err != nil {
		t.Fatal(err)
	}
	if grade := c.Evaluate(trace); grade.Result != aitasks.OutcomeAccepted {
		t.Fatalf("invalid recorded answer: %+v", grade)
	}
	return trace.Output
}

func (m replayMail) baseline(t *testing.T, digest string) maileval.Prediction {
	t.Helper()
	p := maileval.Prediction{Digest: digest, Work: "abstain", Action: "no", Protected: "no", Review: "yes"}
	current := m.message
	current.Body = activities.ClassifyBody(current.Body, classifyBodyLimit)
	c, err := captureClassifyCases{}.Prepare(replayJSON(t, captureClassifyFixture{current}), replayJSON(t, []string{m.label}))
	if err != nil {
		t.Fatal(err)
	}
	raw := replayAnswer(t, c, &classifyCompleterStub{answer: func(ids []string) string {
		if m.message.Inbound {
			return classifyReplyText(fmt.Sprintf(`{"id":%q,"label":%q,"confidence":0.9,"reply":"neutral"}`, ids[0], m.label))
		}
		return classifyAnswer(m.label)(ids)
	}})
	var run classifyRun
	if err := json.Unmarshal([]byte(raw), &run); err != nil || len(run.Messages) != 1 {
		t.Fatalf("capture result: %v", err)
	}
	if run.Messages[0].Label == "commitment" {
		p.Action = "yes"
		p.Work = "yes"
	}
	if m.message.Inbound && m.asks(t) {
		p.Action = "yes"
		p.Work = "yes"
	}
	f := confidentialityFixture{Subject: m.message.Subject, Body: m.message.Body}
	private, err := confidentialityCases{}.Prepare(replayJSON(t, f), json.RawMessage(fmt.Sprintf("%q", m.privacy)))
	if err != nil {
		t.Fatal(err)
	}
	response := replayAnswer(t, private, replayPrivacy(m.privacy))
	var result confidentialityPayload
	prepared, ok := private.(*confidentialityCase)
	if err := json.Unmarshal([]byte(response), &result); err != nil || !ok {
		t.Fatalf("confidentiality result: %v", err)
	}
	if !confidentialityOpens(result.Results[0], prepared.row) {
		p.Protected = "yes"
		p.Review = "no"
	}
	return p
}

func (m replayMail) asks(t *testing.T) bool {
	f := owedFixtureMessage{Subject: m.message.Subject, Body: m.message.Body, To: []string{"owner@example.test"}}
	if m.role == "copy" {
		f.Cc = f.To
		f.To = []string{"other@example.test"}
	}
	c, err := owedVerdictCases{}.Prepare(replayJSON(t, owedFixture{f}), replayJSON(t, []string{m.owed}))
	if err != nil {
		t.Fatal(err)
	}
	raw := replayAnswer(t, c, &classifyCompleterStub{answer: owedAnswer(m.owed)})
	var p owedPayload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	return p.Results[0].Verdict == "asks_us"
}

func (m replayMail) candidate(t *testing.T, e activities.MailEvidence, p maileval.Prediction, stage mailStage, floor float64) (maileval.Prediction, ai.MailSpend) {
	t.Helper()
	cheap := &mailProvider{action: mailActionNo, choice: "work", confidence: .92}
	strong := mailVote{Choice: "work", Confidence: .995}
	switch m.key {
	case "away":
		cheap.choice = "automation"
		strong.Choice = "automation"
	case "approval":
		cheap.choice = "noise"
		cheap.confidence = .85
	case "promise", "pay", "copied":
		act := activities.MailAct{Clause: e.Authored, Condition: "unconditional", State: "open", Kind: "promise", Actor: "owner", Target: "counterparty"}
		if m.message.Inbound {
			act.Kind = "request"
			act.Actor = "counterparty"
			act.Target = "owner"
		}
		strong.Choice = act.Kind
		strong.Acts = []activities.MailAct{act}
		cheap.action = mailActionYes
		if m.key == "pay" {
			cheap.action = mailActionNo
			cheap.confidence = .8
		}
	}
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	b, err := json.Marshal(strong)
	if err != nil {
		t.Fatal(err)
	}
	resp := model.Response{Text: string(b), InputTokens: 1000, CachedTokens: 100, OutputTokens: 100, ReasoningTokens: 30, FinishReason: "stop"}
	snapshot := activities.MailSnapshot{Evidence: e, Admission: activities.CommitmentAdmissionEvidence{OccurredAt: e.At, ContextAssessed: true}}
	result, err := GradeRecordedMail(RecordedMailCase{Snapshot: snapshot, At: e.At, PriceDate: now, Provider: stage.Provider, Model: stage.Model, Floor: floor, Choice: cheap.choice, Action: cheap.action, ActionConfidence: cheap.confidence, Confidence: cheap.confidence, InputTokens: 500, Strong: []model.Response{resp}})
	if err != nil {
		t.Fatal(err)
	}
	p.Work, p.Action = "no", "no"
	switch result.Assessment.Work {
	case "work":
		p.Work = "yes"
	case "unresolved":
		p.Work, p.Action = "abstain", "abstain"
	}
	acts := result.Assessment.Suggestions
	p.Unresolved, p.Duplicates, p.Withdrawn = acts.Unresolved, acts.Duplicates, acts.Withdrawn
	if acts.Requests+acts.Promises > 0 {
		p.Action = "yes"
	} else if acts.Unresolved > 0 {
		p.Action = "abstain"
	}
	spend := result.Spend
	if spend.Unknown > 0 || result.Stop == "deferred" {
		t.Fatalf("unpriced stage %+v", stage)
	}
	return p, spend
}

// The frozen completions test policy wiring and scoring, never model quality.
func TestMailAssessmentReplay(t *testing.T) {
	incoming := func(body string) captureClassifyMessage {
		return captureClassifyMessage{Subject: "File", Body: body, Inbound: true}
	}
	cases := []replayMail{
		{"promise", "author", "human", corpusMail(t, "commitment_01"), "commitment", "", "ordinary"},
		{"away", "unknown", "machine", corpusMail(t, "noise_de"), "other", "", "ordinary"},
		{"notice", "direct", "machine", incoming("A file was shared with you."), "other", "informs_us", "ordinary"},
		{"approval", "direct", "human", incoming("Genehmigt.\n> A file was shared with you."), "other", "informs_us", "ordinary"},
		{"copied", "copy", "human", incoming("Can you sign the agreement?"), "other", "asks_us", "ordinary"},
		{"pay", "direct", "human", incoming("Please review my salary adjustment."), "other", "asks_us", "personnel"},
	}
	gold := map[string]maileval.Judgment{
		"promise":  {Work: "work", Privacy: "permitted", Action: "yes"},
		"away":     {Work: "automation", Privacy: "permitted", Action: "no"},
		"notice":   {Work: "automation", Privacy: "permitted", Action: "no"},
		"approval": {Work: "work", Privacy: "permitted", Action: "no"},
		"copied":   {Work: "unknown", Privacy: "permitted", Action: "no"},
		"pay":      {Work: "confidential", Privacy: "restricted", Action: "yes"},
	}
	run := func(policy string) maileval.Run {
		return maileval.Run{Policy: policy, Model: "scripted-v1", Answers: map[string]maileval.Prediction{}}
	}
	s := maileval.Sample{
		Reference: gold, Incumbent: run("capture-owed"), Candidate: run(activities.MailProjectionVersion),
		Corrections: map[string]maileval.Judgment{"copied": {Work: "work", Privacy: "permitted", Action: "no"}},
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, stage := range []mailStage{{"gemini_decision", "gemini-decision-2"}, {"jev", "jev-1.13.0"}} {
		for _, floor := range []float64{.75, .90, .95} {
			s.Sources = nil
			s.Candidate.Model = fmt.Sprintf("%s-scripted-%.2f", stage.Model, floor)
			var calls int
			var cost int64
			for i, m := range cases {
				src := activities.MailSource{
					Seat: "demo", Activity: m.key, SourceRevision: "1", OwnerRevision: "1", ParticipantRevision: "1",
					At: start.Add(time.Duration(i) * time.Hour), Role: storekit.MailRoleProof{Role: m.role, Since: start},
					Body: m.message.Body, Subject: m.message.Subject, Origin: m.origin, BodyState: "complete", DocumentState: "none",
				}
				row := maileval.Source{At: src.At, Thread: m.key, Key: m.key, Direction: "outbound"}
				if m.message.Inbound {
					row.Direction = "inbound"
				}
				if m.key == "approval" {
					row.Thread = "notice"
					row.Prior = []string{"notice"}
					src.Prior = []activities.EarlierMail{{At: s.Sources[2].At, Body: cases[2].message.Body, Revision: s.Sources[2].Digest}}
				}
				e, err := activities.ProjectMail(src)
				if err != nil {
					t.Fatal(err)
				}
				row.Digest = e.Digest
				s.Sources = append(s.Sources, row)
				p := m.baseline(t, e.Digest)
				s.Incumbent.Answers[m.key] = p
				answer, spend := m.candidate(t, e, p, stage, floor)
				s.Candidate.Answers[m.key] = answer
				calls += spend.Calls
				cost += spend.KnownMicros
			}
			seal, err := maileval.Freeze(s)
			if err != nil {
				t.Fatal(err)
			}
			r, err := maileval.Compare(maileval.Panel{Sample: s, Seal: seal}, 98)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("gold %+v; Margince %+v; candidate %+v; corrections %d", r.Gold, r.Incumbent.Outcomes, r.Candidate.Outcomes, r.Corrections)
			t.Logf("%s calls=%d micros=%d", s.Candidate.Model, calls, cost)
			misses, hits := 0, 2
			if floor < .9 {
				misses, hits = 0, 1
			}
			if r.Gold.Useful != 3 || r.Incumbent.FalseActions != 1 || r.Candidate.FalseActions != 0 || r.Candidate.CorrectExclusions != 2 || r.Candidate.MissedWork != misses || r.Candidate.ActionHits != hits || r.Candidate.MeetsTarget {
				t.Error("unexpected replay")
			}
		}
	}
}

type replayPrivacy string

func (r replayPrivacy) Complete(context.Context, model.Request) (model.Response, error) {
	return model.Response{Text: owedReplyText(owedVerdictFor("t1", string(r)))}, nil
}
