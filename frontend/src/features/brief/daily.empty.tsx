// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { CircleCheck, Plus } from "lucide-react";
import { type ReactNode, useEffect } from "react";
import { AppLink } from "../../design-system/applink";
import { Card } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { Voice } from "../../design-system/voice";
import { calendarDay } from "../../format/calendarday";
import { formatDateTime, formatTimeOfDay } from "../../format/format.dates";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { CREATE_ID } from "../../lib/createpage";
import { markJourney } from "../../lib/journeymarks";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { useActionRefusal } from "../../lib/writerefusal";
import { NewTask } from "./brief.newtask";
import { DailyCity } from "./daily.city";
import {
  calendarClearToday,
  diaryNote,
  useCalendarRange,
} from "./daily.week.range";
import { HOME_DAY_TIMING } from "./elementtiming";

/**
 * A tinted band where a section would list rows: what is true, one sentence
 * on what comes next, and the way on.
 */
export function DailyStrip({
  title,
  note,
  quote,
  action,
  titleId,
  loading = false,
}: Readonly<{
  title: string;
  note?: string;
  /** A buyer's own words, plain beside the note. */
  quote?: string;
  action?: ReactNode;
  /** The front page's lead keeps its anchor and paint mark on this title. */
  titleId?: string;
  /** The day is still on its way, so this title marks no lead and no paint. */
  loading?: boolean;
}>) {
  return (
    <Card className="daily-strip" ariaLabelledBy={titleId}>
      <div className="daily-strip-words">
        <Heading
          size="large"
          as="h2"
          id={titleId}
          className="t-editorial"
          data-testid={loading ? undefined : "daily-strip-title"}
          elementtiming={titleId && !loading ? HOME_DAY_TIMING : undefined}
        >
          {title}
        </Heading>
        {note && <Voice kind="update">{note}</Voice>}
        {quote && <p className="daily-strip-quote">{quote}</p>}
      </div>
      {action}
    </Card>
  );
}

/** A front-page section with nothing in it: one line under its title, and the way to add one. */
export function DailyEmptyLine({
  text,
  action,
}: Readonly<{ text: string; action?: ReactNode }>) {
  return (
    <div className="daily-empty-line">
      <Voice kind="update">{text}</Voice>
      {action}
    </div>
  );
}

/** Opens the deal or lead page's own create form, for a reader who may create one. */
export function DailyAdd({ kind }: Readonly<{ kind: "deal" | "lead" }>) {
  const t = useT();
  const refused = useActionRefusal({ object: kind, action: "create" });
  if (refused !== undefined) return null;
  return (
    <AppLink
      className="daily-arrow-link"
      href={routeHash({ screen: `${kind}s`, id: CREATE_ID })}
    >
      <Plus aria-hidden="true" />
      {t(kind === "deal" ? "daily.add.deal" : "daily.add.lead")}
    </AppLink>
  );
}

/**
 * The front page of a day with nothing in it: no advice, no Worklist entry,
 * no meeting, deal or lead. It says when that was checked, so "clear" is a
 * reading and not a guess, and offers the one thing left to do.
 */
export function DailyClearDay({
  checkedAt,
  reviewedAt,
  aside,
}: Readonly<{ checkedAt: string; reviewedAt?: string; aside: ReactNode }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const today = calendarDay(new Date(now), zone);
  const range = useCalendarRange(today, zone, true);
  const clear = calendarClearToday(range, today, zone);
  const notice = diaryNote(range, t);
  useEffect(() => {
    if (reviewedAt) markJourney("home:quiet-plan");
  }, [reviewedAt]);
  return (
    <>
      <Card className="daily-clear" ariaLabelledBy="brief-today">
        <div>
          <p className="daily-clear-checked">
            <CircleCheck aria-hidden="true" />
            {t("daily.clear.checked", {
              time: formatTimeOfDay(checkedAt, locale, zone),
            })}
          </p>
          <Heading
            size="xxlarge"
            as="h2"
            id="brief-today"
            className="daily-clear-title t-editorial"
            elementtiming={HOME_DAY_TIMING}
          >
            {t("daily.clear.title")}
          </Heading>
          <div className="daily-clear-note">
            <Voice kind="update">
              {t("daily.clear.note")}
              {clear && ` ${t("daily.clear.calendar")}`}
            </Voice>
          </div>
          {reviewedAt && (
            <p className="daily-foot">
              {t("homeReview.prepared", {
                when: formatDateTime(reviewedAt, locale, zone),
              })}
            </p>
          )}
          {notice && <p className="daily-foot">{notice}</p>}
          <NewTask primary />
        </div>
        <DailyCity />
      </Card>
      <div className="daily-clear-side">{aside}</div>
    </>
  );
}
