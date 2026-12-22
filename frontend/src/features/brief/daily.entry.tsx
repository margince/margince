// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Voice } from "../../design-system/voice";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { isUrgent, whenText } from "../../lib/homedealrow";
import { useViewerZone } from "../../lib/viewerzone";
import type { Said } from "../../lib/writtenby";
import { entryHeadline } from "./daily.model";
import { useWhen } from "./home.otherdue";
import type { QueueEntry } from "./home.queue";
import { leadDueText, replyOverdue } from "./homeleadrow";
import "./daily.css";

/** Words in the voice when a model wrote them, in the page's face when not. */
export function Voiced({
  said,
  as: Tag = "p",
  className,
}: Readonly<{
  said: Said;
  as?: "p" | "h2" | "h3" | "span";
  className: string;
}>) {
  return (
    <Tag className={className}>
      {said.voice ? (
        <Voice as="span" kind="suggestion">
          {said.text}
        </Voice>
      ) : (
        said.text
      )}
    </Tag>
  );
}

/** An entry's deadline as one line of words, and whether it has passed. */
export function useEntryWhen() {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const whenOther = useWhen();
  const words = { t, locale, zone, now };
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
        urgent: isUrgent(entry.deal, now),
      };
    }
    // An undated task has no deadline to show, so the line leaves it out.
    const undated = entry.item.source === "task" && !entry.item.due_at;
    return {
      text: undated ? undefined : whenOther(entry.item, now),
      urgent: entry.item.overdue === true,
      at: entry.item.due_at ?? null,
    };
  };
}

/** The record an entry is about, in a few words under its headline. */
export function entryAbout(
  entry: QueueEntry,
  headline: string,
): string | undefined {
  if (entry.kind === "deal")
    return [
      entry.deal.company?.name,
      entry.deal.name === headline ? undefined : entry.deal.name,
    ]
      .filter(Boolean)
      .join(" · ");
  if (entry.kind === "lead") return entry.lead.company ?? undefined;
  const { subject, contact } = entry.item;
  const name =
    entry.item.source === "awaiting_reply" ? contact?.label : undefined;
  const about = [name || subject?.label, contact?.employer?.company_name];
  return [...new Set(about.filter(Boolean))].join(" · ") || undefined;
}

export function DailyEntryLine({
  entry,
  when,
  status,
}: Readonly<{
  entry: QueueEntry;
  when: ReturnType<typeof useEntryWhen>;
  /** A state that matters more than the deadline while it lasts, such as a send being checked. */
  status?: string;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const due = when(entry);
  const end = status ?? due.text;
  const said = entryHeadline(entry, t, locale);
  return (
    <>
      <Voiced said={said} as="span" className="daily-entry-name" />
      <span className="daily-entry-meta">
        <span>{entryAbout(entry, said.text)}</span>
        {end && (
          <span
            className="daily-entry-due t-num"
            data-urgent={(!status && due.urgent) || undefined}
          >
            {end}
          </span>
        )}
      </span>
    </>
  );
}
