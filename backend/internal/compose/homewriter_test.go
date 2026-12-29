// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// This single-caller registry lives only in a test. A submission can fill one in-memory
// result for a demo seller. It has no store, background jobs or public routes.
type writerTrial struct {
	draft        homereview.Draft
	draftVersion string
	seller       ids.UUID
	snapshot     *agentLoopCase
	result       *homereview.Result
	attempts     int
}

type writerTool struct {
	trial  *writerTrial
	submit bool
}

type writerInput struct {
	Version string          `json:"version"`
	Answer  json.RawMessage `json:"answer"`
}

type writerPacket struct {
	Version string          `json:"version"`
	Rules   string          `json:"rules"`
	Facts   json.RawMessage `json:"facts"`
}

func (w *writerTrial) registry() *agents.Registry {
	reg := agents.NewRegistry(stubApprovals{}, auth.NewGate(fullSeat{}))
	reg.Register(writerTool{trial: w})
	reg.Register(writerTool{trial: w, submit: true})
	return reg
}

func (tool writerTool) Spec() mcp.ToolSpec {
	spec := mcp.ToolSpec{Name: "read_home_facts", Title: "Read demo facts", Version: "1", Description: "Read the demo seller's review packet.", RequiredScope: principal.ScopeRead, Tier: mcp.TierAutoExecute, MaxArgsBytes: agents.MaxMCPRequestBytes, InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false}`)}
	if tool.submit {
		spec.Name = "submit_home_review"
		spec.Title = "Check a demo review"
		spec.Description = "Validate one demo review for the current snapshot."
		spec.RequiredScope = principal.ScopeWrite
		spec.InputSchema = json.RawMessage(`{"type":"object","properties":{"version":{"type":"string"},"answer":{"type":"object"}},"required":["version","answer"],"additionalProperties":false}`)
	}
	return spec
}

func (tool writerTool) Handle(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
	w := tool.trial
	actor, ok := principal.Actor(ctx)
	if !ok || actor.OnBehalfOf != w.seller || !actor.Scopes.Has(principal.ScopeRead) {
		return nil, apperrors.ErrPermissionDenied
	}
	job := w.snapshot.job
	if err := job.Home.Check(ctx); err != nil {
		return nil, err
	}
	rules := job.Goal + "\n" + job.LanguageRule
	version := fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%s/%q/%s", w.seller, rules, job.Home.Evidence)))
	if !json.Valid(raw) || bytes.TrimSpace(raw)[0] != '{' {
		return nil, errors.New("expected a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if !tool.submit {
		var empty struct{}
		if err := dec.Decode(&empty); err != nil {
			return nil, err
		}
		return json.Marshal(writerPacket{Version: version, Rules: rules, Facts: json.RawMessage(job.Home.Evidence)})
	}
	var in writerInput
	if err := dec.Decode(&in); err != nil {
		return nil, err
	}
	if w.result != nil || in.Version != version {
		return nil, apperrors.ErrConflict
	}
	if w.attempts >= 2 {
		return nil, errors.New("correction limit reached")
	}
	w.attempts++
	if w.draftVersion != "" && w.draftVersion != version {
		return nil, apperrors.ErrConflict
	}
	w.draftVersion = version
	merged, err := w.draft.Submit(job.Home, in.Answer)
	if err != nil {
		return nil, err
	}
	result, err := job.Home.Accept(merged)
	if err != nil {
		return nil, err
	}
	if len(job.Home.LeftOut(result)) != 0 {
		return nil, errors.New("supply the missing decisions")
	}
	w.result = &result
	return json.RawMessage(`{"accepted":true}`), nil
}

func trialCase(t *testing.T, fixture homeTestFixture) *agentLoopCase {
	t.Helper()
	prepared, err := homeCases{}.Prepare(fixtureJSON(t, fixture), fixtureJSON(t, homeWant))
	if err != nil {
		t.Fatal(err)
	}
	c, ok := prepared.(*homeLoopCase)
	if !ok {
		t.Fatal("Home must use the production agent loop")
	}
	return c.agentLoopCase
}

func TestAnAssistantCanCorrectAHomeAnswerButCannotChangeItsReaderOrSnapshot(t *testing.T) {
	t.Parallel()
	ctx := agentHolding(t.Context(), principal.ScopeRead, principal.ScopeWrite)
	actor, _ := principal.Actor(ctx)
	fixture := homeFixture()
	trial := writerTrial{seller: actor.OnBehalfOf, snapshot: trialCase(t, fixture)}
	reg := trial.registry()
	read := func() writerPacket {
		t.Helper()
		raw, err := reg.Invoke(ctx, "read_home_facts", json.RawMessage(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		var envelope agents.Envelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatal(err)
		}
		var packet writerPacket
		if err := json.Unmarshal(envelope.Data, &packet); err != nil {
			t.Fatal(err)
		}
		job := trial.snapshot.job
		if packet.Version == "" || packet.Rules != job.Goal+"\n"+job.LanguageRule || !bytes.Equal(packet.Facts, fixtureJSON(t, json.RawMessage(job.Home.Evidence))) {
			t.Fatal("the assistant and the native writer must receive the same facts and rules")
		}
		return packet
	}
	if _, err := reg.Invoke(anArchivingAgent(), "read_home_facts", json.RawMessage(`{}`)); err == nil {
		t.Fatal("another reader saw the packet")
	}
	for _, args := range []string{"null", `{"reader":"other"}`} {
		if _, err := reg.Invoke(ctx, "read_home_facts", json.RawMessage(args)); err == nil {
			t.Fatal("unexpected reader arguments accepted")
		}
	}
	first := read()
	fixture.Facts[0].Summary = "The buyer needs the start moved by Friday."
	trial.snapshot = trialCase(t, fixture)
	reply := homeReply(t, "f1", [2]string{"f1", "act"}, [2]string{"f2", "check"}, [2]string{"f3", "routine"})
	var answer struct {
		Final json.RawMessage `json:"final"`
	}
	if err := json.Unmarshal([]byte(reply), &answer); err != nil {
		t.Fatal(err)
	}
	submit := func(who context.Context, version string, body json.RawMessage) error {
		t.Helper()
		_, err := reg.Invoke(who, "submit_home_review", fixtureJSON(t, writerInput{Version: version, Answer: body}))
		return err
	}
	if err := submit(ctx, first.Version, answer.Final); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("expected stale packet refusal: %v", err)
	}
	packet := read()
	if packet.Version == first.Version {
		t.Fatal("changed evidence kept the old version")
	}
	if err := submit(agentHolding(t.Context(), principal.ScopeRead, principal.ScopeWrite), packet.Version, answer.Final); err == nil {
		t.Fatal("another seller replaced advice")
	}
	writer := actor
	writer.Scopes = principal.NewScopeSet(principal.ScopeWrite)
	if err := submit(principal.WithActor(ctx, writer), packet.Version, answer.Final); err == nil {
		t.Fatal("write scope alone exposed the validator")
	}
	reader := actor
	reader.Scopes = principal.NewScopeSet(principal.ScopeRead)
	if err := submit(principal.WithActor(ctx, reader), packet.Version, answer.Final); err == nil {
		t.Fatal("read-only caller wrote advice")
	}
	blocked := writerTrial{seller: actor.OnBehalfOf, snapshot: trial.snapshot}
	other := blocked.registry()
	for range 2 {
		if _, err := other.Invoke(ctx, "submit_home_review", fixtureJSON(t, writerInput{Version: packet.Version, Answer: json.RawMessage(`{}`)})); err == nil {
			t.Fatal("accepted an empty answer")
		}
	}
	if _, err := other.Invoke(ctx, "submit_home_review", fixtureJSON(t, writerInput{Version: packet.Version, Answer: answer.Final})); err == nil || blocked.result != nil || blocked.attempts != 2 {
		t.Fatal("correction was not bounded")
	}
	if err := submit(ctx, packet.Version, json.RawMessage(`{"first":"f1","decisions":[]}`)); err == nil || trial.result != nil {
		t.Fatal("invalid submission produced advice")
	}
	if err := submit(ctx, packet.Version, answer.Final); err != nil {
		t.Fatal(err)
	}
	native, script := runHomeScript(t, fixture, homeWant, reply)
	if len(script.requests) == 0 || len(script.requests[0].Messages) == 0 || !strings.Contains(script.requests[0].Messages[0].Content, string(packet.Facts)) {
		t.Fatal("native request did not carry the same evidence")
	}
	if native.Result != aitasks.OutcomeAccepted || trial.result == nil || len(homeWant.broken(*trial.result)) != 0 || trial.attempts != 2 {
		t.Fatal("writers disagreed on the corrected answer")
	}
	if err := submit(ctx, packet.Version, answer.Final); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatal("duplicate submission replaced the result")
	}
}
