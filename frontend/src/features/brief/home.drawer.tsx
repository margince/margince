// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type RefObject,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
} from "react";
import { Button } from "../../design-system/atoms";
import { RecordTabs } from "../../design-system/recordtabs";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { markJourney } from "../../lib/journeymarks";
import { replaceDial, useUrlParams } from "../../lib/urlstate";
import { WORKLIST_VIEW_PARAM } from "../../lib/worklistrouting";
import { DailyEmptyTab, DailyLeftPane, DailyRoundHead } from "./daily.drawer";
import { beginRound, type Round } from "./daily.round";
import {
  type DrawerPlace,
  TASK_KEY,
  useDrawerPlace,
  useKeepRow,
} from "./home.drawerplace";
import {
  type DrawerRead,
  type DrawerView,
  type ListView,
  rowsOf,
  useDrawerRead,
} from "./home.drawerread";
import { useAnnounceOutcome } from "./home.outcome.announce";
import { HomeOutcomeLog } from "./home.outcome.receipt";
import { useLeaveCall } from "./home.pinned";
import type { PinnedPanel } from "./home.pinnedpanel";
import type { QueueEntry } from "./home.queue";
import { HomeQueueList } from "./home.queuelist";
import { HomeSystem } from "./home.system";
import { FocusPane } from "./home.workpane";
import "./home.drawer.css";

export type { DrawerView } from "./home.drawerread";

const LISTS: readonly ListView[] = [
  "focus",
  "today",
  "deals",
  "leads",
  "decisions",
  "waiting",
];

const VIEWS: readonly DrawerView[] = [...LISTS, "system"];

/** The tab the address names, reading an older filter as its tab; anything else is Today. */
export function drawerViewOf(params: ReadonlyMap<string, string>): DrawerView {
  const asked = params.get(WORKLIST_VIEW_PARAM);
  const filter = params.get("filter");
  if (filter === "system" || filter === "decisions") return filter;
  return VIEWS.find((view) => view === asked) ?? "today";
}

/** Focus, Today, Deals, Leads, Decisions, Waiting and System, each with how many it holds. */
export function HomeDrawerTabs() {
  const t = useT();
  const [params] = useUrlParams();
  const read = useDrawerRead();
  const { data } = read;
  const view = drawerViewOf(params);
  const leaveCall = useLeaveCall();
  const issues = data?.system.issues.length ?? 0;
  // A System read that did not answer in full keeps its tab, so it is not
  // taken for a clear one.
  const system = issues > 0 || (data && data.system.state.state !== "loaded");
  const options = system ? [...LISTS, "system" as const] : LISTS;
  const count = (list: ListView) => rowsOf(list, read).length;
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
        waiting: t("daily.drawer.waiting"),
        system: t("worklist.view.system"),
      }}
      counts={{
        focus: count("focus"),
        today: count("today"),
        deals: count("deals"),
        leads: count("leads"),
        decisions: count("decisions"),
        waiting: count("waiting"),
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
}: Readonly<{
  view: DrawerView;
}>) {
  const [params] = useUrlParams();
  if (view === "system") return <HomeSystem />;
  // The list is the tab the tabs mark, so the two never disagree.
  const listed = drawerViewOf(params);
  return <HomeQueue view={listed === "system" ? "today" : listed} />;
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
  setPicked: DrawerPlace["setPicked"],
) {
  return () => {
    panel.sent();
    const done = panel.mail && panel.pinned?.key;
    const next = beside(1) ?? beside(-1);
    if (!done || !next || (panel.mail?.more_requests ?? 0) > 0) return;
    setPicked((now) => (now === done ? next.key : now));
  };
}

/** A draft starts on the reader's press, for the row the panel shows. */
function startOn(panel: PinnedPanel, selected: QueueEntry | undefined) {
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

type DailyShows = "missing" | "left" | "empty" | undefined;

/** What the Daily drawer's panel says instead of a row, if anything. */
function dailyPanelOf({
  missing,
  left,
  empty,
  view,
  today,
}: Readonly<{
  missing: boolean;
  left: boolean;
  empty: boolean;
  view: ListView;
  /** How many rows Today lists. */
  today: number;
}>): DailyShows {
  if (missing) return "missing";
  if (left) return "left";
  // An empty tab beside an empty Today is the clear day the shared panel says.
  return empty && view !== "today" && today > 0 ? "empty" : undefined;
}

function DailyPanel({
  show,
  view,
  gone,
  next,
  round,
  nextRound,
  today,
  onPick,
  onBack,
  onStartRound,
}: Readonly<{
  show: DailyShows;
  view: ListView;
  gone: QueueEntry | undefined;
  next: QueueEntry | undefined;
  round: Round;
  nextRound: number;
  today: number;
  onPick: (entry: QueueEntry) => void;
  onBack: () => void;
  onStartRound: () => void;
}>) {
  if (show === "missing" || show === "left") {
    return (
      <DailyLeftPane entry={gone} next={next} onNext={onPick} onBack={onBack} />
    );
  }
  if (show !== "empty" || view === "today") return null;
  return (
    <DailyEmptyTab
      view={view}
      round={round}
      nextRound={nextRound}
      today={today}
      onStartRound={onStartRound}
      onToday={() => replaceDial(WORKLIST_VIEW_PARAM, undefined)}
    />
  );
}

/** Opening Focus begins its round from the day's proposal, once. */
function useBeginRound(
  on: boolean,
  round: Round,
  proposal: readonly string[],
  day: string,
) {
  const begin = on && !round.begun && proposal.length > 0;
  useEffect(() => {
    if (begin) beginRound(day, proposal);
  }, [begin, day, proposal]);
}

/** The drawer is drawn: the benchmark reads how long that took from the press. */
function useDrawnMark() {
  useLayoutEffect(() => {
    const frame = requestAnimationFrame(() => markJourney("home:drawer"));
    return () => cancelAnimationFrame(frame);
  }, []);
}

/**
 * The arrows act only while the drawer is the top dialog. A key pressed in a
 * dialog opened above it (a task, a decision) belongs to that dialog. The
 * listener is swapped before paint, so a key acts on the queue as drawn.
 */
function useArrowKeys(
  root: RefObject<HTMLElement | null>,
  place: DrawerPlace,
  go: (key: string) => void,
) {
  const { beside, selected, viewed } = place;
  useLayoutEffect(() => {
    const move = (event: KeyboardEvent) => {
      const step = arrowStep(event, root.current);
      const next = step === 0 ? undefined : viewed ? selected : beside(step);
      if (!next) return;
      event.preventDefault();
      go(next.key);
      requestAnimationFrame(() =>
        root.current
          ?.querySelector<HTMLElement>(`[data-key="${CSS.escape(next.key)}"]`)
          ?.focus(),
      );
    };
    document.addEventListener("keydown", move);
    return () => document.removeEventListener("keydown", move);
  }, [root, beside, selected, viewed, go]);
}

/**
 * On a phone the list and the item are two steps, and a hidden list forgets
 * its place. Back puts the place and the selected row's focus back.
 */
function usePhoneSteps(
  root: RefObject<HTMLElement | null>,
  place: DrawerPlace,
) {
  const { panel, held, setPicked, setViewKey, setStep } = place;
  const queueTop = useRef(0);
  const queueEl = () => root.current?.querySelector<HTMLElement>(".home-queue");
  const open = (entry: QueueEntry) => {
    queueTop.current = queueEl()?.scrollTop ?? 0;
    if (entry.key !== held?.key) panel.leave();
    setViewKey(null);
    setPicked(entry.key);
    setStep("detail");
  };
  const back = () => {
    panel.leave();
    setViewKey(null);
    // A row that left is let go, so the list says what it holds now.
    if (place.left) setPicked(null);
    setStep("queue");
    requestAnimationFrame(() => {
      const list = queueEl();
      if (list) list.scrollTop = queueTop.current;
      list
        ?.querySelector<HTMLElement>('[aria-current="true"]')
        ?.focus({ preventScroll: true });
    });
  };
  return { open, back };
}

/** A listed deal the day's queue leaves out, such as one in Waiting: Home's view of it, with no mail to start. */
function outsideDeal(
  selected: QueueEntry | undefined,
  queue: readonly QueueEntry[],
) {
  if (selected?.kind !== "deal") return undefined;
  return queue.some((entry) => entry.key === selected.key)
    ? undefined
    : selected.deal;
}

/** The panel beside the list: the selected row, or what the tab says in its place. */
function QueuePanel({
  view,
  read,
  shown,
  place,
  shows,
  onPick,
  onBack,
}: Readonly<{
  view: ListView;
  read: DrawerRead;
  shown: readonly QueueEntry[];
  place: DrawerPlace;
  shows: DailyShows;
  onPick: (entry: QueueEntry) => void;
  onBack: () => void;
}>) {
  const { data, queue, now, staleSince, round, proposal, day } = read;
  const { panel, held, selected, beside, missing } = place;
  const showTask = (id: string) => {
    panel.leave();
    place.show(`${TASK_KEY}${id}`);
  };
  return (
    <FocusPane
      instead={
        shows ? (
          <DailyPanel
            show={shows}
            view={view}
            gone={missing ? undefined : place.lastShown}
            next={missing ? shown[0] : (beside(1) ?? beside(-1))}
            round={round}
            nextRound={proposal.length}
            today={queue.length}
            onPick={onPick}
            onBack={onBack}
            onStartRound={() => beginRound(day, proposal)}
          />
        ) : undefined
      }
      viewed={place.viewed ?? outsideDeal(selected, queue)}
      viewedTask={place.viewedTask}
      selected={selected}
      panel={panel}
      held={held}
      onSent={afterSend(panel, beside, place.setPicked)}
      data={data}
      staleSince={staleSince}
      queue={queue}
      now={now}
      onBack={onBack}
      onOpenTask={showTask}
      onStartDraft={startOn(panel, selected)}
    />
  );
}

/** How many items remain today, and the way to the whole Worklist. */
function DrawerFoot({
  count,
  onLeave,
}: Readonly<{ count: number; onLeave: () => void }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <p className="home-drawer-foot t-caption">
      <span>
        {plural("home.drawer.left", count, {
          count: formatNumber(count, locale),
        })}
      </span>
      <button
        type="button"
        className="link-button"
        onClick={() => {
          onLeave();
          replaceDial("queue_scope", "mine");
        }}
      >
        {t("home.drawer.fullWorklist")}
      </button>
    </p>
  );
}

function HomeQueue({ view }: Readonly<{ view: ListView }>) {
  const read = useDrawerRead();
  const { queue, waiting, round, proposal, day } = read;
  const shown = rowsOf(view, read);
  const known = useMemo(() => [...queue, ...waiting], [queue, waiting]);
  const place = useDrawerPlace(view, shown, known, read.data);
  const { panel, held, selected, viewing, setPicked, setViewKey } = place;
  const root = useRef<HTMLDivElement>(null);
  useBeginRound(view === "focus", round, proposal, day);
  useDrawnMark();
  const go = (key: string) => {
    panel.leave();
    setViewKey(null);
    setPicked(key);
  };
  useArrowKeys(root, place, go);
  useAnnounceOutcome(shown, selected, root);
  useKeepRow(view, viewing ? undefined : selected?.key);
  const { open, back } = usePhoneSteps(root, place);
  const shows = dailyPanelOf({
    missing: place.missing,
    left: place.left,
    empty: !selected && !held && !viewing && !place.asking && !shown.length,
    view,
    today: queue.length,
  });
  const gone = shows === "missing" || shows === "left";
  return (
    <div
      ref={root}
      className="home-drawer"
      data-step={selected || held || viewing || gone ? place.step : "detail"}
    >
      <HomeQueueList
        head={
          view === "focus" && shown.length > 0 ? (
            <DailyRoundHead round={round} />
          ) : undefined
        }
        entries={shown}
        selectedKey={viewing ? undefined : (held?.key ?? selected?.key)}
        onPick={open}
        lane={`home-drawer:${view}`}
      />
      <div className="home-focus">
        <QueuePanel
          view={view}
          read={read}
          shown={shown}
          place={place}
          shows={shows}
          onPick={open}
          onBack={back}
        />
        <HomeOutcomeLog />
        <DrawerSkip
          shown={selected !== undefined}
          next={place.beside(1)}
          onSkip={(next) => go(next.key)}
        />
        <DrawerFoot count={queue.length} onLeave={panel.leave} />
      </div>
    </div>
  );
}
