// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Turns the SVG files of design-system/icons into the icon modules the app
// draws and the one stylesheet of their motion. Run it as `pnpm gen:icons`.
//
// A PixilUI file carries its own stylesheet, with a trigger per icon, states
// this app never sets, and a length of its own. Only the drawing at rest and
// the hover motion are kept, and the motion is written as shares of one token.
//
// The files are third-party input. An element, attribute, resting style or value
// this reader does not know stops the run. Only what it knows gets through.

import { readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import {
  type Animation,
  cssOf,
  hoverAnimations,
  type Keyframes,
  refuseUnknownRest,
  refuseUnmeasuredDash,
  type Sheet,
  sheetOf,
} from "./lib/icon-motion.ts";
import { stable } from "./lib/stable.mjs";

export const ICONS = join(
  dirname(fileURLToPath(import.meta.url)),
  "../src/design-system/icons",
);
/** PixilUI's own files, and the ones we drew. */
const SOURCES = ["pixilui", "drawn"] as const;
const SPDX =
  "// SPDX-License-Identifier: BUSL-1.1\n// SPDX-FileCopyrightText: 2026 Gradion\n";
// What is made from a copied file is under both licences, and names the holder
// its LICENSE names.
const [, COPIED_FROM] =
  /^Copyright \(c\) (.+)$/m.exec(
    readFileSync(join(ICONS, "pixilui/LICENSE"), "utf8"),
  ) ?? [];
if (!COPIED_FROM) throw new Error("pixilui/LICENSE names no holder");
const SPDX_COPIED = [
  "SPDX-License-Identifier: BUSL-1.1 AND MIT",
  "SPDX-FileCopyrightText: 2026 Gradion",
  `SPDX-FileCopyrightText: ${COPIED_FROM}`,
];
const SPDX_COPIED_MODULE = SPDX_COPIED.map((line) => `// ${line}\n`).join("");
/** What the root of a file may set, which is how lineicon.tsx draws it. */
const ROOT: Readonly<Record<string, RegExp>> = {
  xmlns: /^http:\/\/www\.w3\.org\/2000\/svg$/,
  class: /^pxi pxi-[\w-]+$/,
  viewBox: /^0 0 24 24$/,
  width: /^24$/,
  height: /^24$/,
  fill: /^none$/,
  stroke: /^currentColor$/,
  "stroke-width": /^2$/,
  "stroke-linecap": /^round$/,
  "stroke-linejoin": /^round$/,
  "aria-hidden": /^true$/,
};

type Element = {
  tag: "g" | "path";
  classes: string[];
  style: Record<string, string>;
  d?: string;
  /** Only "1" is drawn. A part of a state we never set may have another. */
  pathLength?: string;
  children: Element[];
};
type Part = { d?: string; move?: string; measured?: true; parts?: Part[] };
type Icon = { id: string; module: string; rules: string[]; frames: Keyframes };

function attributes(id: string, source: string): Map<string, string> {
  const found = new Map<string, string>();
  const rest = source.replace(
    /\s+([a-zA-Z-]+)="([^"<>]*)"/g,
    (_, name: string, value: string) => {
      found.set(name, value);
      return "";
    },
  );
  if (rest.trim()) throw new Error(`${id}: cannot read "${rest.trim()}"`);
  return found;
}

function element(id: string, tag: string, source: string): Element {
  const made: Element = {
    tag: tag === "g" ? "g" : "path",
    classes: [],
    style: {},
    children: [],
  };
  for (const [name, value] of attributes(id, source)) {
    if (name === "class") made.classes = value.split(" ");
    else if (name === "d" && tag === "path" && /^[\dA-Za-z\s.,-]+$/.test(value))
      made.d = value;
    else if (name === "pathLength" && tag === "path") made.pathLength = value;
    else if (name === "style" && /^(?:--[a-z]+:[\w\s.-]+(?:;|$))*$/.test(value))
      made.style = Object.fromEntries(
        value
          .split(";")
          .filter(Boolean)
          .map((declaration) => declaration.split(":")),
      );
    else
      throw new Error(
        `${id}: ${name}="${value}" on <${tag}> is not one we draw`,
      );
  }
  return made;
}

const measured = (one: Element) => ({ ...one, measured: !!one.pathLength });

/** The drawing as a tree of groups and paths; any other element is refused. */
function drawing(id: string, body: string): Element[] {
  const root = element(id, "g", "");
  const open = [root];
  const rest = body.replace(
    /<(\/?)(g|path)((?:\s[^<>]*?)?)(\/?)>/g,
    (_, close: string, tag: string, source: string, empty: string) => {
      if (close) {
        if (open.length < 2) throw new Error(`${id}: </g> closes nothing`);
        open.pop();
        return "";
      }
      const made = element(id, tag, source);
      if (tag === "path" && !made.d) throw new Error(`${id}: a path has no d`);
      open[open.length - 1].children.push(made);
      if (!empty) open.push(made);
      return "";
    },
  );
  if (rest.trim() || open.length !== 1)
    throw new Error(`${id}: cannot read "${rest.trim().slice(0, 80)}"`);
  return root.children;
}

function splitFile(id: string, text: string): { css: string; body: string } {
  const file =
    /^\s*<svg\b([^<>]*)>\s*(?:<style>([^<]*)<\/style>)?([\s\S]*)<\/svg>\s*$/.exec(
      text,
    );
  if (!file) throw new Error(`${id}: not an SVG file of the kind we copy`);
  const root = attributes(id, file[1]);
  for (const [name, value] of root)
    if (!ROOT[name]?.test(value))
      throw new Error(`${id}: <svg ${name}="${value}"> is not one we draw`);
  if (!root.has("viewBox"))
    throw new Error(`${id}: an icon is drawn on a 24 by 24 grid`);
  return { css: file[2] ?? "", body: file[3] };
}

/** One icon's module, its rules and its keyframes, from the text of its SVG. */
export function readIcon(id: string, folder: string, text: string): Icon {
  const { css, body } = splitFile(id, text);
  const sheet = sheetOf(id, css);
  const elements = drawing(id, body);
  const moving = new Map<Element, Animation[]>();
  const drawn = new Set<string>();
  const collect = (all: Element[]) => {
    for (const one of all) {
      if (sheet.hidden(one.classes)) continue;
      for (const name of one.classes) drawn.add(name);
      if ((one.pathLength ?? "1") !== "1")
        throw new Error(`${id}: pathLength="${one.pathLength}" is not drawn`);
      refuseUnmeasuredDash(id, sheet, measured(one));
      const animations = hoverAnimations(id, sheet, one.classes, one.style);
      if (animations.length > 0) moving.set(one, animations);
      collect(one.children);
    }
  };
  collect(elements);
  refuseUnknownRest(id, sheet, drawn);
  const total = Math.max(
    0,
    ...[...moving.values()].flat().map((a) => a.delay + a.duration * a.times),
  );
  if (total === 0 && css) throw new Error(`${id}: nothing moves on hover`);

  const names = new Map<string, string>();
  const className = (one: Element, animations: Animation[]) => {
    const rule = cssOf(sheet, measured(one), animations, total);
    const name = names.get(rule) ?? `icon-${id}-${names.size + 1}`;
    names.set(rule, name);
    return name;
  };
  const partsOf = (all: Element[]): Part[] =>
    all.flatMap((one): Part[] => {
      if (sheet.hidden(one.classes)) return [];
      const animations = moving.get(one);
      const move = animations && className(one, animations);
      if (one.tag === "path")
        return [
          {
            d: one.d,
            ...(move && { move }),
            ...(one.pathLength && { measured: true }),
          },
        ];
      const parts = partsOf(one.children);
      return move ? [{ move, parts }] : parts;
    });
  const parts = partsOf(elements);
  return {
    id,
    module: `${folder === "pixilui" ? SPDX_COPIED_MODULE : SPDX}// Generated from ${folder}/${id}.svg by scripts/gen-icons.ts. Do not edit.
import { lineIcon } from "../lineicon";

export const icon = /* @__PURE__ */ lineIcon("${id}", ${JSON.stringify(parts)});
`,
    rules: [...names].map(([rule, name]) => `.${name} {\n${rule}}\n`),
    frames: keyframesUsed(sheet, moving),
  };
}

function keyframesUsed(
  sheet: Sheet,
  moving: ReadonlyMap<Element, Animation[]>,
): Keyframes {
  const used = new Set([...moving.values()].flat().map((a) => a.name));
  return new Map([...sheet.frames].filter(([name]) => used.has(name)));
}

/** Every icon of the folder, read from its SVG, each id once. */
function readIcons(root: string): Icon[] {
  const icons = SOURCES.flatMap((folder) =>
    readdirSync(join(root, folder))
      .filter((file) => file.endsWith(".svg"))
      .toSorted(stable)
      .map((file) =>
        readIcon(
          file.slice(0, -4),
          folder,
          readFileSync(join(root, folder, file), "utf8"),
        ),
      ),
  );
  const ids = new Set<string>();
  for (const { id } of icons) {
    if (ids.has(id)) throw new Error(`${id} is drawn in two folders`);
    ids.add(id);
  }
  return icons;
}

/** The keyframes of all icons by name; two may share one only if it is the same. */
function sharedFrames(icons: readonly Icon[]): Keyframes {
  const frames: Keyframes = new Map();
  for (const { id, frames: own } of icons)
    for (const [name, body] of own) {
      if ((frames.get(name) ?? body) !== body)
        throw new Error(
          `${id}: another icon has a different @keyframes ${name}`,
        );
      frames.set(name, body);
    }
  return frames;
}

function refuseLooseEnds(
  icons: readonly Icon[],
  names: Readonly<Record<string, string>>,
): void {
  const drawn = new Set(icons.map(({ id }) => id));
  const named = new Set(Object.values(names));
  const problems = [
    ...[...named]
      .filter((id) => !drawn.has(id))
      .map((id) => `${id} has no SVG`),
    ...[...drawn]
      .filter((id) => !named.has(id))
      .map((id) => `${id} has no name`),
  ];
  if (problems.length > 0) throw new Error(`icons: ${problems.join(", ")}`);
}

/** Every generated file by its path in the icons folder. */
export function generatedIcons(root = ICONS): Map<string, string> {
  const names: Record<string, string> = JSON.parse(
    readFileSync(join(root, "names.json"), "utf8"),
  );
  const icons = readIcons(root);
  refuseLooseEnds(icons, names);
  const exported = Object.entries(names)
    .toSorted(([a], [b]) => stable(a, b))
    .map(
      ([name, id]) => `export { icon as ${name} } from "./glyphs/${id}.gen";\n`,
    );
  const keyframes = [...sharedFrames(icons)]
    .toSorted(([a], [b]) => stable(a, b))
    .map(([name, body]) => `@keyframes ${name} {\n${body}}\n`);
  return new Map([
    ...icons.map(({ id, module }): [string, string] => [
      `glyphs/${id}.gen.ts`,
      module,
    ]),
    [
      "index.ts",
      `${SPDX}// Generated from names.json by scripts/gen-icons.ts. Do not edit.
export type { LineIcon, LineIconProps } from "./lineicon";
${exported.join("")}`,
    ],
    [
      "motion.gen.css",
      `/* ${SPDX_COPIED.join("\n   ")}

   Generated by scripts/gen-icons.ts from the files in pixilui/ and drawn/.
   Do not edit. motion.css holds the one rule that starts these. */
${icons.flatMap(({ rules }) => rules).join("")}${keyframes.join("")}`,
    ],
  ]);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const files = generatedIcons();
  for (const file of readdirSync(join(ICONS, "glyphs")))
    if (!files.has(`glyphs/${file}`)) rmSync(join(ICONS, "glyphs", file));
  for (const [path, text] of files) writeFileSync(join(ICONS, path), text);
  process.stdout.write(`icons: wrote ${files.size} files\n`);
}
