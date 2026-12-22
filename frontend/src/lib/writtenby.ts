// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

/** How served prose says which writer produced it. */
export type WrittenByWriter = components["schemas"]["WrittenBy"];

/**
 * Whether a rule put the words together, so they are plain text and take no
 * violet. An unnamed writer is not a rule: the words keep the voice.
 */
export function writtenByRule(writer: WrittenByWriter | undefined): boolean {
  return writer !== undefined && writer !== "model";
}
