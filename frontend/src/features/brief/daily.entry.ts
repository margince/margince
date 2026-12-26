// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { isUrgent, whenText } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { useRowWords } from "../../lib/rowwords";
import { useWhen } from "./home.otherdue";
import type { QueueEntry } from "./home.queue";
import { leadDueText, replyOverdue } from "./homeleadrow";

/** An entry's deadline as one line of words, and whether it has passed. */
export function useEntryWhen() {
  const words = useRowWords();
  const { now } = words;
  const whenOther = useWhen();
  return (entry: QueueEntry) => {
    if (entry.kind === "lead")
      return {
        text: leadDueText(entry.lead, words),
        urgent: replyOverdue(entry.lead, now),
      };
    if (entry.kind === "deal") {
      const due = entry.deal.due;
      return {
        text: due ? whenText(due.at, due.has_time, words) : undefined,
        urgent: !!due && isUrgent(entry.deal, now),
      };
    }
    // An undated task has no deadline to show, so the line leaves it out.
    const undated = entry.item.source === "task" && !entry.item.due_at;
    const due = undated ? undefined : whenOther(entry.item);
    return {
      text: due?.text,
      urgent: due?.late ?? entry.item.overdue === true,
      at: entry.item.due_at ?? null,
    };
  };
}

export function dealAbout({ name, company }: HomeDealRow, headline: string) {
  if (name === headline) return company?.name;
  if (headline.startsWith(`${name} — `)) return undefined;
  return !company || name.startsWith(`${company.name} · `)
    ? name
    : [company.name, name].join(" · ");
}

/** The record an entry is about, in a few words under its headline. */
export function entryAbout(
  entry: QueueEntry,
  headline: string,
): string | undefined {
  if (entry.kind === "deal") return dealAbout(entry.deal, headline);
  if (entry.kind === "lead") return entry.lead.company ?? undefined;
  const { subject, contact } = entry.item;
  const name =
    entry.item.source === "awaiting_reply" ? contact?.label : undefined;
  const about = [name || subject?.label, contact?.employer?.company_name];
  return [...new Set(about.filter(Boolean))].join(" · ") || undefined;
}
