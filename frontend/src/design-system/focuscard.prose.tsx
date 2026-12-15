// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { FocusSignal } from "./focuscard.steps";

function sentenceOf({
  label,
  value,
  detail,
  sentence,
}: FocusSignal): string | null {
  if (sentence !== undefined) return sentence;
  return detail ? `${label}: ${value} (${detail}).` : `${label}: ${value}.`;
}

/** The signals as one paragraph, each in its own sentence where it has one.
 *  Its last two words are bound, so no word stands alone on the last line:
 *  beside a drop cap the browser's own widow control gives up. */
export function ReadingsProse({
  signals,
}: Readonly<{ signals: readonly FocusSignal[] }>) {
  const sentences = signals.map(sentenceOf).filter((said) => said !== null);
  if (sentences.length === 0) return null;
  const text = sentences.join(" ");
  return <p>{text.replace(/ (\S+)$/, "\xa0$1")}</p>;
}
