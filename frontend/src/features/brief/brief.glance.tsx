// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Sparkles } from "lucide-react";
import type { ReactNode } from "react";
import { Heading } from "../../design-system/heading";
import { calendarDay, shiftCalendarDay } from "../../format/calendarday";
import {
  calendarDaysBetween,
  formatDayLong,
  formatDayMonthNearYear,
  formatDayRange,
  formatTimeOfDay,
  hourInZone,
} from "../../format/format";
import { useNow } from "../../format/now";
import { startOfDayInZone } from "../../format/timezone";
import { useLocale, useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { useMe } from "../../lib/session";
import { useUrlParams } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import type { Worklist } from "../worklist/worklist.queries";
import type { WeeklyReview } from "./brief.queries";
import { shownAddress } from "./brief.teamselect";
import { teamWeekSentence } from "./brief.teamweeklysentence";
import { addressFrom, type BriefAddress, type BriefView } from "./brief.view";
import { weekSentence } from "./brief.weeksentence";
import { greetingText } from "./home.greeting";
import { useTeamWeeklyReview } from "./teamweekly.queries";

import "./brief.css";
import "./brief.weekly.css";
import "./home.css";

/**
 * The greeting on two lines, cut at the reader's name, in one ink. The name
 * is found in the translated line rather than spliced in, so each language
 * keeps its own word order around it. With no name in the
 * line, the whole line stands on the second.
 */
export function Greeting({
  text,
  firstName,
}: Readonly<{ text: string; firstName: string | null }>) {
  const at = firstName ? text.lastIndexOf(firstName) : -1;
  if (!firstName || at < 0)
    return (
      <>
        <span className="glance-greeting-lead" />
        <span className="glance-greeting-name">{text}</span>
      </>
    );
  return (
    <>
      <span className="glance-greeting-lead">{text.slice(0, at)}</span>
      <span className="glance-greeting-name">{text.slice(at)}</span>
    </>
  );
}

export type GlanceFacts = Readonly<{
  /** The reader's own name, or null while `/me` is still in flight. */
  firstName: string | null;
  /** The moment the page shows. Absent, the head keeps its own minute tick,
   *  so the screen around it does not re-render every minute. */
  now?: Date;
  day: Worklist | undefined;
  /** The week that closed, for the weekly's opening sentence. Null when no week
   *  has been written yet; undefined while the read is in flight or after it
   *  failed — a quiet week and an unread one are different sentences. */
  week: WeeklyReview | null | undefined;
  /** Which Brief this is. Each view composes its own sentence: the morning's
   *  from the ranked queue, the weekly's from the counts the week was frozen
   *  with. Neither can describe the other. */
  view: BriefView;
  /** When the agent wrote the morning brief, for the provenance badge. Only
   *  the reader's own morning carries one. */
  briefedAt?: string;
  /** The page's controls, at the far end of the facts' line. */
  controls?: ReactNode;
  /** What stands at the end of the title's line: the weekly's week stepper. */
  titleAside?: ReactNode;
  /** The facts stand over the page instead, beside its controls. */
  factsApart?: boolean;
}>;

export type GlanceProps = GlanceFacts;

/** The morning's day written out, on the company's clock its contents keep. */
function GlanceWhen({ now }: Readonly<{ now: Date }>) {
  const companyZone = useCompanyZone();
  const { locale } = useLocale();
  const date = now.toISOString();
  return (
    <p className="glance-date">
      <time dateTime={date}>{formatDayLong(date, locale, companyZone)}</time>
    </p>
  );
}

/** The given moment, or the current one read again each minute. */
function useMinute(now: Date | undefined): Date {
  const live = useNow(now === undefined ? 60_000 : 0);
  return now ?? new Date(live);
}

/** The day's date, and when Margince wrote the brief, on one small line. */
export function GlanceFactsLine({
  view,
  now,
  briefedAt,
}: Pick<GlanceFacts, "view" | "now" | "briefedAt">) {
  const at = useMinute(now);
  if (view === "weekly") return null;
  return (
    <div className="glance-facts t-caption">
      <GlanceWhen now={at} />
      {briefedAt && (
        <p className="glance-briefed">
          <Sparkles size={12} aria-hidden="true" />
          <BriefedAt at={briefedAt} now={at} />
        </p>
      )}
    </div>
  );
}

function BriefedAt({ at, now }: Readonly<{ at: string; now: Date }>) {
  const zone = useViewerZone();
  const t = useT();
  const { locale } = useLocale();
  const time = formatTimeOfDay(at, locale, zone);
  const daysAgo = calendarDaysBetween(new Date(at), now, zone);
  if (daysAgo <= 0) return t("brief.briefedAt", { time });
  if (daysAgo === 1) return t("brief.briefedYesterday", { time });
  return t("brief.briefedOn", {
    date: formatDayMonthNearYear(at, locale, zone, now),
    time,
  });
}

export function BriefGlance({
  firstName,
  now,
  week,
  view,
  briefedAt,
  controls,
  titleAside,
  factsApart = false,
}: GlanceProps) {
  const at = useMinute(now);
  if (view === "weekly")
    return (
      <WeeklyHead
        week={week}
        firstName={firstName}
        now={at}
        controls={controls}
        titleAside={titleAside}
      />
    );
  return (
    <MorningGlance
      firstName={firstName}
      now={at}
      briefedAt={briefedAt}
      controls={controls}
      titleAside={titleAside}
      factsApart={factsApart}
    />
  );
}

function MorningGlance({
  firstName,
  now: at,
  briefedAt,
  controls,
  titleAside,
  factsApart,
}: Readonly<
  Omit<GlanceFacts, "day" | "week" | "view" | "now"> & { now: Date }
>) {
  const readerZone = useViewerZone();
  const t = useT();
  const hour = hourInZone(at, readerZone);
  // Small facts over the title, then the title; the view's dial stands at the
  // end of the head.
  return (
    <header className="glance" data-testid="brief-glance">
      <div className="glance-head">
        {!factsApart && (
          <GlanceFactsLine view="morning" now={at} briefedAt={briefedAt} />
        )}
        <div className="glance-title">
          <Heading size="large" as="h1" className="glance-greeting">
            <Greeting
              text={greetingText(firstName, hour, t)}
              firstName={firstName}
            />
          </Heading>
          {titleAside}
        </div>
      </div>
      {controls}
    </header>
  );
}

function mondayOf(day: string): string {
  const weekday = new Date(`${day}T12:00:00Z`).getUTCDay();
  return shiftCalendarDay(day, -((weekday + 6) % 7));
}

type WeekHeadProps = Readonly<{
  now: Date;
  controls?: ReactNode;
  titleAside?: ReactNode;
}>;

/** Weekly's head in Today's shape. The meta line holds the week, its report
 *  and the dials; a serif title and one sentence follow. */
function WeeklyHead({
  week,
  firstName,
  ...head
}: WeekHeadProps & Pick<GlanceFacts, "week" | "firstName">) {
  const t = useT();
  const { locale } = useLocale();
  const [params] = useUrlParams();
  const asked = addressFrom(params);
  const sentence = weekSentence(week, t, locale);
  const own = (
    <WeekHeadShell
      weekStart={week?.local_week_start}
      generatedAt={week?.generated_at}
      name={firstName}
      sentence={sentence && t(sentence.key, sentence.values)}
      {...head}
    />
  );
  if (asked.team)
    return (
      <TeamWeekHead asked={asked} {...head}>
        {own}
      </TeamWeekHead>
    );
  return own;
}

/** A team's head where the reader may open that team's week, else their own. */
function TeamWeekHead({
  asked,
  children,
  ...head
}: WeekHeadProps & Readonly<{ asked: BriefAddress; children: ReactNode }>) {
  const team = shownAddress(asked, useMe().data?.team_week).team;
  if (!team) return children;
  return <TeamHead teamId={team} week={asked.week} {...head} />;
}

function TeamHead({
  teamId,
  week,
  ...head
}: WeekHeadProps & Readonly<{ teamId: string; week?: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const answer = useTeamWeeklyReview(teamId, week);
  const review = answer.data?.kind === "review" ? answer.data.review : null;
  return (
    <WeekHeadShell
      weekStart={review?.local_week_start ?? week}
      generatedAt={review?.generated_at}
      name={review?.team_name ?? null}
      sentence={review ? teamWeekSentence(review, t, locale) : undefined}
      {...head}
    />
  );
}

function WeekHeadShell({
  weekStart,
  generatedAt,
  name,
  sentence,
  now,
  controls,
  titleAside,
}: WeekHeadProps &
  Readonly<{
    weekStart: string | undefined;
    generatedAt: string | undefined;
    name: string | null;
    sentence: string | null | undefined;
  }>) {
  const t = useT();
  const { locale } = useLocale();
  // The week and its report are the server's, on the company's clock.
  const zone = useCompanyZone();
  const lastWeek =
    weekStart === undefined ||
    shiftCalendarDay(weekStart, 7) === mondayOf(calendarDay(now, zone));
  const title = lastWeek
    ? name
      ? t("brief.weekly.hello", { name })
      : t("brief.weekly.helloAlone")
    : t("brief.weekly.weekOf", {
        date: formatDayMonthNearYear(weekStart, locale, zone, now),
      });
  return (
    <header className="home-top brief-weekly-head" data-testid="brief-glance">
      <div className="home-meta">
        <span>
          <span className="home-meta-day">
            <WeekMeta
              weekStart={weekStart}
              generatedAt={generatedAt}
              now={now}
              month="long"
            />
          </span>
          <span className="home-meta-day-short">
            <WeekMeta
              weekStart={weekStart}
              generatedAt={generatedAt}
              now={now}
              month="short"
            />
          </span>
        </span>
        {controls}
      </div>
      <div className="brief-weekly-head-title">
        <Heading size="large" as="h1" className="home-hello">
          {title}
        </Heading>
        {titleAside}
      </div>
      {sentence && (
        <p className="home-count" data-testid="glance-sentence">
          {sentence}
        </p>
      )}
    </header>
  );
}

/** "7 – 13 December · Report of Monday 04:10", or "7–13 Dec · Report of Mon
 *  04:10" where the line is short. */
function WeekMeta({
  weekStart,
  generatedAt,
  now,
  month,
}: Readonly<{
  weekStart: string | undefined;
  generatedAt: string | undefined;
  now: Date;
  month: "long" | "short";
}>) {
  const { locale } = useLocale();
  const zone = useCompanyZone();
  const range =
    weekStart &&
    formatDayRange(
      weekStart,
      startOfDayInZone(weekStart, zone, 6),
      locale,
      zone,
      month,
    );
  const report = generatedAt && (
    <ReportOf at={generatedAt} weekStart={weekStart} now={now} month={month} />
  );
  return (
    <>
      {range}
      {range && report && " · "}
      {report}
    </>
  );
}

/** "Report of Monday 04:10": the report's own Monday by name, else its date. */
function ReportOf({
  at,
  weekStart,
  now,
  month,
}: Readonly<{
  at: string;
  weekStart: string | undefined;
  now: Date;
  month: "long" | "short";
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useCompanyZone();
  const time = formatTimeOfDay(at, locale, zone);
  if (
    weekStart &&
    calendarDay(new Date(at), zone) === shiftCalendarDay(weekStart, 7)
  )
    return t(
      month === "long" ? "brief.report.ofMonday" : "brief.report.ofMondayShort",
      { time },
    );
  return t("brief.report.of", {
    date: formatDayMonthNearYear(at, locale, zone, now),
    time,
  });
}
