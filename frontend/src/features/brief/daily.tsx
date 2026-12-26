// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useId, useMemo } from "react";
import type { components } from "../../api/schema";
import { ArrowRight } from "../../design-system/icons";
import { VoicePaper } from "../../design-system/voice";
import { activityStartsIn, activityTimeOfDay } from "../../format/activitywhen";
import { calendarDay } from "../../format/calendarday";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { type HomeDeals, useHomeDeals } from "../../lib/homedeals";
import { markJourney, useFirstScreenSettled } from "../../lib/journeymarks";
import { useViewerId } from "../../lib/session";
import { useAddressWriters, useUrlParams } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
import { CustomerPaymentsCard } from "./brief.payments";
import { byStart, started } from "./brief.schedule";
import { DailyCalendar } from "./daily.calendar";
import { DailyColophon } from "./daily.colophon";
import { DailyDeals, DealsPage } from "./daily.deals";
import { DailyClearDay } from "./daily.empty";
import { DailyHead } from "./daily.head";
import { DailyLeads, LeadsPage } from "./daily.leads";
import { dailyFront, isClearDay, nextRows } from "./daily.model";
import { DailyOther } from "./daily.other";
import { DAILY_PAGE_PARAM, type DailyTab, dailyPageOf } from "./daily.pages";
import { DailyPriority } from "./daily.priority";
import { leadKey } from "./daily.quiet";
import { PageOpening } from "./daily.section";
import { type DealTasks, dealTasks, featuredTasks } from "./daily.tasks";
import { useNextShown } from "./daily.upnext";
import { DailyWeek } from "./daily.week";
import { diaryNote, useCalendarRange } from "./daily.week.range";
import { DailyMoved, DailyWin } from "./daily.win";
import { useSectionView } from "./home.currency";
import { HomeMeetings } from "./home.meetings";
import {
  HomeSections,
  useHomeSectionFollows,
  useHomeSectionVisible,
} from "./home.sections";
import "./daily.css";

type WorklistItem = components["schemas"]["WorklistItem"];

type SectionRead = Readonly<{
  pending: boolean;
  refreshFailed: boolean;
  answeredAt?: number;
  onRetry: () => void;
}>;

/**
 * The reader's morning as a paper: the nameplate, the sections, and under the
 * front page's lead the deals, leads and other work Home already reads. Every
 * figure comes from the one Home read; the blocks after the fold start their
 * own reads once the first paint has settled.
 */
export function DailyEdition({
  firstName,
  doneForYou,
  onOpenMeeting,
}: Readonly<{
  firstName: string | null;
  /** The "Done for you" block, mounted after the first paint. */
  doneForYou: ReactNode;
  onOpenMeeting: (activityId: string) => void;
}>) {
  const query = useHomeDeals();
  const { data } = query;
  const viewer = useViewerId();
  const tasks = useMemo(() => dealTasks(data, viewer), [data, viewer]);
  const idle = useFirstScreenSettled() && !query.isPending;
  useEffect(() => {
    if (data) markJourney("home:useful");
    else if (query.isError) markJourney("home:failed");
  }, [data, query.isError]);
  useEffect(() => {
    if (data && idle) markJourney("home:complete");
  }, [data, idle]);
  const [params] = useUrlParams();
  const page = dailyPageOf(params);
  const read: SectionRead = {
    pending: query.isPending,
    refreshFailed: query.isRefetchError,
    answeredAt: query.dataUpdatedAt,
    onRetry: () => void query.refetch(),
  };
  return (
    <DailyPaper
      tab={page}
      firstName={firstName}
      data={data}
      stale={read.refreshFailed}
    >
      <div className="daily-page" key={page}>
        {page === "front" && (
          <FrontPage
            tasks={tasks}
            data={data}
            read={read}
            idle={idle}
            doneForYou={doneForYou}
            onOpenMeeting={onOpenMeeting}
          />
        )}
        {page === "deals" && (
          <DealsPage
            tasks={tasks}
            data={data}
            read={read}
            aside={idle && doneForYou}
          />
        )}
        {page === "leads" && <LeadsPage data={data} read={read} />}
        {page === "meetings" && (
          <MeetingsPage data={data} read={read} onOpenMeeting={onOpenMeeting} />
        )}
      </div>
    </DailyPaper>
  );
}

/** One page of the paper between its nameplate and its foot, set as plain print. */
export function DailyPaper({
  tab,
  firstName,
  data,
  stale,
  children,
}: Readonly<{
  tab: DailyTab;
  firstName: string | null;
  data?: HomeDeals;
  stale?: boolean;
  children: ReactNode;
}>) {
  return (
    <VoicePaper>
      <div className="daily" data-surface="daily" data-page={tab}>
        <DailyHead tab={tab} firstName={firstName} data={data} />
        {children}
        <DailyColophon firstName={firstName} data={data} stale={stale} />
      </div>
    </VoicePaper>
  );
}

type FrontProps = Readonly<{
  data: HomeDeals | undefined;
  read: SectionRead;
  tasks: DealTasks;
  doneForYou: ReactNode;
}>;

/**
 * The lead, with what Margince did for the reader beside it and their deals
 * below. The deals join it only while the layout keeps the two sections
 * together; apart, each stands alone.
 */
function FrontStory({
  data,
  read,
  tasks,
  front,
  doneForYou,
}: FrontProps & Readonly<{ front: ReturnType<typeof dailyFront> }>) {
  const t = useT();
  const { locale } = useLocale();
  const paired = useHomeSectionFollows("pipeline", "work_queue");
  const shown = useNextShown();
  // A deal the lead already tells keeps its row and leaves its sentence out.
  const told = useMemo(() => {
    const { advice } = front;
    const first = advice.state === "reviewed" ? advice.first : undefined;
    return new Set(
      [first, ...nextRows(front, t, locale).slice(0, shown)].flatMap((rec) => {
        const deal =
          rec?.deal ??
          (rec?.entry?.kind === "deal" ? rec.entry.deal : undefined);
        return deal ? [deal.id] : [];
      }),
    );
  }, [front, shown, t, locale]);
  return (
    <DailyPriority
      data={data}
      front={front}
      pending={read.pending}
      stale={read.refreshFailed}
      side={paired && doneForYou}
      below={
        paired && (
          <DailyDeals
            data={data}
            read={read}
            tasks={tasks}
            priorities={front.priorities}
            told={told}
          />
        )
      }
    />
  );
}

/** The deals where a unit moved them away from the lead, and the payments line. */
function FrontPipeline({
  data,
  read,
  tasks,
  front,
  doneForYou,
  payments,
}: FrontProps &
  Readonly<{
    front: ReturnType<typeof dailyFront>;
    payments: ReactNode;
  }>) {
  const paired = useHomeSectionFollows("pipeline", "work_queue");
  const lastRow = !useHomeSectionVisible("other_work");
  return (
    <>
      {!paired && (
        <>
          <DailyDeals
            data={data}
            read={read}
            tasks={tasks}
            priorities={front.priorities}
          />
          {doneForYou}
        </>
      )}
      {payments}
      {lastRow && (
        <div className="daily-last">
          <DailyMoved data={data} />
        </div>
      )}
    </>
  );
}

function FrontPage({
  tasks,
  data,
  read,
  idle,
  doneForYou,
  onOpenMeeting,
}: FrontProps &
  Readonly<{
    idle: boolean;
    onOpenMeeting: (activityId: string) => void;
  }>) {
  const front = useMemo(
    () => dailyFront(data, read.refreshFailed, tasks),
    [data, read.refreshFailed, tasks],
  );
  const quiet =
    data &&
    (!data.plan || data.plan.mode === "quiet") &&
    isClearDay(data, front, read.refreshFailed);
  const done = idle && doneForYou;
  const payments = idle && <CustomerPaymentsCard />;
  const moved = <DailyMoved data={data} />;
  const story = { data, read, tasks, front, doneForYou: done };
  return (
    <HomeSections
      parts={{
        meetings: (
          <DailyWeek
            meetings={data?.meetings}
            section={data?.sections.meetings}
            read={read}
            onOpenMeeting={onOpenMeeting}
          />
        ),
        win: <DailyWin data={data} />,
        work_queue: quiet ? (
          <DailyClearDay checkedAt={data.as_of} reviewedAt={data.plan?.as_of} />
        ) : (
          <FrontStory {...story} />
        ),
        pipeline: quiet ? (
          <>
            {done}
            {payments}
            <div className="daily-last">{moved}</div>
          </>
        ) : (
          <FrontPipeline {...story} payments={payments} />
        ),
        leads: quiet ? null : <DailyLeads data={data} read={read} />,
        other_work: quiet ? null : (
          <DailyOther
            tasks={tasks}
            data={data}
            read={read}
            beside={moved}
            featured={featuredTasks(
              front,
              leadKey(data, front, read.refreshFailed),
            )}
          />
        ),
      }}
    />
  );
}

/** The meeting that comes next, in a sentence under the page's opening. */
function useNextMeetingLine(meetings: readonly WorklistItem[], now: number) {
  const { locale } = useLocale();
  const zone = useViewerZone();
  const t = useT();
  const next = byStart([...meetings]).find(
    (item) =>
      item.occurred_precision !== "day" &&
      item.due_at !== undefined &&
      !started(item, now),
  );
  if (!next?.due_at) return undefined;
  const at = { at: next.due_at, precision: next.occurred_precision };
  const soon = activityStartsIn(at, now, locale);
  const time = activityTimeOfDay(at.at, at.precision, locale, zone) ?? "";
  const title = itemTitle(next, t, locale);
  return soon
    ? t("daily.meetings.nextIn", { time, title, soon })
    : t("daily.meetings.next", { time, title });
}

/** The Meetings page: today in a sentence, today's list, and the days around it. */
function MeetingsPage({
  data,
  read,
  onOpenMeeting,
}: Readonly<{
  data: HomeDeals | undefined;
  read: SectionRead;
  onOpenMeeting: (activityId: string) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const titleId = useId();
  const { replaceDial } = useAddressWriters();
  const meetings = data?.meetings ?? [];
  const view = useSectionView(data?.sections.meetings, meetings.length, read);
  const zone = useViewerZone();
  const now = useNow(60_000);
  const range = useCalendarRange(
    calendarDay(new Date(now), zone),
    zone,
    data !== undefined,
  );
  // The calendar is clear only when the reader's own calendar says so.
  const clear =
    range !== "failed" && range?.diary === "connected" && !range.stale
      ? t("daily.empty.meetingsNote")
      : diaryNote(range, t);
  const nextLine = useNextMeetingLine(meetings, now);
  const calendar = data?.sections.meetings.state === "loaded" && (
    <DailyCalendar meetings={data.meetings} onOpenMeeting={onOpenMeeting} />
  );
  if (view.currency === "confirmed_empty")
    return (
      <section aria-labelledby={titleId}>
        <PageOpening
          id={titleId}
          scene="advance"
          title={t("daily.empty.meetings")}
          note={clear}
        />
        <p className="daily-pages-more">
          <button
            type="button"
            className="link-button daily-arrow-link"
            onClick={() => replaceDial(DAILY_PAGE_PARAM, undefined)}
          >
            {t("daily.page.back")}
            <ArrowRight aria-hidden="true" />
          </button>
        </p>
        {calendar}
      </section>
    );
  return (
    <section aria-labelledby={titleId}>
      <PageOpening
        id={titleId}
        scene="advance"
        title={
          view.answered && meetings.length > 0
            ? plural("daily.meetings.today", meetings.length, {
                count: formatNumber(meetings.length, locale),
              })
            : t("daily.page.meetings")
        }
        note={nextLine}
      />
      <div className="daily-schedule">
        <HomeMeetings
          items={meetings}
          section={data?.sections.meetings}
          read={read}
          onOpenMeeting={onOpenMeeting}
        />
      </div>
      {calendar}
    </section>
  );
}
