// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient } from "@tanstack/react-query";
import { describe, expect, it, vi } from "vitest";
import { ConnectivityError } from "../../lib/connectivity";
import { ProblemError } from "../../lib/problem";
import type { ScheduledSend } from "./scheduledqueue";
import { outcomeOf, rereadQueue, settleEach } from "./scheduledsends.moves";
import type { Move } from "./scheduledsends.reschedule";

const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

it("keeps at most four writes open and hands outcomes back in input order", async () => {
  const open = new Map<number, (written: string | null) => void>();
  let most = 0;
  const items = Array.from({ length: 10 }, (_, index) => index);
  const settled = settleEach(
    items,
    (item) =>
      new Promise<string>((resolve, reject) => {
        open.set(item, (written) =>
          written ? resolve(written) : reject(new Error(`refused ${item}`)),
        );
        most = Math.max(most, open.size);
      }),
  );
  // The newest open write answers first, so answers arrive out of order.
  while (open.size > 0) {
    const [item, answer] = [...open].at(-1) ?? [];
    if (item === undefined || !answer) break;
    open.delete(item);
    answer(item === 5 ? null : `send-${item}`);
    await settle();
  }

  const outcomes = await settled;
  expect(most).toBe(4);
  expect(
    outcomes.map((outcome) => (outcome.ok ? outcome.send : "refused")),
  ).toEqual(items.map((item) => (item === 5 ? "refused" : `send-${item}`)));
});

const AT = "2026-09-01T06:00:00.000Z";
const MOVE: Move = { id: "send-1", version: 3, at: AT };

const row = (overrides: Partial<ScheduledSend> = {}): ScheduledSend => ({
  id: "send-1",
  status: "scheduled",
  scheduled_at: "2026-09-02T07:00:00Z",
  scheduled_tz: "UTC",
  subject: "The renewal quote",
  to: ["ceo@acme.example"],
  version: 3,
  created_at: "2026-08-20T09:00:00Z",
  updated_at: "2026-08-20T09:00:00Z",
  ...overrides,
});

describe("outcomeOf", () => {
  const lost = { ok: false, error: new TypeError("Failed to fetch") } as const;
  // The server's own spelling of AT.
  const atMoment = { scheduled_at: "2026-09-01T06:00:00Z" };

  it("takes an answered move at its word, whatever the list shows", () => {
    const send = row({ ...atMoment, version: 4 });
    expect(outcomeOf(MOVE, { ok: true, send }, undefined)).toEqual({
      kind: "moved",
      send,
    });
  });

  it("keeps a refusal and a move that never left the device refused", () => {
    const unsent = new ConnectivityError(
      "offline",
      new Request("https://test.local/v1/scheduled-sends/send-1", {
        method: "PATCH",
      }),
      new TypeError("Failed to fetch"),
      true,
    );
    const landed = [row({ ...atMoment, version: 4 })];
    for (const error of [new ProblemError({ status: 409 }), unsent]) {
      expect(outcomeOf(MOVE, { ok: false, error }, landed)).toEqual({
        kind: "refused",
        error,
      });
    }
  });

  it("finds a lost move landed one version on, at the instant sent", () => {
    const send = row({ ...atMoment, version: 4 });
    expect(outcomeOf(MOVE, lost, [row({ id: "other" }), send])).toEqual({
      kind: "moved",
      send,
    });
  });

  it("finds a lost move not landed while the version stands", () => {
    expect(outcomeOf(MOVE, lost, [row()])).toEqual({ kind: "notMoved" });
    // A held message is not on its way at that moment, though it names it.
    const held = row({ ...atMoment, status: "held" });
    expect(outcomeOf(MOVE, lost, [held])).toEqual({ kind: "notMoved" });
  });

  it("counts a move to the moment the message already holds as made", () => {
    const send = row(atMoment);
    expect(outcomeOf(MOVE, lost, [send])).toEqual({ kind: "moved", send });
  });

  it.each([
    ["another time one version on", [row({ version: 4 })]],
    ["the sent time two versions on", [row({ ...atMoment, version: 5 })]],
    [
      "a message already sent",
      [row({ ...atMoment, version: 4, status: "sent" })],
    ],
    ["no such message", [row({ id: "other" })]],
    ["no list", undefined],
  ])("confirms nothing from %s", (_, list) => {
    expect(outcomeOf(MOVE, lost, list)).toEqual({ kind: "unconfirmed" });
  });
});

describe("rereadQueue", () => {
  const queryKey = ["scheduled-sends"];

  it("answers undefined when the read fails, though the old rows are cached", async () => {
    const client = new QueryClient();
    let fails = false;
    await client.fetchQuery({
      queryKey,
      queryFn: () =>
        fails ? Promise.reject(new Error("down")) : Promise.resolve([row()]),
    });
    fails = true;
    expect(await rereadQueue(client)).toBeUndefined();
    expect(client.getQueryData(queryKey)).toEqual([row()]);
  });

  it("does not take the answer of a read that started before it", async () => {
    const client = new QueryClient();
    const reads: Array<(rows: ScheduledSend[]) => void> = [];
    const read = () =>
      client.fetchQuery({
        queryKey,
        queryFn: () =>
          new Promise<ScheduledSend[]>((resolve) => reads.push(resolve)),
      });
    const out = (count: number) =>
      vi.waitFor(() => expect(reads).toHaveLength(count));
    const first = read();
    await out(1);
    reads[0]?.([row()]);
    await first;
    // A poll is out when the move fails; it answers with the rows of before.
    const poll = read();
    await out(2);
    const fresh = rereadQueue(client);
    await out(3);
    reads[1]?.([row()]);
    reads[2]?.([row({ version: 4 })]);
    expect(await fresh).toEqual([row({ version: 4 })]);
    await poll;
  });
});
