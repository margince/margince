// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Translator } from "../i18n";

/** The booked meeting ahead as a sentence of a record's prose readings. */
export function meetingSentence(
  t: Translator,
  date: string,
  subject?: string | null,
): string {
  return subject
    ? t("focus.prose.meeting.onAbout", { date, subject })
    : t("focus.prose.meeting.on", { date });
}
