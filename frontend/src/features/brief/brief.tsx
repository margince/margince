// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type ComponentProps,
  type ReactNode,
  useEffect,
  useId,
  useState,
} from "react";
import { PageAsideToggle } from "../../components/pageaside";
import { useTaskUpdate } from "../../components/taskactions";
import { Modal } from "../../design-system/atoms";
import { DrawerBody, DrawerHead } from "../../design-system/drawerbands";
import { Heading } from "../../design-system/heading";
import { FlatPanelHeads } from "../../design-system/panel";
import { greetingNameOf } from "../../format/greetingname";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { APPROVAL_PARAM } from "../../lib/approvalhref";
import { useCan, useCanWrite } from "../../lib/capability";
import { markJourney } from "../../lib/journeymarks";
import { useMe } from "../../lib/session";
import { TASK_PARAM } from "../../lib/taskreminders";
import { replaceDial, useUrlParams } from "../../lib/urlstate";
import { readerTask } from "../../lib/worklistcopy";
import { drawerOpen } from "../../lib/worklistrouting";
import {
  MagicPanel,
  STALLED_LANES,
  useWaitingApprovals,
} from "../sign-in/magic";
import {
  useHandledForYou,
  useHomeDay,
  type useWorklist,
  type Worklist,
  type WorklistItem,
  worklistKey,
} from "../worklist/worklist.queries";
import { ActiveDeals } from "./brief.activedeals";
import { changedSinceBrief } from "./brief.changed";
import { DayLine, hasTimedMeetings } from "./brief.dayline";
import {
  MeetingBriefDrawer,
  Quiet,
  WeeklyPage,
  WeekStepper,
  warmWhenIdle,
} from "./brief.deferred";
import { BriefDials } from "./brief.dials";
import { DoneForYou } from "./brief.doneforyou";
import { shownReceiptIds } from "./brief.doneforyou.groups";
import { briefDay } from "./brief.facts";
import { BriefFeed } from "./brief.feed";
import { FirstDayPanel } from "./brief.firstday";
import {
  dayRows,
  FOCUS_PARAM,
  identity,
  rowByKey,
  useStaleFocusCleared,
} from "./brief.focuslink";
import { BriefGlance } from "./brief.glance";
import {
  useDealReads,
  useQueueFigure,
  waitingHeading,
} from "./brief.homereads";
import { HorizonCard } from "./brief.horizon";
import { homeJourneyMarks } from "./brief.journey";
import { NewTask } from "./brief.newtask";
import { CustomerPaymentsCard } from "./brief.payments";
import { useMorningBrief, useWeeklyReview } from "./brief.queries";
import {
  BriefQueue,
  closeQueue,
  loadWorklistScreen,
  openQueue,
} from "./brief.queue";
import { SchedulePanel } from "./brief.schedule";
import { BriefSuggestions } from "./brief.suggestions";
import { taskName } from "./brief.taskcard";
import { shownAddress } from "./brief.teamselect";
import { addressFrom, type BriefAddress, paramsFor } from "./brief.view";
import { BriefCoverage } from "./briefcoverage";
import "./brief.css";

export function BriefScreen() {
  const t = useT();
  const nowMs = useNow(60_000);
  const me = useMe();
  const [params, setParams] = useUrlParams();
  const query = useHomeDay(Boolean(params.get(FOCUS_PARAM)));
  const address = shownAddress(addressFrom(params), me.data?.team_week);
  const day = briefDay(query.data?.pages);
  const queueOpen = drawerOpen(params);
  const review = useWeeklyReview(address.week, address.view === "weekly");
  const firstName = greetingNameOf(me.data?.user);
  const brief = useMorningBrief(useCan("deal", "read"));
  const morning = address.view === "morning";
  const dials = (
    <BriefDials
      address={address}
      onChange={(next) => setParams(paramsFor(next, params))}
    />
  );
  // The way into the reader's own Today: it always opens Mine, Today, every
  // category, so the number is the one the opened list shows.
  const queueFigure = useQueueFigure(day);
  const queueToggle = (
    <PageAsideToggle
      controlled={{
        open: queueOpen,
        ...queueFigure,
        labels: {
          show: t("brief.queue.show"),
          hide: t("brief.queue.hide"),
        },
        onToggle: queueOpen ? closeQueue : openQueue,
      }}
    />
  );
  // The dial ends the facts' line, and the week stepper the title's.
  const glance = (
    <BriefGlance
      view={address.view}
      day={
        day
          ? {
              ...day,
              focus: day.focus
                ? {
                    ...day.focus,
                    items: day.focus.items.map((item) =>
                      readerTask(item, me.data?.user, t),
                    ),
                  }
                : undefined,
            }
          : undefined
      }
      week={address.team ? undefined : review.data}
      firstName={firstName}
      now={new Date(nowMs)}
      pending={query.isPending}
      briefedAt={morning ? brief.data?.generated_at : undefined}
      controls={morning ? undefined : dials}
      titleAside={morning || address.team ? undefined : <WeekStepper />}
    />
  );
  return (
    <div className="wrap brief-wrap">
      {/* A link to one decision, from a notice or a receipt, opens it here. */}
      <LinkedApprovalDrawer />
      {/* The dial stands over the page in both views, so it never moves when
          it is pressed. The morning's greeting opens its top card instead. */}
      <div className="brief-frame arrive-stack">
        {morning ? (
          <div className="hz-head">
            {dials}
            {queueToggle}
            <NewTask />
          </div>
        ) : (
          glance
        )}
        <BriefBody
          address={address}
          query={query}
          glance={glance}
          figure={queueFigure?.countLabel}
        />
      </div>
      <BriefQueue />
    </div>
  );
}

export { deckItems } from "../../lib/brief.decisions.items";

function BriefBody({
  address,
  query,
  glance,
  figure,
}: Readonly<{
  address: BriefAddress;
  query: ReturnType<typeof useWorklist>;
  glance: ReactNode;
  figure?: string;
}>) {
  if (address.view === "weekly") return <WeeklyPage team={address.team} />;
  return <PersonalMorning query={query} glance={glance} figure={figure} />;
}

// Customer payments wait for the day's own reads, so their request never competes
// with the paint Home is measured on. A read that failed has answered too.
function dayAnswered(
  state: string,
  reads: readonly Readonly<{ isPending: boolean }>[],
): boolean {
  return state !== "loading" && reads.every((read) => !read.isPending);
}

function PersonalMorning({
  query,
  glance,
  figure,
}: Readonly<{
  query: ReturnType<typeof useWorklist>;
  /** The greeting and the day in one sentence, which open the top card. */
  glance: ReactNode;
  /** The Worklist's count, in words, under the ring. */
  figure?: string;
}>) {
  const handled = useHandledForYou();
  const [selected, setSelected] = useState("");
  const [params] = useUrlParams();
  // Finishing a task also changes the advice on its deal and contact.
  const update = useTaskUpdate([worklistKey, ["deal-status"], ["contact360"]]);
  // A linked task may sit beyond the loaded queue; its own read says whether
  // this reader may change it, as the Worklist drawer asks.
  const canUpdateTask = useCanWrite("activity", "update");
  const day = briefDay(query.data?.pages);
  const rows = dayRows(day, query.data?.pages);
  // A row named by the address opens as a click on it does; mail links there.
  const linkedFocus = params.get(FOCUS_PARAM);
  const context = rowByKey(rows, linkedFocus || selected);
  useStaleFocusCleared(
    linkedFocus,
    context,
    query.isSuccess && !query.isFetching,
  );
  // A task named by the address, as a reminder notification opens it. It
  // opens whether or not the day lists it, and writes only where a row the
  // reader holds offers `complete`.
  const linkedTask = context ? undefined : params.get(TASK_PARAM);
  const linkedRow = linkedTask
    ? rowByKey(rows, identity({ source: "task", id: linkedTask }))
    : undefined;
  const state = query.isPending
    ? "loading"
    : query.isError && !day
      ? "failed"
      : "ready";
  const { readsDeals, brief, magic, pendingChanges, dealReads, firstDay } =
    useDealReads();
  const settled =
    handled.isSuccess && dealReads.every((read) => read.isSuccess);
  // A decision the day's cards already show is answered there.
  const waiting = useWaitingApprovals(
    day?.focus?.items
      .filter(
        (item) => item.source === "approval" && item.actions.includes("decide"),
      )
      .map((item) => item.id),
  );
  useEffect(() => {
    const marks = homeJourneyMarks({
      state,
      day,
      settled,
      receipt: magic.data,
    });
    for (const mark of marks) markJourney(mark);
    if (marks.includes("home:useful"))
      warmWhenIdle([loadDetails, loadPane, loadApproval, loadWorklistScreen]);
  }, [state, day, settled, magic.data]);
  const answeredDay = dayAnswered(state, [handled, ...dealReads]);
  return (
    <>
      <div className="brief-morning arrive-stack">
        {firstDay && <FirstDayPanel />}
        <HorizonCard
          day={day}
          head={glance}
          figure={figure}
          focus={
            <BriefFeed
              day={day}
              onContext={(item) => setSelected(identity(item))}
              state={state}
              changed={changedSinceBrief(day)}
              refreshFailed={query.isRefetchError}
              onRetry={() => void query.refetch()}
              waiting={waiting}
              leadOnly
            />
          }
          foot={
            day && (
              <>
                <ScheduleWithMeetings day={day} state={state} />
                <BriefCoverage
                  day={day}
                  run={brief.data}
                  onRetry={() => void query.refetch()}
                />
              </>
            )
          }
        />
        {readsDeals && (
          <FollowThrough
            day={day}
            answered={answeredDay}
            handled={handled}
            bundles={pendingChanges.data?.bundles}
            firstDay={firstDay}
          />
        )}
        <FlatPanelHeads value>
          <CustomerPaymentsCard enabled={answeredDay} />
        </FlatPanelHeads>
      </div>
      {linkedTask && (
        <TaskDetailModal
          activityId={linkedTask}
          item={linkedRow}
          readOnly={!canUpdateTask}
          update={update}
          onClose={() => replaceDial(TASK_PARAM, undefined)}
        />
      )}
      {context && (
        <FocusDetails
          item={context}
          update={update}
          onClose={() => {
            setSelected("");
            if (linkedFocus) replaceDial(FOCUS_PARAM, undefined);
          }}
        />
      )}
    </>
  );
}

// Under the top card: the reader's open deals, then what Margince finished,
// where a reader reviews or undoes it, and what still waits on them.
function FollowThrough({
  day,
  answered,
  handled,
  bundles,
  firstDay,
}: Readonly<{
  day: Worklist | undefined;
  answered: boolean;
  handled: ReturnType<typeof useHandledForYou>;
  bundles: Parameters<typeof shownReceiptIds>[1];
  firstDay: boolean;
}>) {
  return (
    <>
      <ActiveDeals day={day} enabled={answered} />
      <DoneForYou
        completed={() => (
          <MagicPanel
            lanes={["done"]}
            embedded
            visibleReceiptIds={
              handled.isSuccess && !handled.isRefetchError
                ? shownReceiptIds(handled.data.receipts, bundles)
                : []
            }
          />
        )}
      />
      <BriefSuggestions />
      <MagicPanel lanes={STALLED_LANES} heading={waitingHeading(firstDay)} />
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

// The schedule, whose meeting titles open the meeting over Home and whose
// next meeting's brief opens there too.
function ScheduleWithMeetings({
  day,
  state,
}: Readonly<Omit<ComponentProps<typeof SchedulePanel>, "onOpenMeeting">>) {
  const [meeting, setMeeting] = useState<string | null>(null);
  const [prepFor, setPrepFor] = useState<string | null>(null);
  // Mounted from the first open on, so closing the brief plays its exit.
  const [briefAsked, setBriefAsked] = useState(false);
  const prepare = (activityId: string) => {
    setPrepFor(activityId);
    setBriefAsked(true);
  };
  return (
    <>
      {/* A day with timed meetings lays them on a line; any other day says
          what the calendar holds in the panel's words. */}
      {day && hasTimedMeetings(day) ? (
        <DayLine
          day={day}
          onOpenMeeting={setMeeting}
          onPrepareMeeting={prepare}
        />
      ) : (
        <SchedulePanel
          day={day}
          state={state}
          onOpenMeeting={setMeeting}
          onPrepareMeeting={prepare}
        />
      )}
      {/* Opening it is what has Margince write the brief. */}
      {briefAsked && (
        <MeetingBriefDrawer
          activityId={prepFor}
          open={prepFor !== null}
          onClose={() => setPrepFor(null)}
        />
      )}
      {meeting && (
        <ActivityDetailModal
          activityId={meeting}
          onClose={() => setMeeting(null)}
        />
      )}
    </>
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
