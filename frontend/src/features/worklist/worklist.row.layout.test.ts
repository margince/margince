// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

// happy-dom lays nothing out, so the row's two width rules are read off the
// sheets that hold them.
const here = dirname(fileURLToPath(import.meta.url));
const sheet = (name: string) => readFileSync(join(here, name), "utf8");

// The container width from which a sheet stands the verbs beside the work.
function verbsBesideFrom(css: string): string[] {
  const widths: string[] = [];
  for (const block of css.matchAll(
    /@container \(min-width: ([\d.]+rem)\) \{([\s\S]*?)\n\}/g,
  )) {
    if (/\.worklist-row-acts\s*\{[^}]*grid-column:\s*[234];/.test(block[2])) {
      widths.push(block[1]);
    }
  }
  return widths;
}

describe("a row's verbs leave the title its width", () => {
  // The drawer's rows are one line of work and its answer, so they stand the
  // verbs beside sooner than the page does, never later.
  it("stand beside the work in the drawer no later than on the queue page", () => {
    const page = verbsBesideFrom(sheet("worklist.row.css"));
    const drawer = verbsBesideFrom(sheet("worklist.embedded.css"));
    expect(page).toHaveLength(1);
    expect(drawer).toHaveLength(1);
    expect(Number.parseFloat(drawer[0] ?? "")).toBeLessThanOrEqual(
      Number.parseFloat(page[0] ?? ""),
    );
  });

  // The Brief hides some captions, which still count as siblings; its dot rule
  // must skip the captions its hide rule hides, and no others.
  it("puts no dot before a caption the Brief hides", () => {
    const css = sheet("../brief/brief.feed.css");
    const hidden = [
      ...(
        /((?:\.brief-triage-lead [^,{]+,\s*)+[^,{]+)\{\s*display: none;/.exec(
          css,
        )?.[1] ?? ""
      ).matchAll(/\.(worklist-row-(?:about|when|host|facts))\b/g),
    ].map((m) => m[1]);
    const skipped = /:not\(([^)]*)\):has\(\s*~ :not\(([^)]*)\)/.exec(css);
    const names = (list = "") =>
      list.split(",").map((part) => part.trim().replace(/^\./, ""));
    expect(hidden.length).toBeGreaterThan(0);
    expect(new Set(names(skipped?.[1]))).toEqual(new Set(hidden));
    expect(new Set(names(skipped?.[2]))).toEqual(new Set(hidden));
  });

  it("never opens a wrapped caption line on its separator", () => {
    const css = sheet("worklist.row.css");
    expect(css).not.toMatch(/\.worklist-row-facts-line > \* \+ \*::before/);
    expect(css).toMatch(
      /\.worklist-row-facts-line > :has\(\+ \*\)::after\s*\{\s*content: "·" \/ "";/,
    );
  });
});
