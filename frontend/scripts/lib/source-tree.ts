// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The walk the source-wide fitness functions share: which files a gate reads,
// how an import between them resolves, and where an extension's frontend
// layer is.
//
// Every gate that walks the tree asks these questions, and a second answer to
// one of them drifts: the gate whose walk is narrower reads a smaller tree and
// reports the same word, PASS.

import type { Dirent } from "node:fs";
import {
  existsSync,
  readdirSync,
  readFileSync,
  realpathSync,
  statSync,
} from "node:fs";
import { dirname, join, relative, resolve, sep } from "node:path";
import ts from "typescript";

// Every extension a bundler resolves. Not just the two a well-behaved unit
// writes: a `"main": "screen.jsx"` is a legal unit, and a gate whose coverage
// depends on which extension a file happens to carry is a gate with a way
// around it.
export const MODULE_FILE = /\.(ts|tsx|mts|cts|js|jsx|mjs|cjs)$/;

// filesUnder walks `dir` and returns every module file beneath it.
//
// node_modules is skipped by NAME at every level, which matters most inside an
// extension: pnpm links the host into
// extensions/<unit>/frontend/node_modules/@margince/frontend, so a walk that
// followed it would read the entire core tree as though the unit shipped it.
export function filesUnder(dir: string, seen = new Set<string>()): string[] {
  return filesMatching(dir, MODULE_FILE, seen);
}

// filesMatching is the walk itself, for a gate whose corpus is not modules —
// the type-scale gate reads `.css` as well as `.tsx`, and a second walker for
// it would be a second answer to node_modules and symlinks both.
export function filesMatching(
  dir: string,
  pattern: RegExp,
  seen = new Set<string>(),
): string[] {
  if (!existsSync(dir)) return [];
  const here = realpathSync(dir);
  if (seen.has(here)) return [];
  seen.add(here);
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = join(dir, entry.name);
    // A symlinked subdirectory is DESCENDED, for the same reason a symlinked
    // layer is followed: `Dirent.isDirectory()` is false for one, so the files
    // under `frontend/vendor -> ../../elsewhere` were never collected and so
    // never judged — the gate read past them in silence. A bundler follows the
    // link and ships what is behind it.
    if (isDirectory(entry, full)) {
      return entry.name === "node_modules"
        ? []
        : filesMatching(full, pattern, seen);
    }
    return pattern.test(entry.name) ? [full] : [];
  });
}

// isDirectory answers for a symlink what `Dirent.isDirectory()` will not: it is
// false for every link, so both walks used to treat a linked directory as a
// file and skip it. A broken link answers false rather than throwing.
function isDirectory(entry: Dirent, full: string): boolean {
  return entry.isSymbolicLink()
    ? existsSync(full) && statSync(full).isDirectory()
    : entry.isDirectory();
}

// extensionLayers returns every directory named `frontend` under `root`, at ANY
// depth. The shell gates these replaced globbed `extensions/*/frontend`, so a
// unit that nested one was invisible to them — latent in today's tree, which
// has only top-level layers, and latent is exactly how a walk-shape hole
// survives to bite somebody later.
export function extensionLayers(
  root: string,
  visited = { walked: new Set<string>(), emitted: new Set<string>() },
): string[] {
  if (!existsSync(root)) return [];
  // TWO sets, keyed on real paths, and they are not interchangeable.
  //
  //   walked  — directories recursed THROUGH. Without it a cycle (`a/loop -> ..`
  //             is enough) recurses until the stack gives out, and the gate dies
  //             instead of reporting.
  //   emitted — layers already RETURNED. Two parents can reach one layer —
  //             `a/frontend` real, `b/frontend` a link to it — and those parents
  //             are distinct real paths, so both are visited and the layer came
  //             back twice: every file judged twice, every finding reported
  //             twice.
  //
  // One set for both jobs looks like the tidier version and drops a real layer:
  // a directory walked through on the way to nothing, whose real path is also a
  // layer's target, marks that layer seen before it is ever returned. That is
  // `unit/frontend -> elsewhere` where `elsewhere` sits beside it, and the walk
  // reaches `elsewhere` first.
  const here = realpathSync(root);
  if (visited.walked.has(here)) return [];
  visited.walked.add(here);
  return readdirSync(root, { withFileTypes: true }).flatMap((entry) => {
    if (entry.name === "node_modules") return [];
    const full = join(root, entry.name);
    // A symlink is FOLLOWED, layer or not. `Dirent.isDirectory()` is false for
    // one, so both a linked layer and a unit hidden behind a linked parent were
    // absent from the walk rather than refused — and the census floor stays
    // green off the other units, so nothing notices. Git commits symlinks, so
    // such a unit ships in a PR that looks like two ordinary files.
    if (!isDirectory(entry, full)) return [];
    if (entry.name !== "frontend") return extensionLayers(full, visited);
    const real = realpathSync(full);
    if (visited.emitted.has(real)) return [];
    visited.emitted.add(real);
    return [full];
  });
}

// The layers gen-composition mounts (collectUnitFrontend): a `frontend/` with a
// package.json. A unit shipping copy alone (frontend/i18n) holds no source.
export function extensionPackageLayers(root: string): string[] {
  return extensionLayers(root).filter((layer) =>
    existsSync(join(layer, "package.json")),
  );
}

// The files of every extension layer that match `pattern`, less a built
// `dist/`: output a gate on source would judge twice, once as its source.
export function extensionFilesMatching(
  root: string,
  pattern: RegExp,
): string[] {
  return extensionLayers(root).flatMap((layer) =>
    filesMatching(layer, pattern).filter(
      (file) => !relative(layer, file).split(sep).includes("dist"),
    ),
  );
}

// scriptKindFor picks the dialect to parse a file as. ONE answer, because there
// were two: the native-control gate read a `.js` as TypeScript and the
// extension-import gate read it as JavaScript, neither stating why, in the pair
// this module exists to stop from drifting.
//
// `.ts` must NOT be asked for TSX — `<T>()` there is a type argument, and
// asking would misparse every ordinary generic. That is the whole reason the
// distinction exists; everything else follows from it.
export function scriptKindFor(path: string): ts.ScriptKind {
  if (/\.(tsx|jsx)$/.test(path)) return ts.ScriptKind.TSX;
  if (/\.(js|mjs|cjs)$/.test(path)) return ts.ScriptKind.JS;
  return ts.ScriptKind.TS;
}

// The name a detector parses a non-TSX file under to see its JSX. It always ends
// in `.tsx`, so a detector that re-reads itself under it stops after one step.
export function tsxNameFor(path: string): string {
  return scriptKindFor(path) === ts.ScriptKind.TSX ? path : `${path}.tsx`;
}

// A unit's screen is shipped UI in the same bundle, so a gate stopping at
// frontend/src would hold the core to a standard the extension tier escapes.
export function extensionFrontendFiles(extensionsDir: string): string[] {
  // A fresh visited set per layer, and NOT `.flatMap(filesUnder)` — a bare
  // reference hands flatMap's INDEX to the second parameter, so layer 1 walks
  // with `1` where a Set belongs. The compiler catches it; the shape is worth
  // naming because the point-free version is the one that looks tidier.
  return extensionLayers(extensionsDir).flatMap((layer) => filesUnder(layer));
}

// parseSource is the ONE way this tree turns source text into a syntax tree.
//
// Every source-wide gate used to call `ts.createSourceFile` itself, and the
// calls disagreed in the two arguments that change what a walk sees: the
// language target and the script kind. One gate read a `.ts` file as TSX, where
// a generic arrow is an unclosed element and everything after it is parse
// recovery; another read it as TS. Both reported PASS over trees they had read
// differently. The dialect comes from `scriptKindFor`, the target is the newest
// the compiler knows, and parent pointers are always set, because a walk that
// asks a node for its parent gets `undefined` and a silent non-match otherwise.
//
// `path` names the file for diagnostics and the dialect; `text` is what is
// parsed, so a fixture or a prefiltered read can be handed in directly.
//
// The last tree parsed for each path is kept and handed back for the same
// text, which can only parse the same way. A gate that walks the corpus once
// per rule, or an import graph from many entry points, asks for the same files
// again and again. The cache lives as long as this module does: one test file
// under vitest's isolation.
const parsedSources = new Map<string, ts.SourceFile>();

export function parseSource(path: string, text: string): ts.SourceFile {
  const known = parsedSources.get(path);
  if (known?.text === text) return known;
  const parsed = parseUncached(path, text);
  parsedSources.set(path, parsed);
  return parsed;
}

// parseUncached is parseSource for a walk that calls getChildren. That call
// keeps every token it makes on the tree, and the cache would hold them all.
export function parseUncached(path: string, text: string): ts.SourceFile {
  return ts.createSourceFile(
    path,
    text,
    ts.ScriptTarget.Latest,
    true,
    scriptKindFor(path),
  );
}

// sourceFileAt is parseSource for a committed file, read once for the run.
export function sourceFileAt(path: string): ts.SourceFile {
  return parseSource(path, sourceTextAt(path));
}

// sourceTextAt is sourceFileAt for a gate that reads text rather than syntax:
// one read per file per run, however many rules ask. Both answer with the file
// as it was first read: the committed tree does not change during a run. A
// test reading back a file it rewrites uses readFileSync.
const sourceTexts = new Map<string, string>();

export function sourceTextAt(path: string): string {
  const known = sourceTexts.get(path);
  if (known !== undefined) return known;
  const text = readFileSync(path, "utf8");
  sourceTexts.set(path, text);
  return text;
}

// Vite's default `resolve.extensions`, in its order, tried on the exact path and
// then as a directory's `index`. `.json` is left out: it is data, not a module.
const RESOLVED_EXTENSIONS = [".mjs", ".js", ".mts", ".ts", ".jsx", ".tsx"];

// A module FILE: taking the directory `./x` would end a walk before its
// `index.tsx`, and `./x.css` is no module a walk can parse.
export function isModuleOnDisk(path: string): boolean {
  return MODULE_FILE.test(path) && existsSync(path) && statSync(path).isFile();
}

// moduleAt is the file a bundler loads for an extensionless absolute `base`.
// `isModule` lets a caller resolve against the files it read instead of the disk.
export function moduleAt(
  base: string,
  isModule: (path: string) => boolean = isModuleOnDisk,
): string | null {
  const candidates = [
    base,
    ...RESOLVED_EXTENSIONS.map((extension) => base + extension),
    ...RESOLVED_EXTENSIONS.map((extension) => join(base, `index${extension}`)),
  ];
  return candidates.find(isModule) ?? null;
}

// resolveRelative resolves `./x` or `../x` beside `fromFile`. A bare specifier
// is a package or an alias, which only the caller knows how to map, so it is null.
export function resolveRelative(
  fromFile: string,
  specifier: string,
  isModule: (path: string) => boolean = isModuleOnDisk,
): string | null {
  return specifier.startsWith(".")
    ? moduleAt(resolve(dirname(fromFile), specifier), isModule)
    : null;
}

type Specifier = Readonly<{
  text: string;
  typeOnly: boolean;
  dynamic: boolean;
}>;

// Each node's imports are read once a run, whichever edges a caller asks for.
const specifiersOf = new WeakMap<ts.Node, readonly Specifier[]>();

// moduleSpecifiers lists what `source` imports, statically or by `import()`.
// "values" drops only `import type` and `export type … from`, the forms erased.
export function moduleSpecifiers(
  source: ts.Node,
  edges: "all" | "values" | "static",
): string[] {
  let specifiers = specifiersOf.get(source);
  if (specifiers === undefined) {
    specifiers = specifiersIn(source);
    specifiersOf.set(source, specifiers);
  }
  return specifiers
    .filter(
      ({ typeOnly, dynamic }) =>
        (edges === "all" || !typeOnly) && (edges !== "static" || !dynamic),
    )
    .map(({ text }) => text);
}

function specifiersIn(source: ts.Node): Specifier[] {
  const found: Specifier[] = [];
  const visit = (node: ts.Node): void => {
    const declared = declaredSpecifier(node);
    if (declared !== null) found.push(declared);
    const specifier = ts.isCallExpression(node) ? node.arguments[0] : undefined;
    if (
      ts.isCallExpression(node) &&
      node.expression.kind === ts.SyntaxKind.ImportKeyword &&
      specifier !== undefined &&
      ts.isStringLiteralLike(specifier)
    ) {
      found.push({ text: specifier.text, typeOnly: false, dynamic: true });
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return found;
}

function declaredSpecifier(node: ts.Node): Specifier | null {
  if (!ts.isImportDeclaration(node) && !ts.isExportDeclaration(node)) {
    return null;
  }
  const specifier = node.moduleSpecifier;
  if (specifier === undefined || !ts.isStringLiteral(specifier)) return null;
  // Not the inline `{ type X }`: under verbatimModuleSyntax it emits
  // `import {} from "m"`, and the module still loads.
  const typeOnly = ts.isImportDeclaration(node)
    ? node.importClause?.phaseModifier === ts.SyntaxKind.TypeKeyword
    : node.isTypeOnly;
  return { text: specifier.text, typeOnly, dynamic: false };
}

// Every literal piece of a JSX `className`, however the caller composed it. A
// piece that runs into an expression keeps its tail: `rmap-pill-${x}` reads
// as `rmap-pill-`, a prefix of every class it can become.
export function classNameLiterals(
  attribute: ts.JsxAttribute | undefined,
): string[] {
  if (!attribute?.initializer) return [];
  const out: string[] = [];
  const visit = (node: ts.Node) => {
    if (ts.isStringLiteral(node) || ts.isNoSubstitutionTemplateLiteral(node)) {
      out.push(node.text);
    }
    if (ts.isTemplateExpression(node)) {
      out.push(node.head.text);
      for (const span of node.templateSpans) out.push(span.literal.text);
    }
    ts.forEachChild(node, visit);
  };
  visit(attribute.initializer);
  return out;
}

// The compiler options the app itself is built with. Borrowed rather than
// restated, because the path aliases are how an extension screen's imports
// resolve at all.
export function appCompilerOptions(frontendRoot: string): ts.CompilerOptions {
  const config = ts.getParsedCommandLineOfConfigFile(
    join(frontendRoot, "tsconfig.app.json"),
    {},
    {
      ...ts.sys,
      onUnRecoverableConfigFileDiagnostic: (diagnostic) => {
        throw new Error(
          ts.flattenDiagnosticMessageText(diagnostic.messageText, " "),
        );
      },
    },
  );
  if (config === undefined) {
    throw new Error("tsconfig.app.json did not parse");
  }
  return config.options;
}

// A typed program over the swept corpus, not over the project's file list. The
// project excludes every test and never reaches `extensions/`, so its list
// would read a smaller tree and report the same word, PASS.
export function programOver(files: string[], frontendRoot: string): ts.Program {
  return ts.createProgram(files, appCompilerOptions(frontendRoot));
}

// Every planted program reads the same lib, contract and React declarations,
// and a declaration file does not change during a run.
const declarations = new Map<string, ts.SourceFile>();

/** The host's own read, with each declaration file parsed once a run. */
export function sharedDeclarations(
  host: ts.CompilerHost,
): ts.CompilerHost["getSourceFile"] {
  const read = host.getSourceFile.bind(host);
  return (name, version, onError, create) => {
    if (create === true || !name.endsWith(".d.ts")) {
      return read(name, version, onError, create);
    }
    const { languageVersion, impliedNodeFormat, jsDocParsingMode } =
      typeof version === "object" ? version : { languageVersion: version };
    const key = [languageVersion, impliedNodeFormat, jsDocParsingMode, name];
    const known = declarations.get(key.join(":"));
    if (known !== undefined) return known;
    const parsed = read(name, version, onError, create);
    if (parsed !== undefined) declarations.set(key.join(":"), parsed);
    return parsed;
  };
}

// A program over one virtual file of planted cases, typed against the real
// tree. A gate shows with it that each shape it claims to see fails.
export function plantedProgram(
  fixture: string,
  source: string,
  frontendRoot: string,
): ts.Program {
  const options = appCompilerOptions(frontendRoot);
  const host = ts.createCompilerHost(options, true);
  const readReal = sharedDeclarations(host);
  host.getSourceFile = (name, version, onError, shouldCreate) =>
    name === fixture
      ? parseSource(name, source)
      : readReal(name, version, onError, shouldCreate);
  host.fileExists = (name) => name === fixture || ts.sys.fileExists(name);
  host.readFile = (name) => (name === fixture ? source : ts.sys.readFile(name));
  return ts.createProgram([fixture], options, host);
}

// checkedProgram is a type-checked program over `roots`, for a gate that has to
// know what a name REFERS to rather than how it is spelled: a renamed import, a
// namespace read or a function passed uncalled. It is built here so this file
// stays the one place the frontend calls the compiler, and every source file it
// reads goes through parseSource.
//
// `overlay` holds files that exist only in memory, for a gate's planted cases.
// Options come from the app's own tsconfig, so imports resolve the way the
// build resolves them.
export function checkedProgram(
  configPath: string,
  roots: readonly string[],
  overlay: ReadonlyMap<string, string> = new Map(),
): { program: ts.Program; checker: ts.TypeChecker } {
  const read = ts.readConfigFile(configPath, ts.sys.readFile);
  const parsed = ts.parseJsonConfigFileContent(
    read.config,
    ts.sys,
    dirname(configPath),
  );
  const options = { ...parsed.options, noEmit: true, incremental: false };
  const host = ts.createCompilerHost(options, true);
  const readFile = host.readFile.bind(host);
  const fileExists = host.fileExists.bind(host);
  host.readFile = (file) => overlay.get(file) ?? readFile(file);
  host.fileExists = (file) => overlay.has(file) || fileExists(file);
  host.getSourceFile = (file) => {
    const text = overlay.get(file) ?? readFile(file);
    return text === undefined ? undefined : parseSource(file, text);
  };
  const program = ts.createProgram([...roots], options, host);
  return { program, checker: program.getTypeChecker() };
}
