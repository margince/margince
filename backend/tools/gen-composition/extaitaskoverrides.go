// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

// A unit's api/ai-task-overrides.yaml, beside its ai-tasks.yaml. It is not an
// overlay of a core contract: it lists the unit's changes to core AI sites.
// The core tables decide what is allowed (ai.CheckSiteOverride), so the build
// refuses what the boot would. The result goes into extensions_gen.go as Go
// literals and into each unit's manifest.generated.json.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/pkg/extension"
)

// aiTaskOverridesFile is the unit's override file name under api/.
const aiTaskOverridesFile = "ai-task-overrides.yaml"

// aiOverrideEntry is one overrides[] entry. Strictly decoded, so a typo in a
// key is an error and not a dropped override.
type aiOverrideEntry struct {
	Task         string `yaml:"task"`
	Site         string `yaml:"site"`
	Mode         string `yaml:"mode"`
	System       string `yaml:"system"`
	AnswerSchema any    `yaml:"answer_schema"`
	Reason       string `yaml:"reason"`
}

// extensionAITaskOverrides reads and checks every enabled unit's override file.
// The order is (unit, task, site), because it is emitted into Go.
func extensionAITaskOverrides(units []extensionUnit) ([]extension.AITaskOverride, error) {
	var out []extension.AITaskOverride
	owners := map[string]string{}
	for _, u := range units {
		raw, err := os.ReadFile(filepath.Join(u.Dir, apiLayer, aiTaskOverridesFile)) // #nosec G304 -- the unit tree this composer was pointed at
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		decls, err := readAITaskOverrides(u.Name, raw)
		if err != nil {
			return nil, fmt.Errorf("extensions/%s/%s/%s: %w", u.Name, apiLayer, aiTaskOverridesFile, err)
		}
		for _, d := range decls {
			key := d.Task + "/" + d.Site
			if other, dup := owners[key]; dup {
				return nil, fmt.Errorf("extensions/%s: %s overrides %s, which %s already overrides; one unit may change a site", u.Name, key, key, other)
			}
			owners[key] = u.Name
		}
		out = append(out, decls...)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		return string(a.Unit)+"\x00"+a.Task+"\x00"+a.Site < string(b.Unit)+"\x00"+b.Task+"\x00"+b.Site
	})
	return out, nil
}

// readAITaskOverrides decodes one unit's file and checks each entry.
func readAITaskOverrides(unit string, raw []byte) ([]extension.AITaskOverride, error) {
	var doc struct {
		Overrides []aiOverrideEntry `yaml:"overrides"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	var extra struct{}
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("extensions/%s: %s holds more than one YAML document", unit, aiTaskOverridesFile)
	}
	out := make([]extension.AITaskOverride, 0, len(doc.Overrides))
	seen := map[string]bool{}
	for i, e := range doc.Overrides {
		d := extension.AITaskOverride{Unit: extension.Name(unit), Task: e.Task, Site: e.Site, Mode: e.Mode, System: e.System, Reason: e.Reason}
		if d.Mode == "" {
			d.Mode = extension.OverrideModeAppend
		}
		if e.AnswerSchema != nil {
			schema, err := json.Marshal(e.AnswerSchema)
			if err != nil {
				return nil, fmt.Errorf("overrides[%d]: answer_schema is not plain data: %w", i, err)
			}
			d.AnswerSchema = string(schema)
		}
		if seen[d.Task+"/"+d.Site] {
			return nil, fmt.Errorf("overrides[%d]: %s/%s is listed twice", i, d.Task, d.Site)
		}
		seen[d.Task+"/"+d.Site] = true
		if err := ai.CheckSiteOverride(d); err != nil {
			return nil, fmt.Errorf("overrides[%d] (%s/%s): %w", i, d.Task, d.Site, err)
		}
		out = append(out, d)
	}
	return out, nil
}

// aiOverrideDecl is the manifest block for a unit's overrides: the task, the
// site, the mode, the reason, and the hash of the text sent.
type aiOverrideDecl struct {
	AITaskOverrides []declaredAIOverride `json:"ai_task_overrides,omitempty"`
}

// declaredAIOverride is one override as the manifest carries it: what an
// operator needs to see, with the hash that names the text in force.
type declaredAIOverride struct {
	Task   string `json:"task"`
	Site   string `json:"site"`
	Mode   string `json:"mode"`
	Reason string `json:"reason"`
	Hash   string `json:"hash"`
}

// declaredAIOverrides is the block for one unit, empty when it overrides none.
func declaredAIOverrides(decls []extension.AITaskOverride, unit string) aiOverrideDecl {
	var out aiOverrideDecl
	for _, d := range decls {
		if string(d.Unit) == unit {
			out.AITaskOverrides = append(out.AITaskOverrides,
				declaredAIOverride{Task: d.Task, Site: d.Site, Mode: d.Mode, Reason: d.Reason, Hash: d.ContentHash()})
		}
	}
	return out
}

// writeAITaskOverrideLiterals emits AITaskOverrides() beside AITasks().
func writeAITaskOverrideLiterals(b *strings.Builder, decls []extension.AITaskOverride) {
	if len(decls) == 0 {
		b.WriteString("\treturn nil\n}\n")
		return
	}
	b.WriteString("\treturn []extension.AITaskOverride{\n")
	for _, d := range decls {
		b.WriteString("\t\t{\n")
		field := func(name, value string) { fmt.Fprintf(b, "\t\t\t%s: %q,\n", name, value) }
		field("Unit", string(d.Unit))
		field("Task", d.Task)
		field("Site", d.Site)
		field("Mode", d.Mode)
		field("System", d.System)
		field("AnswerSchema", d.AnswerSchema)
		field("Reason", d.Reason)
		b.WriteString("\t\t},\n")
	}
	b.WriteString("\t}\n}\n")
}
