// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { FocusSignal } from "./focuscard.steps";

function sentenceOf({ label, value, detail, sentence }: FocusSignal): string {
  if (sentence) return sentence;
  return detail ? `${label}: ${value} (${detail}).` : `${label}: ${value}.`;
}

/** The signals as one paragraph, each in its own sentence where it has one. */
export function ReadingsProse({
  signals,
}: Readonly<{ signals: readonly FocusSignal[] }>) {
  if (signals.length === 0) return null;
  return <p>{signals.map(sentenceOf).join(" ")}</p>;
}
