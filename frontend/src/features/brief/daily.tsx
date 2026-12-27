// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, Suspense, useEffect, useMemo, useState } from "react";
import { Heading } from "../../design-system/heading";
import { ArrowRight, Printer } from "../../design-system/icons";
import { RecordTabs } from "../../design-system/recordtabs";
import { calendarDay } from "../../format/calendarday";
import { formatDayLong, formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { type HomeDeals, useHomeDeals } from "../../lib/homedeals";
import { markJourney, useFirstScreenSettled } from "../../lib/journeymarks";
import { useViewerId } from "../../lib/session";
import { useAddressWriters, useUrlParams } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { usePhoneViewport, useViewportUnder } from "../../lib/viewport";
import { NewTask } from "./brief.newtask";
import { CustomerPaymentsCard } from "./brief.payments";
import { openQueue } from "./brief.queue";
import { DailyCalendar } from "./daily.calendar";
import { DailyDeals } from "./daily.deals";
import { DailyClearDay, DailyStrip } from "./daily.empty";
import { DailyLeads } from "./daily.leads";
import { dailyFront, isClearDay } from "./daily.model";
import { DailyMoved, DailyMovedAlone } from "./daily.moved";
import { DailyOther } from "./daily.other";
import { DAILY_PAGE_PARAM } from "./daily.pages";
import { DailyPriority } from "./daily.priority";
import { leadKey } from "./daily.quiet";
import { DailyPreparation } from "./daily.refresh";
import { type DealTasks, dealTasks, featuredTasks } from "./daily.tasks";
import { DailyWeek } from "./daily.week";
import { diaryNote, useCalendarRange } from "./daily.week.range";
import { DailyWin } from "./daily.win";
import { DailyWordmark } from "./daily.wordmark";
import { useSectionView } from "./home.currency";
import { HomeMeetings } from "./home.meetings";
import { HomeSections } from "./home.sections";
import "./daily.css";

const PAGES = ["front", "deals", "leads", "meetings"] as const;
export type DailyPage = (typeof PAGES)[number];

const pageOf = (value: string | undefined): DailyPage =>
  PAGES.find((page) => page === value) ?? "front";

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
  dials,
  firstName,
  doneForYou,
  onOpenMeeting,
}: Readonly<{
  /** The Today and Weekly switch. */
  dials: ReactNode;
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
  const page = pageOf(params.get(DAILY_PAGE_PARAM));
  const read: SectionRead = {
    pending: query.isPending,
    refreshFailed: query.isRefetchError,
    answeredAt: query.dataUpdatedAt,
    onRetry: () => void query.refetch(),
  };
  return (
    <div className="daily" data-surface="daily" data-page={page}>
      <DailyHead page={page} firstName={firstName} dials={dials} data={data} />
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
          <DailyDeals
            tasks={tasks}
            data={data}
            read={read}
            full
            aside={idle && doneForYou}
          />
        )}
        {page === "leads" && <DailyLeads data={data} read={read} full />}
        {page === "meetings" && (
          <>
            <MeetingsPage
              data={data}
              read={read}
              onOpenMeeting={onOpenMeeting}
            />
            {data?.sections.meetings.state === "loaded" && (
              <DailyCalendar
                meetings={data.meetings}
                onOpenMeeting={onOpenMeeting}
              />
            )}
          </>
        )}
      </div>
      <DailyColophon
        firstName={firstName}
        data={data}
        stale={read.refreshFailed}
        review={page !== "front"}
      />
    </div>
  );
}

function FrontPage({
  tasks,
  data,
  read,
  idle,
  doneForYou,
  onOpenMeeting,
}: Readonly<{
  data: HomeDeals | undefined;
  read: SectionRead;
  tasks: DealTasks;
  idle: boolean;
  doneForYou: ReactNode;
  onOpenMeeting: (activityId: string) => void;
}>) {
  const front = useMemo(
    () => dailyFront(data, read.refreshFailed, tasks),
    [data, read.refreshFailed, tasks],
  );
  const aside = (
    <>
      {idle && doneForYou}
      <DailyMoved data={data} />
      {idle && <CustomerPaymentsCard />}
    </>
  );
  const quiet =
    data &&
    (!data.plan || data.plan.mode === "quiet") &&
    isClearDay(data, front, read.refreshFailed);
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
          <DailyPriority
            data={data}
            front={front}
            pending={read.pending}
            stale={read.refreshFailed}
          />
        ),
        pipeline: quiet ? (
          <div className="daily-clear-side">{aside}</div>
        ) : (
          <DailyDeals
            data={data}
            read={read}
            tasks={tasks}
            priorities={front.priorities}
            aside={aside}
          />
        ),
        leads: quiet ? null : <DailyLeads data={data} read={read} />,
        other_work: (
          <>
            {!quiet && (
              <DailyOther
                tasks={tasks}
                data={data}
                read={read}
                featured={featuredTasks(
                  front,
                  leadKey(data, front, read.refreshFailed),
                )}
              />
            )}
            <DailyMovedAlone data={data} />
          </>
        ),
      }}
    />
  );
}

/** Today's meetings across the paper, or one band that says the calendar is clear. */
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
  if (view.currency === "confirmed_empty")
    return (
      <DailyStrip
        title={t("daily.empty.meetings")}
        words={{ plain: clear }}
        action={
          <button
            type="button"
            className="link-button daily-arrow-link"
            onClick={() => replaceDial(DAILY_PAGE_PARAM, undefined)}
          >
            {t("daily.page.back")}
            <ArrowRight aria-hidden="true" />
          </button>
        }
      />
    );
  return (
    <div className="daily-meetings">
      {view.answered && meetings.length > 0 && (
        <p className="daily-foot">
          {plural("daily.meetings.today", meetings.length, {
            count: formatNumber(meetings.length, locale),
          })}
        </p>
      )}
      <HomeMeetings
        items={meetings}
        section={data?.sections.meetings}
        read={read}
        onOpenMeeting={onOpenMeeting}
      />
    </div>
  );
}

/** Up to this width a long weekday would push the preparation time off its line. */
const SHORT_WEEKDAY_MAX_WIDTH = 379;

/**
 * The nameplate, the dateline and the section tabs. The name stands alone. The
 * period dial and Add task stand at the two ends of the tabs' row. A phone has
 * no room there, so they take a row of their own under the name. On Weekly the
 * nameplate stays as the page's masthead, without the day's dateline or
 * sections.
 */
export function DailyHead({
  page,
  firstName,
  dials,
  data,
  weekly = false,
}: Readonly<{
  page: DailyPage;
  firstName: string | null;
  dials: ReactNode;
  /** Today's read, for the time the edition was prepared; the weekly page has none. */
  data?: HomeDeals;
  weekly?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const { replaceDial } = useAddressWriters();
  const phone = usePhoneViewport();
  const narrow = useViewportUnder(SHORT_WEEKDAY_MAX_WIDTH);
  const folded = weekly || page !== "front";
  const add = <NewTask variant="link" />;
  return (
    <header className="daily-head" data-compact={folded || undefined}>
      <div className="daily-plate">
        {weekly ? (
          <div className="daily-plate-name">
            <span className="sr-only">{t("daily.name")}</span>
            <DailyWordmark />
          </div>
        ) : (
          <Heading size="large" as="h1" className="daily-plate-name">
            <span className="sr-only">{t("daily.name")}</span>
            <DailyWordmark />
          </Heading>
        )}
        {phone && (
          <div className="daily-tools">
            {dials}
            {add}
          </div>
        )}
      </div>
      <div className="daily-dateline" inert={folded}>
        <div className="daily-dateline-fold">
          <p className="daily-dateline-row">
            <span>
              {formatDayLong(
                new Date(now).toISOString(),
                locale,
                zone,
                narrow ? "short" : "long",
              )}
            </span>
            <span className="daily-edition">
              {firstName
                ? t("daily.edition", { name: firstName })
                : t("daily.editionYours")}
            </span>
            {data && (
              <span className="daily-prepared">
                <DailyPreparation data={data} folded={folded} />
              </span>
            )}
          </p>
        </div>
      </div>
      {(!weekly || !phone) && (
        <div className="daily-bar">
          {!phone && dials}
          {!weekly && (
            <div className="daily-tabs">
              <RecordTabs
                align="center"
                label={t("daily.sections")}
                options={PAGES}
                value={page}
                onChange={(next) =>
                  replaceDial(
                    DAILY_PAGE_PARAM,
                    next === "front" ? undefined : next,
                  )
                }
                labels={{
                  front: t("daily.page.front"),
                  deals: t("daily.page.deals"),
                  leads: t("daily.page.leads"),
                  meetings: t("daily.page.meetings"),
                }}
              />
            </div>
          )}
          {!phone && <div className="daily-bar-add">{add}</div>}
        </div>
      )}
    </header>
  );
}

// The press and its PDF load on the first press of their link, not with Home.
const DailyPress = lazy(async () => ({
  default: (await import("./daily.press")).DailyPress,
}));

/** The foot of the paper: the edition's end, the ways on from it, and its PDF. */
export function DailyColophon({
  firstName,
  data,
  stale = false,
  review = false,
}: Readonly<{
  firstName: string | null;
  /** Today's read, for the printed edition; the weekly page has none. */
  data?: HomeDeals;
  stale?: boolean;
  /** The section pages fold the dateline away, so their foot renews the review. */
  review?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const [printing, setPrinting] = useState(false);
  if (printing && (!data || stale)) setPrinting(false);
  return (
    <footer className="daily-colophon">
      <Heading
        size="medium"
        as="h2"
        className="daily-colophon-title t-editorial"
      >
        {t("daily.end.title")}
      </Heading>
      <p className="daily-colophon-meta">
        {firstName
          ? t("daily.edition", { name: firstName })
          : t("daily.editionYours")}
        {" · "}
        {formatDayLong(new Date(now).toISOString(), locale, zone)}
      </p>
      {review && data && (
        <p className="daily-colophon-meta">
          <span className="daily-prepared">
            <DailyPreparation data={data} folded={false} />
          </span>
        </p>
      )}
      {/* The paper marks no text by itself, so its foot says once who writes. */}
      <p className="daily-colophon-meta">{t("daily.end.byline")}</p>
      <p className="daily-colophon-links">
        <button
          type="button"
          className="link-button"
          onClick={() =>
            document
              .querySelector(".daily-head")
              ?.scrollIntoView({ behavior: "smooth", block: "start" })
          }
        >
          {t("daily.end.top")}
        </button>
        <button
          type="button"
          className="link-button"
          onClick={() => openQueue(undefined, "focus")}
        >
          {t("daily.end.worklist")}
        </button>
        {data && (
          <button
            type="button"
            className="link-button"
            disabled={stale}
            onClick={() => setPrinting(true)}
          >
            <Printer aria-hidden="true" />
            {t("daily.press.open")}
          </button>
        )}
      </p>
      {printing && data && !stale && (
        <Suspense fallback={null}>
          <DailyPress
            data={data}
            firstName={firstName}
            stale={stale}
            onClose={() => setPrinting(false)}
          />
        </Suspense>
      )}
    </footer>
  );
}
