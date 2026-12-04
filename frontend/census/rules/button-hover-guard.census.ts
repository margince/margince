// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Every hover on a button skips a disabled and a refused one itself. Several
// contextual hovers outrank the waiting fade, so a hover that does not skip
// both refusals repaints a button the user cannot press.
//
// Each folder of src/ has a floor of hovers found, so a scan that stops
// finding them fails instead of passing on fewer.

import {
  compounds,
  functionCall,
  rulesOfText,
} from "../../scripts/lib/css-rules";
import { stable } from "../../src/format/collate";
import type { CensusFile, CensusRule } from "../tree";

// The hovers on a button each folder of src/ holds, `.` being the sheets
// directly in src/.
export const HOVERS_ON_A_BUTTON: Readonly<Record<string, number>> = {
  ".": 0,
  app: 12,
  components: 3,
  "design-system": 60,
  features: 31,
  "mcp-apps": 1,
  offline: 0,
};

// The controls drawn with no fill, so neither a face nor a screen names them.
const UNFILLED = ["iconbtn", "link-button", "cell-link"];

const GUARD =
  /:not\((?=[^)]*:disabled\b)(?=[^)]*\[aria-disabled="true"\])[^)]*\)/;

const isSheet = (file: CensusFile) => file.rel.endsWith(".css");

/** A compound with every `:name(…)` call of the given names taken out. */
function withoutCalls(compound: string, names: readonly string[]) {
  let out = "";
  for (let at = 0; at < compound.length; ) {
    const call =
      compound[at] === ":" ? functionCall(compound.slice(at + 1)) : undefined;
    if (call && names.includes(call.name.toLowerCase())) {
      at += 1 + call.end;
    } else {
      out += compound[at];
      at += 1;
    }
  }
  return out;
}

/** Whether a hover skips both refusals. A `:has()` names another element, so
 * a guard inside one guards nothing. */
const isGuarded = (compound: string) =>
  GUARD.test(withoutCalls(compound, ["has"]));

/** The folder of src/ a file sits in, `.` for one directly in src/. */
export const folderOf = (file: CensusFile): string => {
  const parts = file.rel.split("/");
  return parts.length > 2 ? parts[1] : ".";
};

/**
 * The classes that draw a button. A design-system class whose own rule sets
 * `--btnFill` is a face; a class a screen hands `Button`, a `<button>` or a
 * view's `el("button")` rides on one.
 */
export function buttonClasses(corpus: readonly CensusFile[]): Set<string> {
  const faces = corpus
    .filter((file) => isSheet(file) && folderOf(file) === "design-system")
    .flatMap((file) => rulesOfText(file.rel, file.text))
    .filter(
      ({ selector, body }) =>
        /^\.[\w-]+$/.test(selector) && body.includes("--btnFill:"),
    )
    .map(({ selector }) => selector.slice(1));
  const onButton = corpus
    .filter((file) => !isSheet(file))
    .flatMap((file) => [
      ...file.text.matchAll(
        /<[Bb]utton\b(?:[^>]|=>)*?\bclassName="([^"]+)"|\bel\("button",\s*"([^"]+)"/g,
      ),
    ])
    .flatMap(([, onComponent, onElement]) =>
      (onComponent ?? onElement).split(/\s+/),
    );
  return new Set([...faces, ...onButton, ...UNFILLED]);
}

// A `:not()` names what a compound skips and a `:has()` another element, so
// neither makes the compound a hover on a button. The `button` type selector
// counts: it paints a disabled or refused `<button>` as readily as a class.
export function hoversAButton(
  compound: string,
  buttons: ReadonlySet<string>,
): boolean {
  const positive = withoutCalls(compound, ["not", "has"]);
  const classes = [...positive.matchAll(/\.([\w-]+)/g)].map(([, name]) => name);
  return (
    /:hover\b/.test(positive) &&
    (/(?:^|[(,\s])button(?![\w-])/.test(positive) ||
      classes.some((name) => buttons.has(name)))
  );
}

type Hover = { folder: string; rel: string; compound: string };

/** Every compound in a sheet that hovers a button, with where it is. */
export function buttonHovers(corpus: readonly CensusFile[]): Hover[] {
  const buttons = buttonClasses(corpus);
  return corpus.filter(isSheet).flatMap((file) =>
    rulesOfText(file.rel, file.text)
      .flatMap(({ selector }) => compounds(selector))
      .filter((compound) => hoversAButton(compound, buttons))
      .map((compound) => ({ folder: folderOf(file), rel: file.rel, compound })),
  );
}

/** Each folder whose sheets have no floor, or hold fewer hovers than it. */
export function hoverFloors(
  corpus: readonly CensusFile[],
  floors: Readonly<Record<string, number>>,
): string[] {
  const folders = [...new Set(corpus.filter(isSheet).map(folderOf))].toSorted(
    stable,
  );
  const hovers = buttonHovers(corpus);
  return [
    ...folders
      .filter((folder) => !(folder in floors))
      .map((folder) => `src/${folder} holds sheets and has no hover floor`),
    ...Object.keys(floors)
      .filter((folder) => !folders.includes(folder))
      .map((folder) => `src/${folder} has a hover floor and no sheet`),
    ...folders.flatMap((folder) => {
      const found = hovers.filter((hover) => hover.folder === folder).length;
      const floor = floors[folder] ?? 0;
      return found < floor
        ? [
            `src/${folder} holds ${found} hovers on a button; the floor is ${floor}`,
          ]
        : [];
    }),
  ];
}

export const rule: CensusRule = {
  name: "button-hover-guard",
  corpus: (tree) =>
    tree.files.filter(
      (file) =>
        file.area === "src" &&
        (isSheet(file) || /(?<!\.test|\.stories)\.tsx?$/.test(file.rel)),
    ),
  floors: (corpus) => hoverFloors(corpus, HOVERS_ON_A_BUTTON),
  across: (corpus) =>
    buttonHovers(corpus)
      .filter(({ compound }) => !isGuarded(compound))
      .map(({ rel, compound }) => `${rel}: ${compound.replace(/\s+/g, " ")}`),
  advice:
    'A hover on a button skips a refused one: give the compound `:not(:disabled, [aria-disabled="true"])`, ' +
    "or the same inside `:where()`. A folder whose sheets gain or lose button hovers moves its floor in HOVERS_ON_A_BUTTON.",
};
