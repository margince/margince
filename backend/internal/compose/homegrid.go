// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/pkg/extension"
)

// HomeLayouts scopes preferences to the signed-in reader.
type HomeLayouts struct {
	DB         *database.DB
	Extensions *Extensions
}

const (
	homeRows    = 64
	homeColumns = 12
)

// HomePanel retains its position while a provider is unavailable.
type HomePanel struct {
	ID          string `json:"id"`
	Row         int    `json:"row"`
	Column      int    `json:"column"`
	Span        int    `json:"span"`
	Hidden      bool   `json:"hidden"`
	Density     string `json:"density"`
	Unavailable bool   `json:"unavailable"`
}

// HomeLayout distinguishes an intentionally empty page from a reset.
type HomeLayout struct {
	Revision      int64       `json:"revision"`
	Schema        int         `json:"schema"`
	PresetVersion int         `json:"preset_version"`
	Preset        string      `json:"preset"`
	Custom        bool        `json:"custom"`
	Panels        []HomePanel `json:"panels"`
}

// HomeChoices bounds the layouts a reader can save.
type HomeChoices struct {
	Default   []string `json:"default"`
	Densities []string `json:"densities"`
	Rows      int      `json:"rows"`
	Columns   int      `json:"columns"`
	Panels    []string `json:"panels"`
	Presets   []string `json:"presets"`
	Suggested []string `json:"suggested"`
}

// Discover lists the presets and panels available under current permissions.
func (s HomeLayouts) Discover(ctx context.Context) (HomeChoices, error) {
	var choices HomeChoices
	err := s.withChoices(ctx, func(_ pgx.Tx, _ ids.UUID, c HomeChoices) error { choices = c; return nil })
	return choices, err
}

func (s HomeLayouts) choices(ctx context.Context) (HomeChoices, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalHuman || actor.UserID.IsZero() {
		return HomeChoices{}, apperrors.ErrPermissionDenied
	}
	out := HomeChoices{Rows: homeRows, Columns: homeColumns, Densities: []string{"normal", "compact"}, Presets: []string{"default", "rep", "manager"}}
	for _, role := range out.Presets[1:] {
		if slices.Contains(actor.Permissions.RoleKeys, role) {
			out.Suggested = append(out.Suggested, role)
		}
	}
	out.Default = s.defaultSections(ctx)
	out.Panels = slices.Clone(out.Default)
	for _, desc := range s.Extensions.HomeDirectory(ctx) {
		if !extension.HomeSection(desc.ID).Valid() && slices.Contains(desc.Definition.Capabilities, "content") {
			out.Panels = append(out.Panels, desc.ID)
		}
	}
	return out, nil
}

// Preview leaves the saved layout untouched.
func (s HomeLayouts) Preview(ctx context.Context, preset string) (HomeLayout, error) {
	var preview HomeLayout
	err := s.withChoices(ctx, func(tx pgx.Tx, user ids.UUID, c HomeChoices) error {
		prior, err := readGrid(ctx, tx, user, c)
		if err != nil {
			return err
		}
		preview, err = c.previewPreset(prior, preset)
		return err
	})
	return preview, err
}

func (c HomeChoices) previewPreset(prior HomeLayout, preset string) (HomeLayout, error) {
	if !slices.Contains(c.Presets, preset) {
		return HomeLayout{}, apperrors.ErrInvalidArgument
	}
	layout := c.presetLayout(preset)
	layout.Revision = prior.Revision
	reserved := map[int]bool{}
	for _, panel := range prior.Panels {
		if !slices.Contains(c.Panels, panel.ID) {
			reserved[panel.Row] = true
			layout.Panels = append(layout.Panels, panel)
			c.Panels = append(c.Panels, panel.ID)
		}
	}
	row := 0
	for i := range c.Default {
		for reserved[row] {
			row++
		}
		layout.Panels[i].Row = row
		row++
	}
	if err := layout.validate(c); err != nil {
		return HomeLayout{}, err
	}
	for i := len(c.Default); i < len(layout.Panels); i++ {
		layout.Panels[i] = placeholder(layout.Panels[i])
	}
	return layout, nil
}

func (s HomeLayouts) defaultSections(ctx context.Context) []string {
	sections := []string{}
	for _, section := range extension.HomeSections() {
		sections = append(sections, string(section))
	}
	if s.Extensions == nil {
		return sections
	}
	hidden := map[string]bool{}
	for _, unit := range s.Extensions.units {
		if unit.Home == nil {
			continue
		}
		if r := unit.Home.Replace; r != nil && auth.Allows(ctx, r.Object, principal.ActionRead) {
			return []string{string(unit.Name) + ":" + r.Export}
		}
		for _, change := range unit.Home.Changes {
			id := string(change.Section)
			switch change.Action {
			case extension.HomeHide:
				hidden[id] = true
				continue
			case extension.HomeMove:
				if i := slices.Index(sections, id); i >= 0 {
					sections = slices.Delete(sections, i, i+1)
				}
			case extension.HomeAdd:
				if !auth.Allows(ctx, change.Object, principal.ActionRead) {
					continue
				}
				id = string(unit.Name) + ":" + change.Export
			}
			sections = slices.Insert(sections, slices.Index(sections, string(change.After))+1, id)
		}
	}
	return slices.DeleteFunc(sections, func(id string) bool { return hidden[id] })
}

func (c HomeChoices) presetLayout(preset string) HomeLayout {
	sections := slices.Clone(c.Default)
	var first extension.HomeSection
	switch preset {
	case "manager":
		first = extension.HomeSectionPipeline
	case "rep":
		first = extension.HomeSectionLeads
	}
	if i := slices.Index(sections, string(first)); i > 0 {
		copy(sections[1:i+1], sections[:i])
		sections[0] = string(first)
	}
	out := HomeLayout{Panels: []HomePanel{}, Schema: 1, Preset: preset, PresetVersion: 1}
	for i, section := range sections {
		out.Panels = append(out.Panels, HomePanel{ID: section, Row: i, Span: homeColumns})
	}
	return out
}

func (l HomeLayout) validate(choices HomeChoices) error {
	if l.Revision < 0 || l.Schema != 1 || l.PresetVersion != 1 || !slices.Contains(choices.Presets, l.Preset) || l.Panels == nil || len(l.Panels) > homeRows {
		return apperrors.ErrInvalidArgument
	}
	var occupied homeOccupancy
	seen := make(map[string]bool, len(l.Panels))
	for _, panel := range l.Panels {
		if seen[panel.ID] || len(panel.ID) > 256 || !slices.Contains(choices.Panels, panel.ID) || panel.Unavailable {
			return apperrors.ErrInvalidArgument
		}
		if panel.Density != "" && !slices.Contains(choices.Densities, panel.Density) {
			return apperrors.ErrInvalidArgument
		}
		seen[panel.ID] = true
		if !occupied.place(panel) {
			return apperrors.ErrInvalidArgument
		}
	}
	return nil
}

type homeOccupancy [homeRows][homeColumns]bool

func (occupied *homeOccupancy) place(panel HomePanel) bool {
	if panel.Row < 0 || panel.Row >= len(occupied) || panel.Column < 0 || panel.Column >= homeColumns || panel.Span < 1 || panel.Span > homeColumns-panel.Column {
		return false
	}
	for column := panel.Column; column < panel.Column+panel.Span; column++ {
		if occupied[panel.Row][column] {
			return false
		}
		occupied[panel.Row][column] = true
	}
	return true
}
