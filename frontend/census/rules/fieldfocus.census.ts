// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Forced-colors mode drops box-shadow and paints every border in one color,
// so a text field shows focus there only by an outline. A field that turns its
// outline off gets one from the ring tokens, on its own focus or its frame's.

import {
  alternativesOf,
  chain,
  declaredValues,
  joined,
  selectorList,
  specificity,
  subjectOf,
} from "../../scripts/lib/css-rules";
import { rulesIn } from "../../src/testing/css";
import { type CensusFile, type CensusRule, isAppSheet } from "../tree";
import {
  fieldCorpus,
  fieldPainter,
  fieldsOf,
  loose,
  runsEndingAt,
} from "./fieldedge.census";

const RING = /^var\(--focus-ring(?:-forced)?\)$/;
const FOCUS = /:focus(?:-visible|-within)?(?![\w-])/;
const NEGATED = /:not\((?:[^()]|\([^()]*\))*\)/g;
// What a focus rule adds to the box it lights, taken off to name that box.
const STATE = /:not\(:focus[\w-]*\)|:focus[\w-]*|::[\w-]+|:(?:before|after)\b/g;
const FORCED = /forced-colors\s*:\s*active/;
// A frame lit by the focus of a box inside it.
const LIT_FROM_WITHIN = /:focus-within|:has\([^)]*:focus/;

type Placed = {
  rel: string;
  line: number;
  alternative: string;
  /** The box the rule paints, its focus and pseudo-elements taken off. */
  box: string;
  conditions: readonly string[];
};

const valuesOf = (body: string, property: string) =>
  declaredValues(body, property).map((value) =>
    value.replace(/\s*!important$/, ""),
  );

const turnsOutlineOff = (body: string) =>
  valuesOf(body, "outline").some((value) =>
    /^(?:none|0(?:px)?)$/.test(value),
  ) ||
  valuesOf(body, "outline-style").some((value) =>
    /^(?:none|hidden)$/.test(value),
  ) ||
  valuesOf(body, "outline-width").some((value) => /^0(?:px)?$/.test(value));

const drawsRing = (body: string, alternative: string) =>
  valuesOf(body, "outline").some((value) => RING.test(value)) &&
  FOCUS.test(subjectOf(alternative).replace(NEGATED, ""));

function boxOf(alternative: string): string {
  const { compounds, combinators } = chain(alternative.replace(STATE, ""));
  return compounds.length === 0 ? "*" : joined({ compounds, combinators });
}

// The runs naming a box the field sits inside. They stop at a `+` or `~`,
// which names a box beside the field rather than round it.
function framesOf(box: string): string[] {
  const { compounds, combinators } = chain(box);
  const out: string[] = [];
  for (let at = compounds.length - 2; at >= 0; at -= 1) {
    if (![" ", ">"].includes(combinators[at])) break;
    out.push(...runsEndingAt(box, at));
  }
  return out;
}

// A ring for the field's own box has to win the cascade over the rule that
// turns it off. Across two sheets a tie falls to bundle order, which is no promise.
const outranks = (ring: Placed, off: Placed) => {
  const ringWeight = specificity(ring.alternative);
  const offWeight = specificity(off.alternative);
  return (
    ringWeight > offWeight ||
    (ringWeight === offWeight && ring.rel === off.rel && ring.line > off.line)
  );
};

function answers(ring: Placed, off: Placed): boolean {
  if (
    !ring.conditions.every(
      (at) => FORCED.test(at) || off.conditions.includes(at),
    )
  ) {
    return false;
  }
  const named = (runs: readonly string[]) =>
    runs.some((run) => run === ring.box || loose(run) === ring.box);
  const own = runsEndingAt(off.box, chain(off.box).compounds.length - 1);
  return (
    (named(own) && outranks(ring, off)) ||
    (LIT_FROM_WITHIN.test(subjectOf(ring.alternative)) &&
      named(framesOf(off.box)))
  );
}

function placed(sheets: readonly CensusFile[]) {
  const offs: Placed[] = [];
  const rings: Placed[] = [];
  for (const sheet of sheets) {
    for (const rule of rulesIn(sheet.text)) {
      for (const alternative of selectorList(rule.selector).flatMap(
        alternativesOf,
      )) {
        const at = {
          rel: sheet.rel,
          line: rule.line,
          alternative,
          box: boxOf(alternative),
          conditions: rule.conditions,
        };
        if (turnsOutlineOff(rule.body)) offs.push(at);
        if (drawsRing(rule.body, alternative)) rings.push(at);
      }
    }
  }
  return { offs, rings };
}

const fieldsTurnedOff = (corpus: readonly CensusFile[]) => {
  const { offs, rings } = placed(corpus.filter(isAppSheet));
  const paintsField = fieldPainter(fieldsOf(corpus));
  return { offs: offs.filter((off) => paintsField(off.alternative)), rings };
};

export const rule: CensusRule = {
  name: "fieldfocus",
  corpus: fieldCorpus,
  floors: (corpus) =>
    fieldsTurnedOff(corpus).offs.length >= 5
      ? []
      : ["fewer than 5 text fields that turn their outline off were read"],
  across: (corpus) => {
    const { offs, rings } = fieldsTurnedOff(corpus);
    return offs
      .filter((off) => !rings.some((ring) => answers(ring, off)))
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
