// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What Home's lead card says, and which piece of work it names. The drawer's
// Today starts with that same piece, so both read it here.

import { formatNumber } from "../../format/format";
import type { Locale, PluralTranslator, Translator } from "../../i18n";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { type DailyFront, entryHeadline } from "./daily.model";
import { everySourceAnswered } from "./home.model";
import { namesEntry, type QueueEntry } from "./home.queue";

type QuietLead =
  | Readonly<{ says: "unread" | "urgent" | "unavailable" | "quiet" }>
  | Readonly<{ says: "pending"; next?: QueueEntry }>
  | Readonly<{ says: "unassessed"; count: number }>
  | Readonly<{ says: "undelivered"; deal: HomeDealRow }>;

/** Why no recommendation leads, in the order that matters. */
function quietLead(
  data: HomeDeals | undefined,
  { advice, urgent }: DailyFront,
  stale: boolean,
): QuietLead {
  if (stale || !data || !everySourceAnswered(data.sections))
    return { says: "unread" };
  if (advice.state === "pending") return { says: "pending", next: advice.next };
  if (urgent.length) return { says: "urgent" };
  if (advice.state === "unavailable") return { says: "unavailable" };
  const count = data.deals.filter((row) => row.assessment_pending).length;
  if (count > 0) return { says: "unassessed", count };
  const deal = data.deals.find((row) => row.source.delivery_issue);
  return deal ? { says: "undelivered", deal } : { says: "quiet" };
}

/** The quiet lead's title. */
export function quietWords(
  t: Translator,
  plural: PluralTranslator,
  locale: Locale,
  data: HomeDeals | undefined,
  front: DailyFront,
  stale: boolean,
): string {
  const lead = quietLead(data, front, stale);
  switch (lead.says) {
    case "unread":
      return t("home.sentence.unread");
    case "pending":
      return lead.next
        ? entryHeadline(lead.next, t, locale).text
        : t("homeReview.pending");
    case "urgent":
      return t("daily.priority.openTasks");
    case "unavailable":
      return t("homeReview.unavailable");
    case "unassessed":
      return plural("daily.priority.unassessed", lead.count, {
        count: formatNumber(lead.count, locale),
      });
    case "undelivered":
      return t("daily.priority.undelivered", { name: lead.deal.name });
    case "quiet":
      return t("daily.priority.quiet");
  }
}

/** The entry the lead names until the first AI review; none when a source did not answer. */
export function pendingEntry(
  data: HomeDeals | undefined,
  front: DailyFront,
  stale: boolean,
): QueueEntry | undefined {
  const lead = quietLead(data, front, stale);
  return lead.says === "pending" ? lead.next : undefined;
}

/** The key of the queue row Home's lead card names, if it names one the queue holds. */
export function leadKey(
  data: HomeDeals | undefined,
  front: DailyFront,
  stale: boolean,
): string | undefined {
  const { advice } = front;
  if (advice.state === "reviewed" && advice.first)
    return advice.first.entry?.key;
  const lead = quietLead(data, front, stale);
  if (lead.says === "pending") return lead.next?.key;
  if (lead.says !== "undelivered") return undefined;
  const key = `deal:${lead.deal.id}`;
  return front.queue.find((entry) => namesEntry(entry, key))?.key;
}
