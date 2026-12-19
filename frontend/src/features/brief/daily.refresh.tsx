// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { useNow } from "../../format/now";
import { useT } from "../../i18n";
import { useRefreshHomeReview } from "../../lib/homedeals";
import { problemDetailsOf, problemStatus } from "../../lib/problem";

export function DailyRefresh() {
  const t = useT();
  const refresh = useRefreshHomeReview();
  const error = refresh.error;
  const conflict = problemStatus(error) === 409;
  const details = conflict ? problemDetailsOf(error) : null;
  const retryAt =
    typeof details?.retry_at === "string"
      ? Date.parse(details.retry_at)
      : Number.NaN;
  const timed = Number.isFinite(retryAt);
  const now = useNow(timed && !details?.daily_limit ? 1000 : 60_000);
  if (timed && retryAt > now) {
    return (
      <span role="status">
        {details?.daily_limit === true
          ? t("home.refresh.tomorrow")
          : t("home.refresh.wait", {
              minutes: Math.ceil((retryAt - now) / 60_000),
            })}
      </span>
    );
  }
  const queued = refresh.isSuccess && now - refresh.submittedAt < 10 * 60_000;
  return (
    <>
      <Button
        variant="aiQuiet"
        pending={refresh.isPending}
        disabled={queued}
        onClick={() => refresh.mutate()}
      >
        {queued ? t("home.refresh.queued") : t("home.refresh.request")}
      </Button>
      {refresh.isError && !timed && (
        <span className="daily-refresh-error">
          <ErrorLine inline>
            {problemStatus(refresh.error) === 409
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
