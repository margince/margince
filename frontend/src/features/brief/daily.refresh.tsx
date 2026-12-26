// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { RefreshCcw } from "lucide-react";
import { useEffect, useState } from "react";
import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { IconAction } from "../../design-system/iconaction";
import { calendarDay } from "../../format/calendarday";
import { formatNumber } from "../../format/format";
import { formatDayMonth, formatTimeOfDay } from "../../format/format.dates";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { type HomeDeals, useRefreshHomeReview } from "../../lib/homedeals";
import { problemDetailsOf, problemStatus } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { usePhoneViewport } from "../../lib/viewport";

/** `prepared` is the time's own words (`usePrepared`), or null where none is due. */
export function DailyRefresh({
  prepared,
}: Readonly<{ prepared: string | null }>) {
  const t = useT();
  const phone = usePhoneViewport();
  const refresh = useRefreshHomeReview();
  const error = refresh.error;
  const conflict = problemStatus(error) === 409;
  const details = conflict ? problemDetailsOf(error) : null;
  const wait = details?.retry_after_ms;
  const timed = typeof wait === "number" && wait > 0;
  const now = useNow(refresh.isSuccess ? 15_000 : 0);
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
  const queued = refresh.isSuccess && now - refresh.submittedAt < 10 * 60_000;
  const Control = phone ? RefreshLink : RefreshGlyph;
  return (
    <>
      <Control
        prepared={prepared}
        queued={queued}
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
  queued: boolean;
  pending: boolean;
  onRefresh: () => void;
}>;

/**
 * The time, then the glyph that renews it. Once queued, the request takes the
 * time's place and the glyph rests until the new review lands, so the dateline
 * keeps its shape.
 */
function RefreshGlyph({
  prepared,
  queued,
  pending,
  onRefresh,
}: RefreshControl) {
  const t = useT();
  return (
    <>
      {queued ? (
        <span role="status">{t("home.refresh.queued")}</span>
      ) : (
        <PreparedTime words={prepared} />
      )}
      <IconAction
        inline
        icon={<RefreshCcw aria-hidden />}
        label={t("home.refresh.request")}
        tipSide="below-end"
        pending={pending}
        disabled={queued}
        onClick={onRefresh}
      />
    </>
  );
}

/** On a phone the time and its glyph are one press, as wide as the words. */
function RefreshLink({ prepared, queued, pending, onRefresh }: RefreshControl) {
  const t = useT();
  if (queued)
    return (
      <span role="status" className="daily-refresh-queued">
        {t("home.refresh.queued")}
        <RefreshCcw aria-hidden />
      </span>
    );
  return (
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
  );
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
