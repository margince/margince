// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { effectiveDisplayLocale } from "../i18n/locale";

type Display = components["schemas"]["SystemDisplay"];
type Presentable = { system_display?: Display };
export function displayedSubject<
  T extends Presentable & { subject?: string | null },
>(record: T): string | null | undefined {
  return matching(record)?.subject ?? record.subject;
}
export function displayedBody<T extends Presentable & { body?: string | null }>(
  record: T,
): string | null | undefined {
  return matching(record)?.body ?? record.body;
}
export function displayedTitle<
  T extends Presentable & { title?: string | null },
>(record: T): string | null | undefined {
  return matching(record)?.subject ?? record.title;
}
/**
 * Whether Margince wrote the subject shown: a sentence of its own, or prose its
 * model wrote. The server sends neither for a subject someone typed or renamed,
 * or for one quoted from a message, so those stay the author's words.
 */
export function subjectByMargince(record: Presentable): boolean {
  const display = record.system_display;
  return Boolean(
    display?.subject || display?.generated_parts?.includes("subject"),
  );
}

function matching(record: Presentable): Display | undefined {
  const display = record.system_display;
  return display?.locale === effectiveDisplayLocale() ? display : undefined;
}
