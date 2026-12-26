// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect } from "react";
import { DealSay } from "../../components/dealsay";
import { AppLink } from "../../design-system/applink";
import { Heading } from "../../design-system/heading";
import { Plus } from "../../design-system/icons";
import { Voice } from "../../design-system/voice";
import { calendarDay } from "../../format/calendarday";
import { formatDateTime, formatTimeOfDay } from "../../format/format.dates";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { CREATE_ID } from "../../lib/createpage";
import type { DealWords } from "../../lib/homedealrow";
import { markJourney } from "../../lib/journeymarks";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { useActionRefusal } from "../../lib/writerefusal";
import { NewTask } from "./brief.newtask";
import { DailyPlate } from "./daily.art";
import { DailyCity } from "./daily.city";
import type { Scene } from "./daily.scenes";
import { calendarClearToday, useCalendarRange } from "./daily.week.range";
import { HOME_DAY_TIMING } from "./elementtiming";

/**
 * What stands where a section would lead with a row: what is true, one
 * sentence on what comes next, and the way on.
 */
export function DailyStrip({
  title,
  words = {},
  action,
  titleId,
  loading = false,
  kicker,
  scene,
  facts,
}: Readonly<{
  title: string;
  words?: DealWords;
  action?: ReactNode;
  /** The front page's lead keeps its anchor and paint mark on this title. */
  titleId?: string;
  /** The day is still on its way, so this title marks no lead and no paint. */
  loading?: boolean;
  /** A few words over the title that say why no story leads. */
  kicker?: string;
  /** The engraving beside it, where it stands in the story's place. */
  scene?: Scene;
  /** What the record in the words stands at. */
  facts?: ReactNode;
}>) {
  return (
    <section
      className="daily-strip"
      aria-labelledby={titleId}
      data-plate={scene ? "" : undefined}
    >
      {scene && <DailyPlate scene={scene} />}
      {kicker && <p className="daily-lead-context">{kicker}</p>}
      <Heading
        size="large"
        as="h2"
        id={titleId}
        className={loading ? "daily-strip-title" : "daily-lead-title"}
        data-long
        data-testid={loading ? undefined : "daily-strip-title"}
        elementtiming={titleId && !loading ? HOME_DAY_TIMING : undefined}
      >
        {title}
      </Heading>
      <div className="daily-lead-dek">
        <DealSay words={words} />
      </div>
      {facts}
      {action && <div className="daily-lead-go">{action}</div>}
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
      <p>{text}</p>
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
}: Readonly<{ checkedAt: string; reviewedAt?: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const today = calendarDay(new Date(now), zone);
  const range = useCalendarRange(today, zone, true);
  const clear = calendarClearToday(range, today, zone);
  useEffect(() => {
    if (reviewedAt) markJourney("home:quiet-plan");
  }, [reviewedAt]);
  return (
    <section className="daily-clear" aria-labelledby="brief-today">
      <Heading
        size="xxlarge"
        as="h2"
        id="brief-today"
        className="daily-clear-title"
        elementtiming={HOME_DAY_TIMING}
      >
        {t("daily.clear.title")}
      </Heading>
      <div className="daily-lead-dek">
        <Voice kind="update">
          {[
            t("daily.clear.note"),
            clear && t("daily.clear.calendar"),
            t("daily.clear.checked", {
              time: formatTimeOfDay(checkedAt, locale, zone),
            }),
          ]
            .filter(Boolean)
            .join(" ")}
        </Voice>
      </div>
      {reviewedAt && (
        <p className="daily-front-note">
          {t("homeReview.prepared", {
            when: formatDateTime(reviewedAt, locale, zone),
          })}
        </p>
      )}
      <DailyCity />
      <NewTask primary />
    </section>
  );
}
