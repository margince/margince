// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useState } from "react";
import { ErrorLine } from "../../design-system/errorline";
import { IconAction } from "../../design-system/iconaction";
import { RefreshCcw } from "../../design-system/icons";
import { SparksMark } from "../../design-system/sparksmark";
import { calendarDay } from "../../format/calendarday";
import { formatNumber } from "../../format/format";
import { formatDayMonth, formatTimeOfDay } from "../../format/format.dates";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { type HomeDeals, useRefreshHomeReview } from "../../lib/homedeals";
import { problemDetailsOf, problemStatus } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";

/** When the edition was prepared, and the button that asks for a new one. */
export function DailyPreparation({ data }: Readonly<{ data: HomeDeals }>) {
  const available = data.refresh_state
    ? data.refresh_state !== "unavailable"
    : data.review && data.review.coverage !== "unavailable";
  const prepared = <DailyPrepared data={data} />;
  if (!available) return prepared;
  return (
    <DailyRefresh
      key={data.review?.as_of}
      state={data.refresh_state}
      prepared={prepared}
    />
  );
}

export function DailyRefresh({
  prepared,
  state,
}: Readonly<{ prepared: ReactNode; state?: HomeDeals["refresh_state"] }>) {
  const t = useT();
  const refresh = useRefreshHomeReview();
  const error = refresh.error;
  const conflict = problemStatus(error) === 409;
  const details = conflict ? problemDetailsOf(error) : null;
  const wait = details?.retry_after_ms;
  const timed = typeof wait === "number" && wait > 0;

  const legacy = state === undefined && refresh.isSuccess;
  const now = useNow(legacy ? 15_000 : 0);
  if (timed) {
    return (
      <>
        {prepared}
        <RefreshWait
          daily={details?.daily_limit === true}
          wait={wait}
          reset={refresh.reset}
        />
      </>
    );
  }
  const queued =
    state === "queued" ||
    state === "running" ||
    (legacy && now - refresh.submittedAt < 10 * 60_000);
  return (
    <>
      <span className="daily-prepared-row">
        {prepared}
        <IconAction
          inline
          icon={<RefreshCcw aria-hidden />}
          label={t("home.refresh.request")}
          tipSide="below-end"
          pending={refresh.isPending}
          disabled={queued}
          onClick={() => refresh.mutate()}
        />
      </span>
      {queued && (
        <span role="status">
          {state === "running"
            ? t("agent.activity.homeReview.running")
            : t("home.refresh.queued")}
        </span>
      )}
      {state === "failed" && !refresh.isError && (
        <span role="status">{t("agent.activity.homeReview.failed")}</span>
      )}
      {refresh.isError && (
        <span className="daily-refresh-error">
          <ErrorLine inline>
            {conflict
              ? t("home.refresh.limit")
              : problemStatus(refresh.error) === 403
                ? t("home.refresh.grant")
                : t("home.refresh.failed")}
          </ErrorLine>
        </span>
      )}
    </>
  );
}

function RefreshWait({
  daily,
  wait,
  reset,
}: {
  daily: boolean;
  wait: number;
  reset: () => void;
}) {
  const t = useT();
  const { locale } = useLocale();
  const now = useNow(1000);
  const [until] = useState(() => now + wait);
  const remaining = until - now;
  useEffect(() => {
    if (remaining <= 0) reset();
  }, [remaining, reset]);
  if (remaining <= 0) return null;
  return (
    <span role="status">
      {daily
        ? t("home.refresh.tomorrow")
        : t("home.refresh.wait", {
            minutes: formatNumber(Math.ceil(remaining / 60_000), locale),
          })}
    </span>
  );
}

/** When the edition was prepared, or when its next review is due. */
export function DailyPrepared({ data }: Readonly<{ data: HomeDeals }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const review = data.review;
  if (!review || review.coverage === "unavailable") return null;
  const waiting = review.coverage === "pending" && !review.as_of;
  const at = waiting ? review.next_review : review.as_of;
  if (!at || (waiting && !(Date.parse(at) > now))) return null;
  const today =
    calendarDay(new Date(now), zone) === calendarDay(new Date(at), zone);
  const clock = formatTimeOfDay(at, locale, zone);
  const time = today
    ? clock
    : [formatDayMonth(at, locale, zone), clock].join(" · ");
  const label = waiting ? "home.meta.retry" : "home.meta.prepared";
  return (
    <span className="daily-prepared-at">
      <SparksMark />
      {t(label, { time })}
    </span>
  );
}
