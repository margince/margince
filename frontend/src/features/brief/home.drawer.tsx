// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type Dispatch,
  type SetStateAction,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import type { components } from "../../api/schema";
import { useSettledValue } from "../../design-system/debouncedsearch";
import { RecordTabs } from "../../design-system/recordtabs";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import {
  type HomeDealRow,
  type HomeDeals,
  useHomeDeals,
} from "../../lib/homedeals";
import { markJourney } from "../../lib/journeymarks";
import {
  replaceDial,
  useAddressWriters,
  useUrlParams,
} from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import {
  QUEUE_ITEM_PARAM,
  WORKLIST_VIEW_PARAM,
} from "../../lib/worklistrouting";
import {
  HomeFocus,
  HomeNothingDue,
  HomeTaskViewFocus,
  HomeViewFocus,
} from "./home.focus";
import { everySourceAnswered } from "./home.model";
import { useAnnounceOutcome } from "./home.outcome.announce";
import { HomeOutcomeLog } from "./home.outcome.receipt";
import { liveEntry, type Pinned, requestOf, useLeaveCall } from "./home.pinned";
import { type PinnedPanel, usePinnedPanel } from "./home.pinnedpanel";
import {
  buildQueue,
  isDecision,
  nextCommitment,
  type QueueEntry,
} from "./home.queue";
import { HomeQueueList } from "./home.queuelist";
import { HomeSystem } from "./home.system";
import "./home.drawer.css";

type WorklistItem = components["schemas"]["WorklistItem"];

export type DrawerView = "today" | "decisions" | "system";

/** The tab the address names; anything else is Today. */
export function drawerViewOf(params: ReadonlyMap<string, string>): DrawerView {
  const asked = params.get(WORKLIST_VIEW_PARAM);
  if (params.get("filter") === "system") return "system";
  return asked === "decisions" || asked === "system" ? asked : "today";
}

/** The queue as the drawer holds it, from Home's own read: opening it asks for nothing. */
function useQueue() {
  const query = useHomeDeals();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const data = query.data;
  const queue = useMemo(
    () => buildQueue(data, now, locale, zone),
    [data, now, locale, zone],
  );
  return { data, queue, now, pending: query.isPending };
}

/** Today, Decisions and System, each with how many it holds. */
export function HomeDrawerTabs() {
  const t = useT();
  const [params] = useUrlParams();
  const { data, queue } = useQueue();
  const view = drawerViewOf(params);
  const leaveCall = useLeaveCall();
  const issues = data?.system.issues.length ?? 0;
  // A System read that did not answer in full keeps its tab, so it is not
  // taken for a clear one.
  const options: readonly DrawerView[] =
    issues > 0 || (data && data.system.state.state !== "loaded")
      ? ["today", "decisions", "system"]
      : ["today", "decisions"];
  return (
    <RecordTabs
      options={options}
      value={view}
      onChange={(next) => {
        leaveCall();
        replaceDial(WORKLIST_VIEW_PARAM, next === "today" ? undefined : next);
      }}
      label={t("worklist.view.label")}
      labels={{
        today: t("worklist.view.today"),
        decisions: t("worklist.view.decisions"),
        system: t("worklist.view.system"),
      }}
      counts={{
        today: queue.length,
        decisions: queue.filter(isDecision).length,
        system: issues,
      }}
    />
  );
}

/** +1 or -1 for an arrow key meant for this drawer, else 0. */
function arrowStep(event: KeyboardEvent, drawer: HTMLElement | null): number {
  if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return 0;
  const target = event.target;
  if (!(target instanceof Element) || target.closest(TYPING)) return 0;
  const mine = drawer?.closest('[role="dialog"]');
  const top = [...document.querySelectorAll('[role="dialog"]')].at(-1);
  if (!mine || mine !== top) return 0;
  const inside = mine.contains(target);
  if (!inside && target !== document.body) return 0;
  return event.key === "ArrowDown" ? 1 : -1;
}

const TASK_KEY = "task:";

const TYPING = "input, textarea, select, [contenteditable='true']";

/**
 * The queue on the left and the selected item on the right. The arrow keys move
 * in the queue and do nothing in a text field. Enter does what the control that
 * has focus does and nothing else.
 */
export function HomeDrawerBody({
  view,
  onOpenItem,
}: Readonly<{
  view: DrawerView;
  onOpenItem: (item: WorklistItem) => void;
}>) {
  if (view === "system") return <HomeSystem />;
  return <HomeQueue view={view} onOpenItem={onOpenItem} />;
}

/**
 * The entry a Home row that opened the drawer named in the address. It is read
 * once and then taken off the address. It is a row of the queue (selected, on
 * the item's step) or a deal that waits (shown read only, no queue row marked).
 */
function useAskedEntry(shown: readonly QueueEntry[]) {
  const [params] = useUrlParams();
  const { replaceDial: replace } = useAddressWriters();
  const live = params.get(QUEUE_ITEM_PARAM) ?? null;
  const [asked] = useState(() => live);
  useEffect(() => {
    if (live !== null) replace(QUEUE_ITEM_PARAM, undefined);
  }, [live, replace]);
  return { asked, live, inQueue: shown.some((entry) => entry.key === asked) };
}

/**
 * A link followed while the drawer is open asks for an item after the first
 * draw. The first request is the initial state. A new one is taken while
 * rendering, as the row that leaves the queue is.
 */
function useLaterRequest(
  asked: string | null,
  live: string | null,
  take: (key: string) => void,
) {
  const [handled, setHandled] = useState(asked);
  if (live === handled) return;
  setHandled(live);
  if (live !== null) take(live);
}

/**
 * What a Home row or link asked the drawer to show that the queue does not
 * hold: a deal that waits, or a task. Both are read only views of the panel.
 */
function unlistedView(
  shown: readonly QueueEntry[],
  data: HomeDeals | undefined,
  viewKey: string | null,
): Readonly<{ viewed?: HomeDealRow; viewedTask?: string }> {
  if (viewKey === null || shown.some((entry) => entry.key === viewKey)) {
    return {};
  }
  if (viewKey.startsWith(TASK_KEY)) {
    return { viewedTask: viewKey.slice(TASK_KEY.length) };
  }
  return { viewed: data?.deals.find((deal) => `deal:${deal.id}` === viewKey) };
}

/**
 * The selected row. A row that leaves the queue hands the selection to the row
 * that took its place, so the next call is already in front of the seller. While
 * the panel is held on a row that left, no other row is selected.
 */
function useSelection(
  shown: readonly QueueEntry[],
  picked: string | null,
  held: boolean,
  setPicked: (key: string) => void,
) {
  const [place, setPlace] = useState(0);
  const found = shown.findIndex((entry) => entry.key === picked);
  if (found >= 0 && found !== place) setPlace(found);
  const gone = found < 0 && held;
  const at =
    found >= 0 ? found : Math.min(picked ? place : 0, shown.length - 1);
  // The row that took a finished one's place keeps the panel, also when the
  // finished one is listed again with another state.
  const next = picked !== null && found < 0 && !held ? shown[at] : undefined;
  if (next) setPicked(next.key);
  // The row in a held row's place is the next one down, not the one after it.
  const beside = useCallback(
    (step: number) => shown[gone && step > 0 ? at : at + step],
    [shown, at, gone],
  );
  return { selected: gone ? undefined : shown[at], beside };
}

/**
 * What a sent mail does to the queue: the panel goes to the row below, or above
 * on the last one. Home may list the finished deal again at once. A deal with
 * another open request keeps the panel, and so does a row the seller moved to
 * before the send was known.
 */
function afterSend(
  panel: PinnedPanel,
  beside: (step: number) => QueueEntry | undefined,
  setPicked: Dispatch<SetStateAction<string | null>>,
) {
  return () => {
    panel.sent();
    const done = panel.mail && panel.pinned?.key;
    const next = beside(1) ?? beside(-1);
    if (!done || !next || (panel.mail?.more_requests ?? 0) > 0) return;
    setPicked((now) => (now === done ? next.key : now));
  };
}

function HomeQueue({
  view,
  onOpenItem,
}: Readonly<{
  view: Exclude<DrawerView, "system">;
  onOpenItem: (item: WorklistItem) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const { data, queue, now } = useQueue();
  const shown = view === "decisions" ? queue.filter(isDecision) : queue;
  const { asked, live, inQueue } = useAskedEntry(shown);
  const [picked, setPicked] = useState<string | null>(inQueue ? asked : null);
  const [viewKey, setViewKey] = useState<string | null>(
    asked !== null && !inQueue ? asked : null,
  );
  const [step, setStep] = useState<"queue" | "detail">(
    asked !== null ? "detail" : "queue",
  );
  const { viewed, viewedTask } = unlistedView(shown, data, viewKey);
  const panel = usePinnedPanel(asked, view);
  const { pinned, leave } = panel;
  // A deal's task is that task's view: a queue row where it is one, else view mode.
  const show = (key: string) => {
    const listed = shown.some((entry) => entry.key === key);
    setViewKey(listed ? null : key);
    if (listed) setPicked(key);
    setStep("detail");
  };
  const showTask = (id: string) => {
    leave();
    show(`${TASK_KEY}${id}`);
  };
  useLaterRequest(asked, live, (key) => {
    panel.leaveDraft();
    show(key);
  });
  const root = useRef<HTMLDivElement>(null);
  const viewing = viewed !== undefined || viewedTask !== undefined;
  const held = viewing ? null : pinned;
  if (held && picked !== held.key) setPicked(held.key);
  const { selected, beside } = useSelection(
    shown,
    picked,
    held !== null,
    setPicked,
  );
  if (!held && !viewing && selected) panel.startDraft(selected);
  // The drawer is drawn: the benchmark reads how long that took from the press.
  useLayoutEffect(() => {
    const frame = requestAnimationFrame(() => markJourney("home:drawer"));
    return () => cancelAnimationFrame(frame);
  }, []);
  // The arrows act only while the drawer is the top dialog. A key pressed in a
  // dialog opened above it (a task, a decision) belongs to that dialog.
  useEffect(() => {
    const move = (event: KeyboardEvent) => {
      const step = arrowStep(event, root.current);
      if (step === 0) return;
      const next = beside(step);
      if (!next) return;
      event.preventDefault();
      leave();
      setViewKey(null);
      setPicked(next.key);
      requestAnimationFrame(() =>
        root.current
          ?.querySelector<HTMLElement>(`[data-key="${CSS.escape(next.key)}"]`)
          ?.focus(),
      );
    };
    document.addEventListener("keydown", move);
    return () => document.removeEventListener("keydown", move);
  }, [beside, leave]);
  useAnnounceOutcome(shown, selected, root);
  // On a phone the queue is hidden while the item shows, and a hidden list
  // forgets its place. Back puts the place and the selected row's focus back.
  const queueTop = useRef(0);
  const queueEl = () => root.current?.querySelector<HTMLElement>(".home-queue");
  const open = (entry: QueueEntry) => {
    queueTop.current = queueEl()?.scrollTop ?? 0;
    if (entry.key !== held?.key) leave();
    setViewKey(null);
    setPicked(entry.key);
    setStep("detail");
  };
  const back = () => {
    leave();
    setStep("queue");
    requestAnimationFrame(() => {
      const list = queueEl();
      if (list) list.scrollTop = queueTop.current;
      list
        ?.querySelector<HTMLElement>('[aria-current="true"]')
        ?.focus({ preventScroll: true });
    });
  };
  return (
    <div
      ref={root}
      className="home-drawer"
      data-step={selected || held || viewing ? step : "detail"}
    >
      <HomeQueueList
        entries={shown}
        selectedKey={viewing ? undefined : (held?.key ?? selected?.key)}
        onPick={open}
        now={now}
      />
      <div className="home-focus">
        <FocusPane
          viewed={viewed}
          viewedTask={viewedTask}
          selected={selected}
          panel={panel}
          held={held}
          onSent={afterSend(panel, beside, setPicked)}
          data={data}
          queue={queue}
          now={now}
          onBack={back}
          onOpenTask={showTask}
          onOpenItem={onOpenItem}
        />
        <HomeOutcomeLog />
        <p className="home-drawer-foot t-caption">
          <span>
            {plural("home.drawer.left", queue.length, {
              count: formatNumber(queue.length, locale),
            })}
          </span>
          <button
            type="button"
            className="link-button"
            onClick={() => {
              leave();
              replaceDial("queue_scope", "mine");
            }}
          >
            {t("home.drawer.fullWorklist")}
          </button>
        </p>
      </div>
    </div>
  );
}

function FocusPane({
  viewed,
  viewedTask,
  selected,
  panel,
  held,
  onSent,
  data,
  queue,
  now,
  onBack,
  onOpenTask,
  onOpenItem,
}: Readonly<{
  panel: PinnedPanel;
  held: Pinned | null;
  onSent: () => void;
  viewed: HomeDealRow | undefined;
  viewedTask: string | undefined;
  onOpenTask: (id: string) => void;
  selected: QueueEntry | undefined;
  data: HomeDeals | undefined;
  queue: readonly QueueEntry[];
  now: number;
  onBack: () => void;
  onOpenItem: (item: WorklistItem) => void;
}>) {
  // Rows passed with the arrow keys ask the model for nothing.
  const mailReady = useSettledValue(held?.key) === held?.key;
  if (viewedTask) {
    return <HomeTaskViewFocus activityId={viewedTask} onBack={onBack} />;
  }
  if (viewed) return <HomeViewFocus row={viewed} onBack={onBack} />;
  return (
    <WorkPane
      selected={selected}
      panel={panel}
      held={held}
      mailReady={mailReady}
      onSent={onSent}
      data={data}
      queue={queue}
      now={now}
      onBack={onBack}
      onOpenTask={onOpenTask}
      onOpenItem={onOpenItem}
    />
  );
}

type WorkProps = Readonly<{
  panel: PinnedPanel;
  onSent: () => void;
  held: Pinned | null;
  onOpenTask: (id: string) => void;
  selected: QueueEntry | undefined;
  data: HomeDeals | undefined;
  queue: readonly QueueEntry[];
  now: number;
  onBack: () => void;
  onOpenItem: (item: WorklistItem) => void;
}>;

/** What a held panel has to say about its row: nothing while the request still stands. */
function settledOf(data: HomeDeals | undefined, held: Pinned | null) {
  if (!held || !data) return undefined;
  const live = liveEntry(data, held.key);
  return live && requestOf(live) === held.request
    ? undefined
    : { pinned: held, live };
}

/** The row to work on: the one the panel is held on, else the selected one. */
function WorkPane({
  selected,
  panel,
  held,
  mailReady,
  onSent,
  data,
  queue,
  now,
  onBack,
  onOpenTask,
  onOpenItem,
}: WorkProps & Readonly<{ mailReady: boolean }>) {
  const live = held ? liveEntry(data, held.key) : undefined;
  const entry = held ? live : selected;
  if (!entry && !held) {
    return (
      <HomeNothingDue
        next={nextCommitment(data, queue, now)}
        answered={data ? everySourceAnswered(data.sections) : false}
      />
    );
  }
  return (
    <HomeFocus
      entry={entry}
      settled={settledOf(data, held)}
      target={held && !panel.mail ? held.target : undefined}
      mail={held && mailReady ? panel.mail : undefined}
      answered={entry !== undefined && panel.isAnswered(entry)}
      onDial={() => {
        if (entry && entry.kind !== "other") panel.startCall(entry);
      }}
      onDone={panel.leave}
      onSent={onSent}
      onBack={onBack}
      onOpenTask={onOpenTask}
      onOpenItem={onOpenItem}
    />
  );
}
