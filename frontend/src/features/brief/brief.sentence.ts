// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { formatNumber } from "../../format/format";
import { type Locale, pluralKey } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { valueFor } from "../../lib/labelfor";
import type { Worklist, WorklistItem } from "../worklist/worklist.queries";
import {
  boundedCategories,
  laneUnread,
  scopeWasCut,
} from "./brief.readings.honesty";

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

/**
 * The day in one sentence, or null when there is nothing true to say.
 *
 * Null on an unread day, deliberately. A page that said "nothing needs you"
 * over a read that never landed would send a rep away believing their morning
 * was clear — the same distinction the section below keeps between an empty
 * queue and a failed read.
 */
export function briefSentence(
  day: Worklist | undefined,
  t: (key: MessageKey, values?: Record<string, string>) => string,
  locale: Locale,
): BriefSentence | null {
  if (
    !day?.focus ||
    day.readings?.more_available ||
    laneUnread(day) ||
    scopeWasCut(day) ||
    boundedCategories(day).size > 0
  )
    return null;
  const counts = focusCounts(day.focus);
  if (!counts) return null;
  const groups = new Map<AgendaKey, number>();
  for (const { category, total } of counts) {
    const key = valueFor(AGENDA_CATEGORY, category, undefined);
    if (!key) return null;
    if (total > 0) groups.set(key, (groups.get(key) ?? 0) + total);
  }
  if (groups.size === 0) return null;
  const agenda = [];
  for (const [key, total] of groups) {
    agenda.push(
      t(pluralKey(locale, key, total), { count: formatNumber(total, locale) }),
    );
  }
  return {
    key: "brief.agenda.summary",
    values: { agenda: agenda.join(" · ") },
  };
}

type FocusCount = Readonly<{
  category: WorklistItem["category"];
  total: number;
}>;

/** The server's per-category totals, else the loaded cards only while none were cut. */
function focusCounts(
  focus: NonNullable<Worklist["focus"]>,
): readonly FocusCount[] | null {
  if (focus.by_category) return focus.by_category;
  if (focus.total > focus.items.length) return null;
  return focus.items.map((row) => ({ category: row.category, total: 1 }));
}

type AgendaKey = (typeof AGENDA_CATEGORY)[keyof typeof AGENDA_CATEGORY];

const AGENDA_CATEGORY = {
  customer_waiting: "brief.agenda.customer_waiting",
  leads: "brief.agenda.leads",
  deals_at_risk: "brief.agenda.deals_at_risk",
  meetings: "brief.agenda.meetings",
  tasks: "brief.agenda.tasks",
  decisions: "brief.agenda.decisions",
  relationships: "brief.agenda.relationships",
  system: "brief.agenda.system",
  // Focus never admits work due after today; one that did would be a task.
  upcoming: "brief.agenda.tasks",
} as const;
