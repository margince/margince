// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { MessageKey } from "../../i18n/en";
import type { Worklist, WorklistItem } from "../worklist/worklist.queries";

/**
 * What the sentence says, as a key and the parts to fill it with.
 *
 * A key rather than a built string: this composes in three languages, and a
 * function that concatenated clauses would produce German with English word
 * order. The translator gets a whole sentence with named holes.
 */
export type BriefSentence = Readonly<{
  key: MessageKey;
  values: Readonly<Record<string, string>>;
}>;

/** The agenda includes approvals, using the worklist's existing review action. */
export function waitingRows(
  day: Worklist | undefined,
): readonly WorklistItem[] {
  return day?.focus?.items ?? [];
}
