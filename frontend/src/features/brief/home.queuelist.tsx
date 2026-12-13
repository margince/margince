// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { useLocale, useT } from "../../i18n";
import { isUrgent, stateWord, whenText } from "../../lib/homedealrow";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
import { kindWord } from "./home.kind";
import { useWhen } from "./home.otherdue";
import type { QueueEntry } from "./home.queue";

type WorklistItem = components["schemas"]["WorklistItem"];

/** The deadline a queue row shows, or nothing for a row without one. */
function deadline(
  entry: QueueEntry,
  words: Parameters<typeof whenText>[2],
  whenOther: (item: WorklistItem, now: number) => string | undefined,
): string | undefined {
  if (entry.kind === "deal") {
    const due = entry.deal.due;
    return due ? whenText(due.at, due.has_time, words) : undefined;
  }
  return whenOther(entry.item, words.now);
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
  return (
    <ul className="home-queue" aria-label={t("brief.queue.title")}>
      {entries.map((entry) => {
        const when = deadline(entry, words, whenOther);
        const urgent =
          entry.kind === "deal"
            ? isUrgent(entry.deal, now)
            : entry.item.overdue === true;
        const title =
          entry.kind === "deal"
            ? entry.deal.name
            : itemTitle(entry.item, t, locale);
        const about =
          entry.kind === "deal"
            ? [entry.deal.company?.name, stateWord(entry.deal.state, t)]
                .filter(Boolean)
                .join(" · ")
            : t(kindWord(entry.item));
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
