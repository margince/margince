// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { components } from "../../api/schema";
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
      onChange={(next) =>
        replaceDial(WORKLIST_VIEW_PARAM, next === "today" ? undefined : next)
      }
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
  // A deal's task is that task's view: a queue row where it is one, else view mode.
  const showTask = (id: string) => {
    const key = `${TASK_KEY}${id}`;
    if (shown.some((entry) => entry.key === key)) {
      setViewKey(null);
      setPicked(key);
    } else setViewKey(key);
    setStep("detail");
  };
  useLaterRequest(asked, live, (key) => {
    if (shown.some((entry) => entry.key === key)) {
      setViewKey(null);
      setPicked(key);
    } else setViewKey(key);
    setStep("detail");
  });
  const root = useRef<HTMLDivElement>(null);
  // A row that leaves the queue hands the selection to the row that took its
  // place. The next call is then already in front of the seller.
  const [place, setPlace] = useState(0);
  const found = shown.findIndex((entry) => entry.key === picked);
  if (found >= 0 && found !== place) setPlace(found);
  const selected =
    found >= 0
      ? shown[found]
      : shown[Math.min(picked ? place : 0, shown.length - 1)];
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
      const at = shown.findIndex((entry) => entry.key === selected?.key);
      const next = shown[at + step];
      if (!next) return;
      event.preventDefault();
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
  }, [shown, selected]);
  useAnnounceOutcome(shown, selected, root);
  // On a phone the queue is hidden while the item shows, and a hidden list
  // forgets its place. Back puts the place and the selected row's focus back.
  const queueTop = useRef(0);
  const queueEl = () => root.current?.querySelector<HTMLElement>(".home-queue");
  const open = (entry: QueueEntry) => {
    queueTop.current = queueEl()?.scrollTop ?? 0;
    setViewKey(null);
    setPicked(entry.key);
    setStep("detail");
  };
  const back = () => {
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
      data-step={selected || viewed || viewedTask ? step : "detail"}
    >
      <HomeQueueList
        entries={shown}
        selectedKey={viewed || viewedTask ? undefined : selected?.key}
        onPick={open}
        now={now}
      />
      <div className="home-focus">
        <FocusPane
          viewed={viewed}
          viewedTask={viewedTask}
          selected={selected}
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
            onClick={() => replaceDial("queue_scope", "mine")}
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
  data,
  queue,
  now,
  onBack,
  onOpenTask,
  onOpenItem,
}: Readonly<{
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
  if (viewedTask) {
    return <HomeTaskViewFocus activityId={viewedTask} onBack={onBack} />;
  }
  if (viewed) return <HomeViewFocus row={viewed} onBack={onBack} />;
  if (!selected) {
    return (
      <HomeNothingDue
        next={nextCommitment(data, queue, now)}
        answered={data ? everySourceAnswered(data.sections) : false}
      />
    );
  }
  return (
    <HomeFocus
      entry={selected}
      onBack={onBack}
      onOpenTask={onOpenTask}
      onOpenItem={onOpenItem}
    />
  );
}
