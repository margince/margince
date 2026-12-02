// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { execFile } from "node:child_process";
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
async function list(args: readonly string[]): Promise<string> {
  const { stdout } = await run(
    process.execPath,
    [
      join(frontend, "node_modules/@playwright/test/cli.js"),
      "test",
      "--list",
      ...args,
    ],
    { cwd: frontend, env: laneEnv, maxBuffer: 64 * 1024 * 1024 },
  );
  return stdout;
}

// The tests one `playwright test --list` names, read through the real config.
async function listed(...args: string[]): Promise<string[]> {
  return (await list(args))
    .split("\n")
    .filter((line) => / › /.test(line) && /\.spec\.ts:\d+:\d+/.test(line))
    .map((line) => line.trim());
}

const specOf = (test: string) => test.slice(0, test.indexOf(":"));

// A skipped test takes no turn, so a spec skipped in this lane may sit whole
// on one shard. Only the JSON reporter says which tests are skipped.
async function activeTestsPerSpec(): Promise<Map<string, number>> {
  const report: JSONReport = JSON.parse(await list(["--reporter=json"]));
  const active = new Map<string, number>();
  const walk = (suite: JSONReportSuite) => {
    for (const spec of suite.specs) {
      const running = spec.tests.filter(
        (test) => test.expectedStatus !== "skipped",
      ).length;
      active.set(spec.file, (active.get(spec.file) ?? 0) + running);
    }
    suite.suites?.forEach(walk);
  };
  report.suites.forEach(walk);
  return active;
}

describe("the mocked lane's three shards", () => {
  let all: string[] = [];
  let shards: string[][] = [];
  let active = new Map<string, number>();

  beforeAll(async () => {
    [active, [all, ...shards]] = await Promise.all([
      activeTestsPerSpec(),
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

  it("spread every spec of three or more running tests over all three", () => {
    const spread = [...active].filter(([, running]) => running >= 3);
    expect(spread.length).toBeGreaterThan(0);
    const bunched = spread
      .map(([spec]) => spec)
      .filter((spec) =>
        shards.some((shard) => !shard.some((test) => specOf(test) === spec)),
      );
    expect(bunched).toEqual([]);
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
