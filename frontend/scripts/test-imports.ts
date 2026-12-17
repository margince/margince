// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { relative, resolve } from "node:path";
import { importGraph } from "./lib/test-cost.ts";

const tests: unknown = JSON.parse(readFileSync(0, "utf8"));
if (!Array.isArray(tests) || !tests.every((file) => typeof file === "string")) {
  throw new Error("Expected Vitest file paths");
}
const { importers } = importGraph(tests.map((file) => resolve(file)));
const fromRoot = (file: string) => relative(process.cwd(), file);
const entries = [...importers].map(([file, parents]) => [
  fromRoot(file),
  parents.map(fromRoot),
]);
process.stdout.write(JSON.stringify(Object.fromEntries(entries)));
