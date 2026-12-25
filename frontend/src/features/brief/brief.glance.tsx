// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Heading } from "../../design-system/heading";
import { Voice } from "../../design-system/voice";
import { VoiceBlock } from "../../design-system/voiceblock";
import { isoWeekOf } from "../../format/calendarday";
import {
  calendarDaysBetween,
  formatDateTime,
  formatDayLong,
  formatDayMonthNearYear,
  formatDayRange,
  formatNumber,
  formatTimeOfDay,
  hourInZone,
} from "../../format/format";
import { useNow } from "../../format/now";
import { startOfDayInZone } from "../../format/timezone";
import { useLocale, useT } from "../../i18n";
import type { Worklist } from "../worklist/worklist.queries";
import type { WeeklyReview } from "./brief.queries";
import type { BriefSentence } from "./brief.sentence";
import type { BriefView } from "./brief.view";
import { weekSentence } from "./brief.weeksentence";
import { greetingText } from "./home.greeting";

import "./brief.css";
import { useCompanyZone } from "../../lib/companyzone";
import { useViewerZone } from "../../lib/viewerzone";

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
  /** When the agent wrote the morning brief, as the facts line says it. Only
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

/**
 * The first fact on the line under the title. The morning names its day
 * written out; the weekly says when the week was frozen, which only a review
 * that exists can say.
 */
function GlanceWhen({
  view,
  now,
  week,
}: Readonly<{ view: BriefView; now: Date; week: GlanceFacts["week"] }>) {
  const readerZone = useViewerZone();
  // Home's contents are the server's day, bucketed on the company's clock
  // (B1), so the day it is labelled with is that day.
  const companyZone = useCompanyZone();
  const t = useT();
  const { locale } = useLocale();
  if (view === "morning") {
    const date = now.toISOString();
    return (
      <p className="glance-date">
        <time dateTime={date}>{formatDayLong(date, locale, companyZone)}</time>
      </p>
    );
  }
  if (!week?.generated_at) return null;
  return (
    <p className="glance-frozen">
      {t("brief.report.frozenAt", {
        at: formatDateTime(week.generated_at, locale, readerZone),
      })}
    </p>
  );
}

/**
 * The weekly's title: the report and its calendar week over the days it
 * covers. Before any week has closed it names the report itself.
 */
function WeekTitle({ weekStart }: Readonly<{ weekStart: string | undefined }>) {
  const t = useT();
  const { locale } = useLocale();
  // The week is the server's, bucketed on the company's clock.
  const companyZone = useCompanyZone();
  return (
    <>
      <span className="glance-greeting-lead">
        {weekStart && (
          <time dateTime={weekStart}>
            {t("brief.report.kicker", {
              week: formatNumber(isoWeekOf(weekStart), locale),
            })}
          </time>
        )}
        {weekStart && <span className="sr-only">,</span>}
      </span>
      <span className="glance-greeting-name">
        {weekStart
          ? formatDayRange(
              weekStart,
              startOfDayInZone(weekStart, companyZone, 6),
              locale,
              companyZone,
            )
          : t("brief.panel.weekly")}
      </span>
    </>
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
  week,
  briefedAt,
}: Pick<GlanceFacts, "view" | "now" | "week" | "briefedAt">) {
  const at = useMinute(now);
  return (
    <div className="glance-facts t-caption">
      <GlanceWhen view={view} now={at} week={week} />
      {briefedAt && (
        <p>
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
  const readerZone = useViewerZone();
  const t = useT();
  const hour = hourInZone(at, readerZone);
  const { locale } = useLocale();
  // Small facts over the title, the title, then the week in one sentence;
  // the view's dial stands at the end of the head.
  return (
    <header className="glance" data-testid="brief-glance">
      <div className="glance-head">
        {!factsApart && (
          <GlanceFactsLine
            view={view}
            now={at}
            week={week}
            briefedAt={briefedAt}
          />
        )}
        <GlanceOpening
          sentence={
            view === "weekly" && !narratedWeek(week)
              ? weekSentence(week, t, locale)
              : null
          }
        >
          <div className="glance-title">
            <Heading size="large" as="h1" className="glance-greeting">
              {view === "weekly" ? (
                <WeekTitle weekStart={week?.local_week_start} />
              ) : (
                <Greeting
                  text={greetingText(firstName, hour, t)}
                  firstName={firstName}
                />
              )}
            </Heading>
            {titleAside}
          </div>
        </GlanceOpening>
      </div>
      {controls}
    </header>
  );
}

/** A week Margince narrated opens on that narration, under the head; the
 *  counted sentence stands in only where nobody wrote one. */
function narratedWeek(week: GlanceFacts["week"]): boolean {
  return Boolean(week?.narrated_at && week.narrative);
}

/** The title, with the counted sentence under it where there is one. */
function GlanceOpening({
  sentence,
  children,
}: Readonly<{ sentence: BriefSentence | null; children: ReactNode }>) {
  const t = useT();
  // One shape with or without the sentence, so the stepper keeps its focus
  // while a week loads.
  return (
    <VoiceBlock label={children}>
      {sentence && (
        <Voice kind="summary" data-testid="glance-sentence">
          {t(sentence.key, sentence.values)}
        </Voice>
      )}
    </VoiceBlock>
  );
}
