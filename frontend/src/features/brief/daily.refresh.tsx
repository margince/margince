// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { useNow } from "../../format/now";
import { useT } from "../../i18n";
import { useRefreshHomeReview } from "../../lib/homedeals";
import { problemStatus } from "../../lib/problem";

export function DailyRefresh() {
  const t = useT();
  const refresh = useRefreshHomeReview();
  const now = useNow(60_000);
  const queued = refresh.isSuccess && now - refresh.submittedAt < 10 * 60_000;
  return (
    <span>
      <Button
        variant="aiQuiet"
        pending={refresh.isPending}
        disabled={queued}
        onClick={() => refresh.mutate()}
      >
        {queued ? t("home.refresh.queued") : t("home.refresh.request")}
      </Button>
      {refresh.isError && (
        <ErrorLine inline>
          {problemStatus(refresh.error) === 409
            ? t("home.refresh.limit")
            : problemStatus(refresh.error) === 403
              ? t("home.refresh.grant")
              : t("home.refresh.failed")}
        </ErrorLine>
      )}
    </span>
  );
}
