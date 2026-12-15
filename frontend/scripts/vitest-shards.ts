// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Vitest's own `--shard` splits by a hash of the path, which evens out the file
// count and leaves the time to chance. The few files that type-check the whole
// tree cost minutes each, so this splits by expected cost instead.

import { globSync, readFileSync } from "node:fs";
import { join } from "node:path";
import type { TestSequencer, TestSpecification, Vitest } from "vitest/node";
import { stable } from "../src/format/collate";
import { partition } from "./lib/partition.ts";

/**
 * The test order inside each file. `seed` (TEST_SHUFFLE_SEED, the run number
 * in CI) shuffles the tests with it; unset, they run in source order. The files
 * keep the sequencer's order, so the shards split the same files as before.
 */
export function shuffledTests(seed: string | undefined): {
  shuffle?: { files: false; tests: true };
  seed?: number;
} {
  if (seed === undefined || seed === "") return {};
  if (!/^\d+$/.test(seed)) {
    throw new Error(
      `TEST_SHUFFLE_SEED must be a whole number, got "${seed}"`,
    );
  }
  return { shuffle: { files: false, tests: true }, seed: Number(seed) };
}

// The cost model loads the TypeScript compiler, so it is imported only once a
// test run asks for it. A `vite build` reading this config never pays for it.
async function costsOf(
  files: readonly TestSpecification[],
): Promise<Map<string, number>> {
  const { testCosts } = await import("./lib/test-cost.ts");
  const paths = [...new Set(files.map((spec) => spec.moduleId))];
  return new Map([...testCosts(paths)].map(([path, { cost }]) => [path, cost]));
}

// Vitest's default include. A file this misses stays in the isolated project,
// so a gap here costs time and never drops a file.
const TEST_FILES = "**/*.{test,spec}.{ts,tsx,mts,cts,js,jsx,mjs,cjs}";

/**
 * The test files under `frontendRoot` that load the TypeScript compiler, as
 * paths relative to it: the parse and program kinds of the cost model.
 */
export async function compilerTests(frontendRoot: string): Promise<string[]> {
  const { testCosts } = await import("./lib/test-cost.ts");
  const files = globSync(TEST_FILES, {
    cwd: frontendRoot,
    exclude: (path) =>
      path === "node_modules" || path.endsWith("/node_modules"),
  });
  const costs = testCosts(files.map((file) => join(frontendRoot, file)));
  return files
    .filter((file) => costs.get(join(frontendRoot, file))?.kind !== "render")
    .sort(stable);
}

// A file that touches any of these changes state a later file in the same
// worker would see, so it keeps its own module graph.
const SHARES_STATE =
  /@vitest-environment|\bvi\.(?:mock|doMock|hoisted|stubGlobal|stubEnv|resetModules|useFakeTimers|spyOn)\b/;

/**
 * The logic-only test files under `frontendRoot`, as paths relative to it: a
 * `.test.ts` that picks no DOM environment and mocks nothing. They hold no
 * state worth isolating, so a worker can load the app's modules once for all.
 */
export function logicTests(
  frontendRoot: string,
  skip: readonly string[],
): string[] {
  const skipped = new Set(skip);
  return globSync("src/**/*.test.ts", { cwd: frontendRoot })
    .filter(
      (file) =>
        !skipped.has(file) &&
        !SHARES_STATE.test(readFileSync(join(frontendRoot, file), "utf8")),
    )
    .sort(stable);
}

export class CostSequencer implements TestSequencer {
  constructor(private readonly ctx: Vitest) {}

  async shard(files: TestSpecification[]): Promise<TestSpecification[]> {
    const { shard } = this.ctx.config;
    if (!shard) return files;
    const slices = partition(await costsOf(files), shard.count);
    const mine = new Set(slices[shard.index - 1]);
    return files.filter((spec) => mine.has(spec.moduleId));
  }

  // Heaviest first, so a file that takes minutes starts while the other
  // workers still have short files to run beside it.
  async sort(files: TestSpecification[]): Promise<TestSpecification[]> {
    const costs = await costsOf(files);
    return [...files].sort(
      (a, b) => (costs.get(b.moduleId) ?? 0) - (costs.get(a.moduleId) ?? 0),
    );
  }
}
