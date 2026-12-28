// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package extension

// The Home surface: a unit tailors the signed-in reader's Home. The core
// describes Home as an ordered list of named sections and keeps drawing every
// one of its own. A unit may hide, move or add a section, or replace the whole
// screen. Each declaration carries a reason. The core fences every unit part
// by the unit's RBAC object, so Home never shows a reader more than their
// role may read.

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// HomeSection names a section the core draws on Home.
type HomeSection string

// The sections of Home, in the order the core draws them.
const (
	HomeSectionMeetings  HomeSection = "meetings"
	HomeSectionWin       HomeSection = "win"
	HomeSectionWorkQueue HomeSection = "work_queue"
	HomeSectionPipeline  HomeSection = "pipeline"
	HomeSectionLeads     HomeSection = "leads"
	HomeSectionOtherWork HomeSection = "other_work"
)

// HomeSections lists the sections in the core's own order. gen-composition
// writes the list into the SPA's @composition/extensions as
// EXTENSION_HOME_SECTIONS, so Go and the SPA read one list.
func HomeSections() []HomeSection {
	return []HomeSection{
		HomeSectionMeetings, HomeSectionWin, HomeSectionWorkQueue,
		HomeSectionPipeline, HomeSectionLeads, HomeSectionOtherWork,
	}
}

// Valid reports whether the core draws this section.
func (s HomeSection) Valid() bool {
	return slices.Contains(HomeSections(), s)
}

// HomeAction is what one HomeChange does.
type HomeAction string

// The three things a unit may do to Home's layout.
const (
	HomeHide HomeAction = "hide"
	HomeMove HomeAction = "move"
	HomeAdd  HomeAction = "add"
)

// HomeChange is one declared change to Home's layout.
//
//	hide: Section names the core section to leave out.
//	move: Section names the core section; After names the section it follows.
//	add:  Export and Object name the unit's own section; After places it.
//
// An empty After puts the section first. Each change names its Reason, which
// the Extensions and access screen shows beside the unit.
type HomeChange struct {
	Action  HomeAction
	Section HomeSection
	After   HomeSection
	// Export is the named export of the unit's frontend package that draws an
	// added section.
	Export string
	// Object is the unit's RBAC object a reader needs read on to see an added
	// section. The generator refuses one none of the unit's operations gates on.
	Object string
	Reason string
}

// HomeReplacement is one whole Home the unit offers in the core's place. A
// reader without read on Object, and an installation where the unit is off,
// keep the core's Home.
type HomeReplacement struct {
	Export string
	Object string
	Reason string
}

// Home is what a unit declares to tailor Home. Nil on the Extension means none.
type Home struct {
	Changes []HomeChange
	Replace *HomeReplacement
}

// Validate checks what one unit's declaration can show on its own. The export
// and operation checks need the unit's files, so the generator runs them.
func (h Home) Validate(unit Name) error {
	if h.Replace != nil && len(h.Changes) > 0 {
		return fmt.Errorf("%w: a unit that replaces Home says nothing through changes beside it; declare one or the other", ErrInvalid)
	}
	if h.Replace == nil && len(h.Changes) == 0 {
		return fmt.Errorf("%w: Home declares no change and no replacement", ErrInvalid)
	}
	if r := h.Replace; r != nil {
		if err := checkHomePart(unit, "replacement", r.Export, r.Object, r.Reason); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, c := range h.Changes {
		if err := c.validate(unit); err != nil {
			return err
		}
		key := string(c.Section)
		if c.Action == HomeAdd {
			key = "add:" + c.Export
		}
		if seen[key] {
			return fmt.Errorf("%w: Home changes %q twice; one change for each section", ErrInvalid, strings.TrimPrefix(key, "add:"))
		}
		seen[key] = true
	}
	return nil
}

func (c HomeChange) validate(unit Name) error {
	if err := Description(c.Reason).Validate(); err != nil {
		return fmt.Errorf("%w: the reason for a Home change: %w", ErrInvalid, err)
	}
	if c.After != "" && !c.After.Valid() {
		return fmt.Errorf("%w: Home section %q is not one the core draws (%s)", ErrInvalid, c.After, joinHomeSections())
	}
	switch c.Action {
	case HomeHide, HomeMove:
		if !c.Section.Valid() {
			return fmt.Errorf("%w: Home section %q is not one the core draws (%s)", ErrInvalid, c.Section, joinHomeSections())
		}
		if c.Export != "" || c.Object != "" {
			return fmt.Errorf("%w: only an added section names an export and an object", ErrInvalid)
		}
		if (c.Action == HomeHide && c.After != "") || c.After == c.Section {
			return fmt.Errorf("%w: Home section %q cannot follow itself, and a hidden section has no place", ErrInvalid, c.Section)
		}
	case HomeAdd:
		if c.Section != "" {
			return fmt.Errorf("%w: an added Home section names no core section; it names an export", ErrInvalid)
		}
		return checkHomePart(unit, "section", c.Export, c.Object, c.Reason)
	default:
		return fmt.Errorf("%w: Home action %q is not hide, move or add", ErrInvalid, c.Action)
	}
	return nil
}

func checkHomePart(unit Name, what, export, object, reason string) error {
	if !panelExport.MatchString(export) {
		return fmt.Errorf("%w: Home %s export %q must be a component name: a capital letter, then letters and digits", ErrInvalid, what, export)
	}
	namespace, err := unit.Namespace()
	if err != nil {
		return err
	}
	if !strings.HasPrefix(object, namespace+"_") {
		return fmt.Errorf("%w: Home %s object %q must be one of the unit's own RBAC objects (%s_<object>)", ErrInvalid, what, object, namespace)
	}
	if err := Description(reason).Validate(); err != nil {
		return fmt.Errorf("%w: the reason for the Home %s: %w", ErrInvalid, what, err)
	}
	return nil
}

// CheckHomes refuses what two units cannot share: a second replacement of Home,
// and a core section that two units both change. One section has one owner, so
// the layout never depends on which unit loaded first. Added sections from many
// units sit together. It is the one check make gen and the server start share.
func CheckHomes(homes map[Name]Home) error {
	var replacer Name
	owner := map[HomeSection]Name{}
	for _, unit := range slices.Sorted(maps.Keys(homes)) {
		h := homes[unit]
		if h.Replace != nil {
			if replacer != "" {
				return fmt.Errorf("%w: %q and %q both replace Home; only one unit may replace it at a time", ErrInvalid, replacer, unit)
			}
			replacer = unit
		}
		for _, c := range h.Changes {
			if c.Action == HomeAdd {
				continue
			}
			if prev, taken := owner[c.Section]; taken && prev != unit {
				return fmt.Errorf("%w: Home section %q is changed by both %q and %q; one section has one owner", ErrInvalid, c.Section, prev, unit)
			}
			owner[c.Section] = unit
		}
	}
	return nil
}

func joinHomeSections() string {
	names := make([]string, 0, len(HomeSections()))
	for _, s := range HomeSections() {
		names = append(names, string(s))
	}
	return strings.Join(names, ", ")
}
