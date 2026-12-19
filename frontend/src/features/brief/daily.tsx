// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight, Printer } from "lucide-react";
import {
  type ReactNode,
  type RefObject,
  Suspense,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { Button } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { RecordTabs } from "../../design-system/recordtabs";
import { calendarDay } from "../../format/calendarday";
import { formatDayLong } from "../../format/format";
import { formatDayMonth, formatTimeOfDay } from "../../format/format.dates";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import {
  type HomeDeals,
  useHomeDeals,
  useRefreshHomeReview,
} from "../../lib/homedeals";
import { markJourney } from "../../lib/journeymarks";
import { problemStatus } from "../../lib/problem";
import { useAddressWriters, useUrlParams } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { NewTask } from "./brief.newtask";
import { CustomerPaymentsCard } from "./brief.payments";
import { openQueue } from "./brief.queue";
import { DailyCalendar } from "./daily.calendar";
import { DailyDeals } from "./daily.deals";
import { DailyClearDay, DailyStrip } from "./daily.empty";
import { DailyLeads } from "./daily.leads";
import { dailyFront, isClearDay } from "./daily.model";
import { DailyOther } from "./daily.other";
import { DAILY_PAGE_PARAM } from "./daily.pages";
import { DailyPriority } from "./daily.priority";
import { DailyWeek } from "./daily.week";
import { diaryNote, useCalendarRange } from "./daily.week.range";
import { DailyMoved, DailyWin } from "./daily.win";
import { DailyWordmark } from "./daily.wordmark";
import { useSectionView } from "./home.currency";
import { HomeMeetings } from "./home.meetings";
import { buildQueue } from "./home.queue";
import "./daily.css";

const PAGES = ["front", "deals", "leads", "meetings"] as const;
export type DailyPage = (typeof PAGES)[number];

const pageOf = (value: string | undefined): DailyPage =>
  PAGES.find((page) => page === value) ?? "front";

/**
 * Whether the browser has had a quiet moment after the first paint. The blocks
 * that wait on it start their own reads then, so they never compete with the
 * paint the screen is measured on.
 */
function useAfterFirstPaint(painted: boolean): boolean {
  const [idle, setIdle] = useState(false);
  useEffect(() => {
    if (!painted) return;
    const run = () => setIdle(true);
    if (typeof requestIdleCallback === "function") {
      const id = requestIdleCallback(run, { timeout: 2_000 });
      return () => cancelIdleCallback(id);
    }
    const id = setTimeout(run, 0);
    return () => clearTimeout(id);
  }, [painted]);
  return idle;
}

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
  const idle = useAfterFirstPaint(!query.isPending);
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
            data={data}
            read={read}
            idle={idle}
            doneForYou={doneForYou}
            onOpenMeeting={onOpenMeeting}
          />
        )}
        {page === "deals" && (
          <DailyDeals data={data} read={read} full aside={idle && doneForYou} />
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
      />
    </div>
  );
}

function FrontPage({
  data,
  read,
  idle,
  doneForYou,
  onOpenMeeting,
}: Readonly<{
  data: HomeDeals | undefined;
  read: SectionRead;
  idle: boolean;
  doneForYou: ReactNode;
  onOpenMeeting: (activityId: string) => void;
}>) {
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const queue = useMemo(
    () => buildQueue(data, now, locale, zone),
    [data, now, locale, zone],
  );
  const front = dailyFront(data, queue, read.refreshFailed);
  const aside = (
    <>
      {idle && doneForYou}
      <DailyMoved data={data} />
      {idle && <CustomerPaymentsCard />}
    </>
  );
  if (data && isClearDay(data, front, queue.length, read.refreshFailed))
    return <DailyClearDay checkedAt={data.as_of} aside={aside} />;
  return (
    <>
      <DailyWeek
        meetings={data?.meetings}
        section={data?.sections.meetings}
        read={read}
        onOpenMeeting={onOpenMeeting}
      />
      <DailyWin data={data} />
      <DailyPriority
        data={data}
        front={front}
        pending={read.pending}
        stale={read.refreshFailed}
      />
      <DailyDeals data={data} read={read} aside={aside} />
      <DailyLeads data={data} read={read} />
      <DailyOther data={data} read={read} />
    </>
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
        note={clear}
        action={
          <button
            type="button"
            className="link-button daily-arrow-link"
            onClick={() => replaceDial(DAILY_PAGE_PARAM, undefined)}
          >
            {t("daily.page.front")}
            <ArrowRight aria-hidden="true" />
          </button>
        }
      />
    );
  return (
    <div className="daily-meetings">
      <HomeMeetings
        items={meetings}
        section={data?.sections.meetings}
        read={read}
        onOpenMeeting={onOpenMeeting}
      />
    </div>
  );
}

/** The least room the wordmark keeps between the tools and their mirror. */
const WORDMARK_ROOM_REM = 15;

/**
 * Sizes the nameplate's two side tracks to the tools' width, so the wordmark
 * stays centred however long the labels run. Once the middle would fall below
 * its least room, the tools stack under it.
 */
function useBalancedPlate(
  plate: RefObject<HTMLDivElement | null>,
  tools: RefObject<HTMLDivElement | null>,
) {
  useLayoutEffect(() => {
    const host = plate.current;
    const side = tools.current;
    if (!host || !side || typeof ResizeObserver === "undefined") return;
    const balance = () => {
      const rem = Number.parseFloat(getComputedStyle(host).fontSize) || 16;
      const gap = Number.parseFloat(getComputedStyle(host).columnGap) || 0;
      const width = Math.ceil(side.getBoundingClientRect().width);
      host.style.setProperty("--daily-side", `${width}px`);
      const room = host.clientWidth - 2 * (width + gap);
      host.toggleAttribute("data-stack", room < WORDMARK_ROOM_REM * rem);
    };
    balance();
    const observer = new ResizeObserver(balance);
    observer.observe(host);
    observer.observe(side);
    return () => observer.disconnect();
  }, [plate, tools]);
}

/**
 * The nameplate, the dateline and the section tabs. The period dial and New
 * task stand beside the wordmark, outside the dateline. So folding the
 * dateline on a section page moves nothing a reader can press. On Weekly the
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
  const folded = weekly || page !== "front";
  const plate = useRef<HTMLDivElement>(null);
  const tools = useRef<HTMLDivElement>(null);
  useBalancedPlate(plate, tools);
  return (
    <header className="daily-head" data-compact={folded || undefined}>
      <div className="daily-plate" ref={plate}>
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
        <div className="daily-tools" ref={tools}>
          {dials}
          {!weekly && <NewTask />}
        </div>
      </div>
      <div className="daily-dateline" inert={folded}>
        <div className="daily-dateline-fold">
          <p className="daily-dateline-row">
            <span>
              {formatDayLong(new Date(now).toISOString(), locale, zone)}
            </span>
            <span className="daily-edition">
              {firstName
                ? t("daily.edition", { name: firstName })
                : t("daily.editionYours")}
            </span>
            {data && <DailyPrepared data={data} />}
            {!folded &&
              data?.review &&
              data.review.coverage !== "unavailable" && (
                <DailyRefresh key={data.review.as_of} />
              )}
          </p>
        </div>
      </div>
      {!weekly && (
        <div className="daily-tabs">
          <RecordTabs
            align="center"
            label={t("daily.sections")}
            options={PAGES}
            value={page}
            onChange={(next) =>
              replaceDial(DAILY_PAGE_PARAM, next === "front" ? undefined : next)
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
    </header>
  );
}

function DailyRefresh() {
  const t = useT();
  const refresh = useRefreshHomeReview();
  const now = useNow(60_000);
  const queued = refresh.isSuccess && now - refresh.submittedAt < 10 * 60_000;
  return (
    <span>
      <Button
        variant="aiQuiet"
        pending={refresh.isPending}
        disabled={queued}
        onClick={() => refresh.mutate()}
      >
        {queued ? t("home.refresh.queued") : t("home.refresh.request")}
      </Button>
      {refresh.isError && (
        <span role="alert">
          {problemStatus(refresh.error) === 409
            ? t("home.refresh.limit")
            : problemStatus(refresh.error) === 403
              ? t("home.refresh.grant")
              : t("home.refresh.failed")}
        </span>
      )}
    </span>
  );
}

function DailyPrepared({ data }: Readonly<{ data: HomeDeals }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const at = data.review?.as_of;
  if (!at || data.review?.coverage === "unavailable") return null;
  const today =
    calendarDay(new Date(now), zone) === calendarDay(new Date(at), zone);
  const clock = formatTimeOfDay(at, locale, zone);
  return (
    <span>
      {t("home.meta.prepared", {
        time: today
          ? clock
          : [formatDayMonth(at, locale, zone), clock].join(" · "),
      })}
    </span>
  );
}

// The press and its PDF load on the first press of their link, not with Home.
const DailyPress = lazy(async () => ({
  default: (await import("./daily.press")).DailyPress,
}));

/** The foot of the paper: the edition's end, the ways on from it, and its PDF. */
function DailyColophon({
  firstName,
  data,
  stale,
}: Readonly<{
  firstName: string | null;
  data: HomeDeals | undefined;
  stale: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const [printing, setPrinting] = useState(false);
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
            onClick={() => setPrinting(true)}
          >
            <Printer aria-hidden="true" />
            {t("daily.press.open")}
          </button>
        )}
      </p>
      {printing && data && (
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
