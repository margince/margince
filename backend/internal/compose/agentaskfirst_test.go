// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// A tool that archives, merges, decides or disqualifies, and offers no restore
// to take it back, cannot be undone from the conversation. So its listing must
// tell the client to get the user's yes first. Derived from the contract's
// operations, so a new verb of any kind is held by being declared. Sends are
// held by TestEverySendAsksTheUserFirst.
func TestEveryIrreversibleToolAsksTheUserFirst(t *testing.T) {
	irreversible, restores := map[string]bool{}, map[string]bool{}
	for _, pol := range agentPolicies {
		if pol.Access != accessTool {
			continue
		}
		switch {
		case hasAnyPrefix(pol.Op, irreversibleOpPrefixes):
			irreversible[pol.Tool] = true
		case strings.HasPrefix(pol.Op, "restore"):
			restores[pol.Tool] = true
		}
	}

	registry := NewRegistry(nil, SendPath{})
	checked := 0
	tools := make([]string, 0, len(irreversible))
	for tool := range irreversible {
		tools = append(tools, tool)
	}
	sort.Strings(tools)
	for _, tool := range tools {
		if restores[tool] {
			continue
		}
		spec, registered := registry.Spec(tool)
		if !registered {
			continue // TestEveryDeclaredToolVerbIsRegistered reports it.
		}
		checked++
		if !spec.AskUserFirst {
			t.Errorf("%s cannot be undone from the conversation, but its spec leaves "+
				"AskUserFirst unset, so a client is never told to ask the user before it runs", tool)
		}
	}
	if checked < 5 {
		t.Fatalf("only %d tools were checked; the census is short and this gate proves nothing", checked)
	}
}

// A message, mail or invitation that has left cannot be called back. A
// passport's send runs at once. So every tool and router action that spends the
// send scope sets AskUserFirst. The listing a passport caller is served carries
// the ask-first clause for it. The census is the send scope itself, read
// off every registered spec, so a new send of any kind is held by its scope.
func TestEverySendAsksTheUserFirst(t *testing.T) {
	registry := NewRegistry(nil, SendPath{})
	sends := map[string]bool{}
	for _, spec := range registry.Specs() {
		if _, isRouter := registry.RouteTargets(spec.Name); isRouter || spec.RequiredScope != principal.ScopeSend {
			continue
		}
		sends[spec.Name] = true
		if !spec.AskUserFirst {
			t.Errorf("%s spends the send scope but leaves AskUserFirst unset, so a client is never told "+
				"to ask the user before the message leaves", spec.Name)
		}
	}
	if len(sends) < 5 {
		t.Fatalf("only %d send tools were found; the census is short and this gate proves nothing", len(sends))
	}

	caller := loopAgentGrantedEveryScope(registry)
	caller.Permissions = everyMeasuredGrant(t)
	served := map[string]bool{}
	for _, spec := range registry.Offered(principal.WithActor(context.Background(), caller)) {
		clause := askFirstClause(spec)
		if sends[spec.Name] {
			served[spec.Name] = true
			if !strings.Contains(clause, "for it,") {
				t.Errorf("%s is served to a passport caller without the ask-first clause: %q",
					spec.Name, agents.DescribeForClient(spec))
			}
		}
		for _, action := range spec.Actions {
			if !sends[action.Verb] {
				continue
			}
			served[action.Verb] = true
			if !action.AskUserFirst || !regexp.MustCompile(`\b`+action.Action+`\b`).MatchString(clause) {
				t.Errorf("%s's action %s sends (%s), but the clause a passport caller is served does not "+
					"name it: %q", spec.Name, action.Action, action.Verb, clause)
			}
		}
	}
	for send := range sends {
		if !served[send] {
			t.Errorf("%s is neither listed nor an action of a listed router, so its clause was never read", send)
		}
	}
}

// irreversibleOpPrefixes are the contract verbs that act on a record or a
// queue in a way the conversation has no verb to take back.
var irreversibleOpPrefixes = []string{"archive", "merge", "disqualify", "approve", "reject"}

func hasAnyPrefix(op string, prefixes []string) bool {
	return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(op, p) })
}

// promisesApproval is written guidance that tells a caller a human will
// approve the call. A publish step a human takes later is not that promise.
var promisesApproval = regexp.MustCompile(`(?i)waits? for (?:a human|approval)|answers staged|stage[sd]? for (?:approval|confirmation)|needs? (?:a )?human'?s? (?:approval|decision)|a human approves`)

// publishStep is the one promise that stays true for an agent acting as its
// user. The draft is the agent's, and publishing is a later human act.
var publishStep = regexp.MustCompile(`(?i)waits for a human to publish`)

// A passport acting as its own user is admitted at auto-execute unless a tool
// sets WaitsEvenForItsUser (auth.TierFor). Written guidance promising such a
// caller a human approval is then false, and a model that trusts it skips
// asking the user. The tier belongs to the governance clause, which is read off
// the spec the caller is actually admitted on.
func TestNoToolPromisesAnApprovalItsUserSkips(t *testing.T) {
	registry := NewRegistry(nil, SendPath{})
	waits := map[string]bool{}
	for _, spec := range registry.Specs() {
		waits[spec.Name] = spec.WaitsEvenForItsUser
	}
	checked := 0
	for _, spec := range registry.Specs() {
		if spec.HumanOnly || spec.WaitsEvenForItsUser {
			continue
		}
		checked++
		// The input schema is client-facing guidance too.
		for _, sentence := range strings.SplitAfter(spec.Description+". "+string(spec.InputSchema), ". ") {
			if !promisesApproval.MatchString(publishStep.ReplaceAllString(sentence, "")) ||
				namesAToolThatWaits(sentence, spec, waits) {
				continue
			}
			t.Errorf("%s promises a human approval its user's own agent never meets: %q. "+
				"Say what the user should confirm instead; the governance clause states the tier.",
				spec.Name, strings.TrimSpace(sentence))
		}
	}
	if checked < 20 {
		t.Fatalf("only %d tools were checked; the census is short and this gate proves nothing", checked)
	}
}

// The present tense is the form the census missed before. A copy saying a call
// "stages for approval" read as safe, where "staged for approval" was caught.
// Both make a promise an own-user agent never meets. The gate above sees it in
// either tense now.
func TestPromisesApprovalCatchesEveryTense(t *testing.T) {
	for _, made := range []string{
		"the call stages for approval",
		"the call staged for approval",
		"this call stages for confirmation",
		"filing under a project answers staged with an approval id",
	} {
		if !promisesApproval.MatchString(made) {
			t.Errorf("promisesApproval missed %q, a promise an own-user agent never meets", made)
		}
	}
}

// namesAToolThatWaits reports whether the sentence is about an action of this
// router whose target keeps waiting for a human even for its user's agent.
func namesAToolThatWaits(sentence string, spec mcp.ToolSpec, waits map[string]bool) bool {
	for _, action := range spec.Actions {
		if waits[action.Verb] && strings.Contains(sentence, action.Action) {
			return true
		}
	}
	return false
}

// The loop agent runs with no one at the screen. The ask-first clause an MCP
// client reads must never reach the model it reasons with. The run's bounds
// are its passport, its allowlist and the tier. The run here is the production
// runner over the production registry, offered every tool that asks.
func TestTheLoopAgentIsNeverToldToAskItsUser(t *testing.T) {
	registry := NewRegistry(nil, SendPath{})
	ctx := principal.WithActor(context.Background(), loopAgentGrantedEveryScope(registry))

	asks := map[string]string{}
	var tools []string
	for _, spec := range registry.Runnable(ctx) {
		if clause := askFirstClause(spec); clause != "" {
			asks[spec.Name] = clause
			tools = append(tools, spec.Name)
		}
	}
	if len(tools) < 5 {
		t.Fatalf("only %d offered tools carry an ask-first clause; the census is short and this gate proves nothing", len(tools))
	}

	brain := &requestRecorder{}
	if _, err := runner.New(registry, brain).Run(ctx, runner.Job{Goal: "sweep", Tools: tools}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(brain.requests) == 0 {
		t.Fatal("the run made no model call, so nothing it was shown was checked")
	}
	var request strings.Builder
	request.WriteString(brain.requests[0].System + string(brain.requests[0].ResponseSchema))
	for _, m := range brain.requests[0].Messages {
		request.WriteString(m.Content)
	}
	shown := request.String()
	for _, tool := range tools {
		if !strings.Contains(shown, "- "+tool+" — ") {
			t.Errorf("%s is not in the run's listing, so its absent clause proves nothing", tool)
		}
		if strings.Contains(shown, asks[tool]) {
			t.Errorf("the loop agent is told to ask its user before %s: %q", tool, asks[tool])
		}
	}
}

// askFirstClause is what DescribeForClient adds to spec because it asks first:
// the text between the parts it shares with the same spec unmarked.
func askFirstClause(spec mcp.ToolSpec) string {
	unmarked := spec
	unmarked.AskUserFirst = false
	unmarked.Actions = slices.Clone(spec.Actions)
	for i := range unmarked.Actions {
		unmarked.Actions[i].AskUserFirst = false
	}
	with, without := agents.DescribeForClient(spec), agents.DescribeForClient(unmarked)
	prefix := 0
	for prefix < len(without) && with[prefix] == without[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(without)-prefix && with[len(with)-1-suffix] == without[len(without)-1-suffix] {
		suffix++
	}
	return with[prefix : len(with)-suffix]
}

// loopAgentGrantedEveryScope is a scheduled run's principal: an agent on a
// colleague's passport, holding every scope some registered tool requires.
func loopAgentGrantedEveryScope(registry *agents.Registry) principal.Principal {
	var scopes []principal.Scope
	for _, spec := range registry.Specs() {
		scopes = append(scopes, spec.RequiredScope)
	}
	user := ids.NewV7()
	return principal.Principal{
		Type: principal.PrincipalAgent, ID: "agent:loop", UserID: user, OnBehalfOf: user,
		PassportID: ids.NewV7(), SeatType: principal.SeatFull, Scopes: principal.NewScopeSet(scopes...),
	}
}

// requestRecorder is the model boundary: it keeps each request and ends the run.
type requestRecorder struct{ requests []model.Request }

func (r *requestRecorder) Complete(_ context.Context, req model.Request) (model.Response, runner.Meta, error) {
	r.requests = append(r.requests, req)
	return model.Response{Text: `{"final":{"summary":"nothing to do"}}`}, runner.Meta{}, nil
}

func (*requestRecorder) PromptWindow() int { return 0 }

// saysItCannotBeTakenBack is the contract's wording for a final act: data that
// is destroyed, or a change left with no Undo. A sentence that says "not" or
// "never" before the words is about the opposite.
var saysItCannotBeTakenBack = regexp.MustCompile(`(?i)\b(?:is|are|gets?|be) destroyed\b|\bhas no undo\b|cannot be undone`)

var negatedBefore = regexp.MustCompile(`(?i)\b(?:not|never)\b`)

func callsItFinal(text string) bool {
	for _, sentence := range regexp.MustCompile(`[.;]\s`).Split(text, -1) {
		if at := saysItCannotBeTakenBack.FindStringIndex(sentence); at != nil && !negatedBefore.MatchString(sentence[:at[0]]) {
			return true
		}
	}
	return false
}

// The prefix census above knows an irreversible act by its verb. A tool named
// otherwise is held by its own description. A write whose contract says it
// destroys data or leaves no Undo must tell the client to ask first.
func TestAWriteItsContractCallsFinalAsksTheUserFirst(t *testing.T) {
	doc := loadContract(t)
	words := map[string]string{}
	for _, item := range doc.Paths.Map() {
		for _, op := range item.Operations() {
			words[op.OperationID] = op.Summary + ". " + op.Description
		}
	}
	checked := 0
	for _, pol := range agentPolicies {
		if pol.Access != accessTool || pol.Scope == scopeRead || !callsItFinal(words[pol.Op]) {
			continue
		}
		checked++
		if !pol.AskUserFirst {
			t.Errorf("%s (%s) says in the contract that it cannot be taken back, but asks no user first; "+
				"add ask_user_first: true to its x-mcp-tool line", pol.Op, pol.Tool)
		}
	}
	if checked == 0 {
		t.Fatal("no write tool's contract says it is final; the census reads nothing")
	}
}

func TestOnlyAnUnnegatedFinalSentenceCounts(t *testing.T) {
	for text, want := range map[string]bool{
		"Mail already brought in is destroyed.":             true,
		"After it, the change has no Undo.":                 true,
		"It does not destroy mail. Nothing is destroyed.":   true,
		"It does not destroy mail already captured.":        false,
		"Not itself an irreversible act: it can be undone.": false,
		"A deleted note can never be destroyed twice.":      false,
	} {
		if got := callsItFinal(text); got != want {
			t.Errorf("callsItFinal(%q) = %v, want %v", text, got, want)
		}
	}
}

// A call that waits for its own user is confirmed in that user's conversation
// with a preview of what it would do (agents/confirmcode.go). A tool that could
// not describe its target would answer its user a bare refusal instead. The set
// is read off the production registry, so a newly flagged tool is held too.
func TestEveryToolThatWaitsForItsUserCanPreviewTheCall(t *testing.T) {
	registry := NewRegistry(nil, SendPath{})
	held := 0
	for _, spec := range registry.Specs() {
		if !spec.WaitsEvenForItsUser {
			continue
		}
		held++
		if !registry.Stageable(spec.Name) {
			t.Errorf("%s waits for its own user but cannot describe its target, so its user gets no preview to say yes to", spec.Name)
		}
	}
	if held == 0 {
		t.Fatal("no tool waits for its own user: the census read nothing, so it proves nothing")
	}
}
