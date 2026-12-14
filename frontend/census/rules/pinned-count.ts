// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A count a census rule pins in its own source. Two branches that each move it
// by one write the same new number, git merges the two edits with no conflict,
// and the merged tree holds both changes against one count. So the number
// moves only with a new comment line directly above it: two branches that both
// move it then rewrite that one line, and git refuses to merge them.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { frontendRoot, git } from "../tree";
import { type BaseText, baseText } from "./story-play-waivers";

type Pin = Readonly<{ value: string; above: string }>;

/** The number pinned as `export const <name> = <n>;` and the line above it. */
export function pinIn(text: string, name: string): Pin | undefined {
  const lines = text.split("\n");
  const declaration = new RegExp(`^export const ${name} = ([0-9_]+);$`);
  const at = lines.findIndex((line) => declaration.test(line));
  const value = declaration.exec(lines[at] ?? "")?.[1];
  const above = lines[at - 1]?.trim() ?? "";
  return value === undefined || !above.startsWith("//")
    ? undefined
    : { value, above };
}

/** What is wrong with the pin `name` in `text` against the same file at the base. */
export function pinFindings(
  fromRepo: string,
  name: string,
  text: string,
  base: BaseText,
): string[] {
  const now = pinIn(text, name);
  if (now === undefined) {
    return [
      `${fromRepo}: ${name} is not pinned as \`export const ${name} = <n>;\` directly below a comment line`,
    ];
  }
  if (base.kind === "unread") {
    return [
      `${fromRepo}: ${base.why}, so ${name} cannot be checked against its base`,
    ];
  }
  const was = base.kind === "text" ? pinIn(base.text, name) : undefined;
  if (was === undefined || was.value === now.value || was.above !== now.above) {
    return [];
  }
  return [
    `${fromRepo}: ${name} moved from ${was.value} to ${now.value} under an unchanged line; ` +
      "rewrite the comment line directly above it to say what moved it, so a branch that moves it too conflicts with this one",
  ];
}

/** pinFindings for a census source file, read now and at the base. */
export function pinnedCountFindings(
  fromFrontend: string,
  name: string,
  env: NodeJS.ProcessEnv = process.env,
  run: typeof git = git,
): string[] {
  const fromRepo = `frontend/${fromFrontend}`;
  const base = baseText(fromRepo, env, run);
  if (base.kind === "skipped") console.warn(`${name}: ${base.notice}`);
  const text = readFileSync(join(frontendRoot, fromFrontend), "utf8");
  return pinFindings(fromRepo, name, text, base);
}
