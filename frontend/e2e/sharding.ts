// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type {
  FullConfig,
  Reporter,
  Suite,
  TestCase,
  TestRun,
} from "@playwright/test/reporter";

/**
 * The 1-based shard of each run unit, in order. Each goes to the shard that
 * holds the fewest tests so far, and a tie goes to the first.
 *
 * Playwright's own `--shard` cuts the ordered list into equal runs of tests.
 * A spec of slow tests then lands whole on one shard, and that shard sets the
 * lane's time. Dealt in turn, every spec spreads over all the shards.
 */
export function dealShards(sizes: readonly number[], total: number): number[] {
  const held = new Array<number>(total).fill(0);
  return sizes.map((size) => {
    const shard = held.indexOf(Math.min(...held));
    held[shard] += size;
    return shard + 1;
  });
}

// A suite that is not parallel runs its tests in order on one worker. So it
// moves as one unit, as Playwright's own split keeps it.
function runUnit(test: TestCase, testRun: TestRun): TestCase | Suite {
  let unit: TestCase | Suite = test;
  let suite: Suite | undefined = test.parent;
  while (suite && (suite.type === "describe" || suite.type === "file")) {
    if (testRun.mode(suite) !== "parallel") {
      unit = suite;
    }
    suite = suite.parent;
  }
  return unit;
}

function testsOf(unit: TestCase | Suite): TestCase[] {
  return unit.type === "test" ? [unit] : unit.allTests();
}

/**
 * Splits a `--shard` run with `dealShards` in place of Playwright's own split.
 * A `--reporter` flag replaces the configured list, and with it this split.
 */
export default class DealtShards implements Reporter {
  printsToStdio(): boolean {
    return false;
  }

  preprocess({
    config,
    suite,
    testRun,
  }: {
    config: FullConfig;
    suite: Suite;
    testRun: TestRun;
  }): Promise<void> {
    const shard = config.shard;
    if (shard) {
      // Playwright runs a setup project whole on every shard, and exclude()
      // refuses its tests, so this deal cannot split such a run.
      if (
        config.projects.some(
          (project) => project.dependencies.length > 0 || project.teardown,
        )
      ) {
        throw new Error(
          "e2e/sharding.ts cannot shard a config with setup or teardown projects. Remove it from the reporters, or teach it to leave those projects whole.",
        );
      }
      testRun.skipSharding();
      const units = [
        ...new Set(suite.allTests().map((test) => runUnit(test, testRun))),
      ];
      const active = units.map(
        (unit) =>
          testsOf(unit).filter((test) => test.expectedStatus !== "skipped")
            .length,
      );
      // A skipped test takes no turn, unless every test is skipped: then the
      // skipped ones are spread, as Playwright's own split spreads them.
      const sizes = active.some(Boolean)
        ? active
        : units.map((unit) => testsOf(unit).length);
      const dealt = dealShards(sizes, shard.total);
      units.forEach((unit, index) => {
        if (dealt[index] !== shard.current) {
          testRun.exclude(unit);
        }
      });
    }
    return Promise.resolve();
  }
}
