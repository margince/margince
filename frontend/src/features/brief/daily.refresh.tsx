// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { RefreshCcw } from "lucide-react";
import { useEffect, useState } from "react";
import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { IconAction } from "../../design-system/iconaction";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { useRefreshHomeReview } from "../../lib/homedeals";
import { problemDetailsOf, problemStatus } from "../../lib/problem";
import { usePhoneViewport } from "../../lib/viewport";

export function DailyRefresh() {
  const t = useT();
  const refresh = useRefreshHomeReview();
  const error = refresh.error;
  const conflict = problemStatus(error) === 409;
  const details = conflict ? problemDetailsOf(error) : null;
  const wait = details?.retry_after_ms;
  const timed = typeof wait === "number" && wait > 0;
  const now = useNow(refresh.isSuccess ? 15_000 : 0);
  const phone = usePhoneViewport();
  if (timed) {
    return (
      <RefreshWait
        daily={details?.daily_limit === true}
        wait={wait}
        reset={refresh.reset}
      />
    );
  }
  const queued = refresh.isSuccess && now - refresh.submittedAt < 10 * 60_000;
  // A desktop dateline keeps the edition centred, so its verb is a glyph.
  // Once queued, the glyph gives way to words a keyboard reader can still see.
  return (
    <>
      {phone ? (
        <Button
          variant="aiQuiet"
          pending={refresh.isPending}
          disabled={queued}
          onClick={() => refresh.mutate()}
        >
          {queued ? t("home.refresh.queued") : t("home.refresh.request")}
        </Button>
      ) : queued ? (
        <span role="status">{t("home.refresh.queued")}</span>
      ) : (
        <IconAction
          inline
          icon={<RefreshCcw aria-hidden />}
          label={t("home.refresh.request")}
          pending={refresh.isPending}
          onClick={() => refresh.mutate()}
        />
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
