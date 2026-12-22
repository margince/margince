// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Margince speaks in one voice, from one place.
//
// A screen sets Margince's words with `Voice` (design-system/voice.tsx), and
// voice.css is the sheet that reads the voice tokens and dresses the component.
// A copy in a feature drifts the day the voice changes.
//
// Four spellings bring a copy back:
//  (a) a read of a `--fontVoice*` token anywhere but tokens.css and voice.css,
//      or of `--fontFamilySerif` anywhere but tokens.css and base.css (the
//      Daily's editorial furniture, which is no voice);
//  (b) the serif's name ("Aleo") anywhere
//      but tokens.css and the font faces that load it;
//  (c) a `t-voice` class name anywhere under src/, tests and comments included;
//  (d) a stylesheet other than voice.css that selects the component's classes
//      or attributes, which would change its look past its props.

import type { CensusRule } from "../tree";

export const TOKENS = "src/design-system/tokens.css";
export const VOICE_SHEET = "src/design-system/voice.css";
export const EDITORIAL = "src/design-system/base.css";
// The @font-face rules that load the serif name it; they dress nothing.
export const FACES = "src/fonts.css";

const VOICE_TOKEN_READ = /var\(\s*--(fontVoice[A-Za-z]*)\s*[,)]/g;
const SERIF_READ = /var\(\s*--(fontFamilySerif)\s*[,)]/g;
const SERIF_NAME = /(?<![\w-])Aleo(?![\w-])/g;
const ROLE_CLASS = /(?<![\w-])t-voice(?:-[a-z]+)*(?![\w-])/g;
const COMPONENT_SELECTOR =
  /\.voice(?:-bubble|-name|-words|-mark)?(?![\w-])|\[data-voice(?![\w-])/g;
// Other components own attributes of these names, so one counts only in a
// compound that names the voice too.
const PROP_SELECTOR = /\[data-(?:follows|quiet|inline|wide)(?![\w-])/g;
const COMPOUND = /(?:[\w*&#.:-]|\[[^\]]*\]|\((?:[^()]|\([^()]*\))*\))+/g;

/** Comments blanked, keeping every line, so prose about the voice is not a read. */
const withoutComments = (text: string, file: string) =>
  file.endsWith(".css")
    ? text.replace(/\/\*[\s\S]*?\*\//g, (c) => c.replace(/[^\n]/g, " "))
    : text
        .replace(/\/\*[\s\S]*?\*\//g, (c) => c.replace(/[^\n]/g, " "))
        .replace(
          /(^|[^:"'`])\/\/[^\n]*/g,
          (c, lead: string) => lead + " ".repeat(c.length - lead.length),
        );

const lineOf = (text: string, index: number) =>
  text.slice(0, index).split("\n").length;

const at = (file: string, text: string, match: RegExpMatchArray) =>
  `${file}:${lineOf(text, match.index ?? 0)}`;

/** Every selector on the Voice in one stylesheet, in source order. */
function voiceSelectors(sheet: string): { name: string; index: number }[] {
  return [...sheet.matchAll(COMPOUND)].flatMap((compound) => {
    const named = [...compound[0].matchAll(COMPONENT_SELECTOR)];
    if (named.length === 0) return [];
    return [...named, ...compound[0].matchAll(PROP_SELECTOR)]
      .map((match) => ({
        name: match[0],
        index: compound.index + match.index,
      }))
      .sort((a, b) => a.index - b.index);
  });
}

/** Every token read, serif name and stray selector in one shipped source. */
export function voiceViolations(file: string, text: string): string[] {
  const body = withoutComments(text, file);
  const tokenReads =
    file === TOKENS || file === VOICE_SHEET
      ? []
      : [...body.matchAll(VOICE_TOKEN_READ)].map(
          (match) =>
            `${at(file, body, match)} reads --${match[1]}: set the words with <Voice> instead`,
        );
  const serifReads =
    file === TOKENS || file === EDITORIAL
      ? []
      : [...body.matchAll(SERIF_READ)].map(
          (match) =>
            `${at(file, body, match)} reads --${match[1]}: set the words with <Voice> instead`,
        );
  const names =
    file === TOKENS || file === FACES
      ? []
      : [...body.matchAll(SERIF_NAME)].map(
          (match) =>
            `${at(file, body, match)} names the serif: the voice's face is --fontFamilySerif in tokens.css`,
        );
  const selectors =
    file.endsWith(".css") && file !== VOICE_SHEET
      ? voiceSelectors(body).map(
          ({ name, index }) =>
            `${file}:${lineOf(body, index)} selects ${name}: a Voice changes only through its props`,
        )
      : [];
  return [...tokenReads, ...serifReads, ...names, ...selectors];
}

/** Every `t-voice` class name in one file, comments included. */
export function roleClassNames(file: string, text: string): string[] {
  return [...text.matchAll(ROLE_CLASS)].map(
    (match) =>
      `${at(file, text, match)} names ${match[0]}: the voice is the <Voice> component now`,
  );
}

// A test naming a token is its assertion, so only (c) reads a test; a `.d.ts`
// sets no face.
const SOURCE = /\.(css|html|mdx|[cm]?[jt]sx?)$/;
const NOT_SHIPPED = /\.test\.[cm]?[jt]sx?$/;
const DECLARATION = /\.d\.ts$/;

const isShipped = (file: string) => !NOT_SHIPPED.test(file);

export const rule: CensusRule = {
  name: "voice",
  corpus: (tree) =>
    tree.files.filter(
      (file) =>
        file.area === "src" &&
        SOURCE.test(file.path) &&
        !DECLARATION.test(file.path),
    ),
  // The sheet must exist and read every voice token, or a rule that read
  // neither source would report every copy as the only one.
  floors: (corpus) => {
    const sheet = corpus.find((file) => file.rel === VOICE_SHEET)?.text ?? "";
    const tokens = corpus.find((file) => file.rel === TOKENS)?.text ?? "";
    const declared = [...tokens.matchAll(/(--fontVoice[A-Za-z]*)\s*:/g)].map(
      (match) => match[1],
    );
    return [
      ...(declared.length > 0
        ? []
        : ["tokens.css declares no --fontVoice token"]),
      ...declared
        .filter((token) => !sheet.includes(`var(${token})`))
        .map((token) => `voice.css never reads ${token}`),
    ];
  },
  visit: (file) => [
    ...(isShipped(file.rel) ? voiceViolations(file.rel, file.text) : []),
    ...roleClassNames(file.rel, file.text),
  ],
  advice:
    "Set Margince's own words with <Voice as follows quiet inline> (design-system/voice.tsx); never a t-voice class, a --fontVoice* read, or a selector on the Voice's classes outside voice.css.",
};
