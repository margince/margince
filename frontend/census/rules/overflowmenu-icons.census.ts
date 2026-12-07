// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Overflow-menu gate: a menu's rows lead with a glyph, all of them or none,
// and the glyph comes from the verb's key in design-system/actionicons.ts.
// A glyph drawn by hand is a second answer to which glyph a verb has.
//
// 1. No glyph is written by hand inside a menu, nor inside a wrapper that
//    renders its children into one. Not an item's own component
//    (`<ArchiveAction />`): OverflowMenu reports a row with no glyph in
//    development, and the story run fails on that report.
// 2. Every menu states `glyphs=`. In a menu of glyphs every `<Button>` row
//    names its `action=`; in any other menu none does.
// 3. `glyphs="none"` is for a pick list or a list of places, named in
//    WORDS_ONLY with why.
// 4. A menu that states nothing yet is counted per file in ACCEPTED, which
//    only shrinks.

import ts from "typescript";
import { mayHoldLiteral } from "../../scripts/lib/literal-text";
import { parseSource } from "../../scripts/lib/source-tree";
import type { CensusFile, CensusRule } from "../tree";

// The menu this gate is about, named once. overflowmenu-icons.test.ts checks
// it against the design system, so a rename fails instead of emptying the
// census.
export const MENU = "OverflowMenu";
const GLYPH_PACKAGE = "lucide-react";

/** Every local name in this file that resolves to a glyph from the icon set. */
function glyphImports(source: ts.SourceFile): Set<string> {
  const names = new Set<string>();
  for (const statement of source.statements) {
    if (
      !ts.isImportDeclaration(statement) ||
      !ts.isStringLiteral(statement.moduleSpecifier) ||
      statement.moduleSpecifier.text !== GLYPH_PACKAGE
    ) {
      continue;
    }
    const clause = statement.importClause;
    if (!clause) {
      continue;
    }
    // `import Mail from` and `import * as Icons from` both bind a glyph to one
    // name. The tag reads `Mail` or `Icons.Mail`, and the root of a qualified tag
    // is matched below, so one set holds both.
    if (clause.name) {
      names.add(clause.name.text);
    }
    if (clause.namedBindings) {
      if (ts.isNamespaceImport(clause.namedBindings)) {
        names.add(clause.namedBindings.name.text);
      } else {
        for (const element of clause.namedBindings.elements) {
          names.add(element.name.text);
        }
      }
    }
  }
  return names;
}

function isElement(
  node: ts.Node,
): node is ts.JsxElement | ts.JsxSelfClosingElement {
  return ts.isJsxElement(node) || ts.isJsxSelfClosingElement(node);
}

function tagOf(
  node: ts.JsxElement | ts.JsxSelfClosingElement,
  source: ts.SourceFile,
): string {
  const tag = ts.isJsxElement(node)
    ? node.openingElement.tagName
    : node.tagName;
  return tag.getText(source);
}

/**
 * Why this tag is a glyph rather than a word, or undefined when it is neither.
 *
 * The three answers are the three ways a glyph reaches the markup. Each is
 * named in the finding, because each sends the author to a different line.
 */
function glyphReason(tag: string, glyphs: ReadonlySet<string>): string {
  // `Icons.Mail` is the namespace form; the root is what the import bound.
  const root = tag.split(".")[0];
  const leaf = tag.split(".").at(-1) ?? tag;
  if (glyphs.has(root)) {
    return `\`${tag}\` is a glyph from ${GLYPH_PACKAGE}`;
  }
  if (tag === "svg") {
    return "an `<svg>` is drawn here";
  }
  if (/Icon$/.test(leaf) && leaf !== "Icon") {
    return `\`${tag}\` is named as a glyph`;
  }
  return "";
}

type Finding = Readonly<{ file: string; line: number; why: string }>;

type ModuleText = Readonly<{ path: string; text: string }>;

type ComponentFunction =
  | ts.FunctionDeclaration
  | ts.ArrowFunction
  | ts.FunctionExpression;

type Component = Readonly<{ name: string; fn: ComponentFunction }>;

function componentsOf(source: ts.SourceFile): Component[] {
  const found: Component[] = [];
  const visit = (node: ts.Node) => {
    if (ts.isFunctionDeclaration(node) && node.name) {
      found.push({ name: node.name.text, fn: node });
    }
    if (
      ts.isVariableDeclaration(node) &&
      ts.isIdentifier(node.name) &&
      node.initializer &&
      (ts.isArrowFunction(node.initializer) ||
        ts.isFunctionExpression(node.initializer))
    ) {
      found.push({ name: node.name.text, fn: node.initializer });
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return found;
}

/** The names a component reads its children by: `children`, and any rename. */
function childrenNames(fn: ComponentFunction): Set<string> {
  const names = new Set(["children"]);
  const props = fn.parameters[0]?.name;
  if (props && ts.isObjectBindingPattern(props)) {
    for (const element of props.elements) {
      const key = element.propertyName ?? element.name;
      if (
        ts.isIdentifier(key) &&
        key.text === "children" &&
        ts.isIdentifier(element.name)
      ) {
        names.add(element.name.text);
      }
    }
  }
  return names;
}

function rendersChildrenInto(
  component: Component,
  source: ts.SourceFile,
  menus: ReadonlySet<string>,
): boolean {
  const names = childrenNames(component.fn);
  const passed = (node: ts.Node): boolean =>
    (ts.isIdentifier(node) && names.has(node.text)) ||
    (ts.isPropertyAccessExpression(node) && node.name.text === "children") ||
    ts.forEachChild(node, passed) === true;
  const inMenu = (node: ts.Node): boolean =>
    (ts.isJsxElement(node) &&
      menus.has(tagOf(node, source)) &&
      node.children.some(passed)) ||
    ts.forEachChild(node, inMenu) === true;
  return component.fn.body !== undefined && inMenu(component.fn.body);
}

/** The menu's tag and every component that renders its children into it,
 *  wrappers of wrappers included, read from the modules so none is missed. */
export function menuTags(modules: readonly ModuleText[]): Set<string> {
  const read = new Map<
    ModuleText,
    { component: Component; source: ts.SourceFile }[]
  >();
  const componentsIn = (module: ModuleText) => {
    const known = read.get(module);
    if (known) return known;
    const source = parseSource(module.path, module.text);
    const found = componentsOf(source).map((component) => ({
      component,
      source,
    }));
    read.set(module, found);
    return found;
  };
  const menus = new Set([MENU]);
  let grew = true;
  while (grew) {
    grew = false;
    // A component renders into a menu only where its module spells that menu.
    const spelled = spellingOf(menus);
    for (const module of modules.filter((each) =>
      mayHoldLiteral(each, spelled),
    )) {
      for (const { component, source } of componentsIn(module)) {
        if (
          !menus.has(component.name) &&
          rendersChildrenInto(component, source, menus)
        ) {
          menus.add(component.name);
          grew = true;
        }
      }
    }
  }
  return menus;
}

const spellingOf = (menus: ReadonlySet<string>) =>
  new RegExp([...menus].map((name) => name.replaceAll("$", "\\$")).join("|"));

/**
 * Every glyph written by hand inside an overflow menu in one file. A row's
 * glyph comes from its `action=` key, never from markup of its own.
 *
 * Taken as text, not read from the path, so the planted cases run the same
 * function the tree does.
 */
export function glyphsInMenus(
  file: string,
  text: string,
  menus: ReadonlySet<string> = new Set([MENU]),
): Finding[] {
  if (!mayHoldLiteral({ text }, spellingOf(menus))) return [];
  const source = parseSource(file, text);
  const glyphs = glyphImports(source);
  const findings: Finding[] = [];

  const inspect = (node: ts.Node) => {
    if (isElement(node)) {
      const why = glyphReason(tagOf(node, source), glyphs);
      if (why) {
        const { line } = source.getLineAndCharacterOfPosition(
          node.getStart(source),
        );
        findings.push({ file, line: line + 1, why });
      }
    }
    ts.forEachChild(node, inspect);
  };

  const visit = (node: ts.Node) => {
    if (ts.isJsxElement(node) && menus.has(tagOf(node, source))) {
      // The children only: the menu's trigger draws the ellipsis, the one glyph that
      // is the control itself.
      for (const child of node.children) {
        inspect(child);
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return findings;
}

/** How a menu says what its rows lead with. `computed` is a value read at run time. */
type Stated = "action" | "none" | "unstated" | "computed";

function attributeOf(
  opening: ts.JsxOpeningLikeElement,
  name: string,
  source: ts.SourceFile,
): ts.JsxAttribute | undefined {
  return opening.attributes.properties.find(
    (each): each is ts.JsxAttribute =>
      ts.isJsxAttribute(each) && each.name.getText(source) === name,
  );
}

/** The string an attribute holds, written as `a="x"` or `a={"x"}`. */
function literalOf(attribute: ts.JsxAttribute | undefined): string | undefined {
  const value = attribute?.initializer;
  if (value && ts.isStringLiteral(value)) return value.text;
  if (
    value &&
    ts.isJsxExpression(value) &&
    value.expression &&
    ts.isStringLiteralLike(value.expression)
  ) {
    return value.expression.text;
  }
  return undefined;
}

function openingOf(
  node: ts.JsxElement | ts.JsxSelfClosingElement,
): ts.JsxOpeningLikeElement {
  return ts.isJsxElement(node) ? node.openingElement : node;
}

function statedBy(
  opening: ts.JsxOpeningLikeElement,
  source: ts.SourceFile,
): Stated {
  const attribute = attributeOf(opening, "glyphs", source);
  if (!attribute) return "unstated";
  const value = literalOf(attribute);
  return value === "action" || value === "none" ? value : "computed";
}

export type MenuReading = Readonly<{
  /** Menus that state no `glyphs=`. */
  unstated: number;
  /** The lines of menus that state `glyphs="none"`. */
  wordsOnly: readonly number[];
  /** Every `<OverflowMenu>` read, stated or not. */
  menus: number;
  findings: readonly Finding[];
}>;

/** What each `<OverflowMenu>` in one file states, and the rows that disagree with it. */
export function readMenus(file: string, text: string): MenuReading {
  if (!text.includes(`<${MENU}`)) {
    return { unstated: 0, wordsOnly: [], menus: 0, findings: [] };
  }
  const source = parseSource(file, text);
  const lineOf = (node: ts.Node) =>
    source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1;
  const findings: Finding[] = [];
  const wordsOnly: number[] = [];
  let unstated = 0;
  let menus = 0;

  // A nested menu is judged as its own, so the walk stops at one.
  const rows = (node: ts.Node, stated: Stated) => {
    if (isElement(node) && tagOf(node, source) === MENU) return;
    if (isElement(node) && tagOf(node, source) === "Button") {
      const opening = openingOf(node);
      const keyed = attributeOf(opening, "action", source) !== undefined;
      const variant = literalOf(attributeOf(opening, "variant", source));
      const marked = variant === "ai" || variant === "aiQuiet";
      if (stated === "action" && !keyed && !marked) {
        findings.push({
          file,
          line: lineOf(node),
          why: "a row of a menu that draws glyphs names no `action=`",
        });
      }
      if ((stated === "none" || stated === "unstated") && keyed) {
        findings.push({
          file,
          line: lineOf(node),
          why: 'a row names `action=` in a menu that draws no glyphs; state `glyphs="action"` and key every row',
        });
      }
    }
    ts.forEachChild(node, (child) => rows(child, stated));
  };

  const visit = (node: ts.Node) => {
    if (isElement(node) && tagOf(node, source) === MENU) {
      menus += 1;
      const stated = statedBy(openingOf(node), source);
      if (stated === "unstated") unstated += 1;
      if (stated === "none") wordsOnly.push(lineOf(node));
      if (ts.isJsxElement(node)) {
        for (const child of node.children) rows(child, stated);
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return { unstated, wordsOnly, menus, findings };
}

/**
 * Menus whose rows are places or picks, not verbs, so no glyph leads them.
 * A file here may state `glyphs="none"`; nowhere else may.
 */
export const WORDS_ONLY = new Map<string, string>([
  [
    "src/design-system/recordtabs.tsx",
    "More sections lists the tabs that did not fit on the row: places",
  ],
  [
    "src/design-system/overflowmenu.stories.tsx",
    "the button and chip faces are shown on a list of places and a pick list",
  ],
]);

/**
 * Menus that state no `glyphs=` yet, counted per file. Migrating a menu
 * lowers its file's count, and the last one deletes the line. Never raise one.
 */
export const ACCEPTED = new Map<string, number>([
  ["src/components/filerowverbs.tsx", 1],
  ["src/components/messenger/messenger.account.tsx", 1],
  ["src/components/taskactions.tsx", 1],
  ["src/components/taskreminder.tsx", 1],
  ["src/design-system/companycard.stories.tsx", 1],
  ["src/design-system/datatable.stories.tsx", 1],
  ["src/design-system/dealcard.tsx", 1],
  ["src/design-system/decisioncard.verbs.tsx", 1],
  ["src/design-system/imageslot.tsx", 1],
  ["src/design-system/listsurface.tsx", 1],
  ["src/design-system/listtable.stories.tsx", 2],
  ["src/design-system/panel.stories.tsx", 1],
  ["src/design-system/projectlinks.tsx", 1],
  ["src/design-system/providerrow.stories.tsx", 1],
  ["src/features/analytics/analytics.tabverbs.tsx", 1],
  ["src/features/analytics/reporting.report.tsx", 1],
  ["src/features/automations/agent-clients.tsx", 1],
  ["src/features/automations/automations.instances.tsx", 1],
  ["src/features/automations/connected-agents.tsx", 1],
  ["src/features/booking/meeting-calendar.tsx", 1],
  ["src/features/booking/meeting-links.tsx", 1],
  ["src/features/capture/blocked-domains.tsx", 1],
  ["src/features/capture/capture-awaiting.tsx", 1],
  ["src/features/capture/capture-exclusions.tsx", 1],
  ["src/features/capture/capture-senders.tsx", 1],
  ["src/features/capture/connection-account.tsx", 1],
  ["src/features/capture/connectors.business.tsx", 1],
  ["src/features/capture/connectors.telegrambusiness.tsx", 1],
  ["src/features/capture/integrations-provider-credential.tsx", 1],
  ["src/features/companies/companycontracts.tsx", 1],
  ["src/features/companies/companyheader.tsx", 1],
  ["src/features/contacts/contactactions.tsx", 1],
  ["src/features/contacts/contactmeetings.waiting.tsx", 1],
  ["src/features/contacts/contactrecordactions.stories.tsx", 1],
  ["src/features/deals/deal360/dealactions.tsx", 1],
  ["src/features/deals/dealroomaccess.tsx", 1],
  ["src/features/deals/dealroompage.tsx", 1],
  ["src/features/deals/offertemplates.tsx", 1],
  ["src/features/deals/products.tsx", 1],
  ["src/features/leads/leads.actions.tsx", 1],
  ["src/features/leads/leadvocab.rows.tsx", 1],
  ["src/features/lists/filterhead.stories.tsx", 1],
  ["src/features/lists/filterslibrary.tsx", 1],
  ["src/features/lists/filterview.tsx", 1],
  ["src/features/lists/listlibrary.tsx", 2],
  ["src/features/lists/listpage.tsx", 1],
  ["src/features/lists/listrules.stories.tsx", 1],
  ["src/features/lists/tagadmin.tsx", 1],
  ["src/features/mail/emailreply.tsx", 1],
  ["src/features/privacy/noticecases.tsx", 1],
  ["src/features/privacy/privacy.purposeactions.tsx", 1],
  ["src/features/projects/project360.tsx", 1],
  ["src/features/records/customfields.table.tsx", 1],
  ["src/features/records/timelineactions.tsx", 1],
  ["src/features/settings/legalentities.tsx", 1],
  ["src/features/settings/lossreasons.tsx", 1],
  ["src/features/settings/oauth-apps-card.tsx", 2],
  ["src/features/settings/partnerstages.tsx", 1],
  ["src/features/settings/settings-passports.tsx", 1],
  ["src/features/settings/settings.stageverbs.tsx", 1],
  ["src/features/settings/sharedmailboxes.tsx", 1],
  ["src/features/settings/users-access.tsx", 1],
  ["src/features/settings/users-memberverbs.tsx", 1],
  ["src/features/settings/webforms.tsx", 1],
  ["src/features/settings/webhooks.tsx", 1],
  ["src/features/voice-knowledge/knowledge.documents.tsx", 1],
  ["src/features/voice-knowledge/knowledge.tsx", 1],
  ["src/features/voice-knowledge/voice-samples.tsx", 1],
  ["src/features/voice-knowledge/voice-versions.tables.tsx", 1],
  ["src/features/worklist/worklist.rowverbs.tsx", 1],
]);

/** Each file's menus that state nothing, held to its ACCEPTED count both ways. */
export function unstatedAgainst(
  found: ReadonlyMap<string, number>,
  accepted: ReadonlyMap<string, number>,
): string[] {
  const files = [...new Set([...found.keys(), ...accepted.keys()])].sort();
  return files.flatMap((rel) => {
    const now = found.get(rel) ?? 0;
    const allowed = accepted.get(rel) ?? 0;
    if (now > allowed) {
      return [
        `${rel}: ${now} <${MENU}> state no glyphs= where ACCEPTED allows ${allowed}`,
      ];
    }
    if (now < allowed) {
      return [
        `ACCEPTED allows ${allowed} menus with no glyphs= in ${rel}, which now has ${now}; lower the count or delete the line`,
      ];
    }
    return [];
  });
}

// Stories and tests are read for a glyph drawn by hand: a menu in a story is
// a menu a reader is shown. A test's menu ships nothing, so it states no
// glyphs. A unit's screen is shipped UI in the same bundle, so the extension
// layers are read too.
const surfaces = (file: CensusFile) =>
  (file.area === "src" || file.area === "extensions") &&
  file.path.endsWith(".tsx");

const shown = (file: CensusFile) => !file.path.endsWith(".test.tsx");

// Today's tree holds more than 80 menus outside its tests. A walk that reads
// far fewer has lost part of the tree, and would pass every ACCEPTED line it
// no longer reaches as a file that has lost its menus.
const MENU_FLOOR = 60;

export const rule: CensusRule = {
  name: "overflowmenu-icons",
  corpus: (tree) => tree.files.filter(surfaces),
  // Three floors, because each can fall while the others hold. An empty walk,
  // a detector that matches no menu, and a reader that counts too few all pass
  // a clean tree.
  floors: (corpus) => {
    const read = corpus
      .filter(shown)
      .reduce((sum, file) => sum + readMenus(file.path, file.text).menus, 0);
    return [
      ...(corpus.length > 100 ? [] : ["fewer than 100 .tsx files were read"]),
      ...(corpus.some((file) => file.area === "extensions")
        ? []
        : ["the census reached no extension frontend layer"]),
      ...(read >= MENU_FLOOR
        ? []
        : [
            `only ${read} <${MENU}> were read outside the tests, under the floor of ${MENU_FLOOR}: the detector is dark`,
          ]),
    ];
  },
  across: (corpus) => {
    const menus = menuTags(corpus);
    const drawn = corpus.flatMap((file) =>
      glyphsInMenus(file.path, file.text, menus).map(
        (finding) => `${file.rel}:${finding.line}: ${finding.why}`,
      ),
    );
    const unstated = new Map<string, number>();
    const wordsOnlyFiles = new Set<string>();
    const stated = corpus.filter(shown).flatMap((file) => {
      const reading = readMenus(file.path, file.text);
      if (reading.unstated > 0) unstated.set(file.rel, reading.unstated);
      if (reading.wordsOnly.length > 0) wordsOnlyFiles.add(file.rel);
      return [
        ...reading.findings.map(
          (finding) => `${file.rel}:${finding.line}: ${finding.why}`,
        ),
        ...(WORDS_ONLY.has(file.rel) ? [] : reading.wordsOnly).map(
          (line) =>
            `${file.rel}:${line}: glyphs="none" is for a pick list or a list of places; name the file in WORDS_ONLY with why`,
        ),
      ];
    });
    const staleWordsOnly = [...WORDS_ONLY.keys()]
      .filter((rel) => !wordsOnlyFiles.has(rel))
      .map(
        (rel) =>
          `WORDS_ONLY names ${rel}, which holds no glyphs="none" menu; delete the line`,
      );
    return [
      ...drawn,
      ...stated,
      ...unstatedAgainst(unstated, ACCEPTED),
      ...staleWordsOnly,
    ];
  },
  advice:
    `Every overflow menu states glyphs=. A menu of verbs is glyphs="action", ` +
    `and each row takes its glyph from its key (\`<Button action="archive">\`, ` +
    `or \`<ActionGlyph action=… />\` leading a link or a popover face); a key ` +
    `the table lacks goes into design-system/actionicons.ts. Never draw a ` +
    `glyph by hand in a menu. glyphs="none" is for a pick list or a list of ` +
    `places, named in WORDS_ONLY. Migrating a menu lowers its ACCEPTED count.`,
};
