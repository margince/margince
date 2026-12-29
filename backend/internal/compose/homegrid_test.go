// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"errors"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/pkg/extension"
)

func TestHomeLayoutGrid(t *testing.T) {
	t.Parallel()

	var choices HomeChoices
	choices.Presets = []string{"default"}
	for _, section := range extension.HomeSections() {
		choices.Panels = append(choices.Panels, string(section))
	}
	choices.Default = choices.Panels
	layout := choices.presetLayout("default")
	if err := layout.validate(choices); err != nil {
		t.Fatal(err)
	}
	first, second := layout.Panels[0], layout.Panels[1]
	first.Span = 6
	second.Row, second.Column, second.Span = 0, 6, 6
	layout.Panels = []HomePanel{first, second}
	if err := layout.validate(choices); err != nil {
		t.Fatalf("adjacent: %v", err)
	}
	for name, edit := range map[string]func(*HomePanel){
		"overlap":   func(p *HomePanel) { p.Column-- },
		"past edge": func(p *HomePanel) { p.Span++ },
		"negative":  func(p *HomePanel) { p.Row = -1 },
		"too low":   func(p *HomePanel) { p.Row = 64 },
		"duplicate": func(p *HomePanel) { p.ID = first.ID },
		"unknown":   func(p *HomePanel) { p.ID = "unknown" },
		"option":    func(p *HomePanel) { p.Density = "unsupported" },
	} {
		test := layout
		test.Panels = slices.Clone(layout.Panels)
		edit(&test.Panels[1])
		if err := test.validate(choices); !errors.Is(err, apperrors.ErrInvalidArgument) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestHomeLayoutMapsTheInstalledSections(t *testing.T) {
	t.Parallel()
	unit := extension.Extension{Name: "demo", Home: &extension.Home{Changes: []extension.HomeChange{
		{Action: extension.HomeHide, Section: extension.HomeSectionLeads},
		{Action: extension.HomeMove, Section: extension.HomeSectionOtherWork},
		{Action: extension.HomeAdd, After: extension.HomeSectionWin, Export: "Trips", Object: "ext_demo_trip"},
	}}}
	service := HomeLayouts{Extensions: &Extensions{units: []extension.Extension{unit}}}
	got := service.defaultSections(t.Context())
	if got[0] != string(extension.HomeSectionOtherWork) || slices.Contains(got, string(extension.HomeSectionLeads)) || slices.Contains(got, "demo:Trips") {
		t.Fatalf("restricted layout %v", got)
	}
}

func TestHomePreviewPreservesUnavailableCells(t *testing.T) {
	c := HomeChoices{Default: []string{"day"}, Panels: []string{"day"}, Presets: []string{"rep"}}
	hidden := HomePanel{ID: "unavailable", Span: 3}
	prior := HomeLayout{Revision: 7, Panels: []HomePanel{hidden}}
	preview, err := c.previewPreset(prior, "rep")
	if err != nil || preview.Revision != 7 || len(preview.Panels) != 2 || preview.Panels[0].Row != 1 || preview.Panels[1] != placeholder(hidden) {
		t.Fatalf("preview %+v: %v", preview, err)
	}
	if err := preview.retain(prior, &c); err != nil || preview.Panels[1] != hidden || preview.validate(c) != nil {
		t.Fatalf("retained %+v: %v", preview, err)
	}
}
