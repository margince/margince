// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import { dealTaskInstructions } from "../../lib/homedealrow";
import type { HomeDeals } from "../../lib/homedeals";
import { titleByMargince } from "../../lib/worklistvoice";
import type { Recommendation } from "./daily.model";
import { attemptWords, type HomeLeadRow, leadWords } from "./homeleadrow";

type WorklistItem = HomeDeals["other_work"][number];

/** Whether an item's title is a task as someone typed it, and not Margince's. */
const typedTask = (item: WorklistItem | undefined, title: string) =>
  item?.source === "task" && !titleByMargince(item, title);

/** Whether the title is the lead's own dated step, and not a review's words. */
function leadStep(lead: HomeLeadRow, t: Translator, locale: Locale) {
  const step = attemptWords(lead.next_attempt)?.said;
  return !!step && step === leadWords(lead, t, locale).said;
}

/** The records behind a recommendation, whether it names them or a queue row does. */
function recordsOf({ deal, lead, item, entry }: Partial<Recommendation>) {
  return {
    deal: deal ?? (entry?.kind === "deal" ? entry.deal : undefined),
    lead: lead ?? (entry?.kind === "lead" ? entry.lead : undefined),
    item: item ?? (entry?.kind === "other" ? entry.item : undefined),
  };
}

/**
 * Whether the words a story shows are the reader's own task. Without a review
 * the server sends the row alone, so the page sets the task's text as it is.
 */
export function useOwnWords() {
  const { locale } = useLocale();
  const t = useT();
  return (rec: Partial<Recommendation>) => {
    if (!rec.live || !rec.title) return false;
    const { deal, lead, item } = recordsOf(rec);
    if (deal && dealTaskInstructions(deal)) return true;
    return lead ? leadStep(lead, t, locale) : typedTask(item, rec.title);
  };
}
