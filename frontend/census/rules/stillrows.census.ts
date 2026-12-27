// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A row, card or chip that is one control keeps its icons still. A pointer
// passing down a list would otherwise play each one in turn. No tool
// can tell such a control from a button, so its class is named here. The list
// and `data-icons-still` are held to each other both ways.

import ts from "typescript";
import type { CensusFile, CensusRule } from "../tree";
import { isStoryOrTest } from "./tick-spelling.census";

export const STILL = [
  "chip-link",
  "co-deal-card",
  "co-project-card",
  "daily-lead-card",
  "deal-open",
  "emailentry--open",
  "emailref--open",
  "file-chip",
  "latest-line-button",
  "library-name",
  "lt-cellink",
  "notifrow-door",
  "ob-triage-nav-item",
  "ob-triage-row-summary",
  "record-card-open",
  "record-chip",
  "roles-row-press",
  "settings-home-row",
  "stat-card-open",
  "tagresult-row",
  "work-row-press",
] as const;
// A menu's trigger wears the face of a chip and is a button all the same.
const MENU_TRIGGER = "src/design-system/overflowmenu.tsx";
const CONTROLS = /^(?:a|button|Button|AppLink|OffsiteLink)$/;

type Control = { line: number; classes: string[]; still: boolean };

/** Each control in a module, with every class its `className` spells out. */
function controlsOf(source: ts.SourceFile): Control[] {
  const found: Control[] = [];
  const visit = (node: ts.Node): void => {
    if (
      (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) &&
      CONTROLS.test(node.tagName.getText(source))
    ) {
      const given = new Map(
        node.attributes.properties
          .filter(ts.isJsxAttribute)
          .map((one) => [one.name.getText(source), one.getText(source)]),
      );
      found.push({
        line:
          source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1,
        classes: given.get("className")?.match(/[\w-]+/g) ?? [],
        still: given.has("data-icons-still"),
      });
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return found;
}

const isCorpus = (file: CensusFile) =>
  (file.area === "src" || file.area === "extensions") &&
  file.path.endsWith(".tsx") &&
  !isStoryOrTest(file.path);

const controls = (file: CensusFile) =>
  file.source === undefined ? [] : controlsOf(file.source);

export const rule: CensusRule = {
  name: "stillrows",
  corpus: (tree) => tree.files.filter(isCorpus),
  floors: (corpus) => {
    const seen = new Set(
      corpus.flatMap(controls).flatMap((control) => control.classes),
    );
    return STILL.filter((name) => !seen.has(name)).map(
      (name) => `no control has the class ${name}; take it off the list`,
    );
  },
  visit: (file) =>
    controls(file).flatMap(({ line, classes, still }) => {
      const named = STILL.find((name) => classes.includes(name));
      if (named && !still && file.rel !== MENU_TRIGGER)
        return [`${file.rel}:${line}: .${named} has no data-icons-still`];
      if (!named && still)
        return [`${file.rel}:${line}: data-icons-still on a class not listed`];
      return [];
    }),
  advice:
    "A row, card or chip that is one control carries data-icons-still, and its " +
    "class is in STILL in census/rules/stillrows.census.ts. See Line icons in " +
    "src/design-system/README.md.",
};
