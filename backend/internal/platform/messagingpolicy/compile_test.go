// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package messagingpolicy

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"unicode"

	"github.com/margince/margince/backend/pkg/extension/messaging"
)

const pairKeys = `fixtures:
  - finding: objection_route
    triggers: fixtures/a.md
    clears: fixtures/b.md
`

const draft = "---\nadvertising: true\n---\nHello\n"

// policyFS is a one-country policy whose country layer front matter is front.
func policyFS(front string) fstest.MapFS {
	return fstest.MapFS{
		"index.md":      {Data: []byte("---\nlayers: [aa.md]\n---\nThe layers.\n")},
		"aa.md":         {Data: []byte("---\n" + front + pairKeys + "---\nWhy.\n")},
		"fixtures/a.md": {Data: []byte(draft)},
		"fixtures/b.md": {Data: []byte(draft)},
	}
}

const country = "jurisdiction: aa\nversion: 3\ncreated: 2026-01-02\n"

func TestACountryLayerCompilesToItsRules(t *testing.T) {
	policy, err := Compile(policyFS(country + "reply-window: 720h\nconsent-only: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	r := policy.Rules
	if r.Jurisdiction != "aa" || r.Version != 3 || !r.ConsentOnly || r.ReplyWindow.Hours() != 720 {
		t.Errorf("compiled %+v", r)
	}
	if len(r.Digest) != 64 || len(policy.Fixtures) != 1 || policy.Fixtures[0].Triggers.Body != "Hello\n" {
		t.Errorf("digest %q, fixtures %+v", r.Digest, policy.Fixtures)
	}
}

func TestAMarketingModeCompilesAndAPackThatStatesNoneKeepsOptIn(t *testing.T) {
	policy, err := Compile(policyFS(country + "marketing-mode: opt_out\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !policy.Rules.MarketingMode.OptOut() {
		t.Errorf("marketing mode %q, want opt_out", policy.Rules.MarketingMode)
	}
	silent, err := Compile(policyFS(country))
	if err != nil {
		t.Fatal(err)
	}
	if silent.Rules.MarketingMode.OptOut() {
		t.Errorf("a pack that states no mode compiled to %q, want opt-in", silent.Rules.MarketingMode)
	}
	for name, front := range map[string]string{
		"an unknown mode":           country + "marketing-mode: opt_sideways\n",
		"opt-out with consent-only": country + "marketing-mode: opt_out\nconsent-only: true\n",
	} {
		if _, err := Compile(policyFS(front)); err == nil {
			t.Errorf("%s compiled", name)
		}
	}
}

func TestTheSourceIsRefused(t *testing.T) {
	for name, front := range map[string]string{
		"an unknown key":              country + "reply-windw: 720h\n",
		"no version":                  "jurisdiction: aa\ncreated: 2026-01-02\n",
		"a misnamed country":          "jurisdiction: bb\nversion: 1\ncreated: 2026-01-02\n",
		"an invalid obligation":       country + "frequency-cap: {messages: 0, window: 24h}\n",
		"a prose territorial test":    country + reviewed + citation("the sender is in the EU"),
		"no territorial test":         country + reviewed + "citations: [{code: frequency_cap_reached, instrument: Act A}]\n",
		"an undeclared instrument":    country + reviewed + "citations: [{code: c, territorial-test: any_sender, instrument: Act Z}]\n",
		"a citation of no instrument": country + citation("any_sender"),
	} {
		if _, err := Compile(policyFS(front)); err == nil {
			t.Errorf("%s compiled", name)
		}
	}
}

const actA = "instruments: [{name: Act A, provision: §1, source-url: https://example.org/a, text-version: current}]\n"

const reviewed = "source-checked: 2026-01-03\nreviewed: 2026-01-04\nreviewer: maintainers\n" + actA

func citation(territory string) string {
	return "citations: [{code: frequency_cap_reached, instrument: Act A, territorial-test: " + territory + "}]\n"
}

func TestADecidableTerritorialTestSelectsTheCitation(t *testing.T) {
	policy, err := Compile(policyFS(country + reviewed + citation("sender_elsewhere")))
	if err != nil {
		t.Fatal(err)
	}
	if got := policy.Rules.Citations; len(got) != 1 || got[0].Territory != messaging.SenderElsewhere {
		t.Errorf("citations %+v", got)
	}
}

// A pack is refreshed against its sources at release, with no human sign-off,
// so a layer with no review stamp compiles its citations.
func TestADraftLayerCompilesItsCitations(t *testing.T) {
	policy, err := Compile(policyFS(country + actA + citation("any_sender")))
	if err != nil {
		t.Fatal(err)
	}
	if got := policy.Rules.Citations; len(got) != 1 || !policy.Rules.Provenance.ReviewedAt.IsZero() {
		t.Errorf("citations %+v, provenance %+v", got, policy.Rules.Provenance)
	}
}

func TestAnInstrumentCompilesItsRefreshKeys(t *testing.T) {
	digest := strings.Repeat("0f", 32)
	policy, err := Compile(policyFS(country + "instruments:\n" +
		"  - {name: Act A, source-url: https://example.org/a, text-url: https://example.org/a.pdf, text-version: current, text-digest: " + digest + ", text-fetched: 2026-03-09}\n" +
		"  - {name: Act B, source-url: https://example.org/b, checked-by-hand: 2026-02-20, checked-by: A. Reader}\n"))
	if err != nil {
		t.Fatal(err)
	}
	read, byHand := policy.Rules.Instruments[0], policy.Rules.Instruments[1]
	if read.TextURL != "https://example.org/a.pdf" || read.TextDigest != digest || day(read.TextFetchedAt) != "2026-03-09" {
		t.Errorf("the fetched instrument compiled to %+v", read)
	}
	if day(byHand.CheckedByHandAt) != "2026-02-20" || byHand.CheckedBy != "A. Reader" || byHand.TextDigest != "" {
		t.Errorf("the instrument checked by hand compiled to %+v", byHand)
	}
	if _, err := Compile(policyFS(country + "instruments: [{name: Act A, source-url: https://example.org/a, text-version: current, text-digest: " + digest + "}]\n")); err == nil {
		t.Error("a digest with no fetch day compiled")
	}
}

func TestALaterLayerMayOnlyTighten(t *testing.T) {
	layered := func(fallback, country string) fstest.MapFS {
		fsys := policyFS(country)
		fsys["index.md"] = &fstest.MapFile{Data: []byte("---\nlayers: [fallback.md, aa.md]\n---\nThe layers.\n")}
		fsys["fallback.md"] = &fstest.MapFile{Data: []byte("---\n" + fallback + pairKeys + "---\nWhy.\n")}
		return fsys
	}
	policy, err := Compile(layered("reply-window: 720h\n", country+"consent-only: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	if policy.Rules.ReplyWindow.Hours() != 720 || !policy.Rules.ConsentOnly {
		t.Errorf("the country layer did not keep the fallback's window and add its own key: %+v", policy.Rules)
	}
	_, err = Compile(layered("reply-window: 720h\n", country+"reply-window: 8760h\n"))
	if err == nil || !strings.Contains(err.Error(), "ReplyWindow") {
		t.Errorf("a longer window over the fallback compiled: %v", err)
	}
}

func TestTheIndexListsOneCountryInOrder(t *testing.T) {
	for name, layers := range map[string]string{
		"no country":           "[fallback.md]",
		"two countries":        "[aa.md, bb.md]",
		"a fallback last":      "[aa.md, fallback.md]",
		"a research note":      "[research/xx.md, aa.md]",
		"a layer that escapes": "[../aa.md]",
	} {
		fsys := policyFS(country)
		fsys["index.md"] = &fstest.MapFile{Data: []byte("---\nlayers: " + layers + "\n---\nThe layers.\n")}
		if _, err := Compile(fsys); err == nil {
			t.Errorf("an index with %s compiled", name)
		}
	}
}

func TestTheIndexAccountsForEveryPolicyFile(t *testing.T) {
	for name, change := range map[string]func(fstest.MapFS){
		"a layer listed twice": func(fsys fstest.MapFS) {
			fsys["regional/eu.md"] = fsys["aa.md"]
			fsys["index.md"] = &fstest.MapFile{Data: []byte("---\nlayers: [regional/eu.md, regional/eu.md, aa.md]\n---\nThe layers.\n")}
		},
		"an unlisted layer": func(fsys fstest.MapFS) { fsys["regional/eu.md"] = fsys["aa.md"] },
		"an empty index body": func(fsys fstest.MapFS) {
			fsys["index.md"] = &fstest.MapFile{Data: []byte("---\nlayers: [aa.md]\n---\n")}
		},
	} {
		fsys := policyFS(country)
		change(fsys)
		if _, err := Compile(fsys); err == nil {
			t.Errorf("a policy folder with %s compiled", name)
		}
	}
	fsys := policyFS(country)
	fsys["research/bb.md"] = &fstest.MapFile{Data: []byte("Notes on another market.\n")}
	if _, err := Compile(fsys); err != nil {
		t.Errorf("a research note stopped the policy compiling: %v", err)
	}
}

func TestAPairNeedsBothDrafts(t *testing.T) {
	fsys := policyFS(country)
	delete(fsys, "fixtures/b.md")
	if _, err := Compile(fsys); err == nil {
		t.Error("a pair with one draft compiled")
	}
}

func TestTheDigestCoversTheExplanation(t *testing.T) {
	before, err := Compile(policyFS(country))
	if err != nil {
		t.Fatal(err)
	}
	fsys := policyFS(country)
	fsys["aa.md"].Data = []byte(strings.Replace(string(fsys["aa.md"].Data), "Why.", "Why not.", 1))
	after, err := Compile(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if before.Rules.Digest == after.Rules.Digest {
		t.Error("an edit to the explanation left the digest unchanged")
	}
}

// Every obligation a pack can declare has its key. Identity and provenance
// are stated by their own keys, and the generator stamps the digest.
func TestEveryRulesFieldHasAKey(t *testing.T) {
	keys := map[string]bool{}
	layer := reflect.TypeFor[layerFile]()
	for field := range layer.Fields() {
		keys[field.Tag.Get("yaml")] = true
	}
	rules := reflect.TypeFor[messaging.Rules]()
	for field := range rules.Fields() {
		name := field.Name
		if name == "Provenance" || name == "Digest" {
			continue
		}
		if key := hyphenated(name); !keys[key] {
			t.Errorf("messaging.Rules.%s has no front-matter key %q", name, key)
		}
	}
}

// hyphenated spells a Go field name as its key: OptOutAcknowledgementUTCOffset
// is opt-out-acknowledgement-utc-offset.
func hyphenated(name string) string {
	var b strings.Builder
	runes := []rune(name)
	for i, r := range runes {
		startsWord := i > 0 && unicode.IsUpper(r) &&
			(unicode.IsLower(runes[i-1]) || (i+1 < len(runes) && unicode.IsLower(runes[i+1])))
		if startsWord {
			b.WriteByte('-')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// A refresh compares the text it reads. A new version of a law shows only if
// the address serves the version in force, or a list of versions is read too.
func TestAFetchedInstrumentSaysHowANewVersionShows(t *testing.T) {
	act := func(keys string) string {
		return country + "instruments: [{name: Act A, source-url: https://example.org/a" + keys + "}]\n"
	}
	for name, front := range map[string]string{
		"an address that serves the version in force": act(", text-version: current"),
		"a list of versions":                          act(", versions-url: https://example.org/a/versions"),
		"a text as first published":                   act(", text-version: as-published"),
		"a check by hand":                             act(", checked-by-hand: 2026-02-20, checked-by: A. Reader"),
		"no address":                                  country + "instruments: [{name: Act A}]\n",
	} {
		if _, err := Compile(policyFS(front)); err != nil {
			t.Errorf("an instrument with %s was refused: %v", name, err)
		}
	}
	for name, front := range map[string]string{
		"neither":                 act(""),
		"both":                    act(", text-version: current, versions-url: https://example.org/a/versions"),
		"another text-version":    act(", text-version: latest"),
		"a claim checked by hand": act(", text-version: current, checked-by-hand: 2026-02-20, checked-by: A. Reader"),
		"a claim of no address":   country + "instruments: [{name: Act A, text-version: current}]\n",
	} {
		_, err := Compile(policyFS(front))
		if err == nil || !strings.Contains(err.Error(), `instrument "Act A"`) {
			t.Errorf("an instrument with %s compiled or was refused without its name: %v", name, err)
		}
	}
}
