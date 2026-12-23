// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Command gen-aitasks compiles backend/api/ai-tasks.yaml — the AI task
// contract (ai-operational-spec §1.2) — into the tables package ai
// consumes at runtime: the Task/Tier constants, the per-task routing
// ladders, the degrade-to map, and each task's execution mode. It also regenerates
// the routing shape's tier enum from the same contract, so a
// tier can be added or renamed in exactly one place (ai-tasks.yaml) and
// every downstream artifact — the binary and the deployment schema —
// picks it up on the next `make gen`.
//
// A contract that is internally inconsistent (a ladder or degrade_to
// entry naming a tier the tiers list never declares) fails generation
// rather than silently compiling into a broken routing table.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"go/format"
	"log"
	"os"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

var (
	contractPath = flag.String("contract", "../api/ai-tasks.yaml", "the AI task contract to compile")
	outGoPath    = flag.String("out-go", "../internal/modules/ai/tasks_gen.go", "generated Go table destination")
	outEgressDoc = flag.String("out-egress", "../docs/reference/ai-egress.md", "generated egress table destination")
	validateOnly = flag.Bool("validate", false, "check the contract against every rule and write nothing; make gen runs it over the merged contract so extension tasks meet the core's rules")
	outOutageDoc = flag.String("out-outage", "../docs/reference/ai-provider-outages.md", "generated outage table destination")
)

func main() {
	flag.Parse()

	raw, err := os.ReadFile(*contractPath) // #nosec G304 -- build-time tool, operator-chosen contract path
	if err != nil {
		log.Fatalf("gen-aitasks: reading %s: %v", *contractPath, err)
	}

	c, err := parseContract(raw)
	if err != nil {
		log.Fatalf("gen-aitasks: %v", err)
	}

	if *validateOnly {
		fmt.Printf("%d tasks valid\n", len(c.Tasks))
		return
	}

	hash := sha256.Sum256(raw)
	goSrc, err := emitGo(c, hex.EncodeToString(hash[:]))
	if err != nil {
		log.Fatalf("gen-aitasks: %v", err)
	}
	if err := os.WriteFile(*outGoPath, []byte(goSrc), 0o600); err != nil {
		log.Fatalf("gen-aitasks: writing %s: %v", *outGoPath, err)
	}

	// The egress table, from the same parse. A page that answers "does our mail
	// leave the building" has to be generated from the routing table it
	// describes: a hand-written one says what somebody believed, and is wrong
	// in the direction of claiming more privacy than the product delivers.
	if err := os.WriteFile(*outEgressDoc, emitEgressDoc(c), 0o600); err != nil {
		log.Fatalf("gen-aitasks: writing %s: %v", *outEgressDoc, err)
	}

	if err := os.WriteFile(*outOutageDoc, emitOutageDoc(c), 0o600); err != nil {
		log.Fatalf("gen-aitasks: writing %s: %v", *outOutageDoc, err)
	}

	fmt.Printf("%d tasks, %d tiers generated\n", len(c.Tasks), len(c.Tiers))
}

// siteDef is one entry of a task's sites[]: the named model-invocation site
// the build registers. Written either as a bare name (kind defaults to
// one_shot) or as a mapping when the kind differs. Tools is what an
// agent_loop site attaches, and is refused on any other kind. Thinking is the
// level the router asks this site's requests to think at; its vocabulary is
// the ai package's, and that package's tests hold it there.
type siteDef struct {
	Name     string   `yaml:"name"`
	Kind     string   `yaml:"kind"`
	Tools    []string `yaml:"tools"`
	Thinking string   `yaml:"thinking"`
	// Overridable lets an extension change the site's system text and add
	// optional answer fields. Only a one_shot site that names itself on its
	// request may say so.
	Overridable bool `yaml:"overridable"`
}

// UnmarshalYAML accepts both spellings so the common case — a one-shot site —
// stays a bare string in the contract.
func (s *siteDef) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		s.Name, s.Kind = node.Value, kindOneShot
		return nil
	}
	var raw struct {
		Name        string   `yaml:"name"`
		Kind        string   `yaml:"kind"`
		Tools       []string `yaml:"tools"`
		Thinking    string   `yaml:"thinking"`
		Overridable bool     `yaml:"overridable"`
	}
	if err := decodeMapping(node, &raw); err != nil {
		return fmt.Errorf("site: %w", err)
	}
	s.Name, s.Kind, s.Tools, s.Thinking = raw.Name, raw.Kind, raw.Tools, raw.Thinking
	s.Overridable = raw.Overridable
	if s.Kind == "" {
		s.Kind = kindOneShot
	}
	return nil
}

// companyContextDef is the ADR-0065 policy: which anchor-company scopes ride
// this task's prompt, under what character budget, and whether the caller must
// ask. Absent means the task takes none.
type companyContextDef struct {
	Scopes      []string `yaml:"scopes"`
	TokenBudget int      `yaml:"token_budget"`
	Conditional bool     `yaml:"conditional"`
	// OfferingSelectable lets the caller name which legal entity's offering
	// the context describes; every other task reads the main offering.
	OfferingSelectable bool `yaml:"offering_selectable"`
}

// UnmarshalYAML accepts the scalar `none` alongside a policy mapping: most
// tasks take no company context, and spelling that as an empty mapping would
// read as an oversight rather than a decision.
func (p *companyContextDef) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		if node.Value != "none" {
			return fmt.Errorf("company_context: want a policy mapping or %q, got %q", "none", node.Value)
		}
		*p = companyContextDef{}
		return nil
	}
	var raw struct {
		Scopes      []string `yaml:"scopes"`
		TokenBudget int      `yaml:"token_budget"`
		Conditional bool     `yaml:"conditional"`

		OfferingSelectable bool `yaml:"offering_selectable"`
	}
	if err := decodeMapping(node, &raw); err != nil {
		return fmt.Errorf("company_context: %w", err)
	}
	p.Scopes, p.TokenBudget, p.Conditional = raw.Scopes, raw.TokenBudget, raw.Conditional
	p.OfferingSelectable = raw.OfferingSelectable
	return nil
}

// validate refuses a policy that cannot do what it says. Scope names are the
// composition layer's to resolve — this generator does not know the module's
// scope vocabulary — but coherence between the three fields is decidable here,
// and here is where every task is in view at once. An undeclared policy stays
// nil and is caught by CompanyContextFor's bool at the call, not by this rule.
func (p *companyContextDef) validate(task string) error {
	if p == nil {
		return nil
	}
	seen := make(map[string]bool, len(p.Scopes))
	for _, scope := range p.Scopes {
		if seen[scope] {
			return fmt.Errorf("task %q: company_context scope %q is declared twice", task, scope)
		}
		seen[scope] = true
	}
	if len(p.Scopes) == 0 {
		// `none` means none: a budget or a condition attached to a policy that
		// selects nothing reads as a scope list someone deleted, not a decision.
		if p.TokenBudget != 0 || p.Conditional || p.OfferingSelectable {
			return fmt.Errorf("task %q: company_context selects no scopes but carries token_budget %d, conditional %t and offering_selectable %t",
				task, p.TokenBudget, p.Conditional, p.OfferingSelectable)
		}
		return nil
	}
	if p.TokenBudget <= 0 {
		// The budget is what the renderer bounds the block by; at zero it admits
		// no item, so the scopes would ride no prompt.
		return fmt.Errorf("task %q: company_context declares %d scope(s) and needs a positive token_budget, got %d",
			task, len(p.Scopes), p.TokenBudget)
	}
	return nil
}

// embedDef is the embeddings workload. It is NOT a task: its tier is not a
// chat tier, and it has no prompt, no text answer and no completion path, so
// it carries no sites and no certification obligation.
type embedDef struct {
	Tier      string `yaml:"tier"`
	CostUnit  string `yaml:"cost_unit"`
	NoPayload bool   `yaml:"no_payload"`
}

// taskDef is one tasks.<name> entry: the routing ladder and the execution
// mode. It also holds the declaration fields the census is built on (status,
// sites, payload posture, company-context policy, cost-unit rule name).
// An optional doc string is carried through to the generated constant's comment.
type taskDef struct {
	Ladder        []string `yaml:"ladder"`
	ExecutionMode string   `yaml:"execution_mode"`
	// OnOutage is what an interactive task does once no model can answer:
	// "degrades" says it answers from the record's own facts and reports so,
	// and absent means it fails fast. A background task waits, so it declares
	// nothing.
	OnOutage  string    `yaml:"on_outage"`
	Status    string    `yaml:"status"`
	Sites     []siteDef `yaml:"sites"`
	NoPayload bool      `yaml:"no_payload"`
	// LatencyScalesWithInput says the task takes longer the larger its input,
	// so certified latency over fixed fixtures cannot set its time limit.
	LatencyScalesWithInput bool `yaml:"latency_scales_with_input"`
	Decision               bool `yaml:"decision"`
	// DecisionTier is the decision tier a decision task starts on: default
	// unless it names premium. An operator may move it under task_decisions.
	DecisionTier   string             `yaml:"decision_tier"`
	CompanyContext *companyContextDef `yaml:"company_context"`
	CostUnit       string             `yaml:"cost_unit"`
	// SubjectRestriction is honour or none: whether the task refuses to read
	// a contact under a restriction of processing. none names its reason.
	SubjectRestriction       string `yaml:"subject_restriction"`
	SubjectRestrictionReason string `yaml:"subject_restriction_reason"`
	Doc                      string `yaml:"doc"`
	DisplayName              string `yaml:"display_name"`
	Summary                  string `yaml:"summary"`
}

// contract is the parsed ai-tasks.yaml. Tiers is a YAML sequence, so its
// declaration order survives decoding — that order becomes the Tier
// constant order and the routing schema's enum order, byte-stable across
// runs without an extra sort key. Tasks and DegradeTo are YAML mappings;
// Go map iteration order is not stable, so every consumer below sorts or
// walks Tiers explicitly instead of ranging over these maps directly.
type contract struct {
	Tiers     []string           `yaml:"tiers"`
	Tasks     map[string]taskDef `yaml:"tasks"`
	Embed     embedDef           `yaml:"embed"`
	DegradeTo map[string]string  `yaml:"degrade_to"`
}

// taskNameRE is the contract's task-naming rule: lowercase snake_case,
// matching the Go identifier derivation (pascalCase) 1:1.
var taskNameRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// siteNameRE mirrors taskNameRE: a site name is a Go-identifier source too.
var siteNameRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// The closed set of invocation kinds. A new kind is a code-and-test change in
// the census, never data: each one needs a certification strategy that can
// actually run it.
const (
	kindOneShot   = "one_shot"
	kindMultiTurn = "multi_turn"
	kindAgentLoop = "agent_loop"
)

var siteKinds = map[string]bool{kindOneShot: true, kindMultiTurn: true, kindAgentLoop: true}

// A task either ships — and owes a site the census can locate — or is declared
// but unbuilt, and owes none.
const (
	statusShipped = "shipped"
	statusPlanned = "planned"
)

const goConstBlockStart = "const (\n"

// parseContract decodes and validates ai-tasks.yaml. Unknown keys are
// errors: a typo'd field would otherwise silently drop routing policy. The
// two merge-safety rules that KnownFields alone does not buy — strictness
// inside the custom unmarshallers, and refusing anything after a second
// `---` — live in strictdecode.go and are wired here.
func parseContract(raw []byte) (contract, error) {
	var c contract
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return contract{}, fmt.Errorf("parsing contract: %w", err)
	}
	if err := rejectSecondDocument(dec); err != nil {
		return contract{}, err
	}
	if err := c.validate(); err != nil {
		return contract{}, err
	}
	return c, nil
}

// sortedTaskNames returns the contract's task names sorted, the single
// deterministic order every emitted const block, map literal, and
// AllTasks() walks — a map has no stable iteration order, so this is the
// one place that ordering is decided.
func (c contract) sortedTaskNames() []string {
	names := make([]string, 0, len(c.Tasks))
	for name := range c.Tasks {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// pascalCase turns a snake_case contract name into the CamelCase suffix
// every Task/Tier constant uses (cert_judge -> CertJudge).
func pascalCase(snake string) string {
	var b strings.Builder
	for part := range strings.SplitSeq(snake, "_") {
		if part == "" {
			continue
		}
		b.WriteString(strings.ToUpper(part[:1]))
		b.WriteString(part[1:])
	}
	return b.String()
}

func taskConst(name string) string { return "Task" + pascalCase(name) }
func tierConst(name string) string { return "Tier" + pascalCase(name) }

// emitGo renders tasks_gen.go: the Task/Tier types and constants, then the
// routing tables and the declaration tables the census is built on. These are
// the tables compiled from the contract, so tasks.go and routing.go never
// hand-maintain them. The result is gofmt-clean, matching every other
// *_gen.go the repo checks in.
func emitGo(c contract, contractHash string) (string, error) {
	taskNames := c.sortedTaskNames()

	var b strings.Builder
	b.WriteString("// Code generated by tools/gen-aitasks from api/ai-tasks.yaml. DO NOT EDIT.\n\n")
	b.WriteString("package ai\n\n")

	b.WriteString("// Task names one V1 AI workload. Routing is over capability tiers per\n")
	b.WriteString("// task (ai-operational-spec §1.2); code never names a vendor.\n")
	b.WriteString("type Task string\n\n")

	b.WriteString(goConstBlockStart)
	for _, name := range taskNames {
		if doc := c.Tasks[name].Doc; doc != "" {
			fmt.Fprintf(&b, "\t// %s is %s\n", taskConst(name), doc)
		}
		fmt.Fprintf(&b, "\t%s Task = %q\n", taskConst(name), name)
	}
	b.WriteString(")\n\n")

	writeTaskTexts(&b, c, taskNames)

	b.WriteString("// ExecutionMode distinguishes request-bound work from work carried by a\n")
	b.WriteString("// durable background job. Budget exhaustion degrades the former and\n")
	b.WriteString("// defers the latter.\n")
	b.WriteString("type ExecutionMode string\n\n")
	b.WriteString(goConstBlockStart)
	b.WriteString("\tExecutionModeInteractive ExecutionMode = \"interactive\"\n")
	b.WriteString("\tExecutionModeBackground  ExecutionMode = \"background\"\n")
	b.WriteString(")\n\n")

	b.WriteString("// Tier is a capability tier (§1.1); the routing setting binds each to a\n")
	b.WriteString("// provider+model per deployment.\n")
	b.WriteString("type Tier string\n\n")

	b.WriteString(goConstBlockStart)
	for _, name := range c.Tiers {
		fmt.Fprintf(&b, "\t%s Tier = %q\n", tierConst(name), name)
	}
	b.WriteString(")\n\n")

	b.WriteString("// TaskContractHash is the sha256 of api/ai-tasks.yaml at generation\n")
	b.WriteString("// time: a build fingerprint the cert runner can compare against a\n")
	b.WriteString("// freshly hashed contract file to catch a stale generated table.\n")
	fmt.Fprintf(&b, "const TaskContractHash = %q\n\n", contractHash)

	b.WriteString("// AllTasks returns every contract task, sorted — the completeness\n")
	b.WriteString("// check a certification run walks to prove it covers every routed\n")
	b.WriteString("// workload, not just the ones a test author remembered.\n")
	b.WriteString("func AllTasks() []Task {\n\treturn []Task{\n")
	for _, name := range taskNames {
		fmt.Fprintf(&b, "\t\t%s,\n", taskConst(name))
	}
	b.WriteString("\t}\n}\n\n")

	writeRoutingTables(&b, c, taskNames)
	writeDeclarationTables(&b, c, taskNames)

	formatted, err := format.Source([]byte(b.String()))
	if err != nil {
		return "", fmt.Errorf("formatting generated source: %w", err)
	}
	return string(formatted), nil
}

// writeTaskTexts appends what each task is called and what it does, both
// read from the contract so neither can be missing for a new task.
func writeTaskTexts(b *strings.Builder, c contract, taskNames []string) {
	b.WriteString("// taskDisplayNames is what each task is CALLED, for a surface that has to\n")
	b.WriteString("// name one to a contact. The constant is vocabulary — a reader shown\n")
	b.WriteString("// \"site_triage failed 8 times\" learns nothing they can act on.\n")
	b.WriteString("//\n")
	b.WriteString("// Generated from the same declaration as the constants, so a task cannot\n")
	b.WriteString("// be added without a name and the two cannot drift.\n")
	b.WriteString("var taskDisplayNames = map[Task]string{\n")
	for _, name := range taskNames {
		fmt.Fprintf(b, "\t%s: %q,\n", taskConst(name), c.Tasks[name].DisplayName)
	}
	b.WriteString("}\n\n")

	b.WriteString("// DisplayName is what to call this task in front of a contact. An unknown\n")
	b.WriteString("// task answers the empty string: a caller with nothing to show is better\n")
	b.WriteString("// served saying nothing than showing the key it was handed.\n")
	b.WriteString("func DisplayName(t Task) string { return taskDisplayNames[t] }\n\n")

	b.WriteString("// taskSummaries say in plain words what each task does, for a reader\n")
	b.WriteString("// deciding which model should serve it.\n")
	b.WriteString("var taskSummaries = map[Task]string{\n")
	for _, name := range taskNames {
		fmt.Fprintf(b, "\t%s: %q,\n", taskConst(name), c.Tasks[name].Summary)
	}
	b.WriteString("}\n\n")

	b.WriteString("// Summary is what this task does, in plain words; empty for an unknown task.\n")
	b.WriteString("func Summary(t Task) string { return taskSummaries[t] }\n\n")
}

// writeRoutingTables appends the routing half of tasks_gen.go: the per-task
// ladder, the economy-mode degrade move, the execution-mode table, and the
// tier-name validation set.
//
// taskNames arrives already sorted, and the tier-keyed tables walk c.Tiers in
// declaration order, so every map literal is byte-stable across runs.
func writeRoutingTables(b *strings.Builder, c contract, taskNames []string) {
	b.WriteString("// taskLadders is the §1.2 routing table: primary tier first, then the\n")
	b.WriteString("// fallback rungs fired on provider error or schema-validation failure.\n")
	b.WriteString("var taskLadders = map[Task][]Tier{\n")
	for _, name := range taskNames {
		rungs := make([]string, len(c.Tasks[name].Ladder))
		for i, tier := range c.Tasks[name].Ladder {
			rungs[i] = tierConst(tier)
		}
		fmt.Fprintf(b, "\t%s: {%s},\n", taskConst(name), strings.Join(rungs, ", "))
	}
	b.WriteString("}\n\n")

	b.WriteString("// degradeTo is the one-tier-down move economy mode applies at 80–100%\n")
	b.WriteString("// budget utilization (§1.3).\n")
	b.WriteString("var degradeTo = map[Tier]Tier{\n")
	for _, from := range c.Tiers {
		to, ok := c.DegradeTo[from]
		if !ok {
			continue
		}
		fmt.Fprintf(b, "\t%s: %s,\n", tierConst(from), tierConst(to))
	}
	b.WriteString("}\n\n")

	b.WriteString("// taskExecutionModes is the scheduling contract compiled from\n")
	b.WriteString("// execution_mode. Every task is present by construction.\n")
	b.WriteString("var taskExecutionModes = map[Task]ExecutionMode{\n")
	for _, name := range taskNames {
		mode := "ExecutionMode" + pascalCase(c.Tasks[name].ExecutionMode)
		fmt.Fprintf(b, "\t%s: %s,\n", taskConst(name), mode)
	}
	b.WriteString("}\n\n")

	b.WriteString("// taskDegradesOnOutage lists the interactive tasks that answer from the record's\n")
	b.WriteString("// own facts once no model can, compiled from on_outage. Every other interactive\n")
	b.WriteString("// task fails fast, and a background task waits.\n")
	b.WriteString("var taskDegradesOnOutage = map[Task]bool{\n")
	for _, name := range taskNames {
		if c.Tasks[name].OnOutage == "degrades" {
			fmt.Fprintf(b, "\t%s: true,\n", taskConst(name))
		}
	}
	b.WriteString("}\n\n")

	b.WriteString("// knownTiers is the routing config's tier-name validation set: the\n")
	b.WriteString("// contract is the one place tier names are declared, so LoadRoutingFile\n")
	b.WriteString("// rejects any name this set doesn't contain.\n")
	b.WriteString("var knownTiers = map[Tier]bool{\n")
	for _, name := range c.Tiers {
		fmt.Fprintf(b, "\t%s: true,\n", tierConst(name))
	}
	b.WriteString("}\n\n")
}
