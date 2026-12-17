// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { CircleCheck, Plus } from "lucide-react";
import type { ReactNode } from "react";
import { AppLink } from "../../design-system/applink";
import { Heading } from "../../design-system/heading";
import { calendarDay } from "../../format/calendarday";
import { formatTimeOfDay } from "../../format/format.dates";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { CREATE_ID } from "../../lib/createpage";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { useActionRefusal } from "../../lib/writerefusal";
import { NewTask } from "./brief.newtask";
import { DailyCity } from "./daily.city";
import { diaryNote, useCalendarRange } from "./daily.week.range";
import { HOME_DAY_TIMING } from "./elementtiming";

/**
 * A tinted band where a section would list rows: what is true, one sentence
 * on what comes next, and the way on.
 */
export function DailyStrip({
  title,
  note,
  action,
  titleId,
}: Readonly<{
  title: string;
  note?: string;
  action?: ReactNode;
  /** The front page's lead keeps its anchor and paint mark on this title. */
  titleId?: string;
}>) {
  return (
    <section className="daily-strip" aria-labelledby={titleId}>
      <div className="daily-strip-words">
        <Heading
          size="large"
          as="h2"
          id={titleId}
          className="daily-strip-title t-editorial"
          elementtiming={titleId ? HOME_DAY_TIMING : undefined}
        >
          {title}
        </Heading>
        {note && <p className="daily-strip-note t-voice">{note}</p>}
      </div>
      {action}
    </section>
  );
}

/** A front-page section with nothing in it: one line under its title, and the way to add one. */
export function DailyEmptyLine({
  text,
  action,
}: Readonly<{ text: string; action?: ReactNode }>) {
  return (
    <div className="daily-empty-line">
      <p className="t-voice">{text}</p>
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
  aside,
}: Readonly<{ checkedAt: string; aside: ReactNode }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const range = useCalendarRange(calendarDay(new Date(now), zone), zone, true);
  // The calendar is called clear only when the reader's own calendar says so.
  const connected = range !== "failed" && range?.diary === "connected";
  const notice = diaryNote(range, t);
  return (
    <>
      <section className="daily-clear" aria-labelledby="brief-today">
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
          <p className="daily-clear-note t-voice">
            {t("daily.clear.note")}
            {connected && ` ${t("daily.clear.calendar")}`}
          </p>
          {notice && <p className="daily-foot">{notice}</p>}
          <NewTask primary />
        </div>
        <DailyCity />
      </section>
      <div className="daily-clear-side">{aside}</div>
    </>
  );
}
