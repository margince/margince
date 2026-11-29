// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { join, relative, sep } from "node:path";
import ts from "typescript";
import { isPlayProperty } from "../../scripts/lib/story-play-keys";
import { importClosure, PlayWrites } from "../../scripts/lib/story-play-writes";
import {
  type PlayFunction,
  type StoryPlay,
  StoryPlays,
  type Unread,
} from "../../scripts/lib/story-plays";
import { stable } from "../../src/format/collate";
import {
  type CensusFile,
  type CensusRule,
  type CensusTree,
  frontendRoot,
  git,
  repoRoot,
} from "../tree";

// A story play runs in a real browser, the dearest layer a check can sit in.
// Its first line says what only a browser shows it. A check a lower layer can
// hold is then seen and moved (frontend/AGENTS.md, "Where a frontend test goes").
// The tag is the first comment of the body, blank lines before it allowed. A
// play that wraps another function is tagged once, and owns the reason for all.

// The later-write check does not follow a dynamic import(), nor see a play
// built through Object.fromEntries. A target cast to a DOM type gets the
// platform's exemption. A plain string key counts only with a function into a
// target typed with a play. A mocked .play on a non-DOM object in a module a
// story imports is a finding. Type the mock as the element, or keep it out.
// No story in the tree is written so, and each would cost a second walk.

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
const STATE = /^\/\/ state:/;
const STATE_TEXT = /^\/\/ state: .*\p{L}/u;
// Any opening `// word: text` reads as a tag, so a misspelled keyword fails
// rather than passing as prose. `contract-fetch:allow` has no space after its
// colon, so it stays a plain comment.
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
  if (STATE.test(comment)) {
    return STATE_TEXT.test(comment)
      ? "tagged"
      : {
          problem:
            "says no state: write `// state: <why no prop reaches it>`, a space after the colon",
        };
  }
  return LOOKS_LIKE_A_TAG.test(comment)
    ? {
        problem: `is shaped \`// word: text\`, so it reads as a tag, and it is no tag: ${SHAPE}; or reword the comment`,
      }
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

// The waiver list's length. It may only fall: a change that tags a play
// removes its line and lowers this number with it.
export const WAIVED_PLAYS = 2433;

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

export type BaseList =
  | Readonly<{ kind: "list"; keys: ReadonlySet<string>; at: string }>
  | Readonly<{ kind: "absent" }>
  | Readonly<{ kind: "skipped"; notice: string }>
  | Readonly<{ kind: "unread"; why: string }>;

const WAIVERS_FROM_REPO = `frontend/${WAIVER_FILE}`;

// CI=false or CI=0 is a local run, as check-ds-spacing.sh reads it.
const inCi = (env: NodeJS.ProcessEnv) =>
  !!env.CI && env.CI !== "false" && env.CI !== "0";

/** The first line git wrote, or the error itself when git never ran. */
function gitSaid(refused: Error): string {
  const stderr: unknown = Reflect.get(refused, "stderr");
  const text =
    typeof stderr === "string" && stderr.trim() !== ""
      ? stderr
      : refused.message;
  return text.trim().split("\n")[0] ?? "";
}

type Resolved =
  | Readonly<{ base: string }>
  | Readonly<{ unread: string }>
  | Readonly<{ skip: string }>;

// No base outside CI skips the comparison with a notice, and in CI fails, as
// check-ds-spacing.sh does. A named base must be a commit everywhere.
function resolveBase(env: NodeJS.ProcessEnv, run: typeof git): Resolved {
  const named = env.CENSUS_BASE;
  if (named?.startsWith("-")) {
    return { unread: `CENSUS_BASE=${named} is not a commit name` };
  }
  try {
    return named
      ? { base: run(["rev-parse", "--verify", `${named}^{commit}`]).trim() }
      : { base: run(["merge-base", "origin/main", "HEAD"]).trim() };
  } catch (refused) {
    if (!(refused instanceof Error)) throw refused;
    const said = gitSaid(refused);
    if (named) {
      return {
        unread: `CENSUS_BASE=${named} is not a commit in this clone (${said}); fetch it before the census`,
      };
    }
    const why = `no base to compare with (${said})`;
    return inCi(env)
      ? {
          unread: `${why}; set CENSUS_BASE to the commit this change is judged against`,
        }
      : { skip: `${why}; the waiver list's base check is skipped` };
  }
}

/**
 * The waiver list at the base a change is judged against: CENSUS_BASE, which
 * CI sets, or else the merge base with origin/main. A list the base lacks is
 * new, so every line passes.
 */
export function baseList(
  env: NodeJS.ProcessEnv = process.env,
  run: typeof git = git,
): BaseList {
  const resolved = resolveBase(env, run);
  if ("unread" in resolved) return { kind: "unread", why: resolved.unread };
  if ("skip" in resolved) return skipped(resolved.skip);
  try {
    const listed = run([
      "ls-tree",
      "--name-only",
      resolved.base,
      "--",
      WAIVERS_FROM_REPO,
    ]);
    if (listed.trim() === "") return { kind: "absent" };
    const text = run(["show", `${resolved.base}:${WAIVERS_FROM_REPO}`]);
    return {
      kind: "list",
      keys: new Set(readWaivers(text).lines.keys()),
      at: resolved.base.slice(0, 10),
    };
  } catch (refused) {
    if (!(refused instanceof Error)) throw refused;
    const why = `the base ${resolved.base.slice(0, 10)} cannot be read (${gitSaid(refused)})`;
    return inCi(env)
      ? { kind: "unread", why }
      : skipped(`${why}; the waiver list's base check is skipped`);
  }
}

function skipped(notice: string): BaseList {
  console.warn(`story-play-tags: ${notice}`);
  return { kind: "skipped", notice };
}

export type PlayCensus = Readonly<{
  stories: readonly (StoryPlay & { key: string })[];
  /** Play members in the corpus that no story reached. */
  unreached: readonly ts.Node[];
  /** Every write of a member named play in a story file or a module one
   * imports. That is an assignment by dot or key, compound ones too. It is
   * also `Object.defineProperty`, `defineProperties` or `assign`, and
   * `Reflect.defineProperty`, under any alias. */
  assigned: readonly ts.Node[];
  /** Parts of a module the rule could not read, such as a story filter. */
  unread: readonly Unread[];
  /** Story files the checked program holds no source for. */
  missing: readonly string[];
  /** Story files where a text scan finds more play members than the walk. */
  shortWalks: readonly string[];
}>;

/** Every story of the corpus with its play, and the play members it left. */
export function playCensus(
  corpus: readonly CensusFile[],
  tree: CensusTree,
): PlayCensus {
  const program = tree.checked();
  const checker = program.getTypeChecker();
  const plays = new StoryPlays(checker);
  const isPlay = (node: ts.Node) => isPlayProperty(node, checker);
  const sources = corpus.flatMap((file) => {
    const source = program.getSourceFile(file.path);
    return source ? [source] : [];
  });
  const shortWalks = corpus.flatMap((file) => {
    const source = program.getSourceFile(file.path);
    const scanned = source ? scannedPlays(source) : 0;
    const walked = source ? nodesIn(source, isPlay).length : 0;
    return walked < scanned
      ? [
          `${fromRepo(file.path)}: a scan finds ${counted(scanned, "play member")} and the AST walk ${walked}, so the walk misses a shape`,
        ]
      : [];
  });
  const stories = sources.flatMap((source) =>
    plays.stories(source).map((story) => ({
      ...story,
      key: `${fromRepo(source.fileName)}#${story.story}`,
    })),
  );
  const members = sources.flatMap((source) => nodesIn(source, isPlay));
  const assigned = new PlayWrites(program).in(
    importClosure(
      program,
      sources,
      (source) => tree.at(source.fileName) !== undefined,
    ),
  );
  // A play member copied in by a write is that write's finding alone.
  const written = new Set(assigned);
  const inWrite = (node: ts.Node): boolean =>
    written.has(node) || (node.parent !== undefined && inWrite(node.parent));
  return {
    stories,
    unreached: members.filter(
      (member) => !plays.reached.has(member) && !inWrite(member),
    ),
    assigned,
    unread: plays.unread,
    missing: corpus
      .filter((file) => program.getSourceFile(file.path) === undefined)
      .map((file) => fromRepo(file.path)),
    shortWalks,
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
        play.fns.some((fn) => tagOf(openingComment(fn)) === "untagged"),
    )
    .map(({ key }) => key)
    .sort(stable);

const counted = (count: number, noun: string) =>
  `${count} ${noun}${count === 1 ? "" : "s"}`;

/** Every finding over a census, once the waiver list's text is applied. */
export function playFindings(
  census: PlayCensus,
  waiverText: string,
  pinned = WAIVED_PLAYS,
  base: BaseList = { kind: "absent" },
): string[] {
  const waivers = readWaivers(waiverText);
  const untagged = new Set(untaggedKeys(census));
  // A wrong tag or an unresolved play fails on its own; its waiver stays
  // until the play is followed and tagged.
  const held = new Set<string>();
  const out = new Set<string>([
    ...census.missing.map(
      (path) =>
        `${path}: the checked program holds no source for this story file`,
    ),
    ...census.shortWalks,
    ...waivers.problems,
    ...pinFindings(waivers.lines.size, pinned),
    ...newLines(waivers, base),
  ]);
  for (const { key, play } of census.stories) {
    if (play.kind === "unresolved") {
      held.add(key);
      out.add(
        `${key} (${where(play.at)}): its play is ${play.why}, which this rule cannot follow to a function; name the function, or a call that returns one`,
      );
    } else if (play.kind === "function") {
      // Each function a story may run is checked on its own.
      for (const fn of play.fns) {
        const tag = tagOf(openingComment(fn));
        if (typeof tag === "object") {
          held.add(key);
          out.add(`${where(fn)}: the play's first line ${tag.problem}`);
        } else if (tag === "untagged" && !waivers.lines.has(key)) {
          out.add(
            `${key} (${where(fn)}): make the play's first body line \`// browser: <behavior>\` or \`// state: <why>\`, or move its check to a lower layer`,
          );
        }
      }
    }
  }
  const played = new Set(
    census.stories
      .filter(({ play }) => play.kind !== "none")
      .map(({ key }) => key),
  );
  for (const [key, line] of waivers.lines) {
    if (untagged.has(key) || held.has(key)) continue;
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
      `${where(statement)}: a play written after its story; declare a story's play in the story object, never write it later`,
    );
  }
  for (const { at, why } of census.unread) {
    out.add(
      `${where(at)}: ${why}, so this rule cannot tell which exports are stories`,
    );
  }
  return [...out];
}

// A line the base's list lacks would let a change swap a tagged play for an
// untagged one at the same count.
function newLines(waivers: Waivers, base: BaseList): string[] {
  if (base.kind === "unread") {
    return [
      `${WAIVER_FILE}: ${base.why}, so the list cannot be checked against its base`,
    ];
  }
  if (base.kind !== "list") return [];
  return [...waivers.lines]
    .filter(([key]) => !base.keys.has(key))
    .map(
      ([key, line]) =>
        `${WAIVER_FILE}:${line} ${key} is not on the list at ${base.at}; the list only shrinks, so tag the play instead`,
    );
}

function pinFindings(waived: number, pinned: number): string[] {
  if (waived > pinned) {
    return [
      `${WAIVER_FILE} waives ${counted(waived, "play")} and the pin is ${pinned}; the list only shrinks, so tag the play instead`,
    ];
  }
  return waived < pinned
    ? [
        `${WAIVER_FILE} waives ${counted(waived, "play")}; lower WAIVED_PLAYS in story-play-tags.census.ts to ${waived}`,
      ]
    : [];
}

// Play members in code: a property `play:`, or a method `play(` after `{` or
// `,`, never a call such as `play(context)`. The parser
// only marks what is not code: comments, strings, templates, regexes and JSX
// text. A regex then counts, so the scan does not lean on the walk it checks.
const SCANNED_PLAY =
  /(?<![\w$.?])play\s*:|[{,]\s*(?:async\s+)?\*?\s*play\s*\(/g;
const COMMENTS = /\/\*[\s\S]*?\*\/|\/\/[^\n]*/g;

const NOT_CODE = new Set([
  ts.SyntaxKind.StringLiteral,
  ts.SyntaxKind.NoSubstitutionTemplateLiteral,
  ts.SyntaxKind.TemplateHead,
  ts.SyntaxKind.TemplateMiddle,
  ts.SyntaxKind.TemplateTail,
  ts.SyntaxKind.RegularExpressionLiteral,
  ts.SyntaxKind.JsxText,
]);

export function scannedPlays(source: ts.SourceFile): number {
  const text = source.text.split("");
  const blank = (node: ts.Node) => {
    // A function called by name is no member, `play(context)` included.
    const called =
      ts.isCallExpression(node) && ts.isIdentifier(node.expression)
        ? node.expression
        : undefined;
    const hidden = NOT_CODE.has(node.kind) ? node : called;
    if (hidden) text.fill(" ", hidden.getStart(source), hidden.getEnd());
    ts.forEachChild(node, blank);
  };
  blank(source);
  const code = text.join("").replace(COMMENTS, " ");
  return (code.match(SCANNED_PLAY) ?? []).length;
}

const isStoryFile = (file: CensusFile) =>
  (file.area === "src" || file.area === "extensions") &&
  /\.stories\.tsx?$/.test(file.rel);

export const rule: CensusRule = {
  name: "story-play-tags",
  corpus: (tree) => tree.files.filter(isStoryFile),
  // A file whose walk falls short of its scan is a finding, shown beside the
  // rest. The floor holds only that the scan sees a play.
  floors: (corpus) =>
    corpus.some((file) => file.source && scannedPlays(file.source) > 0)
      ? []
      : ["a scan of the story files finds no play"],
  across: (corpus, tree) =>
    playFindings(
      playCensus(corpus, tree),
      readFileSync(waiverPath, "utf8"),
      WAIVED_PLAYS,
      baseList(),
    ),
  advice:
    "A story play's first body line says why it needs a browser. " +
    "frontend/AGENTS.md, Where a frontend test goes, holds the tags and the waiver list's rule.",
};
