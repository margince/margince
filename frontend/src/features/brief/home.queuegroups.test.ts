// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import type { HomeDealRow } from "../../lib/homedeals";
import { dealRow, leadRow, taskRow } from "../../testing/home.fixtures";
import { DRAWER_LISTS, drawerLists, type ListView } from "./home.drawerread";
import type { QueueEntry } from "./home.queue";
import { queueGroups } from "./home.queuegroups";

const deal = (
  id: string,
  state: HomeDealRow["state"],
  over: Partial<HomeDealRow> = {},
  reviewAction?: "act" | "check",
): QueueEntry => ({
  key: id,
  kind: "deal",
  deal: dealRow(id, state, over),
  reviewAction,
});

const lead = (id: string, state: "reply_due" | "attempt_due"): QueueEntry => ({
  key: id,
  kind: "lead",
  lead: leadRow(id, { state }),
});

const other = (
  id: string,
  over: Partial<ReturnType<typeof taskRow>> = {},
): QueueEntry => ({
  key: id,
  kind: "other",
  item: { ...taskRow(id, id), ...over },
});

const drawn = (
  view: ListView,
  rows: readonly QueueEntry[],
  startKey?: string,
) =>
  queueGroups(view, rows, startKey).map((group) => [
    group.key,
    ...group.rows.map((entry) => entry.key),
  ]);

const BUYER = { at: "2026-12-14T09:00:00Z", has_time: false, owner: "buyer" };
const MESSAGE = { kind: "review", activity_kind: "email" } as const;

it("files Today by kind of work, keeps the order inside a kind and draws no empty kind", () => {
  const today = [
    lead("cold", "attempt_due"),
    other("task-1"),
    deal("deal-1", "act_now"),
    other("sent", { source: "awaiting_reply" }),
    lead("asks", "reply_due"),
    other("task-2"),
    deal("deal-2", "suggested"),
  ];
  expect(drawn("today", today)).toEqual([
    ["reply", "asks"],
    ["deals", "deal-1", "deal-2"],
    ["tasks", "task-1", "task-2"],
    ["follow", "sent"],
    ["leads", "cold"],
  ]);
});

it("puts the review's first pick alone on top of Today, and lists it once", () => {
  const today = [other("t1"), other("t2"), deal("d", "act_now")];
  expect(drawn("today", today, "t2")).toEqual([
    ["start", "t2"],
    ["deals", "d"],
    ["tasks", "t1"],
  ]);
  expect(drawn("today", today, "gone")[0]).toEqual(["deals", "d"]);
});

it("files Deals by state", () => {
  const deals = [
    deal("now", "act_now"),
    deal("idea", "suggested"),
    deal("mail", "review", { source: MESSAGE }),
    deal("call", "review", {
      source: { kind: "review", activity_kind: "call" },
    }),
    deal("booked", "scheduled"),
    deal("still", "waiting"),
    deal("theirs", "waiting", { due: BUYER } as Partial<HomeDealRow>),
  ];
  expect(drawn("deals", deals)).toEqual([
    ["act_now", "now"],
    ["message", "mail"],
    ["review", "call"],
    ["suggested", "idea"],
    ["scheduled", "booked"],
    ["waiting", "theirs"],
    ["quiet", "still"],
  ]);
});

it("files a failed send and a check with a colleague under Review, and a paused deal under Waiting", () => {
  const deals = [
    deal("bounced", "review", {
      source: { ...MESSAGE, delivery_issue: "bounced" },
    }),
    deal("check", "waiting", {}, "check"),
    deal("paused", "act_now", { pause_ends_at: "2027-01-11T08:00:00Z" }),
  ];
  expect(drawn("deals", deals)).toEqual([
    ["review", "bounced", "check"],
    ["waiting", "paused"],
  ]);
});

it("keeps the first row of Deals and Leads first, whatever its group", () => {
  expect(
    drawn("deals", [
      deal("idea", "suggested"),
      deal("now", "act_now"),
      deal("idea-2", "suggested"),
    ]),
  ).toEqual([
    ["suggested", "idea", "idea-2"],
    ["act_now", "now"],
  ]);
  expect(
    drawn("leads", [lead("cold", "attempt_due"), lead("asks", "reply_due")]),
  ).toEqual([
    ["leads", "cold"],
    ["reply", "asks"],
  ]);
});

it("files Waiting as our sent mails, then deals by state", () => {
  expect(
    drawn("waiting", [
      other("sent", { source: "awaiting_reply" }),
      deal("still", "waiting"),
      deal("theirs", "waiting", { due: BUYER } as Partial<HomeDealRow>),
    ]),
  ).toEqual([
    ["follow", "sent"],
    ["waiting", "theirs"],
    ["quiet", "still"],
  ]);
});

it("leaves Focus and Decisions as one list with no heading", () => {
  const rows = [other("a"), deal("b", "act_now")];
  for (const view of ["focus", "decisions"] as const) {
    expect(queueGroups(view, rows)).toEqual([{ key: view, rows }]);
  }
});

it("lists every row counted by each drawer tab once, including the promoted row", () => {
  const queue = [
    lead("ask", "reply_due"),
    lead("call", "attempt_due"),
    other("reply", { source: "awaiting_reply" }),
    other("choice", { category: "decisions" }),
    deal("deal", "waiting"),
    deal("check", "waiting", {}, "check"),
  ];
  const lists = { ...drawerLists(undefined, queue), focus: queue.slice(0, 2) };
  expect(lists.waiting.map((row) => row.key)).toEqual(["reply", "deal"]);
  expect(lists.decisions.map((row) => row.key)).toEqual(["choice"]);
  for (const view of DRAWER_LISTS) {
    const entries = lists[view];
    const shown = queueGroups(view, entries, "call").flatMap(
      (group) => group.rows,
    );
    expect(shown.length, view).toBe(entries.length);
    expect(new Set(shown), view).toEqual(new Set(entries));
  }
});
