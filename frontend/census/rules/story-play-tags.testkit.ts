// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { srcDir, treeOf } from "../tree";
import { playCensus, playFindings, rule } from "./story-play-tags.census";
import { readWaivers } from "./story-play-waivers";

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

/** The rule's findings over planted story files, the waiver text applied
 * and the pin set to its length. */
export function planted(text: string, waivers = ""): string[] {
  const tree = plantedTree({ "card.stories.tsx": text });
  const pinned = readWaivers(waivers).lines.size;
  return playFindings(playCensus(rule.corpus(tree), tree), waivers, pinned);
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
    return playFindings(playCensus(rule.corpus(tree), tree), "", 0);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

export const story = (play: string) =>
  `${META}export const Open = { play: async () => {\n${play}\n  await Promise.resolve();\n} };\n`;
