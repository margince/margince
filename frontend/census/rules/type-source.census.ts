// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// One source for type. Outside tokens.css nothing under src/ declares a size,
// a leading, a weight or a tracking by value. A rule wears a `--font*` token or
// it inherits.
//
// A hand-typed size renders and fails nothing. When the token moves, the copy
// does not, and two screens drift a hair apart. A weight the request never
// loaded is synthesized by the engine (weights.census.ts).

import { join } from "node:path";
import ts from "typescript";
import { commentRanges } from "../../scripts/ext-imports";
import {
  classesOf,
  selectorList,
  subjectsOf,
} from "../../scripts/lib/css-rules";
import { withoutCalls } from "../../scripts/lib/css-selectors";
import { classNameLiterals, parseSource } from "../../scripts/lib/source-tree";
import {
  type CensusFile,
  type CensusRule,
  type CensusTree,
  frontendRoot,
} from "../tree";

// The one file that may declare type by value.
export const SOURCE = "src/design-system/tokens.css";

// The two UA resets. Each may hand a control back its platform casing
// (`text-transform: none`), and set `line-height: 0` on `sub`/`sup` alone so a
// footnote ordinal does not grow its line. Everywhere else both are restyling.
export const RESETS: readonly string[] = [
  "src/app.css",
  "src/mcp-apps/view.css",
];

// The selector list a `line-height: 0` may stand on: `sub` and `sup` only.
const NEUTRALISED = /^(sub|sup)(\s*,\s*(sub|sup))*$/;

// The AI chip, the one label in capitals. Badge draws it for every caller, the
// Voice included, so its case and tracking stand on this one rule.
export const AI_CHIP = {
  file: "src/design-system/badge.css",
  selector: ".badge.badge-ai",
  declares: new Map([
    ["letter-spacing", "0.02em"],
    ["text-transform", "uppercase"],
  ]),
} as const;

const isAiChip = (
  file: string,
  selector: string,
  property: string,
  value: string,
) =>
  file === AI_CHIP.file &&
  selector === AI_CHIP.selector &&
  AI_CHIP.declares.get(property) === value;

// A token reference: `--font` plus a capital, so `--fontBody` and
// `--fontWeightMedium` match and `--font-size-13` does not.
const TYPE_TOKEN = /^var\(\s*--font[A-Z][A-Za-z]*\s*\)$/;
const WEIGHT_TOKEN = /^var\(\s*--fontWeight[A-Z][A-Za-z]*\s*\)$/;

const INHERIT = "inherit";
const IMPORTANT = /\s*!important$/i;

// What the serif wears beside its font token: a `font` shorthand carries neither.
const SERIF_FAMILY = "--fontFamilySerif";
const SERIF_SPACING = "var(--letterSpacingSerif)";
const SERIF_WEARS = [
  ["letter-spacing", SERIF_SPACING],
  ["font-feature-settings", "var(--fontFeaturesSerif)"],
] as const;

// Longest property first, so `font-size` is tried before `font`. `font-family`
// is the face gate's question. `font-variant-numeric` is left out, which allows
// the tabular figures `.t-num` draws.
const CSS_DECLARATION =
  /(?:^|[;{}\s])(font-feature-settings|font-variant-caps|font-variant|font-size|font-weight|line-height|letter-spacing|text-transform|font)\s*:\s*([^;}]*)/g;

// Small caps draw capitals by another road, so they answer to the same rule
// as `text-transform`. smcp is small caps, c2sc caps-to-small-caps, pcap petite.
const CAPS_KEYWORD =
  /\b(small-caps|all-small-caps|petite-caps|all-petite-caps|unicase|titling-caps)\b/;
const CAPS_FEATURE = /["'](smcp|c2sc|pcap)["']/;

// A style object's property, inline or hoisted to a `const`. An interpolation
// `${…}` is consumed whole, so its brace does not end the value.
const INLINE_DECLARATION =
  /(?:^|[{,\s])(fontSize|lineHeight|letterSpacing|textTransform|fontWeight|font)\s*:\s*((?:\$\{[^}]*\}|[^,}\n])*)/g;

/** Comments blanked, keeping every line, so prose about a declaration is not one. */
const withoutComments = (source: string) =>
  source.replace(/\/\*[\s\S]*?\*\//g, (comment) =>
    comment.replace(/[^\n]/g, " "),
  );

const lineOf = (text: string, index: number) =>
  text.slice(0, index).split("\n").length;

/**
 * The selector list of the rule a declaration stands in. A nested rule reads
 * its own selector, not the `@media` around it.
 */
function selectorOf(text: string, index: number): string {
  let open = index;
  // Skips each block that closed before the declaration. A rule nested
  // earlier in the same block is not the one the declaration stands in.
  for (let depth = 0; open >= 0; open--) {
    if (text[open] === "}") depth++;
    if (text[open] !== "{") continue;
    if (depth === 0) break;
    depth--;
  }
  if (open < 0) return "";
  const before = text.slice(0, open);
  const ended = Math.max(
    before.lastIndexOf("}"),
    before.lastIndexOf("{"),
    before.lastIndexOf(";"),
  );
  return before
    .slice(ended + 1)
    .replace(/\s+/g, " ")
    .trim();
}

/** A style object's value with its quotes removed. */
const unquoted = (value: string) =>
  value
    .trim()
    .replace(/^["'`]/, "")
    .replace(/["'`]$/, "");

/**
 * Whether a CSS declaration may say what it says. A size or a leading has no
 * token of its own: it exists only inside a `font` shorthand.
 */
function cssDeclarationHolds(
  file: string,
  selector: string,
  property: string,
  value: string,
): boolean {
  if (value === INHERIT) return true;
  if (isAiChip(file, selector, property, value)) return true;
  if (property === "font") return TYPE_TOKEN.test(value);
  // A face's descriptor names the weight its file draws; it dresses nothing.
  if (property === "font-weight" && selector === "@font-face") return true;
  if (property === "font-weight") return WEIGHT_TOKEN.test(value);
  // These three carry figure shapes and ligatures too; only capitals count.
  if (property === "font-variant-caps") return value === "normal";
  if (property === "font-variant") return !CAPS_KEYWORD.test(value);
  if (property === "font-feature-settings") return !CAPS_FEATURE.test(value);
  // A sans piece inside a serif line has to turn the serif's spacing off.
  if (property === "letter-spacing" && value === "normal") return true;
  if (property === "letter-spacing") {
    return value.replace(IMPORTANT, "") === SERIF_SPACING;
  }
  if (!RESETS.includes(file)) return false;
  if (property === "text-transform") return value === "none";
  if (property === "line-height") {
    return value === "0" && NEUTRALISED.test(selector);
  }
  return false;
}

// A `var()` whose name is interpolated resolves to a custom property, which is
// a token. The type specimen page renders its own list of tokens this way.
const isComputedToken = (value: string) =>
  /^var\(\s*\$\{[^}]+\}\s*\)$/.test(value);

function inlineDeclarationHolds(property: string, value: string): boolean {
  if (value === INHERIT) return true;
  if (property === "font")
    return TYPE_TOKEN.test(value) || isComputedToken(value);
  if (property === "fontWeight") return WEIGHT_TOKEN.test(value);
  return false;
}

/** Every declaration in one stylesheet that spells type by value. */
export function cssFindings(file: string, source: string): string[] {
  const text = withoutComments(source);
  return [...text.matchAll(CSS_DECLARATION)].flatMap((match) => {
    const [property, value] = [match[1], match[2].trim()];
    const selector = selectorOf(text, match.index);
    if (cssDeclarationHolds(file, selector, property, value)) return [];
    return [`${file}:${lineOf(text, match.index)}: ${property}: ${value}`];
  });
}

/** The serif family and every custom property built on it, from one sheet's text. */
export function serifTokens(
  sheet: string,
  known: ReadonlySet<string> = new Set([SERIF_FAMILY]),
): ReadonlySet<string> {
  const declared = declarationsOf(sheet).filter(({ property }) =>
    property.startsWith("--"),
  );
  const serif = new Set(known);
  let before = 0;
  while (before < serif.size) {
    before = serif.size;
    for (const { property, value } of declared) {
      if (readsAny(value, serif)) serif.add(property);
    }
  }
  return serif;
}

const readsAny = (value: string, tokens: ReadonlySet<string>) =>
  [...value.matchAll(/var\(\s*(--[\w-]+)/g)].some(([, name]) =>
    tokens.has(name),
  );

/** One declaration and every block open around it, outermost first. */
type Declaration = Readonly<{
  blocks: readonly Readonly<{ prelude: string }>[];
  property: string;
  value: string;
}>;

const DECLARATION = /^([\w-]+)\s*:\s*([\s\S]+)$/;

/** Every declaration of one sheet, in source order. */
function declarationsOf(sheet: string): Declaration[] {
  const text = withoutComments(sheet);
  const open: { prelude: string }[] = [];
  const found: Declaration[] = [];
  let from = 0;
  for (const mark of text.matchAll(/[{};]/g)) {
    const piece = text.slice(from, mark.index).trim();
    from = mark.index + 1;
    if (mark[0] === "{") {
      open.push({ prelude: piece });
      continue;
    }
    const [, property, value] = DECLARATION.exec(piece) ?? [];
    if (property && value) {
      found.push({
        blocks: [...open],
        property,
        value: value.replace(IMPORTANT, ""),
      });
    }
    if (mark[0] === "}") open.pop();
  }
  return found;
}

/** A selector or a condition with only the spaces that mean something. */
const normalised = (prelude: string) =>
  prelude
    .replace(/\s+/g, " ")
    .replace(/\s*([,>+~])\s*/g, "$1")
    .replace(/([([])\s/g, "$1")
    .replace(/\s([)\]])/g, "$1");

const selectorsOf = ({ blocks }: Declaration) =>
  selectorList(blocks.at(-1)?.prelude ?? "");

const conditionsOf = ({ blocks }: Declaration) =>
  blocks.slice(0, -1).map(({ prelude }) => normalised(prelude));

/** Whether `wear` still stands wherever `face` paints `selector`. */
function covers(
  wear: Declaration,
  face: Declaration,
  selector: string,
  isLater: boolean,
): boolean {
  // Only the `font` shorthand resets anything, and only the features.
  const survives =
    wear.blocks.at(-1) === face.blocks.at(-1) &&
    !(face.property === "font" && wear.property === "font-feature-settings");
  const around = conditionsOf(face);
  return (
    (isLater || survives) &&
    selectorsOf(wear).map(normalised).includes(normalised(selector)) &&
    conditionsOf(wear).every((condition) => around.includes(condition))
  );
}

/** Every rule that sets the serif and is left without its letter space or features. */
export function bareSerifFindings(
  file: string,
  source: string,
  tokens: ReadonlySet<string>,
): string[] {
  const serif = serifTokens(source, tokens);
  const declared = declarationsOf(source);
  const found = declared.flatMap((face, at) => {
    if (face.property !== "font" && face.property !== "font-family") return [];
    if (!readsAny(face.value, serif)) return [];
    return selectorsOf(face).flatMap((selector) =>
      SERIF_WEARS.filter(
        ([property, value]) =>
          !declared.some(
            (wear, where) =>
              wear.property === property &&
              wear.value === value &&
              covers(wear, face, selector, where > at),
          ),
      ).map(
        ([property, value]) =>
          `${file}: ${selector.replace(/\s+/g, " ")} sets the serif without ${property}: ${value}`,
      ),
    );
  });
  return [...new Set(found)];
}

const STYLE_FACE = /\b(font|fontFamily)["']?\s*:\s*(["'`][^"'`\n]*["'`])/g;

/** Every style object that names a serif token: it has no place for the pair. */
export function styledSerifFindings(
  file: string,
  source: string,
  serif: ReadonlySet<string>,
): string[] {
  const named = [...source.matchAll(STYLE_FACE)].filter((match) =>
    readsAny(match[2], serif),
  );
  if (named.length === 0) return [];
  const comments = commentRanges(parseSource(file, source), source);
  return named
    .filter(({ index }) =>
      comments.every(({ pos, end }) => index < pos || index >= end),
    )
    .map(
      (match) =>
        `${file}:${lineOf(source, match.index)}: ${match[1]}: ${match[2]} sets the serif on a style object: use a class`,
    );
}

// The elements that take typing, and the components that hand one a class.
const FIELD_TAGS: ReadonlySet<string> = new Set([
  "input",
  "textarea",
  "TextInput",
  "Textarea",
  "SearchField",
]);

const HOLDS_NO_TYPING =
  /\[type=["']?(checkbox|radio)["']?\]|::file-selector-button/;

// iOS Safari zooms the page when a focused field's text is smaller.
const FIELD_REM = 1;

/** The classes one module puts on a field that takes typing. */
export function fieldClasses(source: ts.SourceFile): string[] {
  const found: string[] = [];
  const visit = (node: ts.Node): void => {
    if (ts.isJsxOpeningLikeElement(node)) {
      const attributes = node.attributes.properties.filter(ts.isJsxAttribute);
      const named = (name: string) =>
        attributes.find((attribute) => attribute.name.getText(source) === name);
      if (
        FIELD_TAGS.has(node.tagName.getText(source)) ||
        named("contentEditable")
      ) {
        for (const literal of classNameLiterals(named("className"))) {
          found.push(...literal.split(/\s+/).filter(Boolean));
        }
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return found;
}

/** The size in rem a `font` value draws under a coarse pointer. */
export function touchRem(value: string, tokens: string): number {
  const held = new Map<string, string>();
  for (const declared of declarationsOf(tokens)) {
    const conditions = conditionsOf(declared);
    const touch = conditions.join() === "@media (pointer: coarse)";
    if (!selectorsOf(declared).includes(":root")) continue;
    if (conditions.length === 0 || touch) {
      held.set(declared.property, declared.value);
    }
  }
  let said = value;
  for (let step = 0; step < held.size; step++) {
    const alias = /^var\(\s*(--font\w+)\s*\)$/.exec(said.trim())?.[1];
    if (alias === undefined) break;
    said = held.get(alias) ?? "";
  }
  return Number.parseFloat(/([\d.]+)rem/.exec(said)?.[1] ?? "NaN");
}

/** Every rule that gives a field text under 16px on a touch screen. */
export function fieldFindings(
  file: string,
  source: string,
  classes: ReadonlySet<string>,
  tokens: string,
): string[] {
  const isField = (subject: string) =>
    !HOLDS_NO_TYPING.test(withoutCalls(subject, ["not", "has"])) &&
    (/^(input|textarea)(?![\w-])|\[contenteditable/.test(subject) ||
      [...classesOf(subject)].some((name) => classes.has(name)));
  return declarationsOf(source)
    .filter(
      ({ property, value }) =>
        (property === "font" && !(touchRem(value, tokens) >= FIELD_REM)) ||
        (property === "font-size" && !RESETS.includes(file)),
    )
    .filter((declared) =>
      selectorsOf(declared).flatMap(subjectsOf).some(isField),
    )
    .map(
      (declared) =>
        `${file}: ${selectorsOf(declared).join(", ").replace(/\s+/g, " ")} sets a field's text by ${declared.property}: ${declared.value}`,
    );
}

/** Every style-object declaration in one module that spells type by value. */
export function inlineFindings(file: string, source: string): string[] {
  return [...source.matchAll(INLINE_DECLARATION)].flatMap((match) => {
    const [property, raw] = [match[1], match[2]];
    if (inlineDeclarationHolds(property, unquoted(raw))) return [];
    return [
      `${file}:${lineOf(source, match.index)}: ${property}: ${raw.trim()}`,
    ];
  });
}

const UPPERCASING = new Set(["toUpperCase", "toLocaleUpperCase"]);

/**
 * Whether an expression stands where JSX renders it: a child, an attribute
 * value, or a template piece in either place. A comparison or a map key is
 * data handling and renders nothing.
 */
function isRendered(call: ts.Node): boolean {
  let here: ts.Node = call;
  let parent: ts.Node | undefined = here.parent;
  while (
    parent &&
    (ts.isParenthesizedExpression(parent) ||
      ts.isTemplateSpan(parent) ||
      ts.isTemplateExpression(parent))
  ) {
    here = parent;
    parent = here.parent;
  }
  if (!parent || !ts.isJsxExpression(parent)) return false;
  const holder = parent.parent;
  return (
    holder !== undefined &&
    (ts.isJsxAttribute(holder) ||
      ts.isJsxElement(holder) ||
      ts.isJsxFragment(holder) ||
      ts.isJsxSelfClosingElement(holder))
  );
}

/** Every uppercased string one module puts on the screen. */
export function uppercasingFindings(
  file: string,
  source: ts.SourceFile,
): string[] {
  const found: string[] = [];
  const visit = (node: ts.Node): void => {
    if (
      ts.isCallExpression(node) &&
      ts.isPropertyAccessExpression(node.expression) &&
      UPPERCASING.has(node.expression.name.text) &&
      isRendered(node)
    ) {
      const { line } = source.getLineAndCharacterOfPosition(
        node.getStart(source),
      );
      found.push(
        `${file}:${line + 1}: ${node.getText(source).replace(/\s+/g, " ")}`,
      );
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return found;
}

const tokensText = (tree: CensusTree) =>
  tree.at(join(frontendRoot, SOURCE))?.text ?? "";

const treeSerif = new WeakMap<CensusTree, ReadonlySet<string>>();

/** The serif tokens of one tree, read once however many files ask. */
function serifOf(tree: CensusTree): ReadonlySet<string> {
  const read = treeSerif.get(tree) ?? serifTokens(tokensText(tree));
  treeSerif.set(tree, read);
  return read;
}

const fieldsOf = new WeakMap<CensusTree, ReadonlySet<string>>();

function treeFieldClasses(tree: CensusTree): ReadonlySet<string> {
  const known = fieldsOf.get(tree);
  if (known) return known;
  const read = new Set(
    tree.files
      .filter(
        (file) =>
          file.area === "src" && !/\.(test|stories|testkit)\./.test(file.rel),
      )
      .flatMap((file) => (file.source ? fieldClasses(file.source) : [])),
  );
  fieldsOf.set(tree, read);
  return read;
}

const isSheet = (file: CensusFile) => file.rel.endsWith(".css");
const isModule = (file: CensusFile) =>
  /\.tsx?$/.test(file.rel) && !/\.test\.tsx?$/.test(file.rel);

export const rule: CensusRule = {
  name: "type-source",
  corpus: (tree) =>
    tree.files.filter(
      (file) => file.area === "src" && (isSheet(file) || isModule(file)),
    ),
  floors: (corpus, tree) => {
    const sheets = corpus.filter(isSheet).map((file) => file.rel);
    const modules = corpus.filter(isModule).map((file) => file.rel);
    const components = modules.filter((rel) => rel.endsWith(".tsx"));
    return [
      ...[RESETS[0], SOURCE]
        .filter((rel) => !sheets.includes(rel))
        .map((rel) => `${rel} was not read`),
      ...(serifOf(tree).size > 1
        ? []
        : [`${SOURCE} builds no font token on ${SERIF_FAMILY}`]),
      ...(sheets.length >= 100 ? [] : ["fewer than 100 stylesheets were read"]),
      ...(modules.includes("src/design-system/provider-mark.tsx")
        ? []
        : ["src/design-system/provider-mark.tsx was not read"]),
      ...(modules.length >= 100 ? [] : ["fewer than 100 modules were read"]),
      ...(components.length >= 100
        ? []
        : ["fewer than 100 .tsx modules were read"]),
      ...["input", "textarea", "lt-search-input", "richtext-input"]
        .filter((name) => !treeFieldClasses(tree).has(name))
        .map((name) => `the field class ${name} was not read`),
      ...(/textarea,[^{]*\{\s*font: var\(--fontField\);/.test(
        withoutComments(tree.at(join(frontendRoot, RESETS[0]))?.text ?? ""),
      )
        ? []
        : [`${RESETS[0]} gives a field no --fontField`]),
    ];
  },
  visit: (file, tree) => {
    if (isSheet(file)) {
      if (file.rel === SOURCE) return [];
      return [
        ...cssFindings(file.rel, file.text),
        ...bareSerifFindings(file.rel, file.text, serifOf(tree)),
        ...fieldFindings(
          file.rel,
          file.text,
          treeFieldClasses(tree),
          tokensText(tree),
        ),
      ];
    }
    return [
      ...inlineFindings(file.rel, file.text),
      ...styledSerifFindings(file.rel, file.text, serifOf(tree)),
      ...(file.rel.endsWith(".tsx") && file.source
        ? uppercasingFindings(file.rel, file.source)
        : []),
    ];
  },
  advice:
    "Type comes from tokens.css and from nowhere else: wear a `--font*` token " +
    "(a `font` shorthand, or a `--fontWeight*` for a weight) or inherit. A rule " +
    "that sets the serif also reads `--letterSpacingSerif` and " +
    "`--fontFeaturesSerif`, and a style object uses a class for it. A field that " +
    "takes typing reads `--fontField` from app.css: a rule on one sets no " +
    "`font` under 16px for touch, `inherit` included, and no `font-size`. Draw no capitals by " +
    "casing a string or by small caps.",
};
