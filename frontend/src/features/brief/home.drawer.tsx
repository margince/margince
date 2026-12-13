// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { components } from "../../api/schema";
import { RecordTabs } from "../../design-system/recordtabs";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { useHomeDeals } from "../../lib/homedeals";
import { markJourney } from "../../lib/journeymarks";
import { TASK_PARAM } from "../../lib/taskreminders";
import { replaceDial, useUrlParams } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { WORKLIST_VIEW_PARAM } from "../../lib/worklistrouting";
import { HomeFocus, HomeNothingDue } from "./home.focus";
import { everySourceAnswered } from "./home.model";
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
  const [picked, setPicked] = useState<string | null>(null);
  const [step, setStep] = useState<"queue" | "detail">("queue");
  const root = useRef<HTMLDivElement>(null);
  // A row that changes state and leaves the queue hands the selection to the
  // row that took its place, so the next call is already in front of the seller.
  const place = useRef(0);
  const found = shown.findIndex((entry) => entry.key === picked);
  const selected =
    found >= 0
      ? shown[found]
      : shown[Math.min(picked ? place.current : 0, shown.length - 1)];
  useEffect(() => {
    place.current = Math.max(
      0,
      shown.findIndex((e) => e.key === selected?.key),
    );
  }, [shown, selected]);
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
      const at = shown.findIndex((entry) => entry.key === selected?.key);
      const next = shown[at + step];
      if (!next) return;
      event.preventDefault();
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
  const open = (entry: QueueEntry) => {
    setPicked(entry.key);
    setStep("detail");
  };
  return (
    <div
      ref={root}
      className="home-drawer"
      data-step={selected ? step : "detail"}
    >
      <HomeQueueList
        entries={shown}
        selectedKey={selected?.key}
        onPick={open}
        now={now}
      />
      <div className="home-focus">
        {selected ? (
          <HomeFocus
            entry={selected}
            onBack={() => setStep("queue")}
            onOpenTask={(id) => replaceDial(TASK_PARAM, id)}
            onOpenItem={onOpenItem}
          />
        ) : (
          <HomeNothingDue
            next={nextCommitment(data, queue, now)}
            answered={data ? everySourceAnswered(data.sections) : false}
          />
        )}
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
