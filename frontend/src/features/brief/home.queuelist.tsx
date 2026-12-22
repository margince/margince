// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useRef } from "react";
import { type useLocale, useT } from "../../i18n";
import { dealStateWord } from "../../lib/homedealrow";
import { useMailsOut } from "../../lib/mailsending";
import { useHash } from "../../lib/router";
import { useScrollMemory } from "../../lib/scrollmemory";
import { itemTitle } from "../../lib/worklistcopy";
import { DailyEntryLine, useEntryWhen } from "./daily.entry";
import { checkLabel } from "./home.check";
import type { QueueEntry } from "./home.queue";

/** An entry's name in a sentence, such as the receipt that says what comes next. */
export function entryTitle(
  entry: QueueEntry,
  t: ReturnType<typeof useT>,
  locale: ReturnType<typeof useLocale>["locale"],
): string {
  if (entry.kind === "lead") return entry.lead.name;
  if (entry.kind === "deal") return entry.deal.name;
  return itemTitle(entry.item, t, locale);
}

/** What a row says at the end of line two in place of its deadline, if anything. */
function rowStatus(
  entry: QueueEntry,
  mails: ReturnType<typeof useMailsOut>,
  t: ReturnType<typeof useT>,
): string | undefined {
  if (entry.kind !== "deal") return undefined;
  if (mails.get(entry.deal.id) === "checking") return t("compose.checkingSent");
  if (entry.reviewAction === "check" && !entry.deal.due)
    return checkLabel(entry.deal, t);
  return entry.deal.state === "waiting" && !entry.deal.due
    ? dealStateWord(entry.deal, t)
    : undefined;
}

/**
 * The queue under an optional head. Each row is set as the front page sets
 * it: the step on line one, the record and its status or deadline on line
 * two. The selected row is marked as the current one. The list keeps its
 * scroll for the page load under `lane`, so a reopened drawer is where it was.
 */
export function HomeQueueList({
  entries,
  selectedKey,
  onPick,
  head,
  lane,
}: Readonly<{
  entries: readonly QueueEntry[];
  selectedKey: string | undefined;
  onPick: (entry: QueueEntry) => void;
  head?: ReactNode;
  lane: string;
}>) {
  const t = useT();
  const mails = useMailsOut();
  const when = useEntryWhen();
  const box = useRef<HTMLDivElement>(null);
  useScrollMemory(box, useHash(), { lane, span: "load" });
  // A row selected from outside the list is brought into view.
  useEffect(() => {
    if (selectedKey === undefined) return;
    box.current
      ?.querySelector<HTMLElement>(`[data-key="${CSS.escape(selectedKey)}"]`)
      ?.scrollIntoView?.({ block: "nearest" });
  }, [selectedKey]);
  return (
    <div ref={box} className="home-queue">
      {head}
      <ul className="home-queue-rows" aria-label={t("brief.queue.title")}>
        {entries.map((entry) => (
          <li key={entry.key}>
            <button
              type="button"
              className="home-q"
              data-key={entry.key}
              aria-current={entry.key === selectedKey ? "true" : undefined}
              onClick={() => onPick(entry)}
            >
              <DailyEntryLine
                entry={entry}
                when={when}
                status={rowStatus(entry, mails, t)}
              />
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}
