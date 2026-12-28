// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package aicert is the manual-lane AI certification harness's pure-library
// layer: the scenario corpus format, the verdict math, and the on-disk
// record format. It has no side effects beyond the file I/O its functions
// are named for (LoadCorpus, WriteRecord/LoadRecords) — no time.Now, no
// network, no database — so a certification run is reproducible from a
// corpus, a set of RunResults, and a clock reading the CALLER supplies. The
// runner that drives real model calls lives in this package too, but as its
// own file: this file and its siblings (score.go, record.go) stay callable
// without one.
package aicert

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/modules/ai"
)

// sourceHandAuthored is the only Source value this loader accepts today.
// "extracted:<uuid>" is reserved wire vocabulary for a future extractor
// that turns real captured transcripts into scenarios once consent and
// redaction are wired for it — LoadCorpus refuses it explicitly rather
// than silently accepting a scenario this codebase cannot yet have
// produced safely.
const sourceHandAuthored = "hand_authored"

// extractedSourcePrefix marks the reserved-but-not-yet-supported source.
const extractedSourcePrefix = "extracted:"

// JSONValue is a corpus value the harness never reads itself and hands
// straight to the site that owns it: a fixture is whatever that site's
// Prepare takes, and an expected answer is whatever that site's own
// vocabulary spells an answer in.
//
// It is written as YAML and carried as JSON because those are the two
// different jobs: YAML is what a scenario author edits, JSON is what
// CaseFactory.Prepare unmarshals. yaml.v3 cannot decode a nested mapping
// straight into json.RawMessage, so the node is decoded and re-encoded HERE,
// once, at load time — rather than at every read, where two callers could
// disagree about what the bytes meant.
//
// Declaring it as its own type rather than hand-decoding Scenario keeps the
// corpus-wide decoder's KnownFields(true) in force at every OTHER level: a
// typo'd key in expect.bands is still an error, while the arbitrary keys
// inside a fixture are still the site's business.
type JSONValue []byte

// UnmarshalYAML renders one YAML value as the JSON bytes the owning site
// parses. An absent value stays absent — a nil JSONValue, never the four
// bytes "null" — so a scenario that simply omits the block is refused by the
// field's own rule rather than reaching a site's Prepare as a JSON null.
func (v *JSONValue) UnmarshalYAML(node *yaml.Node) error {
	if node.Tag == "!!null" {
		return nil
	}
	// The shape is the site's, not this package's: decoding through the empty
	// interface is what "carry it through unread" means here.
	var decoded any
	if err := node.Decode(&decoded); err != nil {
		return fmt.Errorf("aicert: value at line %d: %w", node.Line, err)
	}
	rendered, err := json.Marshal(decoded)
	if err != nil {
		return fmt.Errorf("aicert: the value at line %d is not JSON-representable: %w", node.Line, err)
	}
	*v = rendered
	return nil
}

// MarshalJSON emits the value's own JSON bytes, mirroring json.RawMessage —
// without it a []byte-shaped type marshals as base64, and PromptVersion's
// digest would stamp an encoding nobody wrote.
func (v JSONValue) MarshalJSON() ([]byte, error) {
	if len(v) == 0 {
		return []byte("null"), nil
	}
	return v, nil
}

// Bands are the 0-100 score thresholds one scenario's run set is graded
// against: CertifiedMin and DegradedMin gate the bounds on its mean score, and
// Floor gates the worst single run for certified and the mean's upper bound
// for any grade. Verdict states the rule exactly.
type Bands struct {
	CertifiedMin int `yaml:"certified_min"`
	DegradedMin  int `yaml:"degraded_min"`
	Floor        int `yaml:"floor"`
}

// Caps are the resource ceilings a run is judged against alongside its
// validator verdict and rubric score. P95LatencyMS applies to cloud-served candidates
// only (a local model's latency is a deployment fact, not a certification
// criterion).
type Caps struct {
	P95LatencyMS int64 `yaml:"p95_latency_ms,omitempty"`
	MaxTokens    int   `yaml:"max_tokens,omitempty"`
}

// Expectations is what a scenario's candidate output is graded against.
//
// Outcome names which of the three things a certified reply can be this
// scenario asserts, in the seam's own vocabulary (aitasks.OutcomeAccepted and
// its siblings). Answer is the answer itself, in the site's vocabulary rather
// than a common one: the verdict site takes a bare verdict token because a
// correct reply differs from an incorrect one in that token alone, and a
// wrapper around it would be a second thing to keep true.
type Expectations struct {
	Outcome string    `yaml:"outcome"`
	Answer  JSONValue `yaml:"answer,omitempty"`
	Rubric  string    `yaml:"rubric,omitempty"`
	// NearMisses names the tools this scenario's goal makes TEMPTING and its
	// answer does not want — the wrong reaches the rubric argues against.
	//
	// Structured because the alternative was reading them out of the rubric's
	// prose, and that over-counts: a rubric quotes the right tool's copy, and
	// that copy names its neighbours. The published temptation weight was
	// inflated by exactly that, and the page had to admit it.
	//
	// A scenario may legitimately carry none — a goal with no plausible wrong
	// reach is a goal the surface answers unambiguously — so an empty list and
	// an absent one are the same thing here, and the census names which
	// scenarios it is still reading by heuristic rather than assuming.
	NearMisses []string `yaml:"near_misses,omitempty"`
	Bands      Bands    `yaml:"bands"`
	Caps       Caps     `yaml:"caps,omitempty"`
	// Judge is judgeNone for a case its mechanical check grades alone, and
	// JudgeNoneReason says why that check sees everything a judge would. Such a
	// case carries no rubric and no bands, since nothing would read them. Both
	// are omitted from the stamp when empty, so a judged case's stamp is the one
	// it had before they existed.
	Judge           string `yaml:"judge,omitempty" json:"judge,omitempty"`
	JudgeNoneReason string `yaml:"judge_none_reason,omitempty" json:"judge_none_reason,omitempty"`
	// Privacy marks a case whose wrong answer shows a reader content they must
	// not see: it certifies only when every run passes (Verdict). Omitted from
	// the stamp when false, so only a flagged case's records go stale.
	Privacy bool `yaml:"privacy,omitempty" json:"privacy,omitempty"`
	// Route replaces Answer for the route leg alone, where a rule of the chain
	// stores something other than the model's answer. Omitted from the stamp when nil.
	Route *RouteExpectation `yaml:"route,omitempty" json:"route,omitempty"`
}

// RouteExpectation is what the route stores, and the chain rule that makes it
// differ from what the model answers.
type RouteExpectation struct {
	Answer JSONValue `yaml:"answer"`
	Reason string    `yaml:"reason"`
}

// MarshalJSON is the stamp's encoding: a privacy case also carries
// privacyMinRuns, so a record measured under fewer runs reads stale. An
// ordinary case encodes as it always has, and its stamp holds.
func (e Expectations) MarshalJSON() ([]byte, error) {
	type plain Expectations
	stamped := struct {
		plain
		PrivacyMinRuns int `json:"privacy_min_runs,omitempty"`
	}{plain: plain(e)}
	if e.Privacy {
		stamped.PrivacyMinRuns = privacyMinRuns
	}
	return json.Marshal(stamped)
}

// judgeNone is the one value expect.judge takes: the case is not sent to a judge.
const judgeNone = "none"

// Judged says a judge grades this case's quality; a case declaring judge: none
// is graded by its mechanical check alone.
func (e Expectations) Judged() bool { return e.Judge != judgeNone }

// Scenario is one certification test case, parsed from
// corpus/<task>/<name>.yaml.
//
// It carries the DATA production is given, never the prompt production sends:
// Site names which registered invocation site is under certification, and that
// site's own code builds the request from Fixture. A scenario that carried a
// prompt would certify a copy of one, and a copy stays green through the change
// that breaks the original.
type Scenario struct {
	Name        string       `yaml:"name"`
	Task        string       `yaml:"task"`
	Site        string       `yaml:"site"`
	Source      string       `yaml:"source"`
	SanitizedBy string       `yaml:"sanitized_by"`
	Fixture     JSONValue    `yaml:"fixture"`
	Expect      Expectations `yaml:"expect"`
	// CommitmentBand says how firmly the fixture states a promise: firm or
	// hedged. The certified confidence threshold for turning a promise into a
	// task must fall between the two, so a case says which side it measures.
	// Omitted from the stamp when empty, so a case without one keeps its stamp.
	CommitmentBand string `yaml:"commitment_band,omitempty" json:"commitment_band,omitempty"`
	// Path is the file LoadCorpus read this scenario from, so a reader handed a
	// scenario can open it — a filename and a `name:` are two different things
	// here, and nothing else in the tree maps one to the other.
	//
	// It is set by the loader rather than parsed, and is excluded from both
	// encodings on purpose: `yaml:"-"` keeps KnownFields(true) refusing a `path:`
	// key an author might write, and `json:"-"` keeps it out of the certification
	// stamp, which digests the scenario whole. A stamp that moved when a file was
	// renamed would discard measurements nothing about the case had changed.
	Path string `yaml:"-" json:"-"`
}

// LoadCorpus reads every *.yaml file under dir (recursively, so a task's
// own subdirectories — e.g. fixture assets that are not themselves
// scenarios — are simply not *.yaml and are skipped) into a Scenario,
// validating each: Task must name a contract task ai.AllTasks() actually
// carries, Site must name an invocation site census registers, Source must be
// "hand_authored" (an "extracted:" scenario is refused — see
// sourceHandAuthored), and SanitizedBy must be non-empty — every scenario
// names who reviewed it for sensitive content before it entered the corpus. A
// malformed or non-conforming file fails the whole load: a corpus with one bad
// scenario is not a corpus a certification run can trust the rest of.
//
// The census is required rather than optional because a scenario's site is the
// only thing that says which code certifies it. Without one, every scenario
// naming a site nobody built would load cleanly and fail on a paid run.
func LoadCorpus(dir string, census *aitasks.Registry) ([]Scenario, error) {
	if census == nil {
		return nil, fmt.Errorf("aicert: corpus %s: no census supplied — a scenario names the site that certifies it, and only the census says which sites this build has", dir)
	}
	var scenarios []Scenario
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("aicert: corpus %s: %w", path, err)
		}
		if d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return nil
		}
		raw, readErr := os.ReadFile(path) // #nosec G304 G122 -- path is a *.yaml file from walking the trusted corpus tree
		if readErr != nil {
			return fmt.Errorf("aicert: reading %s: %w", path, readErr)
		}
		var sc Scenario
		dec := yaml.NewDecoder(bytes.NewReader(raw))
		dec.KnownFields(true)
		if decodeErr := dec.Decode(&sc); decodeErr != nil {
			return fmt.Errorf("aicert: parsing %s: %w", path, decodeErr)
		}
		if validateErr := validateScenario(sc, path, census); validateErr != nil {
			return validateErr
		}
		sc.Path = path
		scenarios = append(scenarios, sc)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return scenarios, nil
}

// validateScenario enforces the invariants LoadCorpus promises: an unknown
// task, a site this build does not register, a missing fixture, an outcome
// outside the seam's vocabulary, a not-yet-supported or unrecognized source, a
// missing sign-off, or an incoherent set of score bands all fail the load,
// naming both the scenario file and the offending value so a corpus author can
// fix it without re-reading this function.
func validateScenario(sc Scenario, path string, census *aitasks.Registry) error {
	if !isKnownTask(sc.Task) {
		return fmt.Errorf("aicert: %s: unknown task %q (not in ai.AllTasks())", path, sc.Task)
	}
	if sc.Site == "" {
		return fmt.Errorf(
			"aicert: %s: names no site — a scenario certifies ONE invocation site, so `site:` carries the variant the task contract declares",
			path,
		)
	}
	if _, registered := census.Lookup(ai.Task(sc.Task), sc.Site); !registered {
		return fmt.Errorf(
			"aicert: %s: site %s/%s is not registered by this build (fix the site name, or register the site in NewTaskCensus)",
			path, sc.Task, sc.Site,
		)
	}
	if len(sc.Fixture) == 0 {
		return fmt.Errorf(
			"aicert: %s: carries no fixture — the corpus holds the data production is GIVEN, and the site's own code builds the request from it",
			path,
		)
	}
	if err := validateOutcome(sc.Expect.Outcome, path); err != nil {
		return err
	}
	if err := validateCommitmentBand(sc, path); err != nil {
		return err
	}
	if strings.HasPrefix(sc.Source, extractedSourcePrefix) {
		return fmt.Errorf(
			"aicert: %s: source %q refused — extracted scenarios are not yet supported; hand-author it instead (source: %s)",
			path, sc.Source, sourceHandAuthored,
		)
	}
	if sc.Source != sourceHandAuthored {
		return fmt.Errorf("aicert: %s: unknown source %q (want %q)", path, sc.Source, sourceHandAuthored)
	}
	if sc.SanitizedBy == "" {
		return fmt.Errorf("aicert: %s: sanitized_by is required — name who reviewed this scenario for sensitive content", path)
	}
	if err := validateJudge(sc.Expect, path); err != nil {
		return err
	}
	if err := validateRoute(sc, path, census); err != nil {
		return err
	}
	if !sc.Expect.Judged() {
		return nil
	}
	return validateBands(sc.Expect.Bands, path)
}

// validateJudge holds a judge-less case to what makes it honest: a reason, an
// expected answer for the mechanical check to hold the reply to, and no rubric
// or bands, which would read as graded when nothing grades them.
func validateJudge(e Expectations, path string) error {
	switch {
	case e.Judge != "" && e.Judge != judgeNone:
		return fmt.Errorf("aicert: %s: expect.judge is %q; leave it out for a judged case, or write %q", path, e.Judge, judgeNone)
	case e.Judged() && e.JudgeNoneReason != "":
		return fmt.Errorf("aicert: %s: expect.judge_none_reason is set on a judged case; add `judge: %s` or remove the reason", path, judgeNone)
	case e.Judged():
		return nil
	case strings.TrimSpace(e.JudgeNoneReason) == "":
		return fmt.Errorf("aicert: %s: judge: %s needs judge_none_reason saying why the mechanical check sees everything a judge would", path, judgeNone)
	case strings.TrimSpace(e.Rubric) != "":
		return fmt.Errorf("aicert: %s: judge: %s, yet it carries a rubric nobody reads; move what it demands into the expected answer, or keep the judge", path, judgeNone)
	case e.Bands != (Bands{}):
		return fmt.Errorf("aicert: %s: judge: %s, yet it carries quality bands no score is held to; remove them", path, judgeNone)
	case len(e.Answer) == 0:
		return fmt.Errorf("aicert: %s: judge: %s with no expect.answer leaves nothing to grade the reply against", path, judgeNone)
	}
	return nil
}

// validateRoute holds a route expectation to a reason and to a site whose case
// runs the route, so no case carries an answer nothing reads.
func validateRoute(sc Scenario, path string, census *aitasks.Registry) error {
	route := sc.Expect.Route
	switch {
	case route == nil:
		return nil
	case len(route.Answer) == 0 || strings.TrimSpace(route.Reason) == "":
		return fmt.Errorf("aicert: %s: expect.route needs an answer and a reason naming the chain rule that stores it", path)
	case string(route.Answer) == string(sc.Expect.Answer):
		return fmt.Errorf("aicert: %s: expect.route.answer equals expect.answer; remove the route block", path)
	}
	_, runsRoute, err := routeCaseFor(sc, census)
	if err != nil {
		return err
	}
	if !runsRoute {
		return fmt.Errorf("aicert: %s: expect.route is set, yet site %s/%s runs no route", path, sc.Task, sc.Site)
	}
	return nil
}

// validateOutcome holds expect.outcome to the four things a certified reply can
// be. The vocabulary is the seam's own (aitasks), not a corpus-side copy: a
// scenario expecting a fifth word would assert something no Evaluate can ever
// report, and would read as an unmet expectation forever.
func validateOutcome(outcome, path string) error {
	if aitasks.KnownOutcome(outcome) {
		return nil
	}
	return fmt.Errorf("aicert: %s: expect.outcome is %q, want one of %s|%s|%s|%s",
		path, outcome,
		aitasks.OutcomeAccepted, aitasks.OutcomeWrongAnswer, aitasks.OutcomeInvalid, aitasks.OutcomeAbstained)
}

// The two values commitment_band takes.
const (
	CommitmentBandFirm   = "firm"
	CommitmentBandHedged = "hedged"
)

// validateCommitmentBand refuses a band the gate cannot read, and a band on a
// case that has no confidence to measure it by: such a case would sit in the
// corpus claiming to bound a threshold it never reports on.
func validateCommitmentBand(sc Scenario, path string) error {
	switch sc.CommitmentBand {
	case "":
		return nil
	case CommitmentBandFirm, CommitmentBandHedged:
	default:
		return fmt.Errorf("aicert: %s: commitment_band is %q, want %s or %s",
			path, sc.CommitmentBand, CommitmentBandFirm, CommitmentBandHedged)
	}
	if sc.Expect.Outcome != aitasks.OutcomeAccepted || strings.TrimSpace(string(sc.Expect.Answer)) == "[]" {
		return fmt.Errorf("aicert: %s: commitment_band needs an accepted reply that states a commitment, since an abstention carries no confidence to bound",
			path)
	}
	return nil
}

// validateBands enforces the ordering Verdict (score.go) relies on:
// CertifiedMin ≤ 100 and ≥ 1 (0 means the author omitted `bands:` entirely,
// which would otherwise auto-Certify every run — every score is a 0-100
// int, so a zero CertifiedMin is never a real threshold, only a forgotten
// one), DegradedMin between 1 and CertifiedMin, and Floor between 0 and
// DegradedMin. A scenario that fails this check would silently defeat the
// score gate rather than measuring anything, so LoadCorpus refuses it
// outright instead of trusting a caller to notice.
func validateBands(b Bands, path string) error {
	if b.CertifiedMin < 1 || b.CertifiedMin > 100 {
		return fmt.Errorf(
			"aicert: %s: expect.bands.certified_min is %d, want 1-100 — bands are required; did you forget the `bands:` block?",
			path, b.CertifiedMin,
		)
	}
	if b.DegradedMin < 1 || b.DegradedMin > b.CertifiedMin {
		return fmt.Errorf(
			"aicert: %s: expect.bands.degraded_min is %d, want 1-%d (at most certified_min)",
			path, b.DegradedMin, b.CertifiedMin,
		)
	}
	if b.Floor < 0 || b.Floor > b.DegradedMin {
		return fmt.Errorf(
			"aicert: %s: expect.bands.floor is %d, want 0-%d (at most degraded_min)",
			path, b.Floor, b.DegradedMin,
		)
	}
	return nil
}

// isKnownTask reports whether task names a task the generated contract
// (ai.AllTasks) actually carries.
func isKnownTask(task string) bool {
	for _, t := range ai.AllTasks() {
		if string(t) == task {
			return true
		}
	}
	return false
}

// LoadScenarioFile reads ONE scenario file in the corpus format — the debug
// lane's entry point, distinct from LoadCorpus.
//
// It deliberately does NOT apply the corpus's admission rules. Source and
// SanitizedBy gate what may ENTER the committed corpus; a scratch scenario an
// operator is probing with is not entering it, and demanding a provenance
// stamp for a throwaway would only teach contacts to type a false one.
// Everything that says what to RUN is still checked: the site must be one this
// build registers, and the fixture must exist.
func LoadScenarioFile(path string, census *aitasks.Registry) (Scenario, error) {
	if census == nil {
		return Scenario{}, fmt.Errorf("aicert: %s: no census supplied — a scenario names the site that runs it", path)
	}
	raw, err := os.ReadFile(path) // #nosec G304 -- an operator-named scratch scenario is the point of the debug lane
	if err != nil {
		return Scenario{}, fmt.Errorf("aicert: reading %s: %w", path, err)
	}
	var sc Scenario
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&sc); err != nil {
		return Scenario{}, fmt.Errorf("aicert: %s is not a scenario: %w", path, err)
	}
	if _, ok := census.Lookup(ai.Task(sc.Task), sc.Site); !ok {
		return Scenario{}, fmt.Errorf("aicert: %s names site %s/%s, which this build does not register", path, sc.Task, sc.Site)
	}
	if len(sc.Fixture) == 0 {
		return Scenario{}, fmt.Errorf("aicert: %s carries no fixture, so there is nothing to give the site", path)
	}
	sc.Path = path
	return sc, nil
}
