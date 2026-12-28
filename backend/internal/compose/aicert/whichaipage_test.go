// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert_test

// docs/reference/which-ai-you-can-use.md and its handbook copy answer, on one
// page, which AI a client can use with Margince and how well it works. Both are
// rendered from the two result payloads, so neither can disagree with the
// result pages. The handbook copy is short and links only inside the handbook,
// because the app answers questions from it.

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/aicert"
)

var updateWhichAI = flag.Bool("update-which-ai", false,
	"rewrite docs/reference/which-ai-you-can-use.md and its handbook copy from the two result payloads")

const (
	whichAITitle    = "Which AI can I use with Margince?"
	whichAIDocsFile = "which-ai-you-can-use.md"
	whichAICommand  = "go test ./internal/compose/aicert/ -run TestTheWhichAIPageIsPublished -update-which-ai"
)

// whichAIDescribes is the code that decides what this page states: its own
// generator, and the two lanes whose results it copies.
const whichAIDescribes = "backend/internal/compose/aicert/whichaipage_test.go backend/internal/compose/aicert/records " +
	"config/presets e2e/llm/scenarios"

var (
	whichAIReference = filepath.Join("..", "..", "..", "..", "docs", "reference")
	whichAIHandbook  = filepath.Join("..", "..", "..", "..", "docs", "handbook")
	// The program embeds its own copy of the handbook, and this page says it
	// is generated, so the generator writes that copy as well.
	whichAIEmbedded = filepath.Join("..", "..", "modules", "knowledge", "handbook")
)

// whichAIAssistants is the part of mcp-tool-coverage.json this page reads.
type whichAIAssistants struct {
	Models []struct {
		Name      string `json:"name"`
		Route     string `json:"route"`
		Trust     string `json:"trust"`
		CasesRun  int    `json:"cases_with_a_committed_run"`
		CasesHeld int    `json:"cases_that_reached_their_bar"`
	} `json:"models"`
	Cases []struct {
		Name string `json:"name"`
	} `json:"cases"`
}

// whichAICert is the part of ai-certification.json this page reads.
type whichAICert struct {
	Totals struct {
		Places    int `json:"sites"`
		TestCases int `json:"scenarios"`
	} `json:"totals"`
	Presets []whichAISetup `json:"presets"`
}

type whichAISetup struct {
	File          string `json:"file"`
	Title         string `json:"title"`
	WhereDataGoes string `json:"where_data_goes"`
	Bands         struct {
		Ready          int `json:"certified"`
		UsableWithCare int `json:"supported_degraded"`
		NotReliableYet int `json:"not_supported"`
	} `json:"bands"`
	NotMeasured int `json:"untested"`
	Unbound     int `json:"unbound"`
	Tasks       []struct {
		Task  string `json:"task"`
		Label string `json:"label"`
		Band  string `json:"band"`
		State string `json:"state"`
		Model struct {
			Provider string `json:"provider"`
			Model    string `json:"model"`
			Env      string `json:"env"`
		} `json:"model"`
	} `json:"tasks"`
}

func TestTheWhichAIPageIsPublished(t *testing.T) {
	cert := readWhichAIPayload[whichAICert](t, "ai-certification.json")
	assistants := readWhichAIPayload[whichAIAssistants](t, "mcp-tool-coverage.json")
	if len(cert.Presets) == 0 || len(assistants.Cases) == 0 {
		t.Fatal("a result payload names no model setup or no job; the page would answer from nothing")
	}
	handbook := renderWhichAIPage(cert, assistants, true)
	pages := map[string][]byte{
		filepath.Join(whichAIReference, whichAIDocsFile): renderWhichAIPage(cert, assistants, false),
		filepath.Join(whichAIHandbook, whichAIDocsFile):  handbook,
		filepath.Join(whichAIEmbedded, whichAIDocsFile):  handbook,
	}
	for path, want := range pages {
		if *updateWhichAI {
			if err := os.WriteFile(path, want, 0o600); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s is out of date with the result payloads; run `cd backend && %s`", path, whichAICommand)
		}
	}
}

func TestAJobNotYetRunIsNotCountedAsFailed(t *testing.T) {
	if got := jobsDone(70, 70, 82); got != "70 of 70 (12 not yet run)" {
		t.Errorf("70 held of 70 run among 82 jobs reads %q", got)
	}
	if got := jobsDone(69, 70, 70); got != "69 of 70" {
		t.Errorf("a model that ran every job reads %q", got)
	}
}

func readWhichAIPayload[T whichAICert | whichAIAssistants](t *testing.T, name string) T {
	t.Helper()
	var payload T
	raw, err := os.ReadFile(filepath.Join(whichAIReference, name))
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("parsing %s: %v", name, err)
	}
	return payload
}

func renderWhichAIPage(cert whichAICert, assistants whichAIAssistants, handbook bool) []byte {
	var p strings.Builder
	// Not a plain page: its tables copy feature labels and setup names from the
	// result files, which no word list can hold.
	p.WriteString("<!-- describes: " + whichAIDescribes + " -->\n# " + whichAITitle + "\n\n")
	p.WriteString("<!-- Generated by `cd backend && " + whichAICommand + "` from the two test result files; " +
		"do not edit by hand. -->\n\n")
	writeWhichAITwoWays(&p, handbook)
	writeWhichAIModels(&p, cert, handbook)
	writeWhichAIAssistants(&p, assistants, handbook)
	writeWhichAITested(&p, cert, assistants)
	if !handbook {
		writeWhichAINext(&p)
	}
	return []byte(p.String())
}

func writeWhichAITwoWays(p *strings.Builder, handbook bool) {
	models, assistants := "**Settings**, then **AI models**", "**Settings**, then **AI assistants**"
	if handbook {
		models = "[AI providers](ai-providers.md): " + models
		assistants = "[Agents and passports](agents-and-passports.md): " + assistants
	}
	p.WriteString("AI works with Margince in two ways. **Margince AI** is the AI inside the product. It has " +
		"features, such as drafts, document reads and briefs, and night helpers that work while the team sleeps. " +
		"**Your AI assistant** is an AI tool you connect to Margince, such as Claude Code or Codex, which " +
		"works in your records for you.\n\n")
	p.WriteString("| | Margince AI | Your AI assistant |\n|---|---|---|\n")
	p.WriteString("| What it is | The AI inside Margince | An AI tool you connect to Margince |\n")
	p.WriteString("| Whose model thinks | A model your administrator sets up | The model of the assistant you use |\n")
	p.WriteString("| Who starts the work | You, when you use a feature, and the night helpers | You, in the assistant |\n")
	fmt.Fprintf(p, "| Where it is set up | %s | %s |\n", models, assistants)
	p.WriteString("| What it may do | Suggest, with its evidence; a change waits for your approval or shows as an automatic change | " +
		"What you could do yourself, and nothing more |\n")
	p.WriteString("| How we test it | Each feature, on the product's real prompts, many tries | " +
		"Everyday jobs, done from start to end, several tries |\n\n")
}

func writeWhichAIModels(p *strings.Builder, cert whichAICert, handbook bool) {
	best, features := mostReadySetups(cert.Presets)
	p.WriteString("### Which AI model should I choose for Margince?\n")
	fmt.Fprintf(p, "For Margince AI, choose a model setup with the most features ready. Today that is %s, "+
		"with %d of %d features ready. Not every setup was graded by the same AI judge, so a small gap "+
		"between two setups says little. A model setup says which model does which kind of work, and the table "+
		"below shows each one we tested. Your administrator sets it up under **Settings**, then **AI models**.\n",
		best, cert.Presets[features].Bands.Ready, len(cert.Presets[features].Tasks))
	p.WriteString("Also called: which model should I use, best model, recommended model, which LLM, " +
		"which provider, model tiers.\n\n")
	p.WriteString("| Model setup | Where your data goes | Ready | Usable with care | Not reliable yet | Not measured | Off |\n")
	p.WriteString("|---|---|---:|---:|---:|---:|---:|\n")
	for _, s := range cert.Presets {
		fmt.Fprintf(p, "| %s | %s | %d | %d | %d | %d | %d |\n", s.Title, s.WhereDataGoes,
			s.Bands.Ready, s.Bands.UsableWithCare, s.Bands.NotReliableYet, s.NotMeasured, s.Unbound)
	}
	writeWhichAIRecheck(p, cert, handbook)
	p.WriteString("\n### What does a grade of a Margince AI feature mean?\n")
	fmt.Fprintf(p, "A grade of a Margince AI feature says how often it was right. **Ready** means right in at least "+
		"%d of every 100 tries: turn it on. **Usable with care** means right in most tries: have someone look over "+
		"what it makes. **Not reliable yet** means wrong too often: leave it off. **Not measured** means nobody "+
		"has tested that feature on that model yet. **Off** means the setup has no model for the feature.\n", aicert.CertifiedPassPercent)
	p.WriteString("Also called: grade, rating, certified, how reliable is the AI.\n\n")
	if !handbook {
		writeWhichAINotReliable(p, cert)
	}
}

// mostReadySetups names every setup tied for the most ready features, so a tie
// never reads as one winner picked by list order. It also returns the index of
// the first, whose counts the others share.
func mostReadySetups(setups []whichAISetup) (string, int) {
	first := 0
	for i, s := range setups {
		if s.Bands.Ready > setups[first].Bands.Ready {
			first = i
		}
	}
	var titles []string
	for _, s := range setups {
		if s.Bands.Ready == setups[first].Bands.Ready {
			titles = append(titles, "**"+s.Title+"**")
		}
	}
	if last := len(titles) - 1; last > 0 {
		return strings.Join(titles[:last], ", ") + " or " + titles[last], first
	}
	return titles[0], first
}

// writeWhichAIRecheck says how many grades were measured on an older version
// of the product, so the counts above never read as all current.
func writeWhichAIRecheck(p *strings.Builder, cert whichAICert, handbook bool) {
	measured, older := 0, 0
	for _, s := range cert.Presets {
		for _, task := range s.Tasks {
			if task.Band == "" {
				continue
			}
			measured++
			if task.State == "stale" {
				older++
			}
		}
	}
	results := "ai-certification.md#stale-records-and-why"
	if handbook {
		results = "https://github.com/margince/margince/blob/main/docs/reference/" + results
	}
	switch older {
	case 0:
	case measured:
		fmt.Fprintf(p, "\nAll [%d of these grades](%s) were measured on an older version of Margince and wait for a re-check.\n", measured, results)
	default:
		fmt.Fprintf(p, "\n[%d of these %d grades](%s) were measured on an older version of Margince and wait for a re-check.\n",
			older, measured, results)
	}
}

// writeWhichAINotReliable folds away, per model setup, the features to leave
// off, for the reader who has already chosen one.
func writeWhichAINotReliable(p *strings.Builder, cert whichAICert) {
	p.WriteString("<details>\n<summary>Which features not to rely on yet, per model setup</summary>\n\n")
	p.WriteString("| Model setup | Not reliable yet |\n|---|---|\n")
	for _, s := range cert.Presets {
		var labels []string
		for _, task := range s.Tasks {
			if task.Band == "not_supported" {
				labels = append(labels, task.Label)
			}
		}
		if len(labels) == 0 {
			labels = []string{"none"}
		}
		fmt.Fprintf(p, "| %s | %s |\n", s.Title, strings.Join(labels, "<br>"))
	}
	p.WriteString("\n</details>\n\n")
}

func writeWhichAIAssistants(p *strings.Builder, r whichAIAssistants, handbook bool) {
	p.WriteString("### Which AI assistant can I connect to Margince?\n")
	p.WriteString("You can connect an AI assistant to Margince under **Settings**, then **AI assistants**. " +
		"The table shows the assistants we tested, and how many of our everyday jobs each one did reliably. " +
		"A job is one errand, such as logging a call or getting ready for a meeting.\n")
	p.WriteString("Also called: which AI tool works with Margince, Claude, Codex, Gemini, ChatGPT, " +
		"is my assistant supported, MCP client.\n\n")
	if len(r.Models) == 0 {
		p.WriteString("No assistant has been tested yet.\n\n")
	} else {
		p.WriteString("| Assistant | How we connected it | Jobs done reliably | Can I trust it? |\n|---|---|---:|---|\n")
		for _, m := range r.Models {
			fmt.Fprintf(p, "| `%s` | %s | %s | %s |\n", m.Name, m.Route, jobsDone(m.CasesHeld, m.CasesRun, len(r.Cases)), m.Trust)
		}
		p.WriteString("\n")
	}
	p.WriteString("### Can I use an AI assistant that is not in the table?\n")
	p.WriteString("Yes. An AI assistant that is not in the table can still connect to Margince. It can do " +
		"what you could do yourself, and nothing more. We have not measured how well it does the jobs, so check " +
		"what it does before you rely on it.\n")
	p.WriteString("Also called: untested assistant, another AI tool, my own agent.\n\n")
	if !handbook {
		p.WriteString("The job by job results are in [Your AI assistant: test results](mcp-tool-coverage.md).\n\n")
	}
}

// jobsDone counts a job no run has reached apart, so it never reads as failed.
func jobsDone(held, run, jobs int) string {
	done := fmt.Sprintf("%d of %d", held, run)
	if run < jobs {
		done += fmt.Sprintf(" (%d not yet run)", jobs-run)
	}
	return done
}

func writeWhichAITested(p *strings.Builder, cert whichAICert, r whichAIAssistants) {
	p.WriteString("### What did you test, and what not?\n")
	fmt.Fprintf(p, "For Margince AI we wrote %d test cases. Each one is an example with a known right answer, in one "+
		"of the %d places in the product where a feature calls a model. For your AI assistant, we wrote %d "+
		"everyday jobs on a test company. The table counts the jobs each assistant has run, and a job not run yet "+
		"is not counted as failed. A model setup or an assistant missing from the tables above is not "+
		"tested yet.\n", cert.Totals.TestCases, cert.Totals.Places, len(r.Cases))
	p.WriteString("Also called: how is the AI tested, test coverage, certification.\n\n")
}

func writeWhichAINext(p *strings.Builder) {
	p.WriteString("## Where to go next\n\n")
	p.WriteString("- [Margince AI: test results](ai-certification.md): every feature under every model setup.\n")
	p.WriteString("- [Your AI assistant: test results](mcp-tool-coverage.md): every job for every assistant.\n")
	p.WriteString("- [How we test Margince AI](../explanation/ai-certification.md) and " +
		"[How we test your AI assistant](../explanation/how-we-test-your-ai-assistant.md).\n")
	p.WriteString("- [Glossary](glossary.md#words-for-ai-in-margince): one word for each thing.\n")
}
