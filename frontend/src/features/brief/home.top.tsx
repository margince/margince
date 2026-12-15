// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ListChecks } from "lucide-react";
import { type ReactNode, useEffect, useMemo } from "react";
import { Button } from "../../design-system/atoms";
import { type IndexEntry, IndexLine } from "../../design-system/indexline";
import { Masthead } from "../../design-system/masthead";
import {
  formatDateTime,
  formatDayLong,
  formatDayMonthNearYear,
  formatMoneyCompact,
  formatNumber,
  formatTimeOfDay,
  hourInZone,
} from "../../format/format";
import { dayInZone } from "../../format/timezone";
import { listFormat } from "../../format/formatters";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { firstName, stateWord } from "../../lib/homedealrow";
import type {
  HomeDealRow,
  HomeDealState,
  HomeDeals,
} from "../../lib/homedeals";
import { dueToday } from "../../lib/homerows";
import { markJourney } from "../../lib/journeymarks";
import { useMe } from "../../lib/session";
import { readStored, STORAGE_KEYS, writeStored } from "../../lib/storage";
import { useViewerZone } from "../../lib/viewerzone";
import { NewTask } from "./brief.newtask";
import { openQueue } from "./brief.queue";
import { HOME_DAY_TIMING } from "./elementtiming";
import { dealQueueKey, dealsAtGlance } from "./home.glance";
import { greetingText } from "./home.greeting";
import {
  DEAL_STATES,
  everySourceAnswered,
  sentenceCounts,
  stateCounts,
} from "./home.model";
import { commitmentWords } from "./home.nothingdue";
import { useWhen } from "./home.otherdue";
import { nextCommitment } from "./home.queue";

/** "Felix at Peltier": the contact and the company of the one suggested call. */
function suggestedCall(
  deals: readonly HomeDealRow[],
  t: ReturnType<typeof useT>,
): string | undefined {
  const row = deals.find((deal) => deal.state === "suggested");
  if (!row) return undefined;
  const first = firstName(row.contact?.name) || row.name;
  return row.company?.name
    ? t("home.sentence.suggestsOne", {
        name: first,
        company: row.company.name,
      })
    : t("home.sentence.suggestsOneAlone", { name: first });
}

/**
 * What the sentence says when nothing needs the reader. It says "all clear" only
 * for a fully read day with nothing planned. Otherwise it names the next
 * commitment, so a retry planned for 14:00 is not lost behind an all clear.
 */
function useEmptySentence(
  data: HomeDeals,
  suggested: number,
  stale: boolean,
): string {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const whenOther = useWhen();
  if (stale || !everySourceAnswered(data.sections)) {
    return t("home.sentence.unread");
  }
  if (suggested > 0) return t("home.sentence.nothingDue");
  const next = nextCommitment(data, [], now);
  if (!next) return t("home.sentence.allClear");
  return t(
    "home.sentence.nothingNow",
    commitmentWords(next, { t, locale, zone, now }, whenOther),
  );
}

function useSuggestion(data: HomeDeals, suggested: number): string | undefined {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  if (suggested === 0) return undefined;
  const rows = data.deals.filter(
    (deal) => deal.state === "suggested" && deal.counts_for_today,
  );
  const calls =
    rows.length > 0 && rows.every((row) => row.action?.kind === "call");
  const count = formatNumber(suggested, locale);
  if (!calls) {
    return plural("home.sentence.suggestsFollowUps", suggested, { count });
  }
  const named = suggested === 1 ? suggestedCall(data.deals, t) : undefined;
  return named ?? plural("home.sentence.suggests", suggested, { count });
}

/**
 * The count sentence, plain prose: the index line is the page's navigation.
 * Obligations (deals that need the reader, other things due today) and
 * suggestions are counted apart, and together they make Work through's count.
 * A section that could not be read never turns into "all clear".
 */
export function CountSentence({
  data,
  staleAsOf,
}: Readonly<{
  data: HomeDeals;
  /** When the counts were last read, once a refresh has failed. */
  staleAsOf?: string;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const { deals, leads, others, suggested } = sentenceCounts(data.counts);
  const dueOthers = data.other_work.filter(dueToday);
  const tasks =
    dueOthers.length > 0 && dueOthers.every((item) => item.source === "task");
  const counted = [
    { base: "home.sentence.deals", n: deals },
    { base: "home.sentence.leads", n: leads },
    {
      base: tasks ? "home.sentence.tasks" : "home.sentence.others",
      n: others,
    },
  ] as const;
  const parts = counted
    .filter((part) => part.n > 0)
    .map((part) =>
      plural(part.base, part.n, { count: formatNumber(part.n, locale) }),
    );
  const suggestion = useSuggestion(data, suggested);
  const stale = staleAsOf !== undefined;
  const empty = useEmptySentence(data, suggested, stale);
  const owed =
    parts.length === 0
      ? empty
      : `${listFormat(locale, { type: "conjunction" }).format(parts)} ${plural("home.sentence.needYou", deals + leads + others)}.`;
  return [owed, suggestion, stale ? t("state.staleAsOf", { when: staleAsOf }) : ""]
    .filter(Boolean)
    .join(" ");
}

function WorkThrough({ total }: Readonly<{ total: number }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <Button
      variant="primary"
      onClick={() => {
        markJourney("home:drawer-press");
        openQueue();
      }}
    >
      <ListChecks aria-hidden="true" />
      {plural("home.workThrough", total, {
        count: formatNumber(total, locale),
      })}
    </Button>
  );
}

/** The deal at the head of a state: the first the Worklist lists, or the first by rank. */
function useFirstOfState(data: HomeDeals): (state: HomeDealState) => void {
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  return (state) => {
    const { needYou, quiet } = dealsAtGlance(data, now, locale, zone);
    const row = [...needYou, ...quiet].find((deal) => deal.state === state);
    if (row) openQueue(dealQueueKey(row));
  };
}

/** The deals by state, each count opening the Worklist on the first of them, and what they are worth. */
function StateIndex({ data }: Readonly<{ data: HomeDeals }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const open = useFirstOfState(data);
  const counts = stateCounts(data.deals);
  const entries: IndexEntry[] = DEAL_STATES.filter(
    (state) => counts[state] > 0,
  ).map((state) => ({
    key: state,
    label: stateWord(state, t),
    count: formatNumber(counts[state], locale),
    onPress: () => open(state),
  }));
  const { header } = data;
  const left = [
    header.masked_amounts_left_out ? t("home.deals.maskedLeftOut") : "",
    header.unpriced_deals > 0
      ? plural("home.deals.unpriced", header.unpriced_deals, {
          count: formatNumber(header.unpriced_deals, locale),
        })
      : "",
  ].filter(Boolean);
  const figure =
    header.amount_total_minor > 0
      ? [
          t("home.index.inPlay", {
            total: formatMoneyCompact(
              header.amount_total_minor,
              header.currency,
              locale,
            ),
          }),
          ...left,
        ].join(" · ")
      : undefined;
  if (entries.length === 0 && !figure) return null;
  return (
    <IndexLine
      label={t("home.index.label")}
      scope={t("home.deals.title")}
      entries={entries}
      figure={figure}
    />
  );
}

/** "Tuesday 15 December · Edition of 04:08": the day, and when Margince wrote the page. */
function Ear({ prepared }: Readonly<{ prepared?: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const at = new Date(now).toISOString();
  return (
    <span className="home-meta">
      <span className="home-meta-day">{formatDayLong(at, locale, zone)}</span>
      <span className="home-meta-day-short">
        {formatDayMonthNearYear(at, locale, zone, new Date(now))}
      </span>
      {prepared &&
        ` · ${t("home.meta.prepared", {
          time: formatTimeOfDay(prepared, locale, zone),
        })}`}
    </span>
  );
}

/**
 * Whether this reader opened this edition before, so the full nameplate prints
 * once per edition. While loading, an edition stored today stands in for it.
 */
function useEditionSeen(edition: string | undefined): boolean {
  const user = useMe().data?.user?.id;
  const zone = useViewerZone();
  const now = useNow(60_000);
  // Read once per edition, before the effect below records it.
  // biome-ignore lint/correctness/useExhaustiveDependencies: a new edition is what asks for a second read
  const stored = useMemo(
    () =>
      user
        ? readStored({ family: STORAGE_KEYS.homeEditionSeen, member: user })
        : null,
    [user, edition],
  );
  useEffect(() => {
    if (user && edition) {
      writeStored({ family: STORAGE_KEYS.homeEditionSeen, member: user }, edition);
    }
  }, [user, edition]);
  if (!stored) return false;
  if (edition) return stored === edition;
  return dayInZone(Date.parse(stored), zone) === dayInZone(now, zone);
}

/**
 * The masthead of The Margince Daily: the day and the edition switch, the
 * paper's name, the greeting with the count sentence, the deals by state, and
 * the verbs that add a task and open the Worklist.
 */
export function HomeTop({
  data,
  pending,
  firstName,
  dials,
  refreshFailedSince,
}: Readonly<{
  data: HomeDeals | undefined;
  pending?: boolean;
  firstName: string | null;
  dials: ReactNode;
  /** When the counts shown were read, once a later refresh has failed. */
  refreshFailedSince?: number;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const total = data ? sentenceCounts(data.counts).total : 0;
  const staleAsOf =
    data && refreshFailedSince !== undefined
      ? formatDateTime(new Date(refreshFailedSince).toISOString(), locale, zone)
      : undefined;
  const greeting = t("home.daily.greeting", {
    greeting: greetingText(firstName, hourInZone(new Date(now), zone), t),
  });
  const compact = useEditionSeen(data?.brief_generated_at);
  return (
    <Masthead
      compact={compact}
      earStart={<Ear prepared={data?.brief_generated_at} />}
      earEnd={dials}
      name={t("home.daily.name")}
      sub={
        <>
          {greeting}{" "}
          {data && (
            <span id="brief-today" elementtiming={HOME_DAY_TIMING}>
              <CountSentence data={data} staleAsOf={staleAsOf} />
            </span>
          )}
          {!data && pending && (
            <span className="skeleton home-count-wait" aria-hidden="true" />
          )}
        </>
      }
      index={data ? <StateIndex data={data} /> : undefined}
      actions={
        <>
          <NewTask />
          {total > 0 && (
            <div className="home-workthrough">
              <WorkThrough total={total} />
            </div>
          )}
        </>
      }
    />
  );
}
