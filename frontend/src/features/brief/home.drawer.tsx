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
import {
  QUEUE_TOOL_PARAM,
  type QueueTool,
  queueToolOf,
} from "../../components/homedealaction";
import { RecordTabs } from "../../design-system/recordtabs";
import { SurfaceState } from "../../design-system/surfacestate";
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
import { useAnnounceOutcome } from "./home.outcome.announce";
import { HomeOutcomeLog } from "./home.outcome.receipt";
import { useLeaveCall } from "./home.pinned";
import { type PinnedPanel, usePinnedPanel } from "./home.pinnedpanel";
import { buildQueue, isDecision, type QueueEntry } from "./home.queue";
import { HomeQueueList } from "./home.queuelist";
import { HomeSystem } from "./home.system";
import { FocusPane } from "./home.workpane";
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
  const { data, queue } = useQueue();
  if (view === "system") return <HomeSystem />;
  if (view === "decisions" && data && !queue.some(isDecision)) {
    return <NoDecisions />;
  }
  return <HomeQueue view={view} onOpenItem={onOpenItem} />;
}

/** Read once, then taken off the address, so a reload does not reopen the tool.
 * A waiting deal is shown read only, with no queue row marked. */
function useAskedEntry(shown: readonly QueueEntry[]) {
  const [params] = useUrlParams();
  const { replaceDial: replace } = useAddressWriters();
  const live = params.get(QUEUE_ITEM_PARAM) ?? null;
  const liveTool = queueToolOf(params.get(QUEUE_TOOL_PARAM));
  const [asked] = useState(() => live);
  const [askedTool] = useState(() => liveTool);
  useEffect(() => {
    if (live !== null) replace(QUEUE_ITEM_PARAM, undefined);
    if (liveTool) replace(QUEUE_TOOL_PARAM, undefined);
  }, [live, liveTool, replace]);
  return {
    asked,
    live,
    inQueue: shown.some((entry) => entry.key === asked),
    tool: toolFor(asked, askedTool),
    liveTool,
  };
}

/** The tool asked for one item; it opens on that item's pane alone. */
export type AskedTool = Readonly<{ key: string; tool: QueueTool }>;

const toolFor = (
  key: string | null,
  tool: QueueTool | undefined,
): AskedTool | null => (key !== null && tool ? { key, tool } : null);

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
 * The selected row. When a row leaves the queue, the row that took its place is
 * selected, so the next call is in front of the seller. While the panel is held
 * on a row that left, no other row is selected.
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

/**
 * A request made before the queue was read holds as a view until its row
 * arrives. Once the row is listed it is the selected row, as if picked.
 */
function useArrivedRow(
  shown: readonly QueueEntry[],
  viewKey: string | null,
  setPicked: (key: string) => void,
  setViewKey: (key: string | null) => void,
): boolean {
  const arrived = viewKey !== null && shown.some((e) => e.key === viewKey);
  if (arrived) {
    setPicked(viewKey);
    setViewKey(null);
  }
  return arrived;
}

/** What the drawer shows on its first draw: the asked row picked, or held as a view. */
function firstState(asked: string | null, inQueue: boolean) {
  return {
    picked: inQueue ? asked : null,
    viewKey: asked !== null && !inQueue ? asked : null,
    step: asked !== null ? ("detail" as const) : ("queue" as const),
    extraKey:
      asked !== null && !inQueue && asked.startsWith(DEAL_KEY) ? asked : null,
  };
}

const DEAL_KEY = "deal:";

/** The queue with the opened deal first, when the queue does not list it. */
function withOpenedDeal(
  queue: readonly QueueEntry[],
  data: HomeDeals | undefined,
  today: boolean,
  key: string | null,
): readonly QueueEntry[] {
  if (!today || key === null || queue.some((entry) => entry.key === key)) {
    return queue;
  }
  const deal = data?.deals.find((row) => `${DEAL_KEY}${row.id}` === key);
  if (!deal) return queue;
  return [{ key, kind: "deal", deal, at: deal.due?.at }, ...queue];
}

function NoDecisions() {
  const t = useT();
  return (
    <div className="home-drawer-empty">
      <SurfaceState
        state="empty"
        emptyLabel={t("worklist.clear.decisions")}
        loadingLabel={t("worklist.view.decisions")}
      >
        {null}
      </SurfaceState>
    </div>
  );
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
  const listed = view === "decisions" ? queue.filter(isDecision) : queue;
  const { asked, live, inQueue, tool, liveTool } = useAskedEntry(listed);
  const first = firstState(asked, inQueue);
  // A deal opened from Home that the queue does not list is shown as the
  // first row. It is not queued, so no count or progress figure includes it.
  const [extraKey, setExtraKey] = useState<string | null>(first.extraKey);
  const shown = withOpenedDeal(listed, data, view === "today", extraKey);
  const [picked, setPicked] = useState<string | null>(first.picked);
  const [viewKey, setViewKey] = useState<string | null>(first.viewKey);
  const [step, setStep] = useState<"queue" | "detail">(first.step);
  const [asking, setAsking] = useState<AskedTool | null>(tool);
  const arrived = useArrivedRow(shown, viewKey, setPicked, setViewKey);
  const { viewed, viewedTask } = unlistedView(
    shown,
    data,
    arrived ? null : viewKey,
  );
  const panel = usePinnedPanel(asked, view);
  const { pinned, leave } = panel;
  // A deal's task is that task's view: a queue row where it is one, else view mode.
  const show = (key: string) => {
    const inList = listed.some((entry) => entry.key === key);
    setExtraKey(!inList && key.startsWith(DEAL_KEY) ? key : null);
    setViewKey(inList ? null : key);
    if (inList) setPicked(key);
    setStep("detail");
  };
  const showTask = (id: string) => {
    leave();
    setAsking(null);
    show(`${TASK_KEY}${id}`);
  };
  useLaterRequest(asked, live, (key) => {
    panel.leaveDraft();
    setAsking(toolFor(key, liveTool));
    show(key);
  });
  const root = useRef<HTMLDivElement>(null);
  const viewing = viewed !== undefined || viewedTask !== undefined;
  const held = viewing ? null : pinned;
  if (held && picked !== held.key) setPicked(held.key);
  // The asked row is the selection in the render it arrives in. While an asked
  // item cannot be shown yet, no row is selected. That stops a draft starting
  // for the first row in its place.
  const waiting = viewKey !== null && !arrived && !viewing;
  const { selected: chosen, beside } = useSelection(
    shown,
    arrived ? viewKey : picked,
    held !== null,
    setPicked,
  );
  const selected = waiting ? undefined : chosen;
  if (!held && !viewing && selected) panel.startDraft(selected);
  // The drawer is drawn: the benchmark reads how long that took from the press.
  useLayoutEffect(() => {
    const frame = requestAnimationFrame(() => markJourney("home:drawer"));
    return () => cancelAnimationFrame(frame);
  }, []);
  // The arrows act only while the drawer is the top dialog. A key pressed in a
  // dialog opened above it (a task, a decision) belongs to that dialog. The
  // listener is swapped before paint, so a key acts on the queue as drawn.
  useLayoutEffect(() => {
    const move = (event: KeyboardEvent) => {
      const step = arrowStep(event, root.current);
      if (step === 0) return;
      const next = beside(step);
      if (!next) return;
      event.preventDefault();
      leave();
      setAsking(null);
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
    setAsking(null);
    setViewKey(null);
    setPicked(entry.key);
    setStep("detail");
  };
  const back = () => {
    leave();
    setAsking(null);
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
          tool={asking}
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
