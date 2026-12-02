// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, relative } from "node:path";
import { afterAll, describe, expect, it } from "vitest";
import { srcDir } from "../../scripts/lib/dialoglayout";
import { sourceTextAt } from "../../scripts/lib/source-tree";
import { plantedFindings, treeOf } from "../tree";
import { rule } from "./drawer-refusal.census";

const AT = join(srcDir, "features", "planted", "planted.tsx");
const PRELUDE = `import { Modal } from "../../design-system/modal";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { RecordFormDialog } from "../../design-system/recordformdialog";
import { ErrorLine } from "../../design-system/errorline";
import { Callout } from "../../design-system/callout";
import { WriteRefused } from "../../design-system/querystates";
import { PanelNotices } from "../../design-system/panelnotices";
import { Panel } from "../../design-system/panel";
import { DrawerBody } from "../../design-system/drawerbands";
import { RecordPicker } from "../../design-system/recordpicker";`;

// The wrappers a drawer is found through are dialogs only when the tree they
// sit in is read, so the planted tree holds them.
const WRAPPERS = ["modal", "confirmmodal", "recordformdialog"].map((name) => {
  const path = join(srcDir, "design-system", `${name}.tsx`);
  return { path, area: "src" as const, text: sourceTextAt(path) };
});

// The arm a finding comes from, so a case names what it expects.
const arm = (finding: string) => {
  if (finding.includes("hands a request's failure")) return "error prop";
  if (finding.includes("draws a request's failure")) return "failure read";
  if (finding.includes("which draws it in an ErrorLine")) return "wrapper prop";
  return finding.includes("danger outcome Callout")
    ? "danger callout"
    : finding;
};
const planted = (body: string) =>
  plantedFindings(rule, [
    ...WRAPPERS,
    { path: AT, area: "src", text: `${PRELUDE}\n${body}\n` },
  ]).map(arm);
const drawer = (inner: string) =>
  `export const A = () => <Modal intent="drawer"><DrawerBody>${inner}</DrawerBody></Modal>;`;

const tempDirs: string[] = [];
afterAll(() => {
  for (const dir of tempDirs) rmSync(dir, { recursive: true, force: true });
});
// Two files on disk, so the drawer-only child is followed through an import.
// A loader helper, when given, is a third file one folder down.
function plantedAcross(
  child: string,
  load = 'import { Child } from "./b";',
  helper?: string,
) {
  const dir = mkdtempSync(join(tmpdir(), "drawer-refusal-"));
  tempDirs.push(dir);
  const ds = relative(dir, join(srcDir, "design-system"));
  const files = [
    {
      path: join(dir, "a.tsx"),
      text: `import { Modal } from "${ds}/modal";\n${load}\nexport const A = () => <Modal intent="drawer-reading"><Child /></Modal>;\n`,
    },
    {
      path: join(dir, "b.tsx"),
      text: `import { ErrorLine } from "${ds}/errorline";\n${child}\n`,
    },
  ];
  if (helper !== undefined) {
    mkdirSync(join(dir, "loaders"));
    files.push({ path: join(dir, "loaders", "load.ts"), text: `${helper}\n` });
  }
  for (const file of files) writeFileSync(file.path, file.text);
  return plantedFindings(
    rule,
    files.map((file) => ({ ...file, area: "src" as const })),
  ).map(arm);
}

const GUARDED_CHILD = `export function Child() { const q = useQ(); if (q.isError) return <ErrorLine>{t("x.loadFailed")}</ErrorLine>; return null; }`;

const CASES: [spec: string, body: string, found: string[]][] = [
  [
    "flags error= in a drawer",
    drawer("<ErrorLine error={save.error} />"),
    ["error prop"],
  ],
  [
    "flags error= in a reading drawer",
    'export const A = () => <Modal intent="drawer-reading"><ErrorLine error={q.error} /></Modal>;',
    ["error prop"],
  ],
  [
    "flags a drawer picked by a conditional intent",
    'export const A = ({ w }) => <Modal intent={w ? "drawer" : "form"}><ErrorLine error={q.error} /></Modal>;',
    ["error prop"],
  ],
  [
    "flags .rest children",
    drawer("<ErrorLine>{terms.rest(renew)}</ErrorLine>"),
    ["failure read"],
  ],
  [
    "flags problemMessageOf children",
    drawer("<ErrorLine>{problemMessageOf(failure, t)}</ErrorLine>"),
    ["failure read"],
  ],
  [
    "flags a name one hop from the failure",
    'const B = () => { const refusedRest = terms.rest(renew.error); return <Modal intent="drawer"><ErrorLine>{refusedRest}</ErrorLine></Modal>; };',
    ["failure read"],
  ],
  [
    "flags a destructured name one hop from the failure",
    'const B = () => { const { generalError } = useDrawerErrors(save.error); return <Modal intent="drawer"><ErrorLine>{generalError}</ErrorLine></Modal>; };',
    ["failure read"],
  ],
  [
    "flags static words behind a failure guard",
    drawer(
      '{decide.isError ? <ErrorLine>{t("x.decideFailed")}</ErrorLine> : null}',
    ),
    ["failure read"],
  ],
  [
    "flags a guard read off a destructured query",
    'const B = () => { const { isError } = useQ(); return <Modal intent="drawer">{isError && <ErrorLine>{t("x")}</ErrorLine>}</Modal>; };',
    ["failure read"],
  ],
  [
    "flags an early return in a drawer-only child",
    `${drawer("<Child />")}\n${GUARDED_CHILD}`,
    ["failure read"],
  ],
  [
    "flags JSX a local name hands to the drawer",
    'const B = () => { const line = <ErrorLine error={save.error} />; return <Modal intent="drawer">{line}</Modal>; };',
    ["error prop"],
  ],
  [
    "flags a failure handed down as a prop",
    `${drawer("<Body said={problemMessageOf(save.error, t)} />")}\nfunction Body({ said }) { return <ErrorLine>{said}</ErrorLine>; }`,
    ["failure read"],
  ],
  [
    "flags ConfirmModal as a drawer handed error",
    'export const A = () => <ConfirmModal open intent="drawer" title="x" error={send.error}><p /></ConfirmModal>;',
    ["wrapper prop"],
  ],
  [
    "flags a record form over the field limit",
    'export const A = () => <RecordFormDialog open title="x" fieldCount={8} form={<ErrorLine error={save.error} />} actions={null} />;',
    ["error prop"],
  ],
  [
    "flags a record form whose count is not a literal",
    'export const A = ({ n }) => <RecordFormDialog open title="x" fieldCount={n} form={<ErrorLine error={save.error} />} actions={null} />;',
    ["error prop"],
  ],
  [
    "flags a {children} wrapper at its call site",
    'function Sheet({ children }) { return <Modal intent="drawer">{children}</Modal>; }\nexport const A = () => <Sheet><ErrorLine error={save.error} /></Sheet>;',
    ["error prop"],
  ],
  [
    "flags a hand-made danger outcome Callout",
    drawer('<Callout tone="danger" kind="outcome" title="x" />'),
    ["danger callout"],
  ],
  [
    "passes WriteRefused in a drawer",
    drawer('<WriteRefused titleKey="x.notSaved" error={save.error} />'),
    [],
  ],
  [
    "passes PanelNotices in a Panel inside a drawer",
    drawer(
      '<Panel title="x"><PanelNotices refused={{ title: "x", error: save.error }} /></Panel>',
    ),
    [],
  ],
  [
    "passes a field's fault from faults.of()",
    drawer('<ErrorLine>{faults.of("name")}</ErrorLine>'),
    [],
  ],
  [
    "passes static words with no failure guard",
    drawer('<ErrorLine>{t("x.tooLong")}</ErrorLine>'),
    [],
  ],
  [
    "passes a field's sentence from the server",
    'const B = () => { const fieldErrors = problemFieldSentencesOf(save.error); return <Modal intent="drawer"><ErrorLine>{fieldErrors.get("name")}</ErrorLine></Modal>; };',
    [],
  ],
  [
    "passes standing words behind a failure guard",
    drawer('{q.isError && <ErrorLine standing>{t("x.stale")}</ErrorLine>}'),
    [],
  ],
  [
    "flags a standing line handed error=",
    drawer("<ErrorLine standing error={e} />"),
    ["error prop"],
  ],
  [
    "flags standing words that read the failure",
    drawer("<ErrorLine standing>{problemMessageOf(q.error, t)}</ErrorLine>"),
    ["failure read"],
  ],
  [
    "passes a field fault from problemFieldErrorsOf",
    'const B = () => { const alias = problemFieldErrorsOf(save.error).find((p) => p.field === "alias"); return <Modal intent="drawer">{alias && <ErrorLine>{alias.message}</ErrorLine>}</Modal>; };',
    [],
  ],
  [
    "passes a refusal's byField",
    'const B = () => { const refused = nameRefusal(create.error, t, words); return <Modal intent="drawer"><ErrorLine>{refused.byField.get("name")}</ErrorLine></Modal>; };',
    [],
  ],
  [
    "flags a refusal's rest",
    'const B = () => { const refused = nameRefusal(create.error, t, words); return <Modal intent="drawer"><ErrorLine>{refused.rest}</ErrorLine></Modal>; };',
    ["failure read"],
  ],
  [
    "passes a hook of the module's own that reads only field faults",
    'function useFieldProblem(error) { const problems = problemFieldErrorsOf(error); return (f) => problems.find((p) => p.field === f)?.message; }\nconst B = () => { const named = useFieldProblem(register.error); return <Modal intent="drawer"><ErrorLine>{named("name")}</ErrorLine></Modal>; };',
    [],
  ],
  [
    "passes a field line behind a failure guard",
    'const B = () => { const sentences = problemFieldSentencesOf(save.error); return <Modal intent="drawer">{save.isError && <ErrorLine>{sentences.get("name")}</ErrorLine>}</Modal>; };',
    [],
  ],
  [
    "passes a hook's field member and flags its refusal member",
    'function useDrawerErrors(failure) { const sentences = new Map(problemFieldSentencesOf(failure, locale)); let general = null; if (failure) general = problemMessageOf(failure, t); return { sentences, general }; }\nconst B = () => { const { sentences, general } = useDrawerErrors(save.error); return <Modal intent="drawer"><ErrorLine>{sentences.get("name")}</ErrorLine><ErrorLine>{general}</ErrorLine></Modal>; };',
    ["failure read"],
  ],
  [
    "flags a whole refusal held under a field-like name",
    'const B = () => { const fieldMessage = problemMessageOf(save.error, t); return <Modal intent="drawer"><ErrorLine>{fieldMessage}</ErrorLine></Modal>; };',
    ["failure read"],
  ],
  [
    "flags a failure's message held under a field-like name",
    'const B = () => { const fieldError = save.error?.message; return <Modal intent="drawer"><ErrorLine>{fieldError}</ErrorLine></Modal>; };',
    ["failure read"],
  ],
  [
    "flags an ErrorLine wrapper that spreads its props",
    `const Fail = (p) => <ErrorLine {...p} />;\n${drawer("<Fail error={save.error} />")}`,
    ["wrapper prop"],
  ],
  [
    "flags an ErrorLine wrapper handed failure words",
    `function Fail({ children }) { return <ErrorLine>{children}</ErrorLine>; }\n${drawer("<Fail>{problemMessageOf(save.error, t)}</Fail>")}`,
    ["wrapper prop"],
  ],
  [
    "flags a wrapper shared with a page at its drawer call site",
    `function Fail({ children }) { return <ErrorLine>{children}</ErrorLine>; }\nexport const Page = () => <div><Fail>{t("x.tooLong")}</Fail></div>;\n${drawer("<Fail>{problemMessageOf(save.error, t)}</Fail>")}`,
    ["wrapper prop"],
  ],
  [
    "passes an ErrorLine wrapper handed static words",
    `function Fail({ children }) { return <ErrorLine>{children}</ErrorLine>; }\n${drawer('<Fail>{t("x.tooLong")}</Fail>')}`,
    [],
  ],
  [
    "flags a danger tone held in a const",
    `const TONE = "danger";\n${drawer('<Callout tone={TONE} kind="outcome" title="x" />')}`,
    ["danger callout"],
  ],
  [
    "flags a danger tone in a template",
    drawer('<Callout tone={`danger`} kind="outcome" title="x" />'),
    ["danger callout"],
  ],
  [
    "flags a danger tone in one branch",
    drawer(
      '<Callout tone={err instanceof Skew ? "warning" : "danger"} kind="outcome" title="x" />',
    ),
    ["danger callout"],
  ],
  [
    "flags a danger outcome spread from an object",
    `const look = { tone: "danger", kind: "outcome" } as const;\n${drawer('<Callout {...look} title="x" />')}`,
    ["danger callout"],
  ],
  [
    "flags state an onError callback sets",
    'export function A() { const [msg, setMsg] = useState(""); useM({ onError: (e) => setMsg(problemMessageOf(e, t)) }); return <Modal intent="drawer">{msg && <ErrorLine>{msg}</ErrorLine>}</Modal>; }',
    ["failure read"],
  ],
  [
    "flags state a catch block sets",
    'export function A() { const [msg, setMsg] = useState(""); const go = async () => { try { await send(); } catch (e) { setMsg(String(e)); } }; return <Modal intent="drawer"><ErrorLine>{msg}</ErrorLine></Modal>; }',
    ["failure read"],
  ],
  [
    "passes state set only from the client",
    'export function A() { const [msg, setMsg] = useState(""); const check = (v) => setMsg(v ? "" : t("x.required")); return <Modal intent="drawer"><ErrorLine>{msg}</ErrorLine></Modal>; }',
    [],
  ],
  [
    "flags a line after a negated early return",
    `${drawer("<Body />")}\nfunction Body() { const save = useM(); if (!save.isError) return null; return <ErrorLine>{t("x.failed")}</ErrorLine>; }`,
    ["failure read"],
  ],
  [
    "passes a line after an early return on the failure",
    `${drawer("<Body />")}\nfunction Body() { const q = useQ(); if (q.isError) return null; return <ErrorLine>{t("x.tooLong")}</ErrorLine>; }`,
    [],
  ],
  [
    "flags a guard on the error status",
    drawer(
      '{save.status === "error" && <ErrorLine>{t("x.failed")}</ErrorLine>}',
    ),
    ["failure read"],
  ],
  [
    "passes a guard that holds without the failure when either side holds",
    drawer(
      '{(dirty || save.status === "error") && <ErrorLine>{t("x.tooLong")}</ErrorLine>}',
    ),
    [],
  ],
  [
    "flags a guard that holds when both sides read the failure",
    drawer(
      '{(save.isError || save.status === "error") && <ErrorLine>{t("x.failed")}</ErrorLine>}',
    ),
    ["failure read"],
  ],
  [
    "passes a line after an early return that may skip it without the failure",
    `${drawer("<Body />")}\nfunction Body() { const save = useM(); if (!save.isError && ready) return null; return <ErrorLine>{t("x.tooLong")}</ErrorLine>; }`,
    [],
  ],
  [
    "flags a line after an early return on either side being fine",
    `${drawer("<Body />")}\nfunction Body() { const save = useM(); if (!save.isError || closed) return null; return <ErrorLine>{t("x.failed")}</ErrorLine>; }`,
    ["failure read"],
  ],
  [
    "flags the error case of a status switch",
    `${drawer("<Body />")}\nfunction Body() { const q = useQ(); switch (q.status) { case "error": return <ErrorLine>{t("x.failed")}</ErrorLine>; default: return null; } }`,
    ["failure read"],
  ],
  [
    "flags a wrapper that renders a JSX prop inside its drawer",
    'function Sheet({ body }) { return <Modal intent="drawer">{body}</Modal>; }\nexport const A = () => <Sheet body={<ErrorLine error={save.error} />} />;',
    ["error prop"],
  ],
  [
    "passes ConfirmModal as a drawer handed static words",
    'export const A = () => <ConfirmModal open intent="drawer" title="x" error={tooLong ? t("x.tooLong") : null}><p /></ConfirmModal>;',
    [],
  ],
  [
    "passes a form intent held in a const",
    'const intent = "form";\nexport const A = () => <Modal intent={intent}><ErrorLine error={save.error} /></Modal>;',
    [],
  ],
  [
    "passes a form intent spread from an object",
    'const shape = { intent: "form" } as const;\nexport const A = () => <Modal {...shape}><ErrorLine error={save.error} /></Modal>;',
    [],
  ],
  [
    "passes a form intent every caller hands through",
    'export function D({ intent }) { return <Modal intent={intent}><ErrorLine error={save.error} /></Modal>; }\nexport const U = () => <D intent="form" />;',
    [],
  ],
  [
    "passes a field count of literal arithmetic within the limit",
    'export const A = () => <RecordFormDialog open title="x" fieldCount={2 + 1} form={<ErrorLine error={save.error} />} actions={null} />;',
    [],
  ],
  [
    "passes error= in a form dialog",
    'export const A = () => <Modal intent="form"><ErrorLine error={save.error} /></Modal>;',
    [],
  ],
  [
    "passes error= in a confirm dialog",
    'export const A = () => <Modal intent="confirm"><ErrorLine error={save.error} /></Modal>;',
    [],
  ],
  [
    "passes ConfirmModal as a confirm handed error",
    'export const A = () => <ConfirmModal open title="x" error={send.error} />;',
    [],
  ],
  [
    "passes a record form within the field limit",
    'export const A = () => <RecordFormDialog open title="x" fieldCount={3} form={<ErrorLine error={save.error} />} actions={null} />;',
    [],
  ],
  [
    "passes a child shared with a page",
    `${drawer("<Child />")}\nexport const Page = () => <div><Child /></div>;\n${GUARDED_CHILD}`,
    [],
  ],
  [
    "stops at a ConfirmModal nested in a drawer",
    drawer(
      '<ConfirmModal open title="x" error={send.error}><ErrorLine error={send.error} /></ConfirmModal>',
    ),
    [],
  ],
  [
    "stops at a design-system control in a drawer",
    drawer("<RecordPicker />"),
    [],
  ],
  [
    "passes a danger Callout that is standing",
    drawer('<Callout tone="danger" kind="standing" title="x" />'),
    [],
  ],
];

describe("in a drawer, a refused write or read is WriteRefused", () => {
  it.each(CASES)("%s", (_spec, body, found) => {
    expect(planted(body)).toEqual(found);
  });

  it("follows a drawer-only child into the file it is imported from", () => {
    expect(plantedAcross(GUARDED_CHILD)).toEqual(["failure read"]);
  });

  it("counts no drawer in a design-system dialog that draws no known box", () => {
    const popover = {
      path: join(srcDir, "design-system", "plantedpopover.tsx"),
      area: "src" as const,
      text: `export function Popover({ children }) { return <div role="dialog">{children}</div>; }\n`,
    };
    const walked = (files: Parameters<typeof treeOf>[0]) => {
      const tree = treeOf(files);
      return (rule.floors?.(rule.corpus(tree), tree) ?? []).filter((f) =>
        f.startsWith("the walk found"),
      );
    };
    expect(walked([...WRAPPERS, popover])).toEqual(walked(WRAPPERS));
  });

  it("names the line of the finding", () => {
    const body = `export const A = () => (\n  <Modal intent="drawer">\n    <ErrorLine error={save.error} />\n  </Modal>\n);`;
    const [finding] = plantedFindings(rule, [
      { path: AT, area: "src", text: `${PRELUDE}\n${body}\n` },
    ]);
    const line = PRELUDE.split("\n").length + 3;
    expect(finding).toMatch(
      new RegExp(`^features/planted/planted\\.tsx:${line} `),
    );
  });

  it("fails a short census on its floors", () => {
    const tree = treeOf([
      { path: AT, area: "src", text: `${PRELUDE}\n${drawer("<p />")}\n` },
    ]);
    const floors = rule.floors?.(rule.corpus(tree), tree) ?? [];
    expect(floors).toEqual(
      expect.arrayContaining([
        "400 or fewer modules were read",
        "the walk found 1 drawers, under 60",
        "no drawer was found through ConfirmModal",
        "no drawer was found through a wrapper that calls intentForFieldCount",
        "no drawer was found through a {children} wrapper",
      ]),
    );
  });

  it("follows a lazy load of a default export", () => {
    const child = GUARDED_CHILD.replace(
      "export function",
      "export default function",
    );
    const load =
      'import { lazy } from "react";\nconst Child = lazy(() => import("./b"));';
    expect(plantedAcross(child, load)).toEqual(["failure read"]);
  });

  it("follows a lazy load whose import a helper holds", () => {
    const load = [
      'import { lazy } from "react";',
      'const loadB = () => import("./b");',
      "const Child = lazy(async () => ({ default: (await loadB()).Child }));",
    ].join("\n");
    expect(plantedAcross(GUARDED_CHILD, load)).toEqual(["failure read"]);
  });

  it("resolves a helper's import from the helper's own file", () => {
    const load = [
      'import { lazy } from "react";',
      'import { loadB } from "./loaders/load";',
      "const Child = lazy(async () => ({ default: (await loadB()).Child }));",
    ].join("\n");
    const helper = 'export const loadB = () => import("../b");';
    expect(plantedAcross(GUARDED_CHILD, load, helper)).toEqual([
      "failure read",
    ]);
  });

  it("reads the export a helper's own then picks", () => {
    const load = [
      'import { lazy } from "react";',
      'import { loadB } from "./loaders/load";',
      "const Child = lazy(loadB);",
    ].join("\n");
    const helper =
      'export const loadB = () => import("../b").then((m) => ({ default: m.Child }));';
    expect(plantedAcross(GUARDED_CHILD, load, helper)).toEqual([
      "failure read",
    ]);
  });

  it("reads one helper called twice as one load", () => {
    const load = [
      'import { lazy } from "react";',
      'const loadB = () => import("./b").then((m) => ({ default: m.Child }));',
      "const Child = lazy(() => loadB().catch(() => loadB()));",
    ].join("\n");
    expect(plantedAcross(GUARDED_CHILD, load)).toEqual(["failure read"]);
  });

  it("follows no helper when one beside it holds two imports", () => {
    const load = [
      'import { lazy } from "react";',
      'const preload = () => import("./b").then((m) => ({ default: m.Child }));',
      'const loadOther = (x) => (x ? import("./c") : import("./d"));',
      "const Child = lazy(async () => { await preload(); return loadOther(1); });",
    ].join("\n");
    expect(plantedAcross(GUARDED_CHILD, load)).toEqual([]);
  });

  it("reads the export the helper's then picks, not another default", () => {
    const load = [
      'import { lazy } from "react";',
      "const loadB = () => {",
      "  const meta = { default: cfg.fallback };",
      '  return import("./b").then((m) => ({ default: m.Child }));',
      "};",
      "const Child = lazy(loadB);",
    ].join("\n");
    expect(plantedAcross(GUARDED_CHILD, load)).toEqual(["failure read"]);
  });

  it("reads the pick of a then on a parenthesised import", () => {
    const load = [
      'import { lazy } from "react";',
      'const loadB = () => (import("./b")).then((m) => ({ default: m.Child }));',
      "const Child = lazy(loadB);",
    ].join("\n");
    expect(plantedAcross(GUARDED_CHILD, load)).toEqual(["failure read"]);
  });

  it("reads no pick from a then's rejection handler", () => {
    const load = [
      'import { lazy } from "react";',
      'const loadB = () => import("./b").then((m) => m, () => ({ default: e.Other }));',
      "const Child = lazy(loadB);",
    ].join("\n");
    const child = `${GUARDED_CHILD}\nexport default Child;`;
    expect(plantedAcross(child, load)).toEqual(["failure read"]);
  });

  it("reads the pick of a named fulfilment callback", () => {
    const load = [
      'import { lazy } from "react";',
      "const pickChild = (m) => ({ default: m.Child });",
      'const loadB = () => import("./b").then(pickChild);',
      "const Child = lazy(loadB);",
    ].join("\n");
    const child = `${GUARDED_CHILD}\nexport default function Other() { return null; }`;
    expect(plantedAcross(child, load)).toEqual(["failure read"]);
  });

  it("follows no export when the fulfilment callback cannot be read", () => {
    const load = [
      'import { lazy } from "react";',
      'const loadB = () => import("./b").then(makePick());',
      "const Child = lazy(loadB);",
    ].join("\n");
    const child = `${GUARDED_CHILD}\nexport default Child;`;
    expect(plantedAcross(child, load)).toEqual([]);
  });

  it("reads an outer pick through the helper's own remap", () => {
    const load = [
      'import { lazy } from "react";',
      'const loadB = () => import("./b").then((m) => ({ default: m.Child }));',
      "const Child = lazy(async () => ({ default: (await loadB()).default }));",
    ].join("\n");
    expect(plantedAcross(GUARDED_CHILD, load)).toEqual(["failure read"]);
  });

  it("reads a named callback on the loader's own import", () => {
    const load = [
      'import { lazy } from "react";',
      "const pickChild = (m) => ({ default: m.Child });",
      'const Child = lazy(() => import("./b").then(pickChild));',
    ].join("\n");
    const child = `${GUARDED_CHILD}\nexport default function Other() { return null; }`;
    expect(plantedAcross(child, load)).toEqual(["failure read"]);
  });

  it("fails a census that walks past a drawer intent the text spells", () => {
    const text = `${PRELUDE}\n${drawer("<p />")}\nconst note = <Hint intent="drawer" />;\n`;
    const tree = treeOf([{ path: AT, area: "src", text }]);
    const line = PRELUDE.split("\n").length + 2;
    expect(rule.floors?.(rule.corpus(tree), tree)).toContain(
      `features/planted/planted.tsx:${line} spells a drawer intent the walk did not reach`,
    );
  });

  it("reads no drawer intent out of a comment or a string", () => {
    const text = `${PRELUDE}\n${drawer("<p />")}\nconst note = 1;// <Hint intent="drawer" />\nconst sample = '<Hint intent="drawer" />';\n`;
    const tree = treeOf([{ path: AT, area: "src", text }]);
    expect(
      (rule.floors?.(rule.corpus(tree), tree) ?? []).filter((f) =>
        f.includes("spells a drawer intent"),
      ),
    ).toEqual([]);
  });

  it("names a missed drawer intent even when a wrapper's drawer outnumbers it", () => {
    const body = `import * as Ns from "../../design-system/modal";\nexport const A = () => <Ns.Modal intent="drawer"><p /></Ns.Modal>;\nexport const B = () => <RecordFormDialog open title="x" fieldCount={9} form={<p />} actions={null} />;`;
    const tree = treeOf([
      ...WRAPPERS,
      { path: AT, area: "src", text: `${PRELUDE}\n${body}\n` },
    ]);
    const line = PRELUDE.split("\n").length + 2;
    expect(rule.floors?.(rule.corpus(tree), tree)).toContain(
      `features/planted/planted.tsx:${line} spells a drawer intent the walk did not reach`,
    );
  });
});
