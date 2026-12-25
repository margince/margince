// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

/** How served prose says which writer produced it. */
export type WrittenByWriter = components["schemas"]["WrittenBy"];

/**
 * Whether a rule is known to have put the words together, so their foot names it.
 * A head or badge claims AI only for `"model"`: an unknown writer is neither.
 */
export function writtenByRule(writer: WrittenByWriter | undefined): boolean {
  return writer !== undefined && writer !== "model";
}
