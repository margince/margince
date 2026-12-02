// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Forced-colors mode drops box-shadow and paints every border in one color,
// so a text field shows focus there only by an outline. A field that turns its
// outline off gets one from the ring tokens, on its own focus or its frame's.

import {
  alternativesOf,
  type Chain,
  chain,
  classesOf,
  selectorList,
  specificity,
  splitTopLevel,
  subjectOf,
  tokensOf,
} from "../../scripts/lib/css-rules";
import { rulesIn } from "../../src/testing/css";
import { type CensusFile, type CensusRule, isAppSheet } from "../tree";
import { fieldCorpus, fieldPainter, fieldsOf } from "./fieldedge.census";

const FOCUS = /:focus(?:-visible|-within)?(?![\w-])/;
const NEGATED = /:not\((?:[^()]|\([^()]*\))*\)/g;
const HAS = /:has\(((?:[^()]|\([^()]*\))*)\)/g;
const FOCUS_ALONE = /^\s*:focus(?:-visible|-within)?\s*$/;
// What a focus rule adds to the box it lights, taken off to name that box. A
// disabled box takes no focus, so a ring that leaves it out still lights the box.
const STATE =
  /:not\(:focus[\w-]*\)|:not\(\s*(?::disabled|\[disabled\])\s*\)|:focus[\w-]*|::[\w-]+|:(?:before|after)\b/g;
// `:enabled` matches only these; a contenteditable box is never enabled.
const ENABLES = new Set(["input", "textarea", "select", "button"]);
// Only the bare query: `not`, `or`, a list or a second feature narrows or flips it.
const FORCED_ONLY = /^@media\s*\(\s*forced-colors\s*:\s*active\s*\)$/i;
// Outline's initial style is none. A revert rolls back to the platform or an
// earlier layer, whose outline this rule cannot see.
const RESET = /^(?:initial|unset)$/;
const REVERT = /^revert(?:-layer)?$/;
const STYLES =
  /^(?:none|auto|solid|dashed|dotted|double|groove|ridge|inset|outset)$/;
const DRAWN = /^(?:auto|solid|dashed|dotted|double|groove|ridge|inset|outset)$/;
const ZERO = /^[+-]?(?:0+(?:\.0*)?|\.0+)[a-z]*$/;
const RING_TOKEN = /^var\(\s*--focus-ring(?:-forced)?\s*(?:,.*)?\)$/;
const IMPORTANT = /!\s*important\s*$/i;
// `:root` is the document's own box, which is never a text field.
const NAMES_A_BOX = /^(?:[.#[a-zA-Z]|:root$)/;

/** One outline longhand a rule leaves, and whether it was set `!important`. */
type Longhand = { value: string; important: boolean };
/** The outline a rule leaves, read from its declarations in order. */
type Outline = { style?: Longhand; width?: Longhand };

type Placed = {
  rel: string;
  line: number;
  alternative: string;
  /** The box the rule paints, its focus, its focus `:has()` and pseudo-elements taken off. */
  box: Chain;
  conditions: readonly string[];
  outline: Outline;
  /** Lit while focus is anywhere inside it. */
  within: boolean;
  /** The box a focus `:has()` waits on, when the ring is lit by one. */
  target?: string;
};

type Drawn = { style?: string; width?: string };

// A shorthand resets the style and width it leaves out. A style a variable may
// hold is unknown, so it neither turns the outline off nor draws one.
function shorthand(value: string): Drawn {
  if (RESET.test(value)) return { style: "none", width: "medium" };
  if (REVERT.test(value)) return { style: "?", width: "?" };
  if (RING_TOKEN.test(value)) return { style: "solid", width: "2px" };
  const tokens = splitTopLevel(value, " ");
  const style = tokens.find((token) => STYLES.test(token));
  return {
    style: style ?? (value.includes("var(") ? "?" : "none"),
    width:
      tokens.find((token) => /^[\d.+-]|^(?:thin|medium|thick)$/.test(token)) ??
      "medium",
  };
}

function declared(property: string, value: string): Drawn | undefined {
  // `hidden` is a border style outline does not take, so the browser drops it.
  if (splitTopLevel(value, " ").includes("hidden")) return undefined;
  const rolled = REVERT.test(value) ? "?" : undefined;
  const reset = RESET.test(value);
  if (property === "outline") return shorthand(value);
  if (property === "outline-style") {
    return { style: rolled ?? (reset ? "none" : value) };
  }
  if (property === "outline-width") {
    return { width: rolled ?? (reset ? "medium" : value) };
  }
  if (property !== "all" || !(rolled || reset)) return undefined;
  return { style: rolled ?? "none", width: rolled ?? "medium" };
}

// Within one rule an important longhand holds against a later normal one.
const kept = (
  before: Longhand | undefined,
  value: string | undefined,
  important: boolean,
) =>
  value === undefined || (before?.important && !important)
    ? before
    : { value, important };

function outlineOf(body: string): Outline | undefined {
  let outline: Outline | undefined;
  for (const declaration of splitTopLevel(body, ";")) {
    const at = declaration.indexOf(":");
    if (at < 0) continue;
    const raw = declaration.slice(at + 1).trim();
    const set = declared(
      declaration.slice(0, at).trim().toLowerCase(),
      raw.replace(IMPORTANT, "").trim().toLowerCase(),
    );
    if (set === undefined) continue;
    const important = IMPORTANT.test(raw);
    outline = {
      style: kept(outline?.style, set.style, important),
      width: kept(outline?.width, set.width, important),
    };
  }
  return outline;
}

const zeroWide = ({ width }: Outline) =>
  width !== undefined && ZERO.test(width.value);
const styledOff = ({ style }: Outline) => style?.value === "none";
const turnsOff = (outline: Outline) => styledOff(outline) || zeroWide(outline);
const draws = (outline: Outline) =>
  outline.style !== undefined &&
  DRAWN.test(outline.style.value) &&
  !zeroWide(outline);

const FOCUS_WITHIN_ALONE = /^\s*:focus-within\s*$/;

// A `:not()` argument leaves a focus out when it is that focus alone, or an
// `:is()` or `:where()` that lists one.
const excludes =
  (focus: RegExp) =>
  (arg: string): boolean => {
    if (focus.test(arg)) return true;
    const [only, ...rest] = tokensOf(arg.trim());
    const list = only?.pseudo;
    return (
      rest.length === 0 &&
      (list?.name === "is" || list?.name === "where") &&
      list.args.some(excludes(focus))
    );
  };

const negatedIn = (compound: string) =>
  tokensOf(compound).flatMap(({ pseudo }) =>
    pseudo?.name === "not" ? pseudo.args : [],
  );

// A rule scoped to the box while unfocused leaves its focus free: a `:not()`
// that lists its focus, or an ancestor's that lists `:focus-within`. A compound
// before a descendant or child step is an ancestor, even past a sibling step.
function unfocusedOnly(alternative: string): boolean {
  const { compounds, combinators } = chain(alternative);
  const last = compounds.length - 1;
  if (negatedIn(compounds[last] ?? "").some(excludes(FOCUS_ALONE))) return true;
  return compounds
    .slice(0, last)
    .some(
      (compound, at) =>
        [" ", ">"].includes(combinators[at] ?? "") &&
        negatedIn(compound).some(excludes(FOCUS_WITHIN_ALONE)),
    );
}

const simples = (compound: string) =>
  tokensOf(compound)
    .map((token) => token.text.trim())
    .filter((text) => text !== "" && text !== "*");

type Covers = (general: string, specific: string) => boolean;

// A compound matches every box that carries all its simple selectors. A field
// class stands in for the elements the markup writes it on as a field.
const coversWith =
  (tags: ReadonlyMap<string, ReadonlySet<string>>): Covers =>
  (general, specific) => {
    const own = simples(specific);
    const typed = own.some((text) => /^[a-zA-Z]/.test(text));
    const written = [...classesOf(specific)].flatMap((name) => [
      ...(tags.get(name) ?? []),
    ]);
    const elements = typed
      ? own.filter((text) => /^[a-zA-Z]/.test(text))
      : written;
    const enabled =
      elements.length > 0 &&
      elements.every((tag) => ENABLES.has(tag.toLowerCase()));
    return simples(general).every(
      (text) =>
        own.includes(text) ||
        (text === ":enabled" && enabled) ||
        (!typed &&
          /^[a-zA-Z]/.test(text) &&
          written.includes(text.toLowerCase())),
    );
  };

// Where a ring compound one step left of off compound `at` may sit. A
// descendant step may skip ancestors; a child or sibling step may not.
function leftOf(combinator: string, off: Chain, at: number): number[] {
  if (combinator !== " ") {
    return at > 0 && off.combinators[at - 1] === combinator ? [at - 1] : [];
  }
  const out: number[] = [];
  for (let index = at - 1; index >= 0; index -= 1) {
    if (![" ", ">"].includes(off.combinators[index])) break;
    out.push(index);
  }
  return out;
}

// Whether ring compounds up to `step` match off compounds up to `at`, trying
// every place a descendant step may land.
function matchesFrom(
  ring: Chain,
  off: Chain,
  step: number,
  at: number,
  covers: Covers,
): boolean {
  if (!covers(ring.compounds[step], off.compounds[at])) return false;
  if (step === 0) return true;
  return leftOf(ring.combinators[step - 1], off, at).some((index) =>
    matchesFrom(ring, off, step - 1, index, covers),
  );
}

// Whether `ring` matches the box at compound `end` of `off`.
const matches = (ring: Chain, off: Chain, end: number, covers: Covers) =>
  matchesFrom(ring, off, ring.compounds.length - 1, end, covers);

// The compounds that hold the field: every one up to a `+` or `~`, which names
// a box beside the field rather than round it.
function holders(off: Chain): number[] {
  const out: number[] = [];
  for (let at = off.compounds.length - 2; at >= 0; at -= 1) {
    if (![" ", ">"].includes(off.combinators[at])) break;
    out.push(at);
  }
  return out;
}

// A ring on the field's own box must win each longhand the off rule turns off.
// Importance decides first. Across two sheets a tie is bundle order: no promise.
function outranks(ring: Placed, off: Placed): boolean {
  const ringWeight = specificity(ring.alternative);
  const offWeight = specificity(off.alternative);
  const later =
    ringWeight > offWeight ||
    (ringWeight === offWeight && ring.rel === off.rel && ring.line > off.line);
  const wins = (mine: Longhand | undefined, theirs: Longhand) =>
    mine !== undefined &&
    (mine.important === theirs.important ? later : mine.important);
  const { style, width } = off.outline;
  return (
    (!styledOff(off.outline) ||
      (style !== undefined && wins(ring.outline.style, style))) &&
    (!zeroWide(off.outline) ||
      (width !== undefined && wins(ring.outline.width, width)))
  );
}

function answers(ring: Placed, off: Placed, covers: Covers): boolean {
  const applies = ring.conditions.every(
    (at) => FORCED_ONLY.test(at) || off.conditions.includes(at),
  );
  if (!applies) return false;
  const last = off.box.compounds.length - 1;
  if (
    !ring.target &&
    matches(ring.box, off.box, last, covers) &&
    outranks(ring, off)
  ) {
    return true;
  }
  const lit =
    ring.within ||
    (ring.target !== undefined && covers(ring.target, off.box.compounds[last]));
  return (
    lit && holders(off.box).some((at) => matches(ring.box, off.box, at, covers))
  );
}

// The box a rule paints, and what in a focus `:has()` it waits on.
function boxOf(alternative: string): Pick<Placed, "box" | "target"> {
  let target: string | undefined;
  const bare = alternative.replace(HAS, (whole, inner: string) => {
    if (!FOCUS.test(inner)) return whole;
    const focused = selectorList(inner).find((one) => FOCUS.test(one)) ?? inner;
    target = subjectOf(focused.replace(/^\s*[>+~]\s*/, "")).replace(STATE, "");
    return "";
  });
  const box = chain(bare.replace(STATE, "").trim() || "*");
  return { box, target };
}

function placedRules(sheets: readonly CensusFile[]) {
  const offs: Placed[] = [];
  const rings: Placed[] = [];
  for (const sheet of sheets) {
    for (const rule of rulesIn(sheet.text)) {
      const outline = outlineOf(rule.body);
      if (outline === undefined) continue;
      for (const alternative of selectorList(rule.selector).flatMap(
        alternativesOf,
      )) {
        const subject = subjectOf(alternative).replace(NEGATED, "");
        const at: Placed = {
          rel: sheet.rel,
          line: rule.line,
          alternative,
          ...boxOf(alternative),
          conditions: rule.conditions,
          outline,
          within: /:focus-within/.test(subject),
        };
        const whileFocused = !unfocusedOnly(alternative);
        if (turnsOff(outline) && whileFocused) offs.push(at);
        if (draws(outline) && (FOCUS.test(subject) || at.target))
          rings.push(at);
      }
    }
  }
  return { offs, rings };
}

// A subject with no class, id, attribute or element paints every box, fields too.
const paintsAnyBox = (alternative: string) =>
  !simples(subjectOf(alternative).replace(NEGATED, "").replace(STATE, "")).some(
    (text) => NAMES_A_BOX.test(text),
  );

const fieldsTurnedOff = (corpus: readonly CensusFile[]) => {
  const { offs, rings } = placedRules(corpus.filter(isAppSheet));
  const fields = fieldsOf(corpus);
  const paintsField = fieldPainter(fields);
  return {
    offs: offs.filter(
      (off) => paintsField(off.alternative) || paintsAnyBox(off.alternative),
    ),
    rings,
    covers: coversWith(fields.tags),
  };
};

export const rule: CensusRule = {
  name: "fieldfocus",
  corpus: fieldCorpus,
  floors: (corpus) =>
    fieldsTurnedOff(corpus).offs.length >= 5
      ? []
      : ["fewer than 5 text fields that turn their outline off were read"],
  across: (corpus) => {
    const { offs, rings, covers } = fieldsTurnedOff(corpus);
    return offs
      .filter((off) => !rings.some((ring) => answers(ring, off, covers)))
      .map(
        (off) =>
          `${off.rel}:${off.line}: \`${off.alternative}\` turns a text field's outline off and nothing draws one on its focus`,
      );
  },
  advice:
    "forced-colors mode drops box-shadow, so a field's glow is no focus there. " +
    "Give the field's own focus rule `outline: var(--focus-ring-forced)`, which " +
    "is invisible in the themes and repainted there. Where a frame draws the " +
    "field, give the frame's `:focus-within` that outline, and name the frame " +
    "in the selector that turns the field's off.",
};
