// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { join, relative, sep } from "node:path";
import ts from "typescript";
import {
  assignsPlay,
  isPlayProperty,
  type PlayFunction,
  type StoryPlay,
  StoryPlays,
} from "../../scripts/lib/story-plays";
import { stable } from "../../src/format/collate";
import {
  type CensusFile,
  type CensusRule,
  type CensusTree,
  frontendRoot,
  repoRoot,
} from "../tree";

// A story play runs in a real browser, the dearest layer a check can sit in.
// Its first line says what only a browser shows it. A check a lower layer can
// hold is then seen and moved (frontend/AGENTS.md, "Where a frontend test goes").

export const BEHAVIORS = [
  "layout",
  "portal-focus",
  "keys",
  "drag",
  "editable",
  "css-visibility",
  "resolved-value",
] as const;

const BEHAVIOR_SET: ReadonlySet<string> = new Set(BEHAVIORS);
// A detail follows a comma and a space. The line's end is trimmed first, so
// no detail is blank.
const BROWSER = /^\/\/ browser: ([^,]*)(?:, .+)?$/;
const STATE = /^\/\/ state:(.*)$/;
// A first comment shaped like a tag but spelled wrong. `contract-fetch:allow`
// has no space after its colon, so it reads as a plain comment.
const LOOKS_LIKE_A_TAG =
  /^\/\/\s*(?:browser|state)\b|^\/\/\s*[a-z]+(?:-[a-z]+)*\s*:(?:\s|$)/i;

const SHAPE =
  "write `// browser: <behavior>` with one of " +
  `${BEHAVIORS.join(", ")}, or \`// state: <why no prop reaches it>\``;

export type Tag = "tagged" | "untagged" | Readonly<{ problem: string }>;

/** What the first comment of a play's body says. */
export function tagOf(comment: string | undefined): Tag {
  if (comment === undefined) return "untagged";
  const browser = BROWSER.exec(comment);
  if (browser) {
    return BEHAVIOR_SET.has(browser[1] ?? "")
      ? "tagged"
      : { problem: `names no browser behavior: ${SHAPE}` };
  }
  const state = STATE.exec(comment);
  if (state) {
    return state[1]?.trim()
      ? "tagged"
      : { problem: "says no state: write why no prop or arg reaches it" };
  }
  return LOOKS_LIKE_A_TAG.test(comment)
    ? { problem: `is no tag: ${SHAPE}` }
    : "untagged";
}

/** The comment a play's body opens with, on the brace's line or below it. */
export function openingComment(fn: PlayFunction): string | undefined {
  const body = fn.body;
  if (body === undefined || !ts.isBlock(body)) return undefined;
  const text = body.getSourceFile().text;
  const after = body.getStart() + 1;
  const [first] = [
    ...(ts.getTrailingCommentRanges(text, after) ?? []),
    ...(ts.getLeadingCommentRanges(text, after) ?? []),
  ];
  return first?.kind === ts.SyntaxKind.SingleLineCommentTrivia
    ? text.slice(first.pos, first.end).trimEnd()
    : undefined;
}

const fromRepo = (path: string) =>
  relative(repoRoot, path).split(sep).join("/");

const where = (node: ts.Node) => {
  const source = node.getSourceFile();
  const { line } = source.getLineAndCharacterOfPosition(node.getStart());
  return `${fromRepo(source.fileName)}:${line + 1}`;
};

export const waiverPath = join(
  frontendRoot,
  "census",
  "story-play-tags-waivers.txt",
);
const WAIVER_FILE = "census/story-play-tags-waivers.txt";
const WAIVER_LINE = /^\S+\.stories\.tsx?#[A-Za-z_$][\w$]*$/;

export type Waivers = Readonly<{
  lines: ReadonlyMap<string, number>;
  problems: readonly string[];
}>;

/** The waived story keys, each with its line. A line in another shape, a
 * second copy or a line out of order is a problem, so a typo waives nothing. */
export function readWaivers(text: string): Waivers {
  const lines = new Map<string, number>();
  const problems: string[] = [];
  let previous = "";
  text.split("\n").forEach((raw, at) => {
    const key = raw.trim();
    if (key === "" || key.startsWith("#")) return;
    const line = `${WAIVER_FILE}:${at + 1}`;
    if (!WAIVER_LINE.test(key)) {
      problems.push(
        `${line} is not \`<path from the repository root>#<story export>\`: ${key}`,
      );
    } else if (lines.has(key)) {
      problems.push(`${line} lists ${key} a second time: remove the line`);
    } else {
      if (stable(previous, key) > 0) {
        problems.push(`${line} ${key} is out of order: keep the list sorted`);
      }
      lines.set(key, at + 1);
    }
    previous = key;
  });
  return { lines, problems };
}

export type PlayCensus = Readonly<{
  stories: readonly (StoryPlay & { key: string })[];
  /** Play members in the corpus that no story reached. */
  unreached: readonly ts.Node[];
  /** `Story.play = fn` statements, which sit outside every story object. */
  assigned: readonly ts.Node[];
}>;

/** Every story of the corpus with its play, and the play members it left. */
export function playCensus(
  corpus: readonly CensusFile[],
  tree: CensusTree,
): PlayCensus {
  const program = tree.checked();
  const plays = new StoryPlays(program.getTypeChecker());
  const sources = corpus.flatMap((file) => {
    const source = program.getSourceFile(file.path);
    return source ? [source] : [];
  });
  const stories = sources.flatMap((source) =>
    plays.stories(source).map((story) => ({
      ...story,
      key: `${fromRepo(source.fileName)}#${story.story}`,
    })),
  );
  const members = sources.flatMap((source) => nodesIn(source, isPlayProperty));
  return {
    stories,
    unreached: members.filter((member) => !plays.reached.has(member)),
    assigned: sources.flatMap((source) => nodesIn(source, assignsPlay)),
  };
}

function nodesIn(source: ts.Node, test: (node: ts.Node) => boolean): ts.Node[] {
  const found: ts.Node[] = [];
  const visit = (node: ts.Node) => {
    if (test(node)) found.push(node);
    ts.forEachChild(node, visit);
  };
  visit(source);
  return found;
}

/** The keys of the stories whose play opens with no tag: the waiver list's
 * whole possible content. */
export const untaggedKeys = (census: PlayCensus): string[] =>
  census.stories
    .filter(
      ({ play }) =>
        play.kind === "function" &&
        tagOf(openingComment(play.fn)) === "untagged",
    )
    .map(({ key }) => key)
    .sort(stable);

/** Every finding over a census, once the waiver list's text is applied. */
export function playFindings(census: PlayCensus, waiverText: string): string[] {
  const waivers = readWaivers(waiverText);
  const untagged = new Set(untaggedKeys(census));
  // A wrong tag fails on its own; the waiver stays until the tag is right.
  const misTagged = new Set<string>();
  const out = new Set<string>(waivers.problems);
  for (const { key, play } of census.stories) {
    if (play.kind === "unresolved") {
      out.add(
        `${key} (${where(play.at)}): its play is ${play.why}, which this rule cannot follow to a function; name the function, or a call that returns one`,
      );
    } else if (play.kind === "function") {
      const tag = tagOf(openingComment(play.fn));
      if (typeof tag === "object") {
        misTagged.add(key);
        out.add(`${where(play.fn)}: the play's first line ${tag.problem}`);
      } else if (tag === "untagged" && !waivers.lines.has(key)) {
        out.add(
          `${key} (${where(play.fn)}): make the play's first body line \`// browser: <behavior>\` or \`// state: <why>\`, or move its check to a lower layer`,
        );
      }
    }
  }
  const played = new Set(
    census.stories
      .filter(({ play }) => play.kind !== "none")
      .map(({ key }) => key),
  );
  for (const [key, line] of waivers.lines) {
    if (untagged.has(key) || misTagged.has(key)) continue;
    const state = played.has(key)
      ? "its play is tagged now"
      : "it has no play now";
    out.add(
      `${WAIVER_FILE}:${line} ${key}: ${state}, so remove the waiver line`,
    );
  }
  for (const member of census.unreached) {
    out.add(
      `${where(member)}: no story reaches this play through a shape the rule follows; write it in a story object, or in a name or call one names`,
    );
  }
  for (const statement of census.assigned) {
    out.add(
      `${where(statement)}: a play assigned after its story is read by no rule; write it in the story object`,
    );
  }
  return [...out];
}

// Play members spelled `play:` or `play(` in code, comments left out. A
// regex knows no syntax, so it counts what an AST walk that missed a shape
// would not.
const SCANNED_PLAY = /(?<![\w$.])play\s*[:(]/g;
const COMMENTS = /\/\*[\s\S]*?\*\/|(^|[^:"'`\w])\/\/.*$/gm;

export const scannedPlays = (text: string): number =>
  (text.replace(COMMENTS, "$1").match(SCANNED_PLAY) ?? []).length;

const isStoryFile = (file: CensusFile) =>
  (file.area === "src" || file.area === "extensions") &&
  /\.stories\.tsx?$/.test(file.rel);

export const rule: CensusRule = {
  name: "story-play-tags",
  corpus: (tree) => tree.files.filter(isStoryFile),
  floors: (corpus) => {
    const scanned = corpus.reduce(
      (sum, file) => sum + scannedPlays(file.text),
      0,
    );
    const walked = corpus.reduce(
      (sum, file) =>
        sum + (file.source ? nodesIn(file.source, isPlayProperty).length : 0),
      0,
    );
    if (scanned === 0) return ["a scan of the story files finds no play"];
    return walked >= scanned
      ? []
      : [
          `a scan finds ${scanned} play members and the AST walk ${walked}, so the walk misses a shape`,
        ];
  },
  across: (corpus, tree) =>
    playFindings(playCensus(corpus, tree), readFileSync(waiverPath, "utf8")),
  advice:
    "A story play runs in a real browser, so its first body line says why: " +
    "`// browser: <behavior>` or `// state: <why no prop reaches it>` " +
    "(frontend/AGENTS.md, Where a frontend test goes). The waiver list " +
    `${WAIVER_FILE} only shrinks: never add a line.`,
};
