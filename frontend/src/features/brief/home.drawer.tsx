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
import { Button } from "../../design-system/atoms";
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
import { useDailyEdition } from "./daily.edition";
import { dailyFront } from "./daily.model";
import { useAnnounceOutcome } from "./home.outcome.announce";
import { HomeOutcomeLog } from "./home.outcome.receipt";
import { useLeaveCall } from "./home.pinned";
import { type PinnedPanel, usePinnedPanel } from "./home.pinnedpanel";
import { buildQueue, isDecision, type QueueEntry } from "./home.queue";
import { HomeQueueList } from "./home.queuelist";
import { HomeSystem } from "./home.system";
import { FocusPane } from "./home.workpane";
import "./home.drawer.css";

export type DrawerView =
  | "focus"
  | "today"
  | "deals"
  | "leads"
  | "decisions"
  | "system";

const VIEWS: readonly DrawerView[] = [
  "focus",
  "today",
  "deals",
  "leads",
  "decisions",
  "system",
];

/** The tabs only the Daily edition's drawer has. */
const DAILY_VIEWS: ReadonlySet<DrawerView> = new Set([
  "focus",
  "deals",
  "leads",
]);

/** The tab the address names; anything else is Today. */
export function drawerViewOf(params: ReadonlyMap<string, string>): DrawerView {
  const asked = params.get(WORKLIST_VIEW_PARAM);
  if (params.get("filter") === "system") return "system";
  return VIEWS.find((view) => view === asked) ?? "today";
}

/** The tab drawn: a Daily tab is Today in the classic drawer. */
export function useShownView(view: DrawerView): DrawerView {
  const daily = useDailyEdition();
  return !daily && DAILY_VIEWS.has(view) ? "today" : view;
}

/** The rows a tab lists, from the one queue. */
function rowsOf(
  view: Exclude<DrawerView, "system">,
  queue: readonly QueueEntry[],
  data: HomeDeals | undefined,
): readonly QueueEntry[] {
  switch (view) {
    case "focus": {
      const round = new Set(dailyFront(data, queue).round);
      return queue.filter((entry) => round.has(entry.key));
    }
    case "deals":
      return queue.filter((entry) => entry.kind === "deal");
    case "leads":
      return queue.filter((entry) => entry.kind === "lead");
    case "decisions":
      return queue.filter(isDecision);
    default:
      return queue;
  }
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
  // A cache patch moves dataUpdatedAt, so the age comes from the server's own read time.
  const staleSince =
    query.isRefetchError && data ? Date.parse(data.as_of) : undefined;
  return { data, queue, now, pending: query.isPending, staleSince };
}

/** Today, Decisions and System, each with how many it holds. */
export function HomeDrawerTabs() {
  const t = useT();
  const [params] = useUrlParams();
  const { data, queue } = useQueue();
  const daily = useDailyEdition();
  const view = useShownView(drawerViewOf(params));
  const leaveCall = useLeaveCall();
  const issues = data?.system.issues.length ?? 0;
  // A System read that did not answer in full keeps its tab, so it is not
  // taken for a clear one.
  const system = issues > 0 || (data && data.system.state.state !== "loaded");
  const lists: readonly DrawerView[] = daily
    ? ["focus", "today", "deals", "leads", "decisions"]
    : ["today", "decisions"];
  const options = system ? [...lists, "system" as const] : lists;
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
        focus: t("daily.drawer.focus"),
        today: t("worklist.view.today"),
        deals: t("daily.drawer.deals"),
        leads: t("daily.drawer.leads"),
        decisions: t("worklist.view.decisions"),
        system: t("worklist.view.system"),
      }}
      counts={{
        focus: rowsOf("focus", queue, data).length,
        today: queue.length,
        deals: rowsOf("deals", queue, data).length,
        leads: rowsOf("leads", queue, data).length,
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
}: Readonly<{
  view: DrawerView;
}>) {
  const shown = useShownView(view);
  if (shown === "system") return <HomeSystem />;
  return <HomeQueue view={shown} />;
}

/**
 * The entry a Home row that opened the drawer named in the address. It is read
 * once and then taken off the address. It is a row of the queue (selected, on
 * the item's step) or a deal that waits (shown separately, no queue row marked).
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
 * hold: a deal that waits, or a task.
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
  };
}

/** The Daily drawer's draft starts on the reader's press, for the row it shows. */
function startOn(
  daily: boolean,
  panel: ReturnType<typeof usePinnedPanel>,
  selected: QueueEntry | undefined,
) {
  if (!daily) return undefined;
  return (generate: boolean) => {
    if (selected) panel.startDraft(selected, generate);
  };
}

/** Skip leaves the row as it is and moves on; nothing is marked done. */
function DrawerSkip({
  shown,
  next,
  onSkip,
}: Readonly<{
  shown: boolean;
  next: QueueEntry | undefined;
  onSkip: (next: QueueEntry) => void;
}>) {
  const t = useT();
  if (!shown) return null;
  return (
    <div className="home-drawer-skip">
      <Button
        variant="ghost"
        disabled={!next}
        onClick={() => next && onSkip(next)}
      >
        {t("daily.drawer.skip")}
      </Button>
      <span className="t-caption">{t("daily.drawer.keys")}</span>
    </div>
  );
}

function HomeQueue({
  view,
}: Readonly<{
  view: Exclude<DrawerView, "system">;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const { data, queue, now, staleSince } = useQueue();
  const daily = useDailyEdition();
  const shown = rowsOf(view, queue, data);
  const { asked, live, inQueue } = useAskedEntry(shown);
  const first = firstState(asked, inQueue);
  const [picked, setPicked] = useState<string | null>(first.picked);
  const [viewKey, setViewKey] = useState<string | null>(first.viewKey);
  const [step, setStep] = useState<"queue" | "detail">(first.step);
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
    const inList = shown.some((entry) => entry.key === key);
    setViewKey(inList ? null : key);
    if (inList) setPicked(key);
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
  // The asked row is the selection in the render it arrives in. While an asked
  // item cannot be shown yet, no row is selected. That stops a draft starting
  // for the first row in its place.
  const asking = viewKey !== null && !arrived && !viewing;
  const { selected: chosen, beside } = useSelection(
    shown,
    arrived ? viewKey : picked,
    held !== null,
    setPicked,
  );
  const selected = asking ? undefined : chosen;
  // The Daily drawer drafts only on the reader's own press, never on a row
  // being chosen, so no model request runs for a row merely passed.
  if (!daily && !held && !viewing && selected) panel.startDraft(selected);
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
      const next = viewed ? selected : beside(step);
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
  }, [beside, leave, selected, viewed]);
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
    setViewKey(null);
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
          staleSince={staleSince}
          queue={queue}
          now={now}
          onBack={back}
          onOpenTask={showTask}
          onStartDraft={startOn(daily, panel, selected)}
        />
        <HomeOutcomeLog />
        <DrawerSkip
          shown={daily && selected !== undefined}
          next={beside(1)}
          onSkip={(next) => {
            leave();
            setViewKey(null);
            setPicked(next.key);
          }}
        />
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
