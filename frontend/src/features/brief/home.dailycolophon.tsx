// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { calendarDay } from "../../format/calendarday";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { HomeDeals } from "../../lib/homedeals";
import { markJourney } from "../../lib/journeymarks";
import { useViewerZone } from "../../lib/viewerzone";
import { openQueue } from "./brief.queue";
import { EditionColophon } from "./home.colophon";
import { useEditionWhen } from "./home.edition";
import { sentenceCounts } from "./home.model";

type SectionKey = keyof HomeDeals["sections"];

const SECTION_NAMES: readonly (readonly [SectionKey, MessageKey])[] = [
  ["deals", "home.deals.title"],
  ["leads", "home.leads.title"],
  ["meetings", "home.colophon.meetings"],
  ["other_work", "home.other.title"],
];

type FailedWork = Readonly<{ what: string; at: string }>;

/** Machine work that failed on the edition's day, named by what it was and when. */
function failedOnTheDay(data: HomeDeals, zone: string): FailedWork[] {
  const made = data.brief_generated_at;
  if (!made) return [];
  const day = calendarDay(new Date(made), zone);
  return data.system.issues.flatMap((issue) => {
    const { occurred_at: at, title } = issue;
    const sameDay = at ? calendarDay(new Date(at), zone) === day : false;
    return issue.kind === "ai_work" && title && at && sameDay
      ? [{ what: title, at }]
      : [];
  });
}

/**
 * The Daily's foot: where the edition ends and the Worklist goes on, when it
 * was printed and read, who wrote its sentences, and what failed.
 */
export function HomeColophon({
  data,
  read,
}: Readonly<{
  data: HomeDeals;
  read: Readonly<{ refreshFailed: boolean; answeredAt?: number }>;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const when = useEditionWhen();
  const total = sentenceCounts(data.counts).total;
  const made = data.brief_generated_at;
  const today =
    !made ||
    calendarDay(new Date(made), zone) === calendarDay(new Date(), zone);
  const byModel = data.deals.filter(
    (deal) => deal.sentence.made_by !== "rule",
  ).length;
  const imprint = [
    data.brief_generated_at
      ? t("home.colophon.edition", { when: when(data.brief_generated_at) })
      : "",
    byModel > 0
      ? plural("home.colophon.writtenModel", byModel, {
          count: formatNumber(byModel, locale),
        })
      : t("home.colophon.writtenRules"),
    read.answeredAt
      ? t("home.colophon.read", { when: when(read.answeredAt) })
      : "",
  ].filter(Boolean);
  const sections = SECTION_NAMES.flatMap(([key, name]) => {
    const { state } = data.sections[key];
    if (state === "failed")
      return [t("home.colophon.unread", { part: t(name) })];
    if (state === "partial")
      return [t("home.colophon.partial", { part: t(name) })];
    return [];
  });
  const corrections = [
    ...failedOnTheDay(data, zone).map(({ what, at }) =>
      t("home.colophon.failedWork", { what, when: when(at) }),
    ),
    ...sections,
    read.refreshFailed && read.answeredAt
      ? t("home.colophon.stale", { when: when(read.answeredAt) })
      : "",
  ].filter(Boolean);
  return (
    <EditionColophon
      end={t(today ? "home.colophon.end" : "home.colophon.endEarlier")}
      verb={
        total > 0
          ? {
              label: plural("home.workThrough", total, {
                count: formatNumber(total, locale),
              }),
              onPress: () => {
                markJourney("home:drawer-press");
                openQueue();
              },
            }
          : undefined
      }
      imprint={imprint}
      corrections={corrections}
    />
  );
}
