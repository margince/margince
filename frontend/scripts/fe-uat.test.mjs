// The render gate's (fe-uat.mjs) rules, asked of the rules themselves: the gate
// is a script that talks to git and a browser as it loads.

import { execFileSync, spawnSync } from "node:child_process";
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { UNROUTED_WARNING } from "../src/testing/unrouted-session.ts";
import { stable } from "./lib/stable.mjs";
import {
  FAILURE_EVENTS,
  outcomeErrors,
  storyErrors,
} from "./lib/story-outcome.mjs";
import { entryModule, startupModules } from "./lib/uat-entry.mjs";
import { openPage, unroutedHints } from "./lib/uat-page.mjs";
import {
  baseRefFor,
  changesSince,
  needsStory,
  scopeFor,
  storiesInScope,
  uatVerdict,
  unrenderedStoryFiles,
  unresolvedStoryFiles,
} from "./lib/uat-scope.mjs";
import {
  censusOf,
  shardFor,
  shardsVerdict,
  storiesOfShard,
} from "./lib/uat-shards.mjs";
import {
  drainInOrder,
  renewingBroken,
  requestedWorkers,
  workersFor,
} from "./lib/uat-workers.mjs";

// A skip keyed too widely reports PASS over a component that lost its story, so
// the rule staying closed is the half worth a test.
describe("needsStory", () => {
  it("skips a harness by the directory it sits in", () => {
    expect(needsStory("frontend/src/app/testing/x.tsx")).toBe(false);
    expect(needsStory("frontend/src/testing/x.tsx")).toBe(false);
  });

  it("asks for a story from a component beside that directory", () => {
    expect(needsStory("frontend/src/app/x.tsx")).toBe(true);
  });

  // The segment is the whole rule: a component whose name merely begins with
  // those letters is not a harness, and reading it as one is the shape of skip
  // that fails by passing.
  it("reads a whole path segment, not a prefix", () => {
    expect(needsStory("frontend/src/screens/testingground.tsx")).toBe(true);
    expect(needsStory("frontend/src/app/nottesting/x.tsx")).toBe(true);
  });

  it("skips a test, testkit or story by name", () => {
    expect(needsStory("frontend/src/app/x.test.tsx")).toBe(false);
    expect(needsStory("frontend/src/app/x.testkit.tsx")).toBe(false);
    expect(needsStory("frontend/src/app/x.stories.tsx")).toBe(false);
  });

  // Only a renderable module can have a story, so the gate asks nothing of a
  // plain module or a declaration file.
  it("asks nothing of a file no story could render", () => {
    expect(needsStory("frontend/src/lib/router.ts")).toBe(false);
    expect(needsStory("frontend/src/api/schema.d.ts")).toBe(false);
  });
});

describe("scopeFor", () => {
  it("renders the whole catalog when shared Storybook configuration changes", () => {
    expect(scopeFor([], ["frontend/.storybook/preview.tsx"])).toBe("all");
    expect(scopeFor([], ["frontend/src/app.tsx"])).toBe("diff");
  });
  it("renders what the diff reaches unless asked for every story", () => {
    expect(scopeFor(["node", "fe-uat.mjs"])).toBe("diff");
    expect(scopeFor(["node", "fe-uat.mjs", "--allow-missing"])).toBe("diff");
    expect(scopeFor(["node", "fe-uat.mjs", "--all-stories"])).toBe("all");
  });
  it("keeps to the diff's reach under --diff-only, and never narrows --all-stories", () => {
    const config = ["frontend/.storybook/preview.tsx"];
    expect(scopeFor(["--diff-only"], config)).toBe("diff");
    expect(scopeFor(["--diff-only", "--all-stories"], config)).toBe("all");
  });
});

describe("startupModules", () => {
  it("follows the document bootstrap without excusing its UI imports", () => {
    const sources = {
      "bootstrap.ts": 'import "./catalogs"; void import("./main");',
      "main.tsx": 'import App from "./App"; createRoot(root).render(<App />);',
    };
    expect([
      ...startupModules(
        "bootstrap.ts",
        (file) => sources[file],
        (_file, specifier) => (specifier === "./main" ? "main.tsx" : null),
      ),
    ]).toEqual(["bootstrap.ts", "main.tsx"]);
  });

  it("keeps exported and nested lazy components in story coverage", () => {
    const sources = {
      "bootstrap.ts":
        'function later() { return import("./lazy"); } void import("./screen");',
      "screen.tsx": "export function Screen() { return <main />; }",
    };
    expect([
      ...startupModules(
        "bootstrap.ts",
        (file) => sources[file],
        (_file, specifier) => specifier.slice(2) + ".tsx",
      ),
    ]).toEqual(["bootstrap.ts"]);
  });
});

describe("entryModule", () => {
  const treeWith = (html) => {
    const root = mkdtempSync(join(tmpdir(), "fe-uat-entry-"));
    mkdirSync(join(root, "frontend/src"), { recursive: true });
    writeFileSync(join(root, "frontend/src/main.tsx"), "");
    writeFileSync(join(root, "frontend/index.html"), html);
    writeFileSync(join(root, "outside.tsx"), "");
    symlinkSync(join(root, "outside.tsx"), join(root, "frontend/src/link.tsx"));
    return root;
  };

  it("reads a module script whose attributes are unquoted or in any order", () => {
    for (const tag of [
      "<script type=module src=/src/main.tsx></script>",
      "<script src='/src/main.tsx' type=\"module\"></script>",
      '<script type="module" src="./src/main.tsx"></script>',
      '<script type="module" src="src/main.tsx"></script>',
      '<script type="module" src="/src/main.tsx#boot"></script>',
    ]) {
      const root = treeWith(tag);
      expect(entryModule(root)).toBe("frontend/src/main.tsx");
      rmSync(root, { recursive: true });
    }
  });

  it("names no entry from a commented-out tag, a URL off the tree or a missing file", () => {
    for (const html of [
      '<!-- <script type="module" src="/src/main.tsx"></script> -->',
      '<script type="module" src="//cdn.example/src/main.tsx"></script>',
      '<script type="module" src="/src/main.tsx?v=1"></script>',
      '<script type="module" src="/src/gone.tsx"></script>',
      '<script data-type="module" src="/src/main.tsx"></script>',
      '<script type="module" src="/src"></script>',
      '<script type="module" src="/"></script>',
      '<script type="module" src="/../outside.tsx"></script>',
      '<script type="module" src="/src/link.tsx"></script>',
      '<script type="module" src="../outside.tsx"></script>',
      '<script type="module" src="https://cdn.example/src/main.tsx"></script>',
    ]) {
      const root = treeWith(html);
      expect(entryModule(root)).toBeNull();
      rmSync(root, { recursive: true });
    }
  });
});

describe("storiesInScope", () => {
  const index = [
    { id: "a--one", type: "story", importPath: "./src/a.stories.tsx" },
    { id: "a--two", type: "story", importPath: "./src/a.stories.tsx" },
    { id: "b--one", type: "story", importPath: "./src/b.stories.tsx" },
    { id: "intro--docs", type: "docs", importPath: "./src/intro.mdx" },
  ];
  const ids = (entries) => entries.map((entry) => entry.id);

  it("takes every story the build registered, and no docs page", () => {
    expect(ids(storiesInScope(index, "all", new Set()))).toEqual([
      "a--one",
      "a--two",
      "b--one",
    ]);
  });

  it("takes only the story files the diff reached", () => {
    expect(
      ids(storiesInScope(index, "diff", new Set(["./src/a.stories.tsx"]))),
    ).toEqual(["a--one", "a--two"]);
  });
});

describe("unresolvedStoryFiles", () => {
  const stories = [
    { id: "a--one", type: "story", importPath: "./src/a.stories.tsx" },
  ];

  it("reports a story file on disk the build registered no story from", () => {
    expect(
      unresolvedStoryFiles(
        new Set(["./src/a.stories.tsx", "./src/dropped.stories.tsx"]),
        stories,
      ),
    ).toEqual(["./src/dropped.stories.tsx"]);
  });

  it("reports nothing when every story file registered", () => {
    expect(
      unresolvedStoryFiles(new Set(["./src/a.stories.tsx"]), stories),
    ).toEqual([]);
  });
});

describe("uatVerdict", () => {
  const clean = {
    results: [{ id: "a--one", pass: true }],
    unresolved: [],
    missing: [],
    allowMissing: false,
  };

  it("fails an all-stories run that captured nothing", () => {
    expect(uatVerdict({ ...clean, scope: "all", results: [] })).toEqual({
      pass: false,
      emptyCensus: true,
    });
  });

  it("passes a diff run that captured nothing and misses nothing", () => {
    expect(uatVerdict({ ...clean, scope: "diff", results: [] })).toEqual({
      pass: true,
      emptyCensus: false,
    });
  });

  it.each(["all", "diff"])(
    "fails an unregistered story file in the %s scope",
    (scope) => {
      expect(
        uatVerdict({ ...clean, scope, unresolved: ["./src/x.stories.tsx"] })
          .pass,
      ).toBe(false);
    },
  );

  it("fails a reached story file that rendered no story, allowMissing or not", () => {
    const unrendered = ["frontend/src/x.stories.tsx"];
    for (const allowMissing of [true, false]) {
      expect(
        uatVerdict({ ...clean, scope: "diff", allowMissing, unrendered }).pass,
      ).toBe(false);
    }
  });

  it("fails a story that did not render clean", () => {
    expect(
      uatVerdict({
        ...clean,
        scope: "all",
        results: [{ id: "a--one", pass: false }],
      }).pass,
    ).toBe(false);
  });

  it("lets allowMissing excuse a missing story and nothing else", () => {
    const missing = [{ component: "frontend/src/x.tsx" }];
    expect(uatVerdict({ ...clean, scope: "diff", missing }).pass).toBe(false);
    expect(
      uatVerdict({ ...clean, scope: "diff", missing, allowMissing: true }).pass,
    ).toBe(true);
    expect(
      uatVerdict({
        ...clean,
        scope: "diff",
        allowMissing: true,
        unresolved: ["./src/x.stories.tsx"],
      }).pass,
    ).toBe(false);
    expect(
      uatVerdict({
        ...clean,
        scope: "diff",
        allowMissing: true,
        results: [{ id: "a--one", pass: false }],
      }).pass,
    ).toBe(false);
  });
});

describe("requestedWorkers", () => {
  it("defaults to half the cores, at most four and at least one", () => {
    expect(requestedWorkers(undefined, 12)).toBe(4);
    expect(requestedWorkers(undefined, 6)).toBe(3);
    expect(requestedWorkers(undefined, 3)).toBe(1);
    expect(requestedWorkers(undefined, 1)).toBe(1);
  });

  it("takes FE_UAT_WORKERS over the default, above the ceiling too", () => {
    expect(requestedWorkers("1", 12)).toBe(1);
    expect(requestedWorkers("8", 2)).toBe(8);
  });

  it.each(["0", "-1", "1.5", "two", "", " 2", "08"])(
    "refuses %j, naming the variable and the value",
    (value) => {
      expect(() => requestedWorkers(value, 12)).toThrow(
        `FE_UAT_WORKERS must be a positive integer, got "${value}"`,
      );
    },
  );
});

describe("workersFor", () => {
  it("opens no more pages than there are stories", () => {
    expect(workersFor(4, 2)).toBe(2);
    expect(workersFor(4, 165)).toBe(4);
    expect(workersFor(1, 165)).toBe(1);
  });
});

// Settles after `turns` microtask hops, so a test can order completions without
// a clock.
async function settleAfter(turns, value) {
  for (let i = 0; i < turns; i++) await Promise.resolve();
  return value;
}

describe("drainInOrder", () => {
  it("returns results in item order when later items finish first", async () => {
    const finished = [];
    const results = await drainInOrder(
      [0, 1, 2, 3],
      ["a", "b"],
      async (item) => {
        const value = await settleAfter((4 - item) * 3, item * 10);
        finished.push(item);
        return value;
      },
      () => "recovered",
    );
    expect(finished).not.toEqual([0, 1, 2, 3]);
    expect(results).toEqual([0, 10, 20, 30]);
  });

  it("runs one item per lane at a time, on every lane", async () => {
    const busy = new Set();
    const used = new Set();
    const overlaps = [];
    await drainInOrder(
      [0, 1, 2, 3, 4, 5],
      ["a", "b", "c"],
      async (item, lane) => {
        if (busy.has(lane)) overlaps.push(`${lane} took ${item} while busy`);
        busy.add(lane);
        used.add(lane);
        await settleAfter(item + 1);
        busy.delete(lane);
      },
      () => "recovered",
    );
    expect(overlaps).toEqual([]);
    expect([...used].sort(stable)).toEqual(["a", "b", "c"]);
  });

  it("with one lane, runs items strictly in order", async () => {
    const events = [];
    await drainInOrder(
      [0, 1, 2],
      ["only"],
      async (item) => {
        events.push(`start ${item}`);
        await settleAfter(3 - item);
        events.push(`end ${item}`);
      },
      () => "recovered",
    );
    expect(events).toEqual([
      "start 0",
      "end 0",
      "start 1",
      "end 1",
      "start 2",
      "end 2",
    ]);
  });

  it("records a throwing item through recover and keeps draining", async () => {
    const results = await drainInOrder(
      [0, 1, 2, 3, 4],
      ["a", "b"],
      async (item) => {
        if (item === 1) throw new Error("goto timed out");
        return await settleAfter(item, `ok ${item}`);
      },
      (item, error) => `failed ${item}: ${error.message}`,
    );
    expect(results).toEqual([
      "ok 0",
      "failed 1: goto timed out",
      "ok 2",
      "ok 3",
      "ok 4",
    ]);
  });
});

const quiet = Object.fromEntries(FAILURE_EVENTS.map((event) => [event, null]));

describe("unroutedHints", () => {
  it("names each route the stub answered with an empty list, once", () => {
    const [hint] = unroutedHints([
      `${UNROUTED_WARNING} GET /worklist`,
      "something else",
      `${UNROUTED_WARNING} GET /worklist`,
      `${UNROUTED_WARNING} GET /activities/email-1`,
    ]);

    expect(hint).toContain(
      "GET /worklist, GET /activities/email-1 with an empty list",
    );
    expect(hint).toContain("add the route");
  });

  it("says nothing when the stub guessed nothing", () => {
    expect(unroutedHints(["Warning: unrelated"])).toEqual([]);
  });
});

describe("outcomeErrors", () => {
  it("passes a story whose channel reported no failure", () => {
    expect(outcomeErrors(quiet)).toEqual([]);
  });

  // The rejection is on the channel even when no console line reached the gate
  // before the screenshot.
  it("fails a play() that threw, once, on its first line", () => {
    const error = {
      name: "TestingLibraryElementError",
      message: "Unable to find an element\n\n<body>…</body>",
    };
    expect(
      outcomeErrors({
        ...quiet,
        playFunctionThrewException: [error],
        storyThrewException: [error],
      }),
    ).toEqual([
      "play() threw TestingLibraryElementError: Unable to find an element",
    ]);
  });

  it("fails a render that threw or errored without a play()", () => {
    expect(
      outcomeErrors({
        ...quiet,
        storyThrewException: [{ name: "TypeError", message: "x is undefined" }],
        storyErrored: [{ title: "No component", description: "export one" }],
      }),
    ).toEqual([
      "the story threw TypeError: x is undefined",
      "the story errored: No component — export one",
    ]);
  });

  it("fails each error left unhandled while playing", () => {
    expect(
      outcomeErrors({
        ...quiet,
        unhandledErrorsWhilePlaying: [[{ message: "a" }, { message: "b" }]],
      }),
    ).toEqual([
      "unhandled error while playing: a",
      "unhandled error while playing: b",
    ]);
  });

  // A module that throws at import emits nothing but this, with or without the
  // story it could not load.
  it("fails a story Storybook could not load", () => {
    expect(
      outcomeErrors({ ...quiet, storyMissing: ["compose--default"] }),
    ).toEqual([
      "Storybook could not load the story (compose--default): its module failed to import or no longer exports it",
    ]);
    expect(outcomeErrors({ ...quiet, storyMissing: [] })).toEqual([
      "Storybook could not load the story: its module failed to import or no longer exports it",
    ]);
  });
});

describe("renewingBroken", () => {
  it("gives a broken lane a fresh resource, so one crash fails one item", async () => {
    const lanes = [
      { name: "a", broken: false, renewals: 0 },
      { name: "b", broken: false, renewals: 0 },
    ];
    const results = await drainInOrder(
      [0, 1, 2, 3, 4, 5],
      lanes,
      renewingBroken(
        async (item, lane) => {
          if (lane.broken) throw new Error("page crashed");
          if (item === 1) {
            lane.broken = true;
            throw new Error("page crashed");
          }
          return await settleAfter(1, `ok ${item}`);
        },
        {
          isBroken: (lane) => lane.broken,
          renew: async (lane) => {
            lane.broken = false;
            lane.renewals++;
          },
        },
      ),
      (item, error) => `failed ${item}: ${error.message}`,
    );
    expect(results).toEqual([
      "ok 0",
      "failed 1: page crashed",
      "ok 2",
      "ok 3",
      "ok 4",
      "ok 5",
    ]);
    expect(lanes.reduce((sum, lane) => sum + lane.renewals, 0)).toBe(1);
  });
});

// The caller's git setup must not reach the fixture: a global commit.gpgsign
// fails its commits, and an exported GIT_DIR points them at the real repository.
// scripts/lib-git-fixture.sh holds the same list for the shell tests.
const fixtureGitEnv = Object.fromEntries(
  Object.entries(process.env).filter(
    ([name]) =>
      !/^GIT_(DIR|WORK_TREE|INDEX_FILE|OBJECT_DIRECTORY|ALTERNATE_OBJECT_DIRECTORIES|COMMON_DIR|CEILING_DIRECTORIES|CONFIG|CONFIG_COUNT|CONFIG_PARAMETERS|CONFIG_KEY_\d+|CONFIG_VALUE_\d+|TEMPLATE_DIR)$/.test(
        name,
      ),
  ),
);
Object.assign(fixtureGitEnv, {
  GIT_CONFIG_GLOBAL: "/dev/null",
  GIT_CONFIG_SYSTEM: "/dev/null",
  GIT_TERMINAL_PROMPT: "0",
});

it("includes committed, staged, unstaged and new stories before commit", () => {
  const dir = mkdtempSync(join(tmpdir(), "approval-uat-scope-"));
  const git = (args) =>
    execFileSync("git", args.split(" "), {
      cwd: dir,
      encoding: "utf8",
      env: fixtureGitEnv,
    }).trim();
  const write = (name, text) => writeFileSync(join(dir, name), text);
  try {
    git("init --quiet");
    git("config user.name Fixture");
    git("config user.email fixture@example.test");
    for (const name of [
      "committed.tsx",
      "staged.tsx",
      "unstaged.tsx",
      "removed.tsx",
    ])
      write(name, "before");
    mkdirSync(join(dir, "frontend/.storybook"), { recursive: true });
    write("frontend/.storybook/preview.tsx", "export default {};");
    write(".gitignore", "ignored.tsx\n");
    git("add .");
    git("-c core.hooksPath=/dev/null commit --quiet -m fixture");
    const base = git("rev-parse HEAD");
    write("committed.tsx", "committed change");
    git("add committed.tsx");
    git("-c core.hooksPath=/dev/null commit --quiet -m changed");
    write("staged.tsx", "staged change");
    git("add staged.tsx");
    write("unstaged.tsx", "working change");
    write("new.stories.tsx", "new story");
    write("ignored.tsx", "build output");
    rmSync(join(dir, "removed.tsx"));
    rmSync(join(dir, "frontend/.storybook/preview.tsx"));
    const includingDeleted = changesSince(git, base, { includeDeleted: true });
    expect(includingDeleted).toContain("frontend/.storybook/preview.tsx");
    expect(scopeFor([], includingDeleted)).toBe("all");
    expect(changesSince(git, base).sort(stable)).toEqual([
      "committed.tsx",
      "new.stories.tsx",
      "staged.tsx",
      "unstaged.tsx",
    ]);
    write("preview.tsx", "export default {};");
    git("add -A");
    expect(
      scopeFor([], changesSince(git, base, { includeDeleted: true })),
    ).toBe("all");
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

describe("baseRefFor", () => {
  it("defaults to main and permits an explicit develop PR base", () => {
    expect(baseRefFor({})).toBe("origin/main");
    expect(baseRefFor({ FE_UAT_BASE_REF: "origin/develop" })).toBe(
      "origin/develop",
    );
  });
  it("refuses an empty ref or extra git arguments instead of shortening the census", () => {
    for (const ref of ["", "origin/develop HEAD", "--all"]) {
      expect(() => baseRefFor({ FE_UAT_BASE_REF: ref })).toThrow(
        "must name a git ref",
      );
    }
  });
});

const storiesNamed = (count) =>
  Array.from({ length: count }, (_, at) => ({
    id: `s-${String(at).padStart(3, "0")}`,
  }));

describe("shardFor", () => {
  it("reads i/n when it comes with --all-stories", () => {
    expect(shardFor(["--all-stories", "--shard", "2/6"])).toEqual({
      index: 2,
      count: 6,
    });
    expect(shardFor(["--all-stories"])).toBeNull();
  });

  it("reads --shard=i/n the same as --shard i/n", () => {
    expect(shardFor(["--all-stories", "--shard=2/6"])).toEqual({
      index: 2,
      count: 6,
    });
    expect(() => shardFor(["--all-stories", "--shard=7/6"])).toThrow(
      /takes i\/n/,
    );
  });

  it("refuses a slice past the count, a zero or a malformed value", () => {
    for (const value of ["7/6", "0/6", "1/0", "2", "a/b", undefined]) {
      const argv = ["--all-stories", "--shard", value].filter(Boolean);
      expect(() => shardFor(argv)).toThrow(/takes i\/n/);
    }
  });

  it("refuses to split a diff run", () => {
    expect(() => shardFor(["--shard", "1/2"])).toThrow(
      /only an --all-stories run/,
    );
  });
});

describe("storiesOfShard", () => {
  it("puts every story in exactly one shard, and the shards cover the set", () => {
    const stories = storiesNamed(103);
    const shards = [1, 2, 3, 4, 5, 6].map((index) =>
      storiesOfShard(stories, { index, count: 6 }).map((story) => story.id),
    );
    const placed = shards.flat();
    expect(placed).toHaveLength(stories.length);
    expect(new Set(placed)).toEqual(new Set(stories.map((story) => story.id)));
    const sizes = shards.map((ids) => ids.length);
    expect(Math.max(...sizes) - Math.min(...sizes)).toBeLessThanOrEqual(1);
  });

  it("splits the same way whatever order the index lists the stories in", () => {
    const stories = storiesNamed(40);
    const reversed = [...stories].reverse();
    for (const index of [1, 2, 3]) {
      const ids = (from) =>
        storiesOfShard(from, { index, count: 3 })
          .map((story) => story.id)
          .sort(stable);
      expect(ids(reversed)).toEqual(ids(stories));
    }
  });

  it("leaves a shard empty when there are more shards than stories", () => {
    expect(storiesOfShard(storiesNamed(2), { index: 3, count: 3 })).toEqual([]);
  });

  it("returns every story when no shard was asked for", () => {
    const stories = storiesNamed(5);
    expect(storiesOfShard(stories, null)).toBe(stories);
  });
});

const shardedStories = storiesNamed(10);
const shardedCensus = censusOf(shardedStories);
const manifestOf = (index, count, overrides = {}) => ({
  shard: { index, count },
  census: shardedCensus,
  pass: true,
  stories: storiesOfShard(shardedStories, { index, count }).map((story) => ({
    id: story.id,
    pass: true,
    errors: [],
  })),
  ...overrides,
});
const complete = () => [1, 2, 3].map((index) => manifestOf(index, 3));

describe("shardsVerdict", () => {
  it("passes shards that rendered every story once, clean", () => {
    expect(shardsVerdict(complete())).toEqual({ problems: [], failed: [] });
  });

  it("fails a run that left no manifest", () => {
    expect(shardsVerdict([]).problems).toEqual(["no shard left a manifest"]);
  });

  it("fails a shard that left no manifest, and the stories it held", () => {
    const [first, second] = complete();
    const { problems } = shardsVerdict([first, second]);
    const rendered = first.stories.length + second.stories.length;
    expect(problems).toEqual([
      "shard 3/3 left 0 manifests",
      `the shards rendered ${rendered} stories that are not the 10 the build registers`,
    ]);
  });

  it("fails a shard that ran zero stories even when the others hold them all", () => {
    const [first, second, third] = complete();
    const emptied = { ...third, stories: [] };
    const widened = {
      ...second,
      stories: [...second.stories, ...third.stories],
    };
    expect(shardsVerdict([first, widened, emptied]).problems).toContainEqual(
      "shard 3/3 rendered no story",
    );
  });

  it("fails a story rendered by two shards", () => {
    const [first, second, third] = complete();
    const doubled = { ...third, stories: [...third.stories, first.stories[0]] };
    expect(shardsVerdict([first, second, doubled]).problems).toContainEqual(
      `rendered in two shards: ${first.stories[0].id}`,
    );
  });

  it("fails shards cut from different indexes or into different counts", () => {
    const [first, second] = complete();
    const otherIndex = manifestOf(3, 3, {
      census: censusOf(storiesNamed(11)),
    });
    expect(shardsVerdict([first, second, otherIndex]).problems).toContain(
      "the shards split different story indexes",
    );
    const otherCount = manifestOf(3, 4);
    expect(shardsVerdict([first, second, otherCount]).problems).toContain(
      "the shards do not agree on how many shards there are",
    );
  });

  it("names each failing story and the shard whose own verdict failed", () => {
    const [first, second, third] = complete();
    const red = { ...third.stories[0], pass: false, errors: ["boom"] };
    const failing = {
      ...third,
      pass: false,
      stories: [red, ...third.stories.slice(1)],
    };
    const verdict = shardsVerdict([first, second, failing]);
    expect(verdict.failed).toEqual([red]);
    expect(verdict.problems).toEqual(["shard 3/3 failed its own verdict"]);
  });

  it("fails shards whose stories are as many as the census but not the same", () => {
    const [first, second, third] = complete();
    const foreign = { ...third.stories[0], id: "not-in-the-index" };
    const swapped = { ...third, stories: [foreign, ...third.stories.slice(1)] };
    expect(shardsVerdict([first, second, swapped]).problems).toEqual([
      "the shards rendered 10 stories that are not the 10 the build registers",
    ]);
  });

  it("names a manifest with no story list instead of throwing", () => {
    const [first, second, third] = complete();
    const { stories: _dropped, ...listless } = third;
    expect(shardsVerdict([first, second, listless]).problems).toEqual(
      expect.arrayContaining([
        "shard 3/3 left a manifest with no story list",
        "shard 3/3 rendered no story",
      ]),
    );
  });

  it("fails a manifest whose shard is outside the set", () => {
    const extra = manifestOf(4, 3, { stories: [] });
    expect(shardsVerdict([...complete(), extra]).problems).toEqual([
      "shard 4/3 is outside the shard set",
    ]);
  });

  it("names a story record with no id instead of throwing", () => {
    const [first, second, third] = complete();
    const broken = { ...third, stories: [null, ...third.stories] };
    expect(shardsVerdict([first, second, broken]).problems).toContain(
      "shard 3/3 left a story record with no id",
    );
  });

  it("fails a shard count that is no whole number", () => {
    const lone = manifestOf(1, 1);
    const fractional = { ...lone, shard: { index: 1, count: 1.5 } };
    expect(shardsVerdict([fractional]).problems).toEqual([
      "the shard count 1.5 is not a whole number of shards",
    ]);
  });

  it("names a story record with an empty id", () => {
    const [first, second, third] = complete();
    const blank = {
      ...third,
      stories: [{ id: "", pass: true }, ...third.stories],
    };
    expect(shardsVerdict([first, second, blank]).problems).toContain(
      "shard 3/3 left a story record with no id",
    );
  });

  it("reads only a pass of true as passing", () => {
    const [first, second, third] = complete();
    const quoted = { ...third.stories[0], pass: "false" };
    const failing = {
      ...third,
      pass: "false",
      stories: [quoted, ...third.stories.slice(1)],
    };
    const verdict = shardsVerdict([first, second, failing]);
    expect(verdict.failed).toEqual([quoted]);
    expect(verdict.problems).toEqual(["shard 3/3 failed its own verdict"]);
  });
});

describe("fe-uat-shards.mjs", () => {
  const verdictOf = (manifests) => {
    const dir = mkdtempSync(join(tmpdir(), "fe-uat-shards-"));
    try {
      manifests.forEach((manifest, at) =>
        writeFileSync(
          join(dir, `manifest-${at}.json`),
          typeof manifest === "string" ? manifest : JSON.stringify(manifest),
        ),
      );
      const run = spawnSync(
        process.execPath,
        [join(import.meta.dirname, "fe-uat-shards.mjs"), dir],
        { encoding: "utf8" },
      );
      return { status: run.status, said: run.stdout + run.stderr };
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  };

  it("exits 0 on shards that rendered every story once, clean", () => {
    expect(verdictOf(complete())).toEqual({
      status: 0,
      said: expect.stringContaining(
        "fe-uat shards OK — 10 stories over 3 shards",
      ),
    });
  });

  it("exits non-zero and names the problem on a short, doubled or unreadable census", () => {
    const [first, second, third] = complete();
    const doubled = { ...third, stories: [...third.stories, first.stories[0]] };
    for (const [manifests, problem] of [
      [[first, second], "shard 3/3 left 0 manifests"],
      [
        [first, second, doubled],
        `rendered in two shards: ${first.stories[0].id}`,
      ],
      [[], "no shard left a manifest"],
      [[first, second, '{"shard":'], "manifest-2.json is no readable manifest"],
      [[first, second, "null"], "manifest-2.json is no readable manifest"],
    ]) {
      expect(verdictOf(manifests)).toEqual({
        status: 1,
        said: expect.stringContaining(`fe-uat shards FAIL — ${problem}`),
      });
    }
  });
});

describe("openPage", () => {
  it("closes the context of the page it replaces, and only that one", async () => {
    const closed = [];
    const pageNamed = (name) => ({
      once: () => {},
      context: () => ({
        close: async () => {
          closed.push(name);
        },
      }),
    });
    const pages = [pageNamed("crashed"), pageNamed("fresh")];
    const browser = { newPage: async () => pages.shift() };
    const lane = await openPage(browser, {});
    expect(closed).toEqual([]);
    await openPage(browser, lane);
    expect(closed).toEqual(["crashed"]);
  });
});

describe("unrenderedStoryFiles", () => {
  const fanOut = new Map([
    ["frontend/src/a.tsx", ["frontend/src/a.stories.tsx"]],
    [
      "frontend/src/b.tsx",
      ["frontend/src/a.stories.tsx", "frontend/src/b.stories.tsx"],
    ],
  ]);

  it("names a reached story file the run selected no story from, once", () => {
    expect(
      unrenderedStoryFiles(fanOut, [{ importPath: "./src/a.stories.tsx" }]),
    ).toEqual(["frontend/src/b.stories.tsx"]);
  });

  it("names nothing when every reached file has a story to render", () => {
    expect(
      unrenderedStoryFiles(fanOut, [
        { importPath: "./src/a.stories.tsx" },
        { importPath: "./src/b.stories.tsx" },
      ]),
    ).toEqual([]);
  });
});

describe("storyErrors", () => {
  const threw = {
    ...quiet,
    playFunctionThrewException: [{ name: "Error", message: "planted" }],
  };

  it("fails a play that threw in a story tagged to expect console errors", () => {
    expect(
      storyErrors({
        pageErrors: [],
        consoleErrors: ["the boundary caught it"],
        expectsConsoleError: true,
        outcome: threw,
      }),
    ).toEqual(["play() threw Error: planted"]);
  });

  it("keeps console errors for an untagged story, and reads no outcome that never settled", () => {
    expect(
      storyErrors({
        pageErrors: ["TypeError: x"],
        consoleErrors: ["boom"],
        expectsConsoleError: false,
        outcome: null,
      }),
    ).toEqual(["TypeError: x", "boom"]);
  });
});

// A fan-out that loses a story file leaves its component missing, so the job
// that reports on a pull request must not excuse a missing story.
describe("make fe-plays", () => {
  it("runs fe-uat without --allow-missing", () => {
    const makefile = readFileSync(
      new URL("../../Makefile", import.meta.url),
      "utf8",
    );
    const recipe = /^fe-plays:\n((?:\t.*\n)+)/m.exec(makefile)?.[1];
    expect(recipe).toContain("scripts/fe-uat.mjs");
    expect(recipe).not.toContain("--allow-missing");
  });
});
