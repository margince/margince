// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useState } from "react";
import type { HomeDeals } from "../../lib/homedeals";
import { useHomeDeals } from "../../lib/homedeals";
import { markJourney } from "../../lib/journeymarks";
import { CustomerPaymentsCard } from "./brief.payments";
import { DealsSection } from "./home.deals";
import { LeadsSection } from "./home.leads";
import { HomeMeetings } from "./home.meetings";
import { everySourceAnswered } from "./home.model";
import { OtherWorkSection } from "./home.otherwork";
import {
  HOME_DEALS_ID,
  HOME_LEADS_ID,
  HOME_OTHER_ID,
  HomeTop,
} from "./home.top";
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

function nothingAtAll(data: HomeDeals): boolean {
  return (
    everySourceAnswered(data.sections) &&
    data.deals.length === 0 &&
    data.leads.rows.length === 0 &&
    !data.leads.folded &&
    !data.leads.waiting?.length &&
    data.other_work.length === 0 &&
    data.meetings.length === 0 &&
    data.counts.system_issues === 0
  );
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
  onOpenMeeting,
}: Readonly<{
  /** The Today and Weekly switch, which stays on Home. */
  dials: ReactNode;
  firstName: string | null;
  /** The "Done for you" block, mounted after the first paint. */
  doneForYou: ReactNode;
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
  const empty = data !== undefined && nothingAtAll(data);
  return (
    <div className="home arrive-stack">
      <HomeTop
        data={data}
        pending={query.isPending}
        firstName={firstName}
        dials={dials}
        refreshFailedSince={
          query.isRefetchError ? query.dataUpdatedAt : undefined
        }
      />
      {query.isPending && <div className="home-day-wait" aria-hidden="true" />}
      <div className="home-cols">
        {!empty && (
          <div className="home-main">
            <div id={HOME_DEALS_ID} className="home-section">
              <DealsSection
                data={data}
                read={read}
                onOpenActivity={onOpenMeeting}
              />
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
              />
            </div>
          </div>
        )}
        {/* Left empty when no pane has anything, so the main column takes the width. */}
        <aside className="home-rail">
          {!empty && (
            <HomeMeetings
              items={data?.meetings ?? []}
              section={data?.sections.meetings}
              read={read}
              onOpenMeeting={onOpenMeeting}
            />
          )}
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
