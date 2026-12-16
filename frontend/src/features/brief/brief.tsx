// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useId, useState } from "react";
import { Modal } from "../../design-system/atoms";
import { DrawerBody, DrawerHead } from "../../design-system/drawerbands";
import { Heading } from "../../design-system/heading";
import { greetingNameOf } from "../../format/greetingname";
import { useLocale, useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { APPROVAL_PARAM } from "../../lib/approvalhref";
import { useCan } from "../../lib/capability";
import { useMe } from "../../lib/session";
import { TASK_PARAM } from "../../lib/taskreminders";
import { useAddressWriters, useUrlParams } from "../../lib/urlstate";
import type { WorklistItem } from "../worklist/worklist.queries";
import { Quiet, WeeklyPage, WeekStepper, warmWhenIdle } from "./brief.deferred";
import { BriefDials } from "./brief.dials";
import { DoneForYou } from "./brief.doneforyou";
import { BriefGlance } from "./brief.glance";
import { useWeeklyReview } from "./brief.queries";
import {
  BriefQueue,
  loadHomeDrawer,
  loadWorklistScreen,
  openQueue,
} from "./brief.queue";
import { taskName } from "./brief.taskcard";
import { shownAddress } from "./brief.teamselect";
import { addressFrom, paramsFor } from "./brief.view";
import { DailyEdition } from "./daily";
import { DailyEditionContext, useEditionChoice } from "./daily.edition";
import { HomeScreen } from "./home";
import { useLinkedFocus } from "./home.focuslink";
import { rowKey } from "./home.otherdue";
import "./brief.css";

export function BriefScreen() {
  const me = useMe();
  // A row opened directly from a morning link.
  const [item, setItem] = useState<WorklistItem | null>(null);
  const [params, setParams] = useUrlParams();
  // A row the morning mail linked opens as a click on it would.
  useLinkedFocus((row) =>
    row.source === "task" ? openQueue(rowKey(row)) : setItem(row),
  );
  const address = shownAddress(addressFrom(params), me.data?.team_week);
  const review = useWeeklyReview(address.week, address.view === "weekly");
  const firstName = greetingNameOf(me.data?.user);
  const morning = address.view === "morning";
  const daily = useEditionChoice();
  const dials = (
    <BriefDials
      address={address}
      onChange={(next) => setParams(paramsFor(next, params))}
    />
  );
  return (
    <div className="wrap">
      {/* A link to one decision, from a notice or a receipt, opens it here. */}
      <LinkedApprovalDrawer />
      <div className="brief-frame arrive-stack">
        {morning ? (
          <HomeMorning dials={dials} firstName={firstName} daily={daily} />
        ) : (
          <>
            <BriefGlance
              view={address.view}
              day={undefined}
              week={address.team ? undefined : review.data}
              firstName={firstName}
              controls={dials}
              titleAside={address.team ? undefined : <WeekStepper />}
            />
            <WeeklyPage team={address.team} />
          </>
        )}
      </div>
      <DailyEditionContext value={morning && daily}>
        <BriefQueue />
      </DailyEditionContext>
      {item && <FocusDetails item={item} onClose={() => setItem(null)} />}
    </div>
  );
}

export { deckItems } from "../../lib/brief.decisions.items";

/** Done for you, for a reader who may read deals. */
function DoneBlock() {
  return useCan("deal", "read") ? <DoneForYou /> : null;
}

// Home's morning from the one Home read. A row opens its details on demand:
// a task, a meeting, a decision or the rest of the row's context.
function HomeMorning({
  dials,
  firstName,
  daily,
}: Readonly<{
  dials: ReactNode;
  firstName: string | null;
  /** The morning reads as the Daily edition rather than the classic Home. */
  daily: boolean;
}>) {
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
  useEffect(() => {
    void loadHomeDrawer().catch((error: unknown) =>
      console.warn("Home could not fetch the Worklist", error),
    );
    warmWhenIdle([loadDetails, loadPane, loadApproval, loadWorklistScreen]);
  }, []);
  return (
    <>
      {daily ? (
        <DailyEdition
          dials={dials}
          firstName={firstName}
          doneForYou={<DoneBlock />}
          onOpenMeeting={setMeetingId}
        />
      ) : (
        <HomeScreen
          dials={dials}
          firstName={firstName}
          doneForYou={<DoneBlock />}
          onOpenMeeting={setMeetingId}
        />
      )}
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
  const t = useT();
  const { locale } = useLocale();
  const viewer = useMe(false).data?.user;
  const titleId = useId();
  if (item.source === "meeting_outcome") {
    return <MeetingDetailModal item={item} onClose={onClose} />;
  }
  return (
    <Modal open onClose={onClose} labelledBy={titleId} intent="drawer" fit>
      <DrawerHead>
        {/* Named as the card names it, so the drawer says what it is about. */}
        <Heading size="large" id={titleId} className="t-h2">
          {taskName(item, viewer, t, locale)}
        </Heading>
      </DrawerHead>
      <DrawerBody className="form-stack">
        {/* The drawer covers the card, so it answers the row in place. */}
        <WorklistPane item={item} answer />
      </DrawerBody>
    </Modal>
  );
}

const loadDetails = () => import("../worklist/taskdetailmodal");
const loadPane = () => import("../worklist/worklist.pane");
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

const WorklistPane = lazy(
  async () => ({ default: (await loadPane()).WorklistPane }),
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
