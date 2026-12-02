// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { execFile } from "node:child_process";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import type { JSONReport, JSONReportSuite } from "@playwright/test/reporter";
import { beforeAll, describe, expect, it } from "vitest";
import { dealShards } from "../e2e/sharding";
import { stable } from "../src/format/collate";

const frontend = join(dirname(fileURLToPath(import.meta.url)), "..");
const run = promisify(execFile);
// Vite sets BASE_URL for its own base path, and a set one points the specs at
// a live stack. MARGINCE_* picks the bench and engine runs instead of the lane.
const laneEnv = Object.fromEntries(
  Object.entries(process.env).filter(
    ([name]) => name !== "BASE_URL" && !name.startsWith("MARGINCE_"),
  ),
);

// Listing loads every spec and runs the reporters' preprocess, but no browser.
// Each listing compiles into a cache of its own. Playwright rewrites a shared
// cache's source map in place. A listing that reads it mid-write prints the
// compiled line of a test, not its line in the spec.
async function list(args: readonly string[]): Promise<string> {
  const cache = await mkdtemp(join(tmpdir(), "e2e-sharding-"));
  try {
    const { stdout } = await run(
      process.execPath,
      [
        join(frontend, "node_modules/@playwright/test/cli.js"),
        "test",
        "--list",
        ...args,
      ],
      {
        cwd: frontend,
        env: { ...laneEnv, PLAYWRIGHT_TRANSFORM_CACHE_DIR: cache },
        maxBuffer: 64 * 1024 * 1024,
      },
    );
    return stdout;
  } finally {
    await rm(cache, { recursive: true, force: true });
  }
}

// The tests one `playwright test --list` names, read through the real config.
// The count must match Playwright's own footer, so no line shape goes unread.
async function listed(...args: string[]): Promise<string[]> {
  const output = await list(args);
  const tests = output
    .split("\n")
    .map((line) => line.trim())
    .filter((line) => /^(\[[^\]]*\] › )?\S+:\d+:\d+ › /.test(line));
  expect(output).toContain(`Total: ${tests.length} test`);
  return tests;
}

// A named project prefixes each line with "[name] › ".
const specOf = (test: string) => {
  const path = test.replace(/^\[[^\]]*\] › /, "");
  return path.slice(0, path.indexOf(":"));
};

// Only the JSON reporter says which tests are skipped. Its keys are built the
// way `--list` prints a test of the one unnamed project.
async function skippedTests(): Promise<Set<string>> {
  const report: JSONReport = JSON.parse(await list(["--reporter=json"]));
  const skipped = new Set<string>();
  const walk = (suite: JSONReportSuite, path: readonly string[]) => {
    for (const spec of suite.specs) {
      if (spec.tests.every((test) => test.expectedStatus === "skipped")) {
        const titles = [...path, spec.title].join(" › ");
        skipped.add(`${spec.file}:${spec.line}:${spec.column} › ${titles}`);
      }
    }
    for (const child of suite.suites ?? []) {
      walk(child, [...path, child.title]);
    }
  };
  for (const file of report.suites) {
    walk(file, []);
  }
  return skipped;
}

// No suite in this lane runs in order, so every run unit is one test. A suite
// that does moves whole, and its size is then the most two shards may differ.
const LARGEST_UNIT = 1;

describe("the mocked lane's three shards", () => {
  let all: string[] = [];
  let shards: string[][] = [];
  let skipped = new Set<string>();

  beforeAll(async () => {
    [skipped, [all, ...shards]] = await Promise.all([
      skippedTests(),
      Promise.all([
        listed(),
        listed("--shard=1/3"),
        listed("--shard=2/3"),
        listed("--shard=3/3"),
      ]),
    ]);
  });

  // A built-in split left on beside the deal drops tests; an exclude that
  // does nothing runs each test on every shard. Both change this count.
  it("run every test of the suite once", () => {
    expect(all.length).toBeGreaterThan(0);
    expect(shards.flat().sort(stable)).toEqual([...all].sort(stable));
  });

  it("hold as many running tests as each other, give or take one unit", () => {
    expect([...skipped].filter((test) => !all.includes(test))).toEqual([]);
    const running = shards.map(
      (shard) => shard.filter((test) => !skipped.has(test)).length,
    );
    expect(
      Math.max(...running) - Math.min(...running),
      `running tests per shard: ${running.join(", ")}`,
    ).toBeLessThanOrEqual(LARGEST_UNIT);
  });

  it("run the axe sweeps of ac-a11y.spec.ts on all three", () => {
    const sweeps = shards.map(
      (shard) =>
        shard.filter((test) => specOf(test) === "ac-a11y.spec.ts").length,
    );
    expect(sweeps).not.toContain(0);
  });
});

describe("dealShards", () => {
  it("deals a run of tests in turn over every shard", () => {
    expect(dealShards([1, 1, 1, 1, 1, 1, 1], 3)).toEqual([1, 2, 3, 1, 2, 3, 1]);
  });

  it("lets a skipped test ride along without taking a turn", () => {
    expect(dealShards([1, 0, 1, 1, 1], 3)).toEqual([1, 2, 2, 3, 1]);
  });

  it("fills the other shards behind a suite that moves whole", () => {
    expect(dealShards([4, 1, 1, 1, 1, 1], 2)).toEqual([1, 2, 2, 2, 2, 1]);
  });
});
