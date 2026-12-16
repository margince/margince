// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Margince speaks in one voice, from one place.
//
// What Margince wrote itself reads in the serif. The face and its three sizes
// are tokens in tokens.css, and the `.t-voice` roles in base.css are the only
// rules that read them. A feature puts a sentence in the voice by wearing a
// role, never by reading a token itself. A copy in a feature's sheet renders
// the same today and drifts the day the voice changes.
//
// Two spellings bring a copy back:
//  (a) a read of a `--fontVoice*` token, or of `--fontFamilySerif`, in any
//      stylesheet or string other than the two sources;
//  (b) the serif's name ("Newsreader") anywhere but tokens.css and the font
//      faces that load it.

import type { CensusFile, CensusRule } from "../tree";

export const TOKENS = "src/design-system/tokens.css";
export const ROLES = "src/design-system/base.css";
// The @font-face rules that load the serif name it; they dress nothing.
export const FACES = "src/fonts.css";

const VOICE_READ = /var\(\s*--(fontVoice[A-Za-z]*|fontFamilySerif)\s*[,)]/g;
const SERIF_NAME = /Newsreader/g;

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

/** Every place one source text speaks in the voice without wearing a role. */
export function voiceViolations(file: string, text: string): string[] {
  const body = withoutComments(text, file);
  const reads =
    file === TOKENS || file === ROLES
      ? []
      : [...body.matchAll(VOICE_READ)].map(
          (match) =>
            `${file}:${lineOf(body, match.index ?? 0)} reads --${match[1]} — wear t-voice, t-voice-lead or t-voice-greeting instead`,
        );
  const names =
    file === TOKENS || file === FACES
      ? []
      : [...body.matchAll(SERIF_NAME)].map(
          (match) =>
            `${file}:${lineOf(body, match.index ?? 0)} names the serif — the voice's face is --fontFamilySerif in tokens.css`,
        );
  return [...reads, ...names];
}

// Every source the app ships. A test naming a token is its
// assertion, and a `.d.ts` sets no face.
const SOURCE = /\.(css|html|[cm]?[jt]sx?)$/;
const NOT_SOURCE = /\.test\.[cm]?[jt]sx?$|\.d\.ts$/;

const isSource = (file: CensusFile) =>
  file.area === "src" && SOURCE.test(file.path) && !NOT_SOURCE.test(file.path);

const ROLE_NAMES = ["t-voice", "t-voice-lead", "t-voice-greeting"];

export const rule: CensusRule = {
  name: "voice",
  corpus: (tree) => tree.files.filter(isSource),
  // The roles must exist and read the tokens: a rule that read neither source
  // would report every copy as the only one.
  floors: (corpus) => {
    const roles = corpus.find((file) => file.rel === ROLES)?.text ?? "";
    const tokens = corpus.find((file) => file.rel === TOKENS)?.text ?? "";
    return [
      ...ROLE_NAMES.filter(
        (name) => !new RegExp(`\\.${name}(?![\\w-])[^{]*\\{`).test(roles),
      ).map((name) => `base.css declares no .${name} role`),
      ...(/--fontVoice:/.test(tokens)
        ? []
        : ["tokens.css declares no --fontVoice token"]),
    ];
  },
  visit: (file) => voiceViolations(file.rel, file.text),
  advice:
    "Put Margince's own words in the serif with the t-voice, t-voice-lead or t-voice-greeting class (design-system/base.css); never read --fontVoice* or the serif in a feature.",
};
