// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// How a tab of the drawer files its rows. The groups, read top to bottom, are
// the one order the arrow keys, Skip and "what comes next" follow.

import type { MessageKey } from "../../i18n/en";
import { displayState } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { WORK_KIND_LABEL, WORK_KINDS, workKind } from "../../lib/workkind";
import { isNewMessage } from "../../lib/workrow";
import type { ListView } from "./home.drawerread";
import type { QueueEntry } from "./home.queue";

/** Rows under one heading. A tab that is one plain list has no heading. */
export type QueueGroup = Readonly<{
  key: string;
  label?: MessageKey;
  rows: readonly QueueEntry[];
}>;

/** The group that holds the row Home's lead card names, alone. */
export const START_GROUP = "start";

/** What the reader waits on or has to move, in the order Deals and Waiting list it. */
const STANDINGS = [
  "act_now",
  "message",
  "review",
  "suggested",
  "scheduled",
  "follow",
  "waiting",
  "quiet",
] as const;

type Standing = (typeof STANDINGS)[number];

const STANDING_LABEL: Readonly<Record<Standing, MessageKey>> = {
  act_now: "home.state.act_now",
  message: "daily.drawer.group.message",
  review: "home.state.review",
  suggested: "daily.drawer.group.suggested",
  scheduled: "home.state.scheduled",
  follow: WORK_KIND_LABEL.follow,
  waiting: "home.state.waiting",
  quiet: "daily.drawer.group.quiet",
};

const LEAD_KINDS = ["reply", "leads"] as const;

function dealStanding(deal: HomeDealRow): Standing {
  if (deal.pause_ends_at) return "waiting";
  const state = displayState(deal);
  switch (state) {
    case "act_now":
    case "suggested":
    case "scheduled":
      return state;
    case "review":
      return isNewMessage(deal) ? "message" : "review";
    case "waiting":
      return deal.due ? "waiting" : "quiet";
    default:
      return newerState(state);
  }
}

// A newer server can send a state this build does not know; tsc cannot.
const newerState = (_state: never): Standing => "review";

function standingOf(entry: QueueEntry): Standing {
  if (entry.kind !== "deal") return "follow";
  return entry.reviewAction === "check" ? "review" : dealStanding(entry.deal);
}

function grouped<Key extends string>(
  rows: readonly QueueEntry[],
  order: readonly Key[],
  keyOf: (entry: QueueEntry) => Key,
  label: Readonly<Record<Key, MessageKey>>,
): QueueGroup[] {
  return order.flatMap((key) => {
    const own = rows.filter((entry) => keyOf(entry) === key);
    return own.length > 0 ? [{ key, label: label[key], rows: own }] : [];
  });
}

/** The group of the tab's first row comes first, so that row still leads the tab. */
function ledByFirst(
  groups: readonly QueueGroup[],
  first: QueueEntry | undefined,
): QueueGroup[] {
  const leads = (group: QueueGroup) => group.rows[0] === first;
  return [...groups.filter(leads), ...groups.filter((group) => !leads(group))];
}

/** Today by kind of work, under the row Home's lead card names. */
function todayGroups(
  rows: readonly QueueEntry[],
  startKey: string | undefined,
): QueueGroup[] {
  const start = rows.filter((entry) => entry.key === startKey);
  const rest = rows.filter((entry) => entry.key !== startKey);
  const kinds = grouped(rest, WORK_KINDS, workKind, WORK_KIND_LABEL);
  return start.length > 0
    ? [{ key: START_GROUP, label: "daily.drawer.start", rows: start }, ...kinds]
    : kinds;
}

/** A tab's rows in groups, each keeping the order the rows came in. */
export function queueGroups(
  view: ListView,
  rows: readonly QueueEntry[],
  startKey?: string,
): readonly QueueGroup[] {
  switch (view) {
    case "today":
      return todayGroups(rows, startKey);
    case "deals":
    case "waiting":
      return ledByFirst(
        grouped(rows, STANDINGS, standingOf, STANDING_LABEL),
        rows[0],
      );
    case "leads":
      return ledByFirst(
        grouped(
          rows,
          LEAD_KINDS,
          (entry) => (workKind(entry) === "reply" ? "reply" : "leads"),
          WORK_KIND_LABEL,
        ),
        rows[0],
      );
    case "focus":
    case "decisions":
      return [{ key: view, rows }];
  }
}
