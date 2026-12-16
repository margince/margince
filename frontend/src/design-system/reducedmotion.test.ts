// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { type CssRule, rulesIn, withoutComments } from "../testing/css";

const SRC = join(__dirname, "..");

/**
 * Sheets whose motion never starts under reduced motion for a reason this test
 * cannot read off the CSS, with that reason. Keyed by path under src.
 */
const WAIVED_SHEETS: Readonly<Record<string, string>> = {
  "features/onboarding/onboarding-build-scene.css":
    "the component renders nothing under reduced motion, so no animation starts",
};

/** A rule behind this attribute only applies when usePrefersReducedMotion said so. */
const SCRIPT_GATED = '[data-motion="in"]';

function stylesheets(dir: string): string[] {
  return readdirSync(dir, { recursive: true, encoding: "utf8" })
    .filter((name) => name.endsWith(".css"))
    .map((name) => join(dir, name))
    .sort();
}

function declared(body: string, property: string): string[] {
  const found = body.matchAll(
    new RegExp(`(?:^|[;\\s])${property}\\s*:\\s*([^;]+)`, "g"),
  );
  return [...found].map((match) => match[1].trim());
}

function keyframeProperties(css: string, name: string): string[] {
  const start = css.search(new RegExp(`@keyframes\\s+${name}\\s*\\{`));
  if (start < 0) return ["?"];
  let depth = 0;
  let from = css.indexOf("{", start);
  const props: string[] = [];
  for (let i = from; i < css.length; i++) {
    if (css[i] === "{") {
      depth++;
      from = i + 1;
    } else if (css[i] === "}") {
      if (depth === 2) {
        for (const line of css.slice(from, i).split(";")) {
          const prop = line.split(":")[0]?.trim();
          if (prop) props.push(prop);
        }
      }
      depth--;
      if (depth === 0) break;
    }
  }
  return props;
}

/** Splits a value at top-level commas, so `cubic-bezier(a, b)` stays whole. */
function topLevelList(value: string): string[] {
  const parts: string[] = [];
  let depth = 0;
  let current = "";
  for (const char of value) {
    if (char === "(") depth++;
    if (char === ")") depth--;
    if (char === "," && depth === 0) {
      parts.push(current.trim());
      current = "";
    } else {
      current += char;
    }
  }
  return [...parts, current.trim()].filter(Boolean);
}

/** What the rule starts beyond a fade: movement or a colour change. */
function motionKinds(
  rule: CssRule,
  css: string,
): ("transition" | "animation")[] {
  const kinds: ("transition" | "animation")[] = [];
  for (const value of declared(rule.body, "transition")) {
    for (const item of topLevelList(value)) {
      const property = item.split(/\s+/)[0];
      if (property !== "none" && property !== "opacity")
        kinds.push("transition");
    }
  }
  for (const value of declared(rule.body, "animation")) {
    for (const item of topLevelList(value)) {
      const name = item
        .split(/\s+/)
        .find((word) => /^[a-z][\w-]*$/i.test(word) && !KEYWORDS.has(word));
      if (!name || name === "none") continue;
      if (keyframeProperties(css, name).some((p) => p !== "opacity")) {
        kinds.push("animation");
      }
    }
  }
  return kinds;
}

const KEYWORDS = new Set([
  "infinite",
  "alternate",
  "alternate-reverse",
  "reverse",
  "normal",
  "forwards",
  "backwards",
  "both",
  "paused",
  "running",
  "linear",
  "ease",
  "ease-in",
  "ease-out",
  "ease-in-out",
  "step-start",
  "step-end",
]);

const isReduce = (rule: CssRule) =>
  rule.conditions.some((c) => /prefers-reduced-motion:\s*reduce/.test(c));
const isNoPreference = (rule: CssRule) =>
  rule.conditions.some((c) =>
    /prefers-reduced-motion:\s*no-preference/.test(c),
  );

/** One entry per alternative, with `:is(a, b)` spelled out as two selectors. */
function expandIs(selector: string): string[] {
  const match = /^(.*?):is\(([^()]*)\)(.*)$/.exec(selector);
  if (!match) return [selector];
  return topLevelList(match[2]).flatMap((option) =>
    expandIs(`${match[1]}${option}${match[3]}`),
  );
}

function selectorsOf(rule: CssRule): string[] {
  return topLevelList(rule.selector).flatMap((part) =>
    expandIs(part.replace(/\s+/g, " ")),
  );
}

/** The moving rules of one sheet that nothing under reduce switches off. */
function unguarded(
  css: string,
): { selector: string; line: number; kinds: string }[] {
  const rules = rulesIn(css);
  const guarded = new Set(
    rules
      .filter(isReduce)
      .filter((rule) => motionKinds(rule, withoutComments(css)).length === 0)
      .flatMap(selectorsOf),
  );
  const out: { selector: string; line: number; kinds: string }[] = [];
  for (const rule of rules) {
    if (isReduce(rule) || isNoPreference(rule)) continue;
    if (rule.selector.includes(SCRIPT_GATED)) continue;
    const kinds = [...new Set(motionKinds(rule, withoutComments(css)))].join(
      "+",
    );
    if (!kinds) continue;
    for (const selector of selectorsOf(rule)) {
      if (!guarded.has(selector))
        out.push({ selector, line: rule.line, kinds });
    }
  }
  return out;
}

describe("reduced motion", () => {
  it("is switched off, in the owning stylesheet, for every rule that moves", () => {
    const sheets = stylesheets(SRC);
    expect(sheets.length).toBeGreaterThan(100);
    const missing = sheets.flatMap((path) => {
      const name = path.slice(SRC.length + 1);
      if (name in WAIVED_SHEETS) return [];
      return unguarded(readFileSync(path, "utf8")).map(
        ({ selector, line, kinds }) => `${name}:${line} ${kinds} ${selector}`,
      );
    });
    expect(
      missing,
      "a transition or animation of more than opacity runs under prefers-reduced-motion: add a reduce block with `transition: none` or `animation: none` in the same file",
    ).toEqual([]);
  });

  it("waives only sheets that still move something", () => {
    const stale = Object.keys(WAIVED_SHEETS).filter(
      (name) => unguarded(readFileSync(join(SRC, name), "utf8")).length === 0,
    );
    expect(stale).toEqual([]);
  });
});
