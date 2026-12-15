// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Sparkles } from "lucide-react";
import type { ReactNode } from "react";
import { Heading } from "../../design-system/heading";
import { Masthead } from "../../design-system/masthead";
import { calendarDay, shiftCalendarDay } from "../../format/calendarday";
import {
  calendarDaysBetween,
  formatDayLong,
  formatDayMonthNearYear,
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
import {
  useWeeklyReview,
  useWeeklyReviewIndex,
  type WeeklyReview,
} from "./brief.queries";
import {
  opensTeamWeeks,
  shownAddress,
  WeekTeamSelect,
} from "./brief.teamselect";
import { teamWeekSentence } from "./brief.teamweeklysentence";
import {
  addressFrom,
  type BriefAddress,
  type BriefView,
  paramsFor,
} from "./brief.view";
import { TeamWeekStepper } from "./brief.weekly.stepper";
import { weekRangeLabel } from "./brief.weekrange";
import { useFirstEdition, weekSentence } from "./brief.weeksentence";
import { greetingText } from "./home.greeting";
import { useCompactMasthead } from "./mastheadview";
import { useTeams, weekTeamsFor } from "./teams.queries";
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

type WeekHeadProps = Readonly<{
  now: Date;
  controls?: ReactNode;
  titleAside?: ReactNode;
}>;

/** Weekly's masthead: the week and its report in the ear, the paper's name,
 *  and the week in one sentence under it. */
function WeeklyHead({
  week,
  ...head
}: WeekHeadProps & Pick<GlanceFacts, "week">) {
  const t = useT();
  const { locale } = useLocale();
  const [params] = useUrlParams();
  const asked = addressFrom(params);
  const sentence = weekSentence(week, t, locale);
  const next = useNextReport();
  // The first edition's lead names that Monday; the sub-line does not repeat it.
  const firstEdition = useFirstEdition(week);
  const own = (
    <WeekHeadShell
      weekStart={week?.local_week_start}
      generatedAt={week?.generated_at}
      sentence={sentence && t(sentence.key, sentence.values)}
      next={firstEdition?.out === false ? undefined : next}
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
  const shown = review?.local_week_start ?? week;
  return (
    <WeekHeadShell
      weekStart={shown}
      generatedAt={review?.generated_at}
      sentence={review ? teamWeekSentence(review, t, locale) : undefined}
      {...head}
      titleAside={<TeamWeekStepper week={shown} />}
    />
  );
}

/** Whose week it is, offered only where a team's week can be opened; it
 *  stands in the ear beside the edition switch. */
function useTeamPicker(): ReactNode | undefined {
  const me = useMe().data;
  const teams = useTeams().data ?? [];
  const [params, setParams] = useUrlParams();
  const asked = addressFrom(params);
  if (!opensTeamWeeks(me?.team_week)) return undefined;
  if (weekTeamsFor(teams, me).length === 0) return undefined;
  return (
    <div className="brief-weekly-team">
      <WeekTeamSelect
        team={asked.team}
        onChange={(team) => setParams(paramsFor({ ...asked, team }, params))}
      />
    </div>
  );
}

function WeekHeadShell({
  weekStart,
  generatedAt,
  sentence,
  next,
  now,
  controls,
  titleAside,
}: WeekHeadProps &
  Readonly<{
    weekStart: string | undefined;
    generatedAt: string | undefined;
    sentence: string | null | undefined;
    /** When the next report comes, said after the week's sentence. */
    next?: string;
  }>) {
  const t = useT();
  const picker = useTeamPicker();
  const [compact] = useCompactMasthead();
  return (
    <div className="brief-weekly-head" data-testid="brief-glance">
      <Masthead
        compact={compact}
        earStart={
          <span className="brief-weekly-ear">
            <span className="brief-weekly-ear-long">
              <WeekMeta
                weekStart={weekStart}
                generatedAt={generatedAt}
                now={now}
                month="long"
              />
            </span>
            <span className="brief-weekly-ear-short">
              <WeekMeta weekStart={weekStart} now={now} month="short" />
            </span>
            {titleAside}
          </span>
        }
        earEnd={
          picker === undefined ? (
            controls
          ) : (
            <span className="brief-weekly-ear-end">
              {picker}
              {controls}
            </span>
          )
        }
        name={t("brief.weekly.nameplate")}
        sub={
          sentence || next ? (
            <>
              {sentence && (
                <span data-testid="glance-sentence">{sentence}</span>
              )}
              {sentence && next && " "}
              {next && <span>{next}</span>}
              {next && "."}
            </>
          ) : undefined
        }
      />
    </div>
  );
}

/** "Next report on Monday 21 December": after the newest week, whichever
 *  week is shown; undefined while unknown or once that day has passed. */
function useNextReport(): string | undefined {
  const t = useT();
  const { locale } = useLocale();
  const recordZone = useCompanyZone();
  const [params] = useUrlParams();
  const asked = params.get("week") ?? undefined;
  const review = useWeeklyReview(asked).data ?? null;
  const weeks = useWeeklyReviewIndex().data;
  // Until the index loads, only the default view is known to show the newest.
  const newest =
    weeks?.[0] ?? (asked === undefined ? review?.local_week_start : undefined);
  const next = newest ? startOfDayInZone(newest, recordZone, 14) : undefined;
  // A stalled run leaves the newest week behind, and a date already past says
  // nothing true about the next report.
  const now = useNow(HOUR_MS);
  if (!next || Date.parse(next) < now) return undefined;
  return t("brief.report.next", {
    date: formatDayLong(next, locale, recordZone),
  });
}

const HOUR_MS = 3_600_000;

/** "7 – 13 December · Report of Monday 04:10", or "7–13 Dec" where the line
 *  is short, so the ear stays one line beside the switch and the picker. */
function WeekMeta({
  weekStart,
  generatedAt,
  now,
  month,
}: Readonly<{
  weekStart: string | undefined;
  generatedAt?: string;
  now: Date;
  month: "long" | "short";
}>) {
  const { locale } = useLocale();
  const zone = useCompanyZone();
  const range = weekStart && weekRangeLabel(weekStart, locale, zone, month);
  const report = generatedAt && (
    <ReportOf at={generatedAt} weekStart={weekStart} now={now} />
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
}: Readonly<{
  at: string;
  weekStart: string | undefined;
  now: Date;
}>) {
  return useReportOf(at, weekStart, now);
}

/** The report's edition line, for the ear and for the paper's imprint. */
export function useReportOf(
  at: string,
  weekStart: string | undefined,
  now: Date,
): string {
  const t = useT();
  const { locale } = useLocale();
  const zone = useCompanyZone();
  const time = formatTimeOfDay(at, locale, zone);
  if (
    weekStart &&
    calendarDay(new Date(at), zone) === shiftCalendarDay(weekStart, 7)
  )
    return t("brief.report.ofMonday", { time });
  return t("brief.report.of", {
    date: formatDayMonthNearYear(at, locale, zone, now),
    time,
  });
}
