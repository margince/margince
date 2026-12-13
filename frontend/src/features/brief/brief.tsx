// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useId, useState } from "react";
import { useTaskUpdate } from "../../components/taskactions";
import { Modal } from "../../design-system/atoms";
import { DrawerBody, DrawerHead } from "../../design-system/drawerbands";
import { Heading } from "../../design-system/heading";
import { greetingNameOf } from "../../format/greetingname";
import { useLocale, useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { APPROVAL_PARAM } from "../../lib/approvalhref";
import { useCan, useCanWrite } from "../../lib/capability";
import { usePendingMarginceChanges } from "../../lib/marginchanges";
import { useMe } from "../../lib/session";
import { TASK_PARAM } from "../../lib/taskreminders";
import { replaceDial, useUrlParams } from "../../lib/urlstate";
import { MagicPanel } from "../sign-in/magic";
import {
  useHandledForYou,
  type WorklistItem,
  worklistKey,
} from "../worklist/worklist.queries";
import { Quiet, WeeklyPage, WeekStepper, warmWhenIdle } from "./brief.deferred";
import { BriefDials } from "./brief.dials";
import { DoneForYou } from "./brief.doneforyou";
import { shownReceiptIds } from "./brief.doneforyou.groups";
import { BriefGlance } from "./brief.glance";
import { useWeeklyReview } from "./brief.queries";
import { BriefQueue, loadHomeDrawer, loadWorklistScreen } from "./brief.queue";
import { taskName } from "./brief.taskcard";
import { shownAddress } from "./brief.teamselect";
import { addressFrom, paramsFor } from "./brief.view";
import { HomeScreen } from "./home";
import { useLinkedFocus } from "./home.focuslink";
import "./brief.css";

export function BriefScreen() {
  const me = useMe();
  // The row Home or the queue drawer opened, shown above whichever opened it.
  const [item, setItem] = useState<WorklistItem | null>(null);
  // Finishing a task also changes the advice on its deal and contact.
  const update = useTaskUpdate([worklistKey, ["deal-status"], ["contact360"]]);
  const [params, setParams] = useUrlParams();
  // A row the morning mail linked opens as a click on it would.
  useLinkedFocus(setItem);
  const address = shownAddress(addressFrom(params), me.data?.team_week);
  const review = useWeeklyReview(address.week, address.view === "weekly");
  const firstName = greetingNameOf(me.data?.user);
  const morning = address.view === "morning";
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
          <HomeMorning
            dials={dials}
            firstName={firstName}
            update={update}
            onOpenItem={setItem}
          />
        ) : (
          <>
            <BriefGlance
              view={address.view}
              day={undefined}
              week={address.team ? undefined : review.data}
              firstName={firstName}
              pending={review.isPending}
              controls={dials}
              titleAside={address.team ? undefined : <WeekStepper />}
            />
            <WeeklyPage team={address.team} />
          </>
        )}
      </div>
      <BriefQueue onOpenItem={setItem} />
      {item && (
        <FocusDetails
          item={item}
          update={update}
          onClose={() => setItem(null)}
        />
      )}
    </div>
  );
}

export { deckItems } from "../../lib/brief.decisions.items";

/** The "Done for you" block: material changes first, the small ones counted below. */
function DoneBlock() {
  const readsDeals = useCan("deal", "read");
  const handled = useHandledForYou();
  const pending = usePendingMarginceChanges(readsDeals);
  if (!readsDeals) return null;
  return (
    <DoneForYou
      completed={() => (
        <MagicPanel
          lanes={["done"]}
          embedded
          visibleReceiptIds={
            handled.isSuccess && !handled.isRefetchError
              ? shownReceiptIds(handled.data.receipts, pending.data?.bundles)
              : []
          }
        />
      )}
    />
  );
}

// Home's morning from the one Home read. A row opens its details on demand:
// a task, a meeting, a decision or the rest of the row's context.
function HomeMorning({
  dials,
  firstName,
  update,
  onOpenItem,
}: Readonly<{
  dials: ReactNode;
  firstName: string | null;
  update: ReturnType<typeof useTaskUpdate>;
  onOpenItem: (item: WorklistItem) => void;
}>) {
  const [taskId, setTaskId] = useState<string | null>(null);
  const [meetingId, setMeetingId] = useState<string | null>(null);
  const [params] = useUrlParams();
  const canUpdateTask = useCanWrite("activity", "update");
  // A task named by the address, as a reminder notification opens it.
  const linkedTask = params.get(TASK_PARAM);
  const openTask = taskId ?? linkedTask;
  useEffect(() => {
    warmWhenIdle([
      loadDetails,
      loadPane,
      loadApproval,
      loadWorklistScreen,
      loadHomeDrawer,
    ]);
  }, []);
  return (
    <>
      <HomeScreen
        dials={dials}
        firstName={firstName}
        doneForYou={<DoneBlock />}
        onOpenItem={onOpenItem}
        onOpenTask={setTaskId}
        onOpenMeeting={setMeetingId}
      />
      {openTask && (
        <TaskDetailModal
          activityId={openTask}
          readOnly={!canUpdateTask}
          update={update}
          onClose={() => {
            setTaskId(null);
            if (linkedTask) replaceDial(TASK_PARAM, undefined);
          }}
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

// The row in hand, opened. A task opens its own read, a meeting outcome the
// meeting reader, and any other row what it asks beside its contact.
function FocusDetails({
  item,
  update,
  onClose,
}: Readonly<{
  item: WorklistItem;
  update: ReturnType<typeof useTaskUpdate>;
  onClose: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const viewer = useMe(false).data?.user;
  const titleId = useId();
  if (item.source === "meeting_outcome") {
    return <MeetingDetailModal item={item} onClose={onClose} />;
  }
  if (item.source === "task") {
    return (
      <TaskDetailModal
        activityId={item.id}
        item={item}
        title={taskName(item, viewer, t, locale)}
        readOnly={!item.actions.includes("complete")}
        update={update}
        onClose={onClose}
      />
    );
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

const TaskDetailModal = lazy(
  async () => ({ default: (await loadDetails()).TaskDetailModal }),
  "complete",
  Quiet,
);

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
