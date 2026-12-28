// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";

export type ConsentRequest = components["schemas"]["ConsentRequest"];
export type Scope = ConsentRequest["scopes"][number];

// The two common grants, offered as one choice above the boxes. "Read and
// draft" lets an assistant look and prepare without changing or sending
// anything; "Full assistant" is every scope offered. Any other set is custom.
export const PRESETS = ["readDraft", "full", "custom"] as const;
type Preset = (typeof PRESETS)[number];
const READ_AND_DRAFT: readonly Scope[] = ["read", "draft"];

export function presetOf(
  granted: ReadonlySet<Scope>,
  offered: readonly Scope[],
): Preset {
  const readDraft = offered.filter((scope) => READ_AND_DRAFT.includes(scope));
  const exactly = (set: readonly Scope[]) =>
    set.length === granted.size && set.every((scope) => granted.has(scope));
  if (exactly(offered)) return "full";
  if (exactly(readDraft)) return "readDraft";
  return "custom";
}

export function presetScopes(
  preset: Preset,
  offered: readonly Scope[],
  current: ReadonlySet<Scope>,
): ReadonlySet<Scope> {
  switch (preset) {
    case "full":
      return new Set(offered);
    case "readDraft":
      return new Set(offered.filter((scope) => READ_AND_DRAFT.includes(scope)));
    case "custom":
      return current;
  }
}
