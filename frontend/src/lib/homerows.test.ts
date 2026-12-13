// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryObserver } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";
import { taskRow } from "../testing/brief.fixtures";
import { homeDeals } from "../testing/home.fixtures";
import { type HomeDeals, homeDealsKeyFor } from "./homedeals";
import { hideHomeRows } from "./homerows";
import { resetToSignedOut } from "./session";
import { worklistKey } from "./workkeys";

type Item = HomeDeals["other_work"][number];

const key = homeDealsKeyFor("seat-a");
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
    const client = new QueryClient();
    client.setQueryData(key, day(today("a"), today("b")));
    expect(counts(client)?.other_things).toBe(2);
    await hideHomeRows(client, [{ source: "task", id: "a" }]);
    expect(ids(client)).toEqual(["task:b"]);
    expect(counts(client)).toMatchObject({ other_things: 1, work_through: 1 });
  });

  it("leaves the counts alone when the row was a later one", async () => {
    const client = new QueryClient();
    client.setQueryData(key, day(today("a"), later("l")));
    await hideHomeRows(client, [{ source: "task", id: "l" }]);
    expect(ids(client)).toEqual(["task:a"]);
    expect(counts(client)).toMatchObject({ other_things: 2, work_through: 2 });
  });

  it("is matched by source and id, so another lane's row with that id stays", async () => {
    const client = new QueryClient();
    client.setQueryData(key, day(today("x", "task"), meeting("x")));
    await hideHomeRows(client, [{ source: "task", id: "x" }]);
    expect(ids(client)).toEqual(["meeting:x"]);
    expect(counts(client)?.other_things).toBe(1);
  });

  it("reaches every seat's cached Home and no other Worklist read", async () => {
    const client = new QueryClient();
    const screen = [...worklistKey, "mine", "all", "", "today"];
    client.setQueryData(key, day(today("a")));
    client.setQueryData(screen, { pages: [{ queue: [today("a")] }] });
    await hideHomeRows(client, [{ source: "task", id: "a" }]);
    expect(ids(client)).toEqual([]);
    expect(
      client.getQueryData<{ pages: { queue: Item[] }[] }>(screen)?.pages[0]
        ?.queue,
    ).toHaveLength(1);
  });

  it("comes back, with its count, when the write failed and Home is read again", async () => {
    const client = new QueryClient();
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
    const client = new QueryClient();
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
    const client = new QueryClient();
    client.setQueryData(key, day(today("a"), today("b")));
    const hiding = hideHomeRows(client, [{ source: "task", id: "a" }]);
    await resetToSignedOut(client);
    const settle = await hiding;
    settle();
    expect(client.getQueryData(key)).toBeUndefined();
  });
});
