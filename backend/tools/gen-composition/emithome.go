// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

// What Home's declarations add to the SPA's composed registries, split out of
// emitfrontend.go and emitscreens.go so those files stay under the length cap.

import (
	"fmt"
	"strings"

	"github.com/margince/margince/backend/pkg/extension"
)

// frontendHomeTypes is the TypeScript the descriptors above carry for Home.
const frontendHomeTypes = `/**
 * One change a unit declares to the core's Home layout. The strings are plain
 * here; lib/extensionhome.ts narrows them to the sections the core draws.
 */
export type ExtensionHomeChangeDescriptor = {
  readonly action: "hide" | "move" | "add";
  readonly section?: string;
  readonly after?: string;
  readonly export?: string;
  readonly object?: string;
  readonly reason: string;
};

/** A unit's tailoring of Home: layout changes, or one whole replacement. */
export type ExtensionHomeDescriptor = {
  readonly changes?: readonly ExtensionHomeChangeDescriptor[];
  readonly replace?: {
    readonly export: string;
    readonly object: string;
    readonly reason: string;
  };
};

`

// frontendHomeSections is extension.HomeSections() as the SPA reads it, so a
// section added in Go reaches the layout and its copy keys through one list.
func frontendHomeSections() string {
	var b strings.Builder
	b.WriteString("/** The sections the core draws on Home: extension.HomeSections(). */\nexport const EXTENSION_HOME_SECTIONS = [\n")
	for _, section := range extension.HomeSections() {
		fmt.Fprintf(&b, "  %s,\n", tsString(string(section)))
	}
	b.WriteString("] as const;\n\nexport type ExtensionHomeSection = (typeof EXTENSION_HOME_SECTIONS)[number];\n\n")
	return b.String()
}

// writeHomeDescriptor writes a unit's `home` field of the registry.
func writeHomeDescriptor(b *strings.Builder, h declaredHome) {
	b.WriteString("    home: {\n")
	if len(h.Changes) > 0 {
		b.WriteString("      changes: [\n")
		for _, c := range h.Changes {
			fmt.Fprintf(b, "        {\n          action: %s,\n", tsString(c.Action))
			for _, f := range []struct{ key, value string }{
				{"section", c.Section}, {"after", c.After}, {"export", c.Export}, {"object", c.Object},
			} {
				if f.value != "" {
					fmt.Fprintf(b, "          %s: %s,\n", f.key, tsString(f.value))
				}
			}
			fmt.Fprintf(b, "          reason: %s,\n        },\n", tsString(c.Reason))
		}
		b.WriteString("      ],\n")
	}
	if r := h.Replace; r != nil {
		fmt.Fprintf(b, "      replace: {\n        export: %s,\n        object: %s,\n        reason: %s,\n      },\n",
			tsString(r.Export), tsString(r.Object), tsString(r.Reason))
	}
	b.WriteString("    },\n")
}

// homeImports names the exports a unit's Home draws, as import specifiers and
// as the entries of that unit's row of extensionHomes.
func homeImports(unit string, h declaredHome) (named []string, entries string) {
	var b strings.Builder
	for _, export := range homeExports(&h) {
		local := unitCamel(unit) + "__home__" + export
		named = append(named, export+" as "+local)
		fmt.Fprintf(&b, "    %s: %s,\n", tsString(export), local)
	}
	return named, b.String()
}
