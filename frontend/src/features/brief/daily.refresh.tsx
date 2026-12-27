// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useState } from "react";
import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { IconAction } from "../../design-system/iconaction";
import { RefreshCcw } from "../../design-system/icons";
import { calendarDay } from "../../format/calendarday";
import { formatNumber } from "../../format/format";
import { formatDayMonth, formatTimeOfDay } from "../../format/format.dates";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { type HomeDeals, useRefreshHomeReview } from "../../lib/homedeals";
import { problemDetailsOf, problemStatus } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { usePhoneViewport } from "../../lib/viewport";

export function DailyPreparation({
  data,
  folded,
}: Readonly<{ data: HomeDeals; folded: boolean }>) {
  const prepared = usePrepared(data);
  const available = data.refresh_state
    ? data.refresh_state !== "unavailable"
    : data.review && data.review.coverage !== "unavailable";
  if (folded || !available) return <PreparedTime words={prepared} />;
  return (
    <DailyRefresh
      key={data.review?.as_of}
      state={data.refresh_state}
      prepared={prepared}
    />
  );
}

/** What the server does with a request already made, in words. */
function useRefreshStatus(
  state: HomeDeals["refresh_state"],
  { isSuccess, submittedAt }: ReturnType<typeof useRefreshHomeReview>,
): string | undefined {
  const t = useT();
  // A server that names no state leaves the page to count from the request.
  const legacy = state === undefined && isSuccess;
  const now = useNow(legacy ? 15_000 : 0);
  if (state === "running") return t("agent.activity.homeReview.running");
  const queued =
    state === "queued" || (legacy && now - submittedAt < 10 * 60_000);
  return queued ? t("home.refresh.queued") : undefined;
}

/** `prepared` is the time's own words (`usePrepared`), or null where none is due. */
export function DailyRefresh({
  prepared,
  state,
}: Readonly<{
  prepared: string | null;
  state?: HomeDeals["refresh_state"];
}>) {
  const t = useT();
  const phone = usePhoneViewport();
  const refresh = useRefreshHomeReview();
  const error = refresh.error;
  const conflict = problemStatus(error) === 409;
  const details = conflict ? problemDetailsOf(error) : null;
  const wait = details?.retry_after_ms;
  const timed = typeof wait === "number" && wait > 0;

  const status = useRefreshStatus(state, refresh);
  if (timed) {
    return (
      <>
        {!phone && <PreparedTime words={prepared} />}
        <RefreshWait
          daily={details?.daily_limit === true}
          wait={wait}
          reset={refresh.reset}
        />
      </>
    );
  }
  const Control = phone ? RefreshLink : RefreshGlyph;
  return (
    <>
      <Control
        prepared={prepared}
        status={status}
        failed={state === "failed" && !refresh.isError}
        pending={refresh.isPending}
        onRefresh={() => refresh.mutate()}
      />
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

type RefreshControl = Readonly<{
  prepared: string | null;
  /** What the server does with a request already made. */
  status: string | undefined;
  failed: boolean;
  pending: boolean;
  onRefresh: () => void;
}>;

/** The time, what the last request came to, then the glyph that renews it. */
function RefreshGlyph({
  prepared,
  status,
  failed,
  pending,
  onRefresh,
}: RefreshControl) {
  const t = useT();
  return (
    <>
      <PreparedTime words={prepared} />
      {status && <span role="status">{status}</span>}
      {failed && <RefreshFailed />}
      <IconAction
        inline
        icon={<RefreshCcw aria-hidden />}
        label={t("home.refresh.request")}
        tipSide="below-end"
        pending={pending}
        disabled={!!status}
        onClick={onRefresh}
      />
    </>
  );
}

/** On a phone the time and its glyph are one press, as wide as the words. */
function RefreshLink({
  prepared,
  status,
  failed,
  pending,
  onRefresh,
}: RefreshControl) {
  const t = useT();
  if (status)
    return (
      <span role="status" className="daily-refresh-queued">
        {status}
        <RefreshCcw aria-hidden />
      </span>
    );
  return (
    <>
      <Button variant="link" pending={pending} onClick={onRefresh}>
        {prepared && (
          <>
            {prepared}
            <span className="sr-only">, </span>
          </>
        )}
        <span className={prepared ? "sr-only" : undefined}>
          {t("home.refresh.request")}
        </span>
        {!pending && <RefreshCcw aria-hidden />}
      </Button>
      {failed && <RefreshFailed />}
    </>
  );
}

function RefreshFailed() {
  const t = useT();
  return <span role="status">{t("agent.activity.homeReview.failed")}</span>;
}

function PreparedTime({ words }: Readonly<{ words: string | null }>) {
  return words === null ? null : <span>{words}</span>;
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

/** When the edition was prepared, or when its next review is due, in words. */
export function usePrepared(data: HomeDeals | undefined): string | null {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const review = data?.review;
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
  return t(label, { time });
}
