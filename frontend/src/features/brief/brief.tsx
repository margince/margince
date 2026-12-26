// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useState } from "react";
import { greetingNameOf } from "../../format/greetingname";
import { loadLocale, useLocale } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { APPROVAL_PARAM } from "../../lib/approvalhref";
import { useCan } from "../../lib/capability";
import { useMe } from "../../lib/session";
import { TASK_PARAM } from "../../lib/taskreminders";
import { useAddressWriters, useUrlParams } from "../../lib/urlstate";
import type { WorklistItem } from "../worklist/worklist.queries";
import { Quiet, WeeklyPage, WeekStepper } from "./brief.deferred";
import { DoneForYou } from "./brief.doneforyou";
import { BriefGlance } from "./brief.glance";
import { useWeeklyReview } from "./brief.queries";
import { BriefQueue, loadHomeDrawer, openQueue } from "./brief.queue";
import { shownAddress, WeekTeamSelect } from "./brief.teamselect";
import { addressFrom, paramsFor } from "./brief.view";
import { DailyEdition, DailyPaper } from "./daily";
import { DailyPlate } from "./daily.art";
import { DAILY_PAGE_PARAM } from "./daily.pages";
import { focusKey, useLinkedFocus } from "./home.focuslink";
import { rowKey } from "./home.otherdue";
import "./brief.css";

export function BriefScreen() {
  const me = useMe();
  const [params, setParams] = useUrlParams();
  const [picked, setPicked] = useState<string>();
  const item = useLinkedFocus(picked, (row) =>
    row.source === "task" ? openQueue(rowKey(row)) : setPicked(focusKey(row)),
  );
  if (picked && !item) setPicked(undefined);
  const address = shownAddress(addressFrom(params), me.data?.team_week);
  const review = useWeeklyReview(address.week, address.view === "weekly");
  const firstName = greetingNameOf(me.data?.user);
  const morning = address.view === "morning";
  return (
    <div className="wrap">
      {/* A link to one decision, from a notice or a receipt, opens it here. */}
      <LinkedApprovalDrawer />
      <div className="brief-frame arrive-stack">
        {morning ? (
          <HomeMorning firstName={firstName} />
        ) : (
          <DailyPaper tab="week" firstName={firstName}>
            <div className="daily-page daily-weekly">
              <div className="daily-weekly-head">
                <BriefGlance
                  view={address.view}
                  day={undefined}
                  week={address.team ? undefined : review.data}
                  firstName={firstName}
                  titleAside={
                    <div className="daily-weekly-tools">
                      <WeekTeamSelect
                        team={address.team}
                        onChange={(team) =>
                          setParams(paramsFor({ ...address, team }, params))
                        }
                      />
                      {!address.team && <WeekStepper />}
                    </div>
                  }
                />
                {!address.team && Boolean(review.data?.counts.deals_won) && (
                  <DailyPlate scene="cup" />
                )}
              </div>
              <WeeklyPage team={address.team} />
            </div>
          </DailyPaper>
        )}
      </div>
      <BriefQueue />
      {item && (
        <FocusDetails item={item} onClose={() => setPicked(undefined)} />
      )}
    </div>
  );
}

export { deckItems } from "../../lib/brief.decisions.items";

// Home's morning from the one Home read. A row opens its details on demand:
// a task, a meeting, a decision or the rest of the row's context.
function HomeMorning({ firstName }: Readonly<{ firstName: string | null }>) {
  const canReadDeals = useCan("deal", "read");
  const [meetingId, setMeetingId] = useState<string | null>(null);
  const [params] = useUrlParams();
  // A task named by the address, as a reminder notification opens it, opens in
  // the drawer. The dial is dropped first, so Back returns to Home as it was.
  const linkedTask = params.get(TASK_PARAM);
  const { replaceDial } = useAddressWriters();
  useEffect(() => {
    if (!linkedTask) return;
    replaceDial(TASK_PARAM, undefined);
    openQueue(`task:${linkedTask}`);
  }, [linkedTask, replaceDial]);
  // The first press needs both resources. Other screens can load on demand.
  const { locale } = useLocale();
  useEffect(() => {
    void Promise.all([loadHomeDrawer(), loadLocale(locale)]).catch(
      (error: unknown) =>
        console.warn("Home could not fetch the Worklist", error),
    );
  }, [locale]);
  return (
    <>
      <DailyEdition
        firstName={firstName}
        doneForYou={
          canReadDeals ? (
            <DoneForYou compact={params.get(DAILY_PAGE_PARAM) !== "deals"} />
          ) : null
        }
        onOpenMeeting={setMeetingId}
      />
      {meetingId && (
        <ActivityDetailModal
          activityId={meetingId}
          onClose={() => setMeetingId(null)}
        />
      )}
    </>
  );
}

// The row in hand, opened. A meeting outcome opens the meeting reader, and any
// other row what it asks beside its contact. A task opens in the drawer.
function FocusDetails({
  item,
  onClose,
}: Readonly<{
  item: WorklistItem;
  onClose: () => void;
}>) {
  if (item.source === "meeting_outcome") {
    return <MeetingDetailModal item={item} onClose={onClose} />;
  }
  return <ItemDetailModal item={item} onClose={onClose} />;
}

const loadDetails = () => import("../worklist/taskdetailmodal");
const loadApproval = () => import("../automations/approvaldrawer");

const MeetingDetailModal = lazy(
  async () => ({ default: (await loadDetails()).MeetingDetailModal }),
  "complete",
  Quiet,
);

const ActivityDetailModal = lazy(
  async () => ({ default: (await loadDetails()).ActivityDetailModal }),
  "complete",
  Quiet,
);

const ItemDetailModal = lazy(
  async () => ({ default: (await loadDetails()).ItemDetailModal }),
  "complete",
  Quiet,
);

const ApprovalDrawer = lazy(
  async () => ({ default: (await loadApproval()).LinkedApprovalDrawer }),
  "complete",
  Quiet,
);

/**
 * A link to one decision, from a notice or a receipt, opens it over Home. Once
 * opened it stays mounted, so closing it plays the drawer's exit.
 */
function LinkedApprovalDrawer() {
  const [params] = useUrlParams();
  const [asked, setAsked] = useState(false);
  if (params.get(APPROVAL_PARAM) && !asked) setAsked(true);
  return asked ? <ApprovalDrawer /> : null;
}
