// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A transition or animation of more than opacity runs under
// `prefers-reduced-motion` unless the same stylesheet switches it off there.
// The reader of a page, and the axe pass in the browser specs, both see a
// background still fading or a panel still sliding when it should have landed.

import { type CssRule, rulesIn, withoutComments } from "../../src/testing/css";
import type { CensusFile, CensusRule } from "../tree";

/**
 * Sheets whose motion never starts under reduced motion for a reason this rule
 * cannot read off the CSS, with that reason. Keyed by path from frontend/.
 */
const WAIVED_SHEETS: Readonly<Record<string, string>> = {
  "src/features/onboarding/onboarding-build-scene.css":
    "the component renders nothing under reduced motion, so no animation starts",
};

/** A rule behind this attribute only applies when usePrefersReducedMotion said so. */
const SCRIPT_GATED = '[data-motion="in"]';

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
export function unguarded(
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

export const rule: CensusRule = {
  name: "reduced-motion",
  corpus: (tree) =>
    tree.files.filter(
      (file) =>
        (file.area === "src" || file.area === "extensions") &&
        file.rel.endsWith(".css"),
    ),
  floors: (corpus) => [
    ...(corpus.length > 100 ? [] : ["fewer than 100 stylesheets were read"]),
    ...Object.keys(WAIVED_SHEETS)
      .filter((rel) => !corpus.some((file) => file.rel === rel))
      .map((rel) => `${rel} is waived but was not read`),
    ...corpus
      .filter(
        (file) =>
          file.rel in WAIVED_SHEETS && unguarded(file.text).length === 0,
      )
      .map((file) => `${file.rel} is waived but moves nothing`),
  ],
  across: (corpus: readonly CensusFile[]) =>
    corpus
      .filter((file) => !(file.rel in WAIVED_SHEETS))
      .flatMap((file) =>
        unguarded(file.text).map(
          ({ selector, line, kinds }) =>
            `${file.rel}:${line} ${kinds} ${selector}`,
        ),
      ),
  advice:
    "A transition or animation of more than opacity runs under prefers-reduced-motion. " +
    "Add `@media (prefers-reduced-motion: reduce) { <selector> { transition: none; } }` " +
    "(or `animation: none`) to the same stylesheet, after the rule it switches off.",
};
