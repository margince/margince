// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { relative, sep } from "node:path";
import ts from "typescript";
import { isPlayProperty } from "../../scripts/lib/story-play-keys";
import { importClosure, PlayWrites } from "../../scripts/lib/story-play-writes";
import {
  type PlayFunction,
  type StoryPlay,
  StoryPlays,
  type Unread,
} from "../../scripts/lib/story-plays";
import {
  type CensusFile,
  type CensusRule,
  type CensusTree,
  repoRoot,
} from "../tree";

// A story play runs in a real browser, the dearest layer a check can sit in.
// Its first line says what only a browser shows it. A check a lower layer can
// hold is then seen and moved (frontend/AGENTS.md, "Where a frontend test goes").
// The tag is the first comment of the body, blank lines before it allowed. A
// play that wraps another function is tagged once, and owns the reason for all.

// The later-write check does not follow a dynamic import(), nor see a play
// built through Object.fromEntries. A target cast to a DOM type gets the
// platform's exemption. A plain string key in `x[key] =` counts only with a
// function into a target typed with a play. A mocked .play on a non-DOM object in a module a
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

const counted = (count: number, noun: string) =>
  `${count} ${noun}${count === 1 ? "" : "s"}`;

const fromRepo = (path: string) =>
  relative(repoRoot, path).split(sep).join("/");

const where = (node: ts.Node) => {
  const source = node.getSourceFile();
  const { line } = source.getLineAndCharacterOfPosition(node.getStart());
  return `${fromRepo(source.fileName)}:${line + 1}`;
};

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

/** Every finding over a census. */
export function playFindings(census: PlayCensus): string[] {
  const out = new Set<string>([
    ...census.missing.map(
      (path) =>
        `${path}: the checked program holds no source for this story file`,
    ),
    ...census.shortWalks,
  ]);
  for (const { key, play } of census.stories) {
    if (play.kind === "unresolved") {
      out.add(
        `${key} (${where(play.at)}): its play is ${play.why}, which this rule cannot follow to a function; name the function, or a call that returns one`,
      );
    } else if (play.kind === "function") {
      // Each function a story may run is checked on its own.
      for (const fn of play.fns) {
        const tag = tagOf(openingComment(fn));
        if (typeof tag === "object") {
          out.add(`${where(fn)}: the play's first line ${tag.problem}`);
        } else if (tag === "untagged") {
          out.add(
            `${key} (${where(fn)}): make the play's first body line \`// browser: <behavior>\` or \`// state: <why>\`, or move its check to a lower layer`,
          );
        }
      }
    }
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
    // A type's members are no object's, so types are blanked whole.
    // A heritage clause's expression is code: `extends mix({ play: 1 })`.
    const typed =
      (ts.isTypeNode(node) && !ts.isExpressionWithTypeArguments(node)) ||
      ts.isInterfaceDeclaration(node);
    const hidden = NOT_CODE.has(node.kind) || typed ? node : called;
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
  across: (corpus, tree) => playFindings(playCensus(corpus, tree)),
  advice:
    "A story play's first body line says why it needs a browser. " +
    "frontend/AGENTS.md, Where a frontend test goes, holds the tags.",
};
