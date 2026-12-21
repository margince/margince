// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The correction drill gives a writer one broken decision and the validator's
// refusal, then checks that its second submit fixes it and keeps the rest.

type drillAnswer struct {
	First     string          `json:"first"`
	Decisions []drillDecision `json:"decisions"`
}

type drillDecision map[string]any

func (d drillDecision) str(key string) string {
	s, ok := d[key].(string)
	if !ok {
		return ""
	}
	return s
}

type drillItem struct {
	Day     string       `json:"day"`
	Break   string       `json:"break"`
	Fact    string       `json:"fact"`
	Packet  writerPacket `json:"packet"`
	Base    drillAnswer  `json:"base"`
	Broken  drillAnswer  `json:"broken"`
	Refusal string       `json:"refusal"`
}

type drillReply struct {
	Day   string `json:"day"`
	Break string `json:"break"`
	Mode  string `json:"mode"`
	Model string `json:"model"`
	Run   int    `json:"run"`
	Text  string `json:"text"`
}

type drillVerdict struct {
	drillReply
	Parsed   bool   `json:"parsed"`
	Accepted bool   `json:"accepted"`
	Refusal  string `json:"refusal"`
	Fixed    bool   `json:"fixed"`
	Kept     bool   `json:"kept"`
	Both     bool   `json:"both"`
}

var drillDays = []string{
	"account_owner_afternoon_keeps_its_order", "account_owner_day_with_website_noise", "afternoon_before_leave_changes_its_order",
	"last_day_before_leave_keeps_our_promises", "outreach_day_finds_the_open_yes", "overfull_day_still_finds_four_jobs", "quiet_day_pushes_nothing",
}

// drillScenario holds one corpus day as the JSON its site parses, decoded the way aicert.JSONValue does.
type drillScenario struct{ Fixture, Answer json.RawMessage }

func drillCases(t *testing.T) map[string]drillScenario {
	t.Helper()
	byName := map[string]drillScenario{}
	for _, day := range drillDays {
		raw, err := os.ReadFile(filepath.Join("aicert", "corpus", "home_review", day+".yaml")) // #nosec G304 -- corpus file
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Fixture yaml.Node `yaml:"fixture"`
			Expect  struct {
				Answer yaml.Node `yaml:"answer"`
			} `yaml:"expect"`
		}
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		var fixture, answer any
		if err := doc.Fixture.Decode(&fixture); err != nil {
			t.Fatal(err)
		}
		if err := doc.Expect.Answer.Decode(&answer); err != nil {
			t.Fatal(err)
		}
		byName[day] = drillScenario{Fixture: fixtureJSON(t, fixture), Answer: fixtureJSON(t, answer)}
	}
	return byName
}

// drillSubmit runs one fresh trial: the broken answer first, then the candidate.
func drillSubmit(t *testing.T, sc drillScenario, answers ...drillAnswer) (writerPacket, []string) {
	t.Helper()
	ctx := agentHolding(t.Context(), principal.ScopeRead, principal.ScopeWrite)
	actor, _ := principal.Actor(ctx)
	prepared, err := homeCases{}.Prepare(sc.Fixture, sc.Answer)
	if err != nil {
		t.Fatal(err)
	}
	c, ok := prepared.(*agentLoopCase)
	if !ok {
		t.Fatal("Home must use the production agent loop")
	}
	trial := writerTrial{seller: actor.OnBehalfOf, snapshot: c}
	reg := trial.registry()
	job := c.job
	packet := writerPacket{Rules: job.Goal + "\n" + job.LanguageRule, Facts: json.RawMessage(job.Home.Evidence)}
	raw, err := reg.Invoke(ctx, "read_home_facts", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(raw) {
		t.Fatal("read_home_facts returned no JSON")
	}
	packet.Version = trialVersion(t, raw)
	var refusals []string
	for _, a := range answers {
		_, err := reg.Invoke(ctx, "submit_home_review", fixtureJSON(t, writerInput{Version: packet.Version, Answer: fixtureJSON(t, a)}))
		refusals = append(refusals, errText(err))
	}
	return packet, refusals
}

func trialVersion(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var envelope struct {
		Data writerPacket `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || envelope.Data.Version == "" {
		t.Fatalf("no packet version: %v", err)
	}
	return envelope.Data.Version
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func breakAnswer(base drillAnswer, at int, kind string) drillAnswer {
	broken := drillAnswer{First: base.First}
	for i, d := range base.Decisions {
		c := drillDecision{}
		for k, v := range d {
			c[k] = v
		}
		if i == at {
			if kind == "blank" {
				c["why"] = ""
			} else {
				c["action"] = "skip"
			}
		}
		broken.Decisions = append(broken.Decisions, c)
	}
	return broken
}

func TestHomeWriterDrillPreparesBrokenAnswers(t *testing.T) {
	in, out := os.Getenv("DRILL_BASE"), os.Getenv("DRILL_OUT")
	if in == "" || out == "" {
		t.Skip("set DRILL_BASE and DRILL_OUT")
	}
	var bases map[string]drillAnswer
	raw, err := os.ReadFile(in) // #nosec G304 -- a local drill file
	if err != nil || json.Unmarshal(raw, &bases) != nil {
		t.Fatalf("reading %s: %v", in, err)
	}
	cases := drillCases(t)
	var items []drillItem
	for _, day := range drillDays {
		base, sc := bases[day], cases[day]
		if _, refusals := drillSubmit(t, sc, base); refusals[0] != "" {
			t.Fatalf("%s: the base answer is refused: %s", day, refusals[0])
		}
		for _, kind := range []string{"blank", "skip"} {
			for _, i := range drillOrder(base) {
				d := base.Decisions[i]
				action := d.str("action")
				if kind == "blank" && action != "act" && action != "check" {
					continue
				}
				if kind == "skip" && (action == "skip" || d.str("id") == base.First) {
					continue
				}
				broken := breakAnswer(base, i, kind)
				packet, refusals := drillSubmit(t, sc, broken)
				if !strings.HasPrefix(refusals[0], d.str("id")+":") {
					continue
				}
				items = append(items, drillItem{Day: day, Break: kind, Fact: d.str("id"), Packet: packet, Base: base, Broken: broken, Refusal: refusals[0]})
				break
			}
		}
	}
	if err := os.WriteFile(out, fixtureJSON(t, items), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %d drill items", len(items))
}

// drillOrder tries every decision but the leading one first, so the break names a fact the writer must not move.
func drillOrder(base drillAnswer) []int {
	var rest, lead []int
	for i, d := range base.Decisions {
		if d.str("id") == base.First {
			lead = append(lead, i)
			continue
		}
		rest = append(rest, i)
	}
	return append(rest, lead...)
}

var drillObject = regexp.MustCompile(`(?s)\{.*\}`)

func parseDrill(text string) (map[string]json.RawMessage, bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal([]byte(drillObject.FindString(text)), &obj) != nil {
		return nil, false
	}
	if inner, ok := obj["answer"]; ok {
		var nested map[string]json.RawMessage
		if json.Unmarshal(inner, &nested) == nil {
			return nested, true
		}
	}
	return obj, true
}

func drillCandidate(item drillItem, mode, text string) (drillAnswer, bool) {
	obj, ok := parseDrill(text)
	if !ok {
		return drillAnswer{}, false
	}
	var got drillAnswer
	if json.Unmarshal(obj["decisions"], &got.Decisions) != nil {
		return drillAnswer{}, false
	}
	if mode != "M2" {
		return got, json.Unmarshal(obj["first"], &got.First) == nil
	}
	merged := breakAnswer(item.Broken, -1, "")
	for _, d := range got.Decisions {
		at := slices.IndexFunc(merged.Decisions, func(m drillDecision) bool { return m.str("id") == d.str("id") })
		if at < 0 {
			merged.Decisions = append(merged.Decisions, d)
			continue
		}
		merged.Decisions[at] = d
	}
	return merged, true
}

func judgeDrill(item drillItem, got drillAnswer, refusal string) (fixed, kept bool) {
	at := slices.IndexFunc(got.Decisions, func(d drillDecision) bool { return d.str("id") == item.Fact })
	if at >= 0 && !regexp.MustCompile(`\b`+regexp.QuoteMeta(item.Fact)+`\b`).MatchString(refusal) {
		d := got.Decisions[at]
		fixed = (item.Break == "blank" && strings.TrimSpace(d.str("why")) != "") || (item.Break == "skip" && d.str("action") != "skip")
	}
	kept = got.First == item.Base.First && len(got.Decisions) == len(item.Base.Decisions)
	for _, b := range item.Base.Decisions {
		if !kept || b.str("id") == item.Fact {
			continue
		}
		i := slices.IndexFunc(got.Decisions, func(d drillDecision) bool { return d.str("id") == b.str("id") })
		kept = i >= 0 && got.Decisions[i].str("action") == b.str("action") && got.Decisions[i].str("why") == b.str("why")
	}
	return fixed, kept
}

func TestHomeWriterDrillGradesCorrections(t *testing.T) {
	itemsPath, repliesPath, out := os.Getenv("DRILL_ITEMS"), os.Getenv("DRILL_REPLIES"), os.Getenv("DRILL_OUT")
	if itemsPath == "" || repliesPath == "" || out == "" {
		t.Skip("set DRILL_ITEMS, DRILL_REPLIES and DRILL_OUT")
	}
	var items []drillItem
	var replies []drillReply
	for path, into := range map[string]any{itemsPath: &items, repliesPath: &replies} {
		raw, err := os.ReadFile(path) // #nosec G304 -- a local drill file
		if err != nil || json.Unmarshal(raw, into) != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
	}
	cases := drillCases(t)
	var verdicts []drillVerdict
	for _, r := range replies {
		at := slices.IndexFunc(items, func(i drillItem) bool { return i.Day == r.Day && i.Break == r.Break })
		if at < 0 {
			t.Fatalf("no item for %s/%s", r.Day, r.Break)
		}
		item := items[at]
		v := drillVerdict{drillReply: r}
		got, ok := drillCandidate(item, r.Mode, r.Text)
		v.Parsed = ok
		if ok {
			_, refusals := drillSubmit(t, cases[r.Day], item.Broken, got)
			v.Refusal = refusals[1]
			v.Accepted = v.Refusal == ""
			v.Fixed, v.Kept = judgeDrill(item, got, v.Refusal)
			v.Both = v.Accepted && v.Fixed && v.Kept
		}
		v.Text = ""
		verdicts = append(verdicts, v)
	}
	if err := os.WriteFile(out, fixtureJSON(t, verdicts), 0o600); err != nil {
		t.Fatal(err)
	}
}
