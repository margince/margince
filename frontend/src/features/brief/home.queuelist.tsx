// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useRef } from "react";
import type { components } from "../../api/schema";
import { useLocale, useT } from "../../i18n";
import {
  actionText,
  dealSentence,
  dealStateWord,
  isUrgent,
  type RowWords,
  sourceText,
  whenText,
} from "../../lib/homedealrow";
import { useMailsOut } from "../../lib/mailsending";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
import { kindWord } from "./home.kind";
import { useWhen } from "./home.otherdue";
import type { QueueEntry } from "./home.queue";
import { leadDueText, leadSentence, replyOverdue } from "./homeleadrow";

type WorklistItem = components["schemas"]["WorklistItem"];

/** The deadline a queue row shows, or nothing for a row without one. */
function deadline(
  entry: QueueEntry,
  words: Parameters<typeof whenText>[2],
  whenOther: (item: WorklistItem, now: number) => string | undefined,
): string | undefined {
  if (entry.kind === "lead") return leadDueText(entry.lead, words);
  if (entry.kind === "deal") {
    const due = entry.deal.due;
    return due ? whenText(due.at, due.has_time, words) : undefined;
  }
  return whenOther(entry.item, words.now);
}

function isEntryUrgent(entry: QueueEntry, now: number): boolean {
  if (entry.kind === "lead") return replyOverdue(entry.lead, now);
  if (entry.kind === "deal") return isUrgent(entry.deal, now);
  return entry.item.overdue === true;
}

export function entryTitle(
  entry: QueueEntry,
  t: ReturnType<typeof useT>,
  locale: ReturnType<typeof useLocale>["locale"],
): string {
  if (entry.kind === "lead") return entry.lead.name;
  if (entry.kind === "deal") return entry.deal.name;
  return itemTitle(entry.item, t, locale);
}

function entryAbout(entry: QueueEntry, words: RowWords): string {
  const { t } = words;
  if (entry.kind === "lead") {
    return [t("home.queue.lead"), leadSentence(entry.lead, t)].join(" · ");
  }
  if (entry.kind === "deal") {
    return [
      entry.deal.company?.name,
      dealSentence(entry.deal, t),
      sourceText(entry.deal, words),
      actionText(entry.deal, t) ?? dealStateWord(entry.deal, t),
    ]
      .filter(Boolean)
      .join(" · ");
  }
  return t(kindWord(entry.item));
}

/**
 * The queue: each row a title, its deadline and what it is about. The amount is
 * not here. The selected row is marked as the current one.
 */
export function HomeQueueList({
  entries,
  selectedKey,
  onPick,
  now,
}: Readonly<{
  entries: readonly QueueEntry[];
  selectedKey: string | undefined;
  onPick: (entry: QueueEntry) => void;
  now: number;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const whenOther = useWhen();
  const words = { t, locale, zone, now };
  const mails = useMailsOut();
  const list = useRef<HTMLUListElement>(null);
  // A row selected from outside the list is brought into view.
  useEffect(() => {
    if (selectedKey === undefined) return;
    list.current
      ?.querySelector<HTMLElement>(`[data-key="${CSS.escape(selectedKey)}"]`)
      ?.scrollIntoView?.({ block: "nearest" });
  }, [selectedKey]);
  return (
    <ul ref={list} className="home-queue" aria-label={t("brief.queue.title")}>
      {entries.map((entry) => {
        const when = deadline(entry, words, whenOther);
        const urgent = isEntryUrgent(entry, now);
        const title = entryTitle(entry, t, locale);
        const about =
          entry.kind === "deal" && mails.get(entry.deal.id) === "checking"
            ? t("compose.checkingSent")
            : entryAbout(entry, words);
        return (
          <li key={entry.key}>
            <button
              type="button"
              className="home-q"
              data-key={entry.key}
              aria-current={entry.key === selectedKey ? "true" : undefined}
              onClick={() => onPick(entry)}
            >
              <span className="home-q-line">
                <b>{title}</b>
                {when && (
                  <span
                    className="home-q-due t-num"
                    data-urgent={urgent ? "" : undefined}
                  >
                    {when}
                  </span>
                )}
              </span>
              <span className="home-q-about">{about}</span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}
