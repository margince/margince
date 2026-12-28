// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { PendingBody } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { LoadMoreButton, QueryStates } from "../../design-system/querystates";
import { useT } from "../../i18n";
import type { ScheduledHistory } from "./scheduledqueue";
import { GhostDay } from "./scheduledsends.days";

/** History's rows once the first page is in, and the way to the next page. */
export function HistoryPages({
  query,
  children,
}: Readonly<{ query: ScheduledHistory["query"]; children: ReactNode }>) {
  const t = useT();
  if (query.isPending) {
    return (
      <>
        <PendingBody label={t("sched.loading")} lines={0} />
        <GhostDay />
      </>
    );
  }
  return (
    <QueryStates
      keep
      query={{
        isPending: false,
        isError: query.isError && !query.isFetchNextPageError,
        error: query.error,
        data: query.data,
        refetch: query.refetch,
      }}
      pendingLabel={t("sched.loading")}
    >
      {children}
      {query.isFetchNextPageError && !query.isFetching && (
        <ErrorLine>{t("scrollSentinel.failed")}</ErrorLine>
      )}
      {/* A press during a refresh would cancel it and append to the old pages. */}
      <LoadMoreButton
        query={{
          hasNextPage: query.hasNextPage,
          isFetchingNextPage: query.isFetching,
          fetchNextPage: query.fetchNextPage,
        }}
      />
    </QueryStates>
  );
}
