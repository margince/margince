// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

/** How served prose says which writer produced it. */
export type WrittenByWriter = components["schemas"]["WrittenBy"];

/**
 * Whether a rule put the words together, so no heading or badge around them
 * claims AI. The bubble is Margince's voice and does not depend on this.
 */
export function writtenByRule(writer: WrittenByWriter | undefined): boolean {
  return writer !== undefined && writer !== "model";
}
