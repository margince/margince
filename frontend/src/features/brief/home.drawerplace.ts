// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type QueryClient, useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useState } from "react";
import {
  type HomeDealRow,
  type HomeDeals,
  visibleLeads,
} from "../../lib/homedeals";
import { useAddressWriters, useUrlParams } from "../../lib/urlstate";
import {
  QUEUE_ITEM_PARAM,
  WORKLIST_VIEW_PARAM,
} from "../../lib/worklistrouting";
import type { ListView } from "./home.drawerread";
import { useLoggedOutcomes } from "./home.outcomelog";
import { liveEntry } from "./home.pinned";
import { usePinnedPanel } from "./home.pinnedpanel";
import {
  isDecision,
  isSeparateDealTask,
  namesEntry,
  type QueueEntry,
} from "./home.queue";

export const TASK_KEY = "task:";

const holds = (rows: readonly QueueEntry[], key: string | null) =>
  key !== null && rows.some((entry) => namesEntry(entry, key));

// The row each tab last showed. Kept with the query client that read the rows,
// so it lasts as long as the page load and a new session starts with none.
const keptRows = new WeakMap<QueryClient, Map<ListView, string>>();

/** The row this tab showed when the drawer last closed, while the tab still lists it. */
function useKeptRow(view: ListView, shown: readonly QueueEntry[]) {
  const client = useQueryClient();
  const kept = keptRows.get(client)?.get(view) ?? null;
  return holds(shown, kept) ? kept : null;
}

/** Remembers the row a tab shows, so reopening the drawer returns to it. */
export function useKeepRow(view: ListView, key: string | undefined) {
  const client = useQueryClient();
  useEffect(() => {
    if (key === undefined) return;
    const rows = keptRows.get(client) ?? new Map<ListView, string>();
    rows.set(view, key);
    keptRows.set(client, rows);
  }, [client, view, key]);
}

/**
 * The entry a Home row that opened the drawer named in the address. It is read
 * once and then taken off the address.
 */
function useAskedEntry() {
  const [params] = useUrlParams();
  const { replaceDial: replace } = useAddressWriters();
  const live = params.get(QUEUE_ITEM_PARAM) ?? null;
  const [asked] = useState(() => live);
  useEffect(() => {
    if (live !== null) replace(QUEUE_ITEM_PARAM, undefined);
  }, [live, replace]);
  return { asked, live };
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

/** What the drawer shows on its first draw: the asked row, else the row kept from the last visit. */
function firstState(
  asked: string | null,
  shown: readonly QueueEntry[],
  kept: string | null,
) {
  if (asked === null) {
    return { picked: kept, viewKey: null, step: "queue" as const };
  }
  const listed = holds(shown, asked);
  return {
    picked: listed ? asked : null,
    viewKey: listed ? null : asked,
    step: "detail" as const,
  };
}

/** The tab that lists an entry the open tab does not: its kind's own list, else Today. */
function listOf(entry: QueueEntry): ListView {
  if (isSeparateDealTask(entry)) return "today";
  if (entry.kind === "lead") return "leads";
  if (entry.kind === "deal") {
    return entry.reviewAction !== "check" && entry.deal.state === "waiting"
      ? "waiting"
      : "deals";
  }
  return isDecision(entry) ? "decisions" : "today";
}

/**
 * An asked item resolved against what the drawer lists. One the open tab does
 * not list opens the tab that does. One no tab holds, and no view shows, is
 * gone: the panel says so and selects no other.
 */
function useAskedTab(
  view: ListView,
  shown: readonly QueueEntry[],
  known: readonly QueueEntry[],
  data: HomeDeals | undefined,
  viewKey: string | null,
) {
  const { replaceDial } = useAddressWriters();
  const listed = holds(shown, viewKey);
  const elsewhere = listed
    ? undefined
    : known.find((entry) => namesEntry(entry, viewKey));
  const target = elsewhere ? listOf(elsewhere) : undefined;
  useEffect(() => {
    if (target && target !== view) {
      replaceDial(WORKLIST_VIEW_PARAM, target === "today" ? undefined : target);
    }
  }, [target, view, replaceDial]);
  const viewable =
    viewKey === null ||
    viewKey.startsWith(TASK_KEY) ||
    data?.deals.some((deal) => `deal:${deal.id}` === viewKey) === true;
  const missing =
    data !== undefined && !listed && elsewhere === undefined && !viewable;
  return { elsewhere: elsewhere !== undefined, missing };
}

/**
 * What a Home row or link asked the drawer to show that no tab lists: a deal
 * outside the reader's work, or a task.
 */
function unlistedView(
  data: HomeDeals | undefined,
  viewKey: string | null,
): Readonly<{ viewed?: HomeDealRow; viewedTask?: string }> {
  if (viewKey === null) return {};
  if (viewKey.startsWith(TASK_KEY)) {
    return { viewedTask: viewKey.slice(TASK_KEY.length) };
  }
  return { viewed: data?.deals.find((deal) => `deal:${deal.id}` === viewKey) };
}

/**
 * The asked, kept and picked row of one tab, and the view of an item no tab
 * lists. A row picked on another tab gives way to this tab's kept row.
 */
function useRequestedRow(
  view: ListView,
  shown: readonly QueueEntry[],
  known: readonly QueueEntry[],
  data: HomeDeals | undefined,
) {
  const kept = useKeptRow(view, shown);
  const { asked, live } = useAskedEntry();
  const [first] = useState(() => firstState(asked, shown, kept));
  const [picked, setPicked] = useState<string | null>(first.picked);
  const [viewKey, setViewKey] = useState<string | null>(first.viewKey);
  const [step, setStep] = useState<"queue" | "detail">(first.step);
  // A request made before the queue was read holds as a view until its row arrives.
  const arrived = holds(shown, viewKey);
  if (arrived) {
    setPicked(viewKey);
    setViewKey(null);
  }
  const resolved = useAskedTab(view, shown, known, data, viewKey);
  const unlisted = arrived || resolved.elsewhere || resolved.missing;
  const { viewed, viewedTask } = unlistedView(data, unlisted ? null : viewKey);
  return {
    asked,
    live,
    kept,
    picked: arrived ? viewKey : picked,
    setPicked,
    viewKey,
    setViewKey,
    step,
    setStep,
    arrived,
    missing: resolved.missing,
    viewed,
    viewedTask,
  };
}

/**
 * The selected row. A row that leaves the queue is never replaced by another
 * on its own: the panel says it left, and the reader moves on. A row the
 * reader settled here gives way to the next one down. While the panel is held
 * on a row that left, no other row is selected either.
 */
function useSelection(
  shown: readonly QueueEntry[],
  picked: string | null,
  held: boolean,
) {
  const settled = useLoggedOutcomes();
  const [place, setPlace] = useState(0);
  const found = shown.findIndex((entry) => namesEntry(entry, picked));
  if (found >= 0 && found !== place) setPlace(found);
  const mine = settled.some(
    (entry) => `${entry.item_kind}:${entry.item_id}` === picked,
  );
  const gone = found < 0 && picked !== null && !mine;
  const at =
    found >= 0 ? found : Math.min(picked ? place : 0, shown.length - 1);
  // The row in a gone row's place is the next one down, not the one after it.
  const beside = useCallback(
    (step: number) => shown[gone && step > 0 ? at : at + step],
    [shown, at, gone],
  );
  return {
    selected: gone ? undefined : shown[at],
    beside,
    left: gone && !held,
  };
}

// The displayed item can be outside the active list or held open for a call or draft.

function useReadablePanel(
  asked: string | null,
  view: ListView,
  data: HomeDeals | undefined,
) {
  const current = usePinnedPanel(asked, view);
  const lost =
    !!current.pinned &&
    !!data &&
    !liveEntry(data, current.pinned.key) &&
    !visibleLeads(data).some(
      (lead) => current.pinned?.key === `lead:${lead.id}`,
    );
  const { leave } = current;
  useEffect(() => {
    if (lost) leave();
  }, [lost, leave]);
  return lost ? { ...current, pinned: null, mail: undefined } : current;
}

export function useDrawerPlace(
  view: ListView,
  shown: readonly QueueEntry[],
  known: readonly QueueEntry[],
  data: HomeDeals | undefined,
) {
  const request = useRequestedRow(view, shown, known, data);
  const { setPicked, setViewKey, setStep } = request;
  const panel = useReadablePanel(request.asked, view, data);
  // A task, or a deal outside the lists, is shown as a view, not as a row.
  const show = (key: string) => {
    const listed = holds(shown, key);
    setViewKey(listed ? null : key);
    if (listed) setPicked(key);
    setStep("detail");
  };
  useLaterRequest(request.asked, request.live, (key) => {
    panel.leaveDraft();
    show(key);
  });
  const viewing =
    request.viewed !== undefined || request.viewedTask !== undefined;
  const held = viewing ? null : panel.pinned;
  if (held && request.picked !== held.key) setPicked(held.key);
  // A row another tab now lists gives way to this tab's kept row, unless the
  // panel is held on it.
  const moved =
    request.picked !== null &&
    !holds(shown, request.picked) &&
    holds(known, request.picked);
  if (!held && moved) setPicked(request.kept);
  // While an asked item cannot be shown yet, no row is selected. That stops a
  // draft starting for the first row in its place.
  const asking = request.viewKey !== null && !request.arrived && !viewing;
  const choice = useSelection(shown, request.picked, held !== null);
  const selected = asking ? undefined : choice.selected;
  // The last row shown, so a row that left can still be named.
  const [lastShown, setLastShown] = useState<QueueEntry | undefined>(selected);
  if (selected && selected !== lastShown) setLastShown(selected);
  return {
    ...request,
    panel,
    held,
    show,
    viewing,
    asking,
    selected,
    beside: choice.beside,
    left: choice.left,
    lastShown:
      lastShown &&
      (holds(known, lastShown.key) || liveEntry(data, lastShown.key))
        ? lastShown
        : undefined,
  };
}

export type DrawerPlace = ReturnType<typeof useDrawerPlace>;
