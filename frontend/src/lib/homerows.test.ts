// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryObserver } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";
import { taskRow } from "../testing/brief.fixtures";
import { dealRow, homeDeals } from "../testing/home.fixtures";
import { type HomeDealRow, type HomeDeals, homeDealsKeyFor } from "./homedeals";
import {
  dueToday,
  hideHomeRows,
  homeWithAnswered,
  homeWithDeal,
  homeWithoutDeal,
  homeWithoutRows,
} from "./homerows";
import { resetToSignedOut } from "./session";
import { worklistKey } from "./workkeys";

type Item = HomeDeals["other_work"][number];

const key = homeDealsKeyFor(JSON.stringify(["seat-a", null, null]));

// A client whose signed-in seat is seat-a: Home is edited for that seat only.
const seated = () => {
  const client = new QueryClient();
  client.setQueryData(["me"], { user: { id: "seat-a" } });
  return client;
};
const task = (id: string, over: Partial<Item> = {}): Item => ({
  ...taskRow(id, `Task ${id}`),
  ...over,
});
const meeting = (id: string): Item => ({ ...task(id), source: "meeting" });
const today = (id: string, source = "task"): Item =>
  ({
    ...task(id),
    source,
    due_at: "2026-08-31T09:00:00Z",
    due_group: "today",
  }) as Item;
const later = (id: string): Item =>
  ({ ...task(id), due_at: "2026-09-02T09:00:00Z", due_group: "later" }) as Item;

const day = (...items: Item[]) => homeDeals([], items);
const ids = (client: QueryClient, at: readonly unknown[] = key) =>
  client
    .getQueryData<HomeDeals>(at)
    ?.other_work.map((r) => `${r.source}:${r.id}`);
const counts = (client: QueryClient) =>
  client.getQueryData<HomeDeals>(key)?.counts;

// A Home read that answers with whatever `server.rows` holds.
function watchHome(client: QueryClient, server: { rows: Item[] }) {
  const observer = new QueryObserver(client, {
    queryKey: key,
    queryFn: async () => day(...server.rows),
  });
  return observer.subscribe(() => {});
}

describe("a row the reader acted on", () => {
  it("leaves Home at once, and the counts follow", async () => {
    const client = seated();
    client.setQueryData(key, day(today("a"), today("b")));
    expect(counts(client)?.other_things).toBe(2);
    await hideHomeRows(client, [{ source: "task", id: "a" }]);
    expect(ids(client)).toEqual(["task:b"]);
    expect(counts(client)).toMatchObject({ other_things: 1, work_through: 1 });
  });

  it("leaves the counts alone when the row was a later one", async () => {
    const client = seated();
    client.setQueryData(key, day(today("a"), later("l")));
    await hideHomeRows(client, [{ source: "task", id: "l" }]);
    expect(ids(client)).toEqual(["task:a"]);
    expect(counts(client)).toMatchObject({ other_things: 2, work_through: 2 });
  });

  it("is matched by source and id, so another lane's row with that id stays", async () => {
    const client = seated();
    client.setQueryData(key, day(today("x", "task"), meeting("x")));
    await hideHomeRows(client, [{ source: "task", id: "x" }]);
    expect(ids(client)).toEqual(["meeting:x"]);
    expect(counts(client)?.other_things).toBe(1);
  });

  it("edits only the signed-in seat's Home, and no other Worklist read", async () => {
    const client = seated();
    const other = homeDealsKeyFor("seat-b");
    const screen = [...worklistKey, "mine", "all", "", "today"];
    client.setQueryData(key, day(today("a")));
    client.setQueryData(other, day(today("a")));
    client.setQueryData(screen, { pages: [{ queue: [today("a")] }] });
    await hideHomeRows(client, [{ source: "task", id: "a" }]);
    expect(ids(client)).toEqual([]);
    expect(ids(client, other)).toEqual(["task:a"]);
    expect(
      client.getQueryData<{ pages: { queue: Item[] }[] }>(screen)?.pages[0]
        ?.queue,
    ).toHaveLength(1);
  });

  it("comes back, with its count, when the write failed and Home is read again", async () => {
    const client = seated();
    const server = { rows: [today("a"), today("b")] };
    client.setQueryData(key, day(...server.rows));
    const stop = watchHome(client, server);
    const settle = await hideHomeRows(client, [{ source: "task", id: "a" }]);
    expect(ids(client)).toEqual(["task:b"]);
    settle();
    await new Promise((r) => setTimeout(r, 0));
    expect(ids(client)).toEqual(["task:a", "task:b"]);
    expect(counts(client)?.other_things).toBe(2);
    stop();
  });

  it("ends with the server's truth when two actions run and one fails", async () => {
    const client = seated();
    const server = { rows: [today("a"), today("b"), today("c")] };
    client.setQueryData(key, day(...server.rows));
    const stop = watchHome(client, server);
    const first = await hideHomeRows(client, [{ source: "task", id: "a" }]);
    const second = await hideHomeRows(client, [{ source: "task", id: "b" }]);
    expect(ids(client)).toEqual(["task:c"]);
    server.rows = [today("a"), today("c")];
    second();
    first();
    await new Promise((r) => setTimeout(r, 0));
    expect(ids(client)).toEqual(["task:a", "task:c"]);
    stop();
  });

  it("writes nothing for a member who signed out while it waited", async () => {
    const client = seated();
    client.setQueryData(key, day(today("a"), today("b")));
    const hiding = hideHomeRows(client, [{ source: "task", id: "a" }]);
    await resetToSignedOut(client);
    const settle = await hiding;
    settle();
    expect(client.getQueryData(key)).toBeUndefined();
  });
});

describe("a task behind a deal's main action", () => {
  const waiting = (id: string, state: "act_now" | "suggested", task: string) =>
    dealRow(id, state, {
      action: { kind: "open_task", task_id: task },
    } as Partial<HomeDealRow>);

  it("takes the deal out of the day's work at once, and the counts follow", async () => {
    const client = seated();
    const home = homeDeals(
      [waiting("d1", "act_now", "t1"), waiting("d2", "suggested", "t2")],
      [],
    );
    client.setQueryData(key, home);
    const before = counts(client);
    await hideHomeRows(client, [{ source: "task", id: "t1" }]);
    const after = client.getQueryData<HomeDeals>(key);
    expect(after?.deals.map((d) => d.counts_for_today)).toEqual([false, true]);
    expect(after?.counts.deals_need_you).toBe(
      (before?.deals_need_you ?? 0) - 1,
    );
    expect(after?.counts.work_through).toBe((before?.work_through ?? 0) - 1);
    expect(after?.counts.suggested).toBe(before?.suggested);
  });

  it("comes back when the write is refused and Home is read again", async () => {
    const client = seated();
    const server = homeDeals([waiting("d1", "act_now", "t1")], []);
    client.setQueryData(key, server);
    const stop = new QueryObserver(client, {
      queryKey: key,
      queryFn: async () => server,
    }).subscribe(() => {});
    const settle = await hideHomeRows(client, [{ source: "task", id: "t1" }]);
    expect(
      client.getQueryData<HomeDeals>(key)?.deals[0]?.counts_for_today,
    ).toBe(false);
    settle();
    await new Promise((r) => setTimeout(r, 0));
    expect(
      client.getQueryData<HomeDeals>(key)?.deals[0]?.counts_for_today,
    ).toBe(true);
    stop();
  });
});

describe("what Home counts as due today", () => {
  const inTwoDays = { due_at: "2026-12-17T17:00:00Z", due_group: undefined };

  it("keeps a decision whose date is when it expires", () => {
    const decision = {
      ...taskRow("approval-1", "Send the reply"),
      source: "approval" as const,
      category: "decisions" as const,
      ...inTwoDays,
    };
    expect(dueToday(decision)).toBe(true);
  });

  it("leaves a task due in two days for later", () => {
    expect(dueToday({ ...taskRow("task-1", "Call back"), ...inTwoDays })).toBe(
      false,
    );
  });
});

it("removes a paused priority even if the deal has no visible tile", () => {
  const home = homeDeals();
  home.plan = {
    mode: "personal",
    items: [
      { obligation: "deal:d1", action: "check", why: "Check the terms." },
    ],
  };
  const updated = homeWithDeal(home, dealRow("d1", "scheduled"));
  expect(updated.plan).toMatchObject({ mode: "working", items: [] });
  expect(home.plan.items).toHaveLength(1);
});

it("retires a separate check only when the whole deal leaves today", () => {
  const row = dealRow("a", "act_now", {
    counts_for_today: true,
    separate_task: true,
    source: { kind: "task", task_title: "Send quote" },
    due: { owner: "seller", at: "2027-08-08T00:00:00Z", has_time: false },
    more_requests: 0,
    action: { kind: "open_task", task_id: "one", label: { verb: "Open" } },
  });
  const home = homeDeals([row], [], {
    counts: { ...homeDeals().counts, work_through: 2, deals_need_you: 1 },
  });
  const retained = homeWithDeal(
    {
      ...home,
      plan: {
        mode: "personal",
        items: [
          { action: "check", obligation: "deal:a", why: "Check with Sam." },
        ],
      },
    },
    { ...row, separate_task: undefined },
  );
  expect(retained.counts.work_through).toBe(2);
  expect(retained.deals[0]?.separate_task).toBe(true);
  const paused = homeWithDeal(home, {
    ...row,
    pause_ends_at: "2027-08-03T00:00:00Z",
  });
  for (const updated of [
    paused,
    homeWithoutDeal(home, "a"),
    homeWithAnswered(home, "a"),
  ]) {
    expect(updated.counts).toMatchObject({
      work_through: 0,
      deals_need_you: 0,
    });
  }
  const done = homeWithoutRows([{ source: "task", id: "one" }], home);
  expect(done.counts.work_through).toBe(1);
  expect(done.deals[0]?.separate_task).toBeUndefined();
  expect(done.deals[0]?.due).toBeUndefined();
  expect(done.deals[0]?.source).toEqual({ kind: "none" });
  const single = {
    ...retained,
    deals: [{ ...row, separate_task: false }],
    counts: { ...retained.counts, work_through: 1 },
  };
  expect(
    homeWithoutRows([{ source: "task", id: "one" }], single).counts
      .work_through,
  ).toBe(1);
  const checkOnly = { ...done, plan: retained.plan };
  expect(homeWithoutDeal(checkOnly, "a").counts.work_through).toBe(0);
  const withPause = { ...paused, counts: home.counts };
  expect(
    homeWithoutRows([{ source: "task", id: "one" }], withPause).counts
      .work_through,
  ).toBe(2);
});

it.each([
  ["waiting", 1],
  ["scheduled", 0],
] as const)("keeps the check count stable for a %s deal", (state, count) => {
  const row = dealRow("a", state, {
    counts_for_today: true,
    separate_task: false,
    action: { kind: "open_task", task_id: "one", label: { verb: "Open" } },
  });
  const home = homeDeals([row], [], {
    counts: { ...homeDeals().counts, work_through: count },
    plan: {
      mode: "personal",
      items: [
        { action: "check", obligation: "deal:a", why: "Check with Sam." },
      ],
    },
  });
  expect(
    homeWithoutRows([{ source: "task", id: "one" }], home).counts.work_through,
  ).toBe(count);
  expect(homeWithoutDeal(home, "a").counts.work_through).toBe(0);
});
