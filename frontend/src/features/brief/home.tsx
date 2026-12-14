// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useState } from "react";
import type { components } from "../../api/schema";
import { useHomeDeals } from "../../lib/homedeals";
import { markJourney } from "../../lib/journeymarks";
import { CustomerPaymentsCard } from "./brief.payments";
import { DealsSection } from "./home.deals";
import { LeadsSection } from "./home.leads";
import { HomeMeetings } from "./home.meetings";
import { OtherWorkSection } from "./home.otherwork";
import {
  HOME_DEALS_ID,
  HOME_LEADS_ID,
  HOME_OTHER_ID,
  HomeTop,
} from "./home.top";
import "./home.css";

type WorklistItem = components["schemas"]["WorklistItem"];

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
 * Home's morning: the count sentence and its one button, Deals, Other work, and
 * the right column. Everything above the fold is drawn from one read. "Done for
 * you" and customer payments load after it, each with its own request.
 */
export function HomeScreen({
  dials,
  firstName,
  doneForYou,
  onOpenItem,
  onOpenTask,
  onOpenMeeting,
}: Readonly<{
  /** The Today and Weekly switch, which stays on Home. */
  dials: ReactNode;
  firstName: string | null;
  /** The "Done for you" block, mounted after the first paint. */
  doneForYou: ReactNode;
  onOpenItem: (item: WorklistItem) => void;
  onOpenTask: (activityId: string) => void;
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
  const read = {
    pending: query.isPending,
    refreshFailed: query.isRefetchError,
    answeredAt: query.dataUpdatedAt,
    onRetry: () => void query.refetch(),
  };
  return (
    <div className="home arrive-stack">
      <HomeTop
        data={data}
        firstName={firstName}
        dials={dials}
        refreshFailedSince={
          query.isRefetchError ? query.dataUpdatedAt : undefined
        }
      />
      <div className="home-cols">
        <div className="home-main">
          <div id={HOME_DEALS_ID} className="home-section">
            <DealsSection data={data} read={read} onOpenTask={onOpenTask} />
          </div>
          <div id={HOME_LEADS_ID} className="home-section">
            <LeadsSection data={data} read={read} />
          </div>
          <div id={HOME_OTHER_ID} className="home-section">
            <OtherWorkSection
              items={data?.other_work ?? []}
              systemIssues={data?.counts.system_issues ?? 0}
              section={data?.sections.other_work}
              read={read}
              onOpen={onOpenItem}
            />
          </div>
        </div>
        <aside className="home-rail">
          <HomeMeetings
            items={data?.meetings ?? []}
            section={data?.sections.meetings}
            read={read}
            onOpenMeeting={onOpenMeeting}
          />
          {idle && (
            <>
              {doneForYou}
              <CustomerPaymentsCard />
            </>
          )}
        </aside>
      </div>
    </div>
  );
}
