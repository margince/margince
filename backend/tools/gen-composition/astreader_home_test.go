// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"strings"
	"testing"
)

func homeUnitSource(home string) string {
	return `package x

import "github.com/margince/margince/backend/pkg/extension"

func New() extension.Extension {
	return extension.Extension{
		Name:        "x",
		Version:     "0.1.0",
		Description: "A unit composed by a test.",
		Home: ` + home + `,
	}
}
`
}

const homeChanges = `&extension.Home{Changes: []extension.HomeChange{
	{Action: extension.HomeHide, Section: extension.HomeSectionLeads, Reason: "This team sells to accounts only"},
	{Action: extension.HomeMove, Section: extension.HomeSectionOtherWork, After: extension.HomeSectionMeetings, Reason: "Other work comes first"},
	{Action: extension.HomeAdd, After: extension.HomeSectionWorkQueue, Export: "QuoteList", Object: "ext_x_quote", Reason: "Open quotes belong on the first page"},
}}`

func TestHomeChangesDeriveIntoTheManifest(t *testing.T) {
	derived, err := deriveSynthetic(t, "x", homeUnitSource(homeChanges), gatedVerb("ext_x_quote"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"action": "hide"`, `"section": "leads"`, `"action": "move"`, `"after": "meetings"`, `"action": "add"`, `"export": "QuoteList"`, `"object": "ext_x_quote"`, `"reason": "Open quotes belong on the first page"`} {
		if !strings.Contains(string(derived), want) {
			t.Errorf("the manifest misses %s:\n%s", want, derived)
		}
	}
}

func TestAHomeReplacementDerivesIntoTheManifest(t *testing.T) {
	home := `&extension.Home{Replace: &extension.HomeReplacement{Export: "QuotesHome", Object: "ext_x_quote", Reason: "The team starts from its open quotes"}}`
	derived, err := deriveSynthetic(t, "x", homeUnitSource(home), gatedVerb("ext_x_quote"))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(derived); !strings.Contains(s, `"replace"`) || !strings.Contains(s, `"export": "QuotesHome"`) {
		t.Fatalf("the manifest misses the replacement:\n%s", s)
	}
}

// Generation refuses what the boot would, through the same published Validate.
func TestAHomeTheBootWouldRefuseIsRefusedAtGeneration(t *testing.T) {
	for name, home := range map[string]string{
		"an ungated object":      `&extension.Home{Replace: &extension.HomeReplacement{Export: "XHome", Object: "ext_x_other", Reason: "A reason"}}`,
		"another unit's object":  `&extension.Home{Replace: &extension.HomeReplacement{Export: "XHome", Object: "ext_y_quote", Reason: "A reason"}}`,
		"no reason":              `&extension.Home{Changes: []extension.HomeChange{{Action: extension.HomeHide, Section: extension.HomeSectionWin}}}`,
		"an unknown section":     `&extension.Home{Changes: []extension.HomeChange{{Action: extension.HomeHide, Section: "banner", Reason: "A reason"}}}`,
		"an unknown field":       `&extension.Home{Changes: []extension.HomeChange{{Action: extension.HomeHide, Section: extension.HomeSectionWin, Reason: "A reason", Color: "red"}}}`,
		"a value, not a pointer": `extension.Home{}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := deriveSynthetic(t, "x", homeUnitSource(home), gatedVerb("ext_x_quote"), gatedVerb("ext_y_quote")); err == nil {
				t.Fatal("generation accepted a Home the boot refuses")
			}
		})
	}
}

func TestHomeNeedsAFrontendForAnExportAndOneReplacement(t *testing.T) {
	replace := &declaredHome{Replace: &declaredHomeReplacement{Export: "XHome", Object: "ext_x_quote", Reason: "A reason"}}
	noFrontend := []derivedManifest{{Unit: extensionUnit{Name: "x"}, Manifest: unitManifest{homeDecl: homeDecl{Home: replace}}}}
	if err := checkHomes(noFrontend); err == nil || !strings.Contains(err.Error(), "ships no frontend/package.json") {
		t.Fatalf("err = %v, want the missing-frontend refusal", err)
	}
	front := &unitFrontend{Package: "@margince-ext/x", Export: "@margince-ext/x"}
	two := []derivedManifest{
		{Unit: extensionUnit{Name: "a", Frontend: front}, Manifest: unitManifest{homeDecl: homeDecl{Home: replace}}},
		{Unit: extensionUnit{Name: "b", Frontend: front}, Manifest: unitManifest{homeDecl: homeDecl{Home: replace}}},
	}
	if err := checkHomes(two); err == nil || !strings.Contains(err.Error(), "only one unit may replace it") {
		t.Fatalf("err = %v, want the second-replacement refusal", err)
	}
	if err := checkHomes(two[:1]); err != nil {
		t.Fatalf("one replacement was refused: %v", err)
	}
}

func TestExtScreensGenImportsEachDeclaredHomeExport(t *testing.T) {
	front := &unitFrontend{Package: "@margince-ext/alpha", Export: "@margince-ext/alpha"}
	home := declaredHome{
		Changes: []declaredHomeChange{{Action: "add", Export: "QuoteList", Object: "ext_alpha_q", Reason: "A reason"}},
	}
	got := string(extScreensGen([]extensionUnit{{Name: "alpha", Frontend: front}}, nil, nil, map[string]declaredHome{"alpha": home}))
	for _, want := range []string{
		`import AlphaScreen, { QuoteList as Alpha__home__QuoteList } from "@margince-ext/alpha";`,
		"export const extensionHomes = {\n  \"alpha\": {\n    \"QuoteList\": Alpha__home__QuoteList,\n  },\n};\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted registry is missing %q:\n%s", want, got)
		}
	}
}

func TestFrontendGenWritesTheHomeDescriptor(t *testing.T) {
	m := derivedManifest{Unit: extensionUnit{Name: "alpha"}, Manifest: unitManifest{homeDecl: homeDecl{Home: &declaredHome{
		Changes: []declaredHomeChange{{Action: "hide", Section: "leads", Reason: "A reason"}},
	}}}}
	got := string(frontendGen([]derivedManifest{m}, nil, nil))
	for _, want := range []string{"home: {", `action: "hide",`, `section: "leads",`, `reason: "A reason",`, "export const EXTENSION_HOME_SECTIONS"} {
		if !strings.Contains(got, want) {
			t.Errorf("the registry misses %q:\n%s", want, got)
		}
	}
}
