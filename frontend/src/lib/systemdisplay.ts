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
 * Whether Margince wrote the subject shown. The server decides this once for
 * every client (`systemtext.SubjectBySystem`), so there is no second rule here.
 */
export function subjectByMargince(record: Presentable): boolean {
  return record.system_display?.subject_by_system === true;
}
/**
 * Whether a model wrote the subject shown. A subject Margince filled in from a
 * template is Margince's words but no model's, so it is no AI summary.
 */
export function subjectByModel(record: Presentable): boolean {
  return record.system_display?.generated_parts?.includes("subject") === true;
}
/** Whether a model wrote the body shown, which is also a task's stated reason. */
export function bodyByModel(record: Presentable): boolean {
  return record.system_display?.generated_parts?.includes("body") === true;
}

function matching(record: Presentable): Display | undefined {
  const display = record.system_display;
  return display?.locale === effectiveDisplayLocale() ? display : undefined;
}
