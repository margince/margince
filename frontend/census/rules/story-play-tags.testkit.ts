// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { srcDir, treeOf } from "../tree";
import { playCensus, playFindings, rule } from "./story-play-tags.census";

// Planted story files for the story-play-tags tests, run the way the census
// runs the rule.

export const KEY = "frontend/src/planted/card.stories.tsx";
export const META = 'export default { title: "Planted" };\n';

export const plantedTree = (
  files: Record<string, string>,
  dir = join(srcDir, "planted"),
) =>
  treeOf(
    Object.entries(files).map(([name, text]) => ({
      path: join(dir, name),
      area: "src" as const,
      text,
    })),
  );

/** The rule's findings over a planted story file. */
export function planted(text: string): string[] {
  const tree = plantedTree({ "card.stories.tsx": text });
  return playFindings(playCensus(rule.corpus(tree), tree));
}

/** The findings over story files written to a fresh directory, so the
 * checker resolves their imports from disk. */
export function onDisk(files: Record<string, string>): string[] {
  const dir = mkdtempSync(join(tmpdir(), "story-play-tags-"));
  try {
    for (const [name, text] of Object.entries(files)) {
      writeFileSync(join(dir, name), text);
    }
    const tree = plantedTree(files, dir);
    return playFindings(playCensus(rule.corpus(tree), tree));
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

export const story = (play: string) =>
  `${META}export const Open = { play: async () => {\n${play}\n  await Promise.resolve();\n} };\n`;
