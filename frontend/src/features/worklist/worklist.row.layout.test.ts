// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

// happy-dom lays nothing out, so the rule is read off the sheet that holds it.
const here = dirname(fileURLToPath(import.meta.url));
const sheet = (name: string) => readFileSync(join(here, name), "utf8");

describe("the captions of a lead row on the Brief", () => {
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
});
