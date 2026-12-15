// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useState } from "react";
import { useHomeDeals } from "../../lib/homedeals";
import { markJourney } from "../../lib/journeymarks";
import { HomeDaily } from "./home.daily";
import { HomeDay } from "./home.day";
import { FreshProvider, useSinceLastLook } from "./home.since";
import { HomeTop } from "./home.top";
import "./home.css";

/**
 * Whether the browser has had a quiet moment after Home's first paint. The
 * blocks that wait on it start their own reads then, so they never compete with
 * the paint the screen is measured on.
 */
function useAfterFirstPaint(painted: boolean): boolean {
  const [idle, setIdle] = useState(false);
  useEffect(() => {
    if (!painted) return;
    const run = () => setIdle(true);
    if (typeof requestIdleCallback === "function") {
      const id = requestIdleCallback(run, { timeout: 2_000 });
      return () => cancelIdleCallback(id);
    }
    const id = setTimeout(run, 0);
    return () => clearTimeout(id);
  }, [painted]);
  return idle;
}

/**
 * Home as The Margince Daily: the masthead, the day's strip, then the columns.
 * Everything but customer payments and the overnight report is drawn from one
 * read; payments waits for the first quiet moment.
 */
export function HomeScreen({
  dials,
  firstName,
  onOpenMeeting,
}: Readonly<{
  /** The Daily and Weekly switch, which stays on Home. */
  dials: ReactNode;
  firstName: string | null;
  onOpenMeeting: (activityId: string) => void;
}>) {
  const query = useHomeDeals();
  const { data } = query;
  const idle = useAfterFirstPaint(!query.isPending);
  useEffect(() => {
    if (data) markJourney("home:useful");
    else if (query.isError) markJourney("home:failed");
  }, [data, query.isError]);
  useEffect(() => {
    if (data && idle) markJourney("home:complete");
  }, [data, idle]);
  const look = useSinceLastLook(data);
  const read = {
    pending: query.isPending,
    refreshFailed: query.isRefetchError,
    answeredAt: query.dataUpdatedAt,
    onRetry: () => void query.refetch(),
  };
  return (
    <div className="home">
      <HomeTop
        data={data}
        pending={query.isPending}
        firstName={firstName}
        dials={dials}
        refreshFailedSince={
          query.isRefetchError ? query.dataUpdatedAt : undefined
        }
        answeredAt={query.dataUpdatedAt}
        look={look}
      />
      <HomeDay data={data} pending={query.isPending} />
      <FreshProvider look={look}>
        <HomeDaily
          data={data}
          read={read}
          idle={idle}
          onOpenActivity={onOpenMeeting}
        />
      </FreshProvider>
    </div>
  );
}
