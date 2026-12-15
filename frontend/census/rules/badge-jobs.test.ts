// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { parseSource } from "../../scripts/lib/source-tree";
import { baseWithRenames, renamesSince } from "../ledger";
import {
  badgeHandedOn,
  badgeSites,
  baseFindings,
  baseLedger,
  LEDGER_FILE,
  ledgerFindings,
  readLedger,
} from "./badge-jobs.census";

const sitesIn = (text: string) => badgeSites(parseSource("x.tsx", text));

describe("a jobless site", () => {
  it("counts a self-closing Badge and one with children", () => {
    expect(
      sitesIn(
        'import { Badge } from "./atoms";\nexport const A = () => <Badge tone="info" />;\nexport const B = () => <Badge>7</Badge>;\n',
      ),
    ).toEqual({ elements: 2, jobless: [2, 3] });
  });

  it("counts a multi-line element once, at the line it opens on", () => {
    expect(
      sitesIn(
        'export const A = () => (\n  <Badge\n    tone="info"\n    wrap\n  >\n    7\n  </Badge>\n);\n',
      ),
    ).toEqual({ elements: 1, jobless: [2] });
  });

  it("counts two elements on one line as two", () => {
    expect(
      sitesIn(
        "export const A = () => <><Badge>a</Badge><Badge>b</Badge></>;\n",
      ),
    ).toEqual({ elements: 2, jobless: [1, 1] });
  });

  it("does not count a job, however it is handed", () => {
    expect(
      sitesIn(
        [
          'export const A = () => <Badge job="count">7</Badge>;',
          "export const B = (job: Job) => <Badge job={job}>7</Badge>;",
          'export const C = () => <Badge {...{ job: "status" as const }}>7</Badge>;',
          "export const D = (job: Job) => <Badge {...({ job } as Props)} />;",
          'export const E = () => <Badge {...{ "job": "count" }} />;',
        ].join("\n"),
      ),
    ).toEqual({ elements: 5, jobless: [] });
  });

  it("counts a spread it cannot read as naming no job", () => {
    expect(
      sitesIn("export const A = (props: Props) => <Badge {...props} />;\n"),
    ).toEqual({ elements: 1, jobless: [1] });
  });

  it("reads Badge under an alias and through a namespace", () => {
    expect(
      sitesIn(
        'import { Badge as Pill } from "./atoms";\nexport const A = () => <Pill>a</Pill>;\nexport const B = () => <ds.Badge>b</ds.Badge>;\n',
      ),
    ).toEqual({ elements: 2, jobless: [2, 3] });
  });
});

describe("a Badge handed on as a value", () => {
  const handedIn = (text: string, path = "x.tsx") =>
    badgeHandedOn(parseSource(path, text));

  it.each([
    ["an alias", "const Pill = Badge;"],
    ["an assignment", "let Pill; Pill = Badge;"],
    ["an object value", "const parts = { pill: Badge };"],
    ["a shorthand property", "const parts = { Badge };"],
    ["an array", "const parts = [Badge];"],
    ["a factory argument", 'createElement(Badge, { tone: "info" }, "7");'],
    ["a cast factory argument", "React.createElement(Badge as Kind, null);"],
    ["a wrapper", "const Quiet = memo(Badge);"],
    ["a styled wrapper", "const Loud = styled(Badge)``;"],
    ["a forwarded ref", "forwardRef(Badge);"],
    ["a prop", "const A = () => <Slot as={Badge} />;"],
    ["a namespaced prop", "const A = () => <Slot as={ds.Badge} />;"],
    ["a namespaced alias", "const Pill = ds.Badge;"],
    ["a parameter default", "const A = ({ as: Tag = Badge }) => <Tag />;"],
    ["a default export", "export default Badge;"],
    ["a meta component outside a story", "const meta = { component: Badge };"],
    ["a renaming re-export", "export { Badge as Pill };"],
    ["a renaming destructuring", "const { Badge: Pill } = ds;"],
  ])("fails %s", (_, line) => {
    expect(handedIn(`import { Badge } from "./atoms";\n${line}`)).toEqual([2]);
  });

  it("passes a tag, an import, an export, a type, a declaration and a key", () => {
    expect(
      handedIn(
        [
          'import { Badge, Badge as Chip } from "./atoms";',
          'export { Badge } from "./atoms";',
          "const { Badge } = ds;",
          'export const A = () => <Badge job="count">7</Badge>;',
          'export const B = () => <ds.Badge job="count">7</ds.Badge>;',
          'export const C = () => <Chip job="status" />;',
          "type Props = ComponentProps<typeof Badge>;",
          "export function Badge() { return null; }",
          "const keys = { Badge: 1 };",
          "const Pill = Chip2; const D = () => <Slot as={Other} />;",
        ].join("\n"),
      ),
    ).toEqual([]);
  });

  it("passes the Storybook meta's component, in a story file only", () => {
    expect(
      handedIn(
        'import { Badge } from "./atoms";\nconst meta = { component: Badge };',
        "src/x.stories.tsx",
      ),
    ).toEqual([]);
  });
});

describe("the ledger", () => {
  const read = new Set(["src/a.tsx", "src/b.tsx", "src/c.tsx"]);
  const ledger = readLedger("# head\nsrc/a.tsx 2\nsrc/b.tsx 1\n").counts;
  const sites = (entries: [string, number[]][]) => new Map(entries);

  it("passes a tree that holds every pin exactly", () => {
    expect(
      ledgerFindings(
        sites([
          ["src/a.tsx", [3, 9]],
          ["src/b.tsx", [4]],
        ]),
        ledger,
        read,
        3,
      ),
    ).toEqual([]);
  });

  it("fails a new site in a pinned module, even when another module lost one", () => {
    expect(
      ledgerFindings(sites([["src/a.tsx", [3, 9, 12]]]), ledger, read, 3),
    ).toEqual([
      "src/a.tsx:3  <Badge> names no job; the ledger keeps 2 here",
      "src/a.tsx:9  <Badge> names no job; the ledger keeps 2 here",
      "src/a.tsx:12  <Badge> names no job; the ledger keeps 2 here",
      `src/b.tsx: delete its line in ${LEDGER_FILE}, it names every job`,
    ]);
  });

  it("fails a module the ledger does not list", () => {
    expect(
      ledgerFindings(
        sites([
          ["src/a.tsx", [3, 9]],
          ["src/b.tsx", [4]],
          ["src/c.tsx", [5]],
        ]),
        ledger,
        read,
        3,
      ),
    ).toEqual(["src/c.tsx:5  <Badge> names no job; the ledger keeps 0 here"]);
  });

  it("asks a count that fell to be re-pinned, line and total", () => {
    expect(
      ledgerFindings(
        sites([
          ["src/a.tsx", [3]],
          ["src/b.tsx", [4]],
        ]),
        ledger,
        read,
        3,
      ),
    ).toEqual([`src/a.tsx: lower its count in ${LEDGER_FILE} to 1`]);
    const lowered = readLedger("src/a.tsx 1\nsrc/b.tsx 1\n").counts;
    expect(
      ledgerFindings(
        sites([
          ["src/a.tsx", [3]],
          ["src/b.tsx", [4]],
        ]),
        lowered,
        read,
        3,
      ),
    ).toEqual([
      `${LEDGER_FILE} keeps 2 jobless badges; lower JOBLESS_BADGES in badge-jobs.census.ts to 2`,
    ]);
  });

  it("refuses a ledger raised past its pin, and a line for a module it does not read", () => {
    const raised = readLedger("src/a.tsx 3\nsrc/gone.tsx 1\n").counts;
    expect(
      ledgerFindings(sites([["src/a.tsx", [1, 2, 3]]]), raised, read, 3),
    ).toEqual([
      `src/gone.tsx: delete its line in ${LEDGER_FILE}, no such module is read`,
      `${LEDGER_FILE} keeps 4 jobless badges and the pin is 3; the ledger only falls, so name the job instead`,
    ]);
  });
});

describe("a ledger line", () => {
  it.each([
    ["no count", "src/a.tsx"],
    ["zero", "src/a.tsx 0"],
    ["a word for a count", "src/a.tsx two"],
    ["a token past the count", "src/a.tsx 1 more"],
  ])("refuses %s", (_, line) => {
    const read = readLedger(`# head\n${line}\n`);
    expect(read.counts.size).toBe(0);
    expect(read.problems).toEqual([
      `${LEDGER_FILE}:2 is not \`<path> <count above zero>\`: ${line}`,
    ]);
  });

  it("refuses a module listed twice", () => {
    expect(readLedger("src/a.tsx 1\nsrc/a.tsx 2\n").problems).toEqual([
      `${LEDGER_FILE}:2 lists src/a.tsx a second time`,
    ]);
  });
});

describe("the ledger against its base", () => {
  const base = {
    kind: "text",
    text: "src/a.tsx 2\nsrc/b.tsx 3\n",
    at: "abc1234567",
    base: "abc1234567890",
  } as const;
  const ledger = (text: string) => readLedger(text).counts;
  const none = new Map<string, string>();

  it("passes lines at or under their base count", () => {
    expect(
      baseFindings(ledger("src/a.tsx 2\nsrc/b.tsx 1\n"), base, none),
    ).toEqual([]);
  });

  it("fails a raised line", () => {
    expect(
      baseFindings(ledger("src/a.tsx 3\nsrc/b.tsx 3\n"), base, none),
    ).toEqual([
      `${LEDGER_FILE}: src/a.tsx keeps 3, above its 2 at abc1234567; the ledger only falls, so name the job instead`,
    ]);
  });

  it("fails a new line", () => {
    expect(
      baseFindings(
        ledger("src/a.tsx 2\nsrc/b.tsx 3\nsrc/c.tsx 1\n"),
        base,
        none,
      ),
    ).toEqual([
      `${LEDGER_FILE}: src/c.tsx is not in the ledger at abc1234567; the ledger only falls, so name the job instead`,
    ]);
  });

  it("fails a count moved between modules at the same total", () => {
    expect(
      baseFindings(ledger("src/a.tsx 4\nsrc/b.tsx 1\n"), base, none),
    ).toEqual([
      `${LEDGER_FILE}: src/a.tsx keeps 4, above its 2 at abc1234567; the ledger only falls, so name the job instead`,
    ]);
  });

  it("carries a line across a git rename, at or under its count", () => {
    const renamed = new Map([["src/moved/b.tsx", "src/b.tsx"]]);
    expect(
      baseFindings(ledger("src/a.tsx 2\nsrc/moved/b.tsx 3\n"), base, renamed),
    ).toEqual([]);
    expect(
      baseFindings(ledger("src/a.tsx 2\nsrc/moved/b.tsx 4\n"), base, renamed),
    ).toEqual([
      `${LEDGER_FILE}: src/moved/b.tsx keeps 4, above its 3 at abc1234567; the ledger only falls, so name the job instead`,
    ]);
  });

  it("fails a new path that no rename brought, though another line left", () => {
    expect(
      baseFindings(ledger("src/a.tsx 2\nsrc/c.tsx 3\n"), base, none),
    ).toEqual([
      `${LEDGER_FILE}: src/c.tsx is not in the ledger at abc1234567; the ledger only falls, so name the job instead`,
    ]);
  });

  it("carries a renamed line once, and not while the old path keeps its own", () => {
    const renamed = new Map([["src/moved/b.tsx", "src/b.tsx"]]);
    expect(
      baseFindings(
        ledger("src/a.tsx 2\nsrc/b.tsx 3\nsrc/moved/b.tsx 3\n"),
        base,
        renamed,
      ),
    ).toEqual([
      `${LEDGER_FILE}: src/moved/b.tsx is not in the ledger at abc1234567; the ledger only falls, so name the job instead`,
    ]);
  });

  // git is the boundary here: the stub plays the diff a clone would print.
  it("reads renames from git as census paths, and nothing else", () => {
    const asked: string[][] = [];
    const run = (args: readonly string[]) => {
      asked.push([...args]);
      return [
        ...["R100", "frontend/src/b.tsx", "frontend/src/moved/b.tsx"],
        ...["M", "frontend/src/a.tsx"],
        ...["R087", "extensions/x/a.tsx", "extensions/y/a.tsx"],
        ...["C100", "frontend/src/c.tsx", "frontend/src/copy.tsx"],
        ...["R100", "frontend/src/café.tsx", "frontend/src/moved/café.tsx"],
        ...["D", "frontend/src/gone.tsx"],
        "",
      ].join("\0");
    };
    expect(renamesSince("abc1234567890", run)).toEqual(
      new Map([
        ["src/moved/b.tsx", "src/b.tsx"],
        ["../extensions/y/a.tsx", "../extensions/x/a.tsx"],
        ["src/moved/café.tsx", "src/café.tsx"],
      ]),
    );
    expect(asked).toEqual([
      [
        "diff",
        "-M",
        "--name-status",
        "-z",
        "abc1234567890",
        "--",
        "frontend",
        "extensions",
      ],
    ]);
  });

  it("reports the base unread when git refuses the rename diff", () => {
    const refused = () => {
      throw Object.assign(new Error("git failed"), {
        stderr: "fatal: bad revision 'abc1234567890'",
      });
    };
    const read = baseWithRenames(base, refused);
    expect(read.base).toEqual({
      kind: "unread",
      why: "the renames since abc1234567 cannot be read (fatal: bad revision 'abc1234567890')",
    });
    expect(
      baseFindings(ledger("src/a.tsx 2\n"), read.base, read.renames),
    ).toEqual([
      `${LEDGER_FILE}: the renames since abc1234567 cannot be read (fatal: bad revision 'abc1234567890'), so the ledger cannot be checked against its base`,
    ]);
  });

  it("skips the comparison when the base has no ledger, and fails an unread base", () => {
    expect(
      baseFindings(
        ledger("src/a.tsx 9\n"),
        { kind: "absent", at: "abc" },
        none,
      ),
    ).toEqual([]);
    expect(
      baseFindings(
        ledger("src/a.tsx 1\n"),
        {
          kind: "unread",
          why: "the base abc cannot be read (fatal: bad object)",
        },
        none,
      ),
    ).toEqual([
      `${LEDGER_FILE}: the base abc cannot be read (fatal: bad object), so the ledger cannot be checked against its base`,
    ]);
  });

  // git is the boundary here: each stub plays a clone at one state.
  it("reads the ledger from the repository root at the merge base", () => {
    const asked: string[][] = [];
    const run = (args: readonly string[]) => {
      asked.push([...args]);
      if (args[0] === "merge-base") return "abc1234567890\n";
      if (args[0] === "ls-tree") return `frontend/${LEDGER_FILE}\n`;
      return "src/a.tsx 2\n";
    };
    expect(baseLedger({}, run)).toEqual({
      kind: "text",
      text: "src/a.tsx 2\n",
      at: "abc1234567",
      base: "abc1234567890",
    });
    expect(asked.at(-1)).toEqual([
      "show",
      `abc1234567890:frontend/${LEDGER_FILE}`,
    ]);
    const absent = (args: readonly string[]) =>
      args[0] === "merge-base" ? "abc1234567890" : "";
    expect(baseLedger({}, absent)).toEqual({
      kind: "absent",
      at: "abc1234567",
    });
  });

  it("skips a missing base locally and fails it in CI, as the story-play list does", () => {
    const noOrigin = () => {
      throw Object.assign(new Error("git failed"), {
        stderr: "fatal: Not a valid object name origin/main",
      });
    };
    expect(baseLedger({}, noOrigin).kind).toBe("skipped");
    expect(baseLedger({ CI: "true" }, noOrigin)).toEqual({
      kind: "unread",
      why: "no base to compare with (fatal: Not a valid object name origin/main); set CENSUS_BASE to the commit this change is judged against",
    });
  });
});
