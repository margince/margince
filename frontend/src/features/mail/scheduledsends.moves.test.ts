// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";
import { translate } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { ScheduledSend } from "./scheduledqueue";
import {
  type MoveAnswer,
  outcomeOf,
  rereadQueue,
  sendMove,
} from "./scheduledsends.moves";
import type { Move } from "./scheduledsends.reschedule";

const ZONE = "the zone sent";
const OTHER_ZONE = "another zone";
const AT = "2026-09-01T06:00:00.000Z";
const MOVE: Move = { id: "send-1", version: 3, at: AT };

const row = (overrides: Partial<ScheduledSend> = {}): ScheduledSend => ({
  id: "send-1",
  status: "scheduled",
  scheduled_at: "2026-09-02T07:00:00Z",
  scheduled_tz: ZONE,
  subject: "The renewal quote",
  to: ["ceo@acme.example"],
  version: 3,
  created_at: "2026-08-20T09:00:00Z",
  updated_at: "2026-08-20T09:00:00Z",
  ...overrides,
});

describe("sendMove", () => {
  const t = Object.assign((key: MessageKey) => translate("en", key), {
    locale: "en" as const,
  });
  const answering = (fetch: () => Promise<Response>) =>
    vi.stubGlobal("fetch", vi.fn(fetch));

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("takes an answered move at its word", async () => {
    const send = row({ version: 4 });
    answering(async () => Response.json(send));
    expect(await sendMove(MOVE, ZONE, t)).toEqual({ kind: "moved", send });
  });

  it("reads a refusal and a write rolled back as refused", async () => {
    for (const [status, code] of [
      [409, "version_skew"],
      [503, "write_contention"],
    ] as const) {
      answering(async () => Response.json({ status, code }, { status }));
      expect(await sendMove(MOVE, ZONE, t)).toMatchObject({ kind: "refused" });
    }
  });

  it("hands on a lost move with the zone it asked for", async () => {
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    const error = new TypeError("Failed to fetch");
    answering(() => Promise.reject(error));
    expect(await sendMove(MOVE, OTHER_ZONE, t)).toEqual({
      kind: "lost",
      move: MOVE,
      zone: OTHER_ZONE,
      error,
    });
    expect(logged).toHaveBeenCalledWith(error);
  });
});

describe("outcomeOf", () => {
  const error = new TypeError("Failed to fetch");
  const lost: MoveAnswer = { kind: "lost", move: MOVE, zone: ZONE, error };
  // The server's own spelling of AT.
  const atMoment = { scheduled_at: "2026-09-01T06:00:00Z" };
  const notMoved = { kind: "notMoved", version: 3, error };

  it("leaves a move whose answer arrived as that answer said", () => {
    const send = row({ version: 4 });
    const answers = [
      { kind: "moved", send },
      { kind: "refused", error },
    ] as const;
    for (const answer of answers) {
      expect(outcomeOf(answer, undefined)).toBe(answer);
    }
  });

  it("finds a lost move landed one version on, at the instant sent", () => {
    const send = row({ ...atMoment, version: 4 });
    expect(outcomeOf(lost, [row({ id: "other" }), send])).toEqual({
      kind: "moved",
      send,
    });
  });

  it("finds a lost move not landed while the version stands", () => {
    expect(outcomeOf(lost, [row()])).toEqual(notMoved);
    // A held message is not on its way at that moment, though it names it.
    const held = row({ ...atMoment, status: "held" });
    expect(outcomeOf(lost, [held])).toEqual(notMoved);
  });

  it("counts a move to the moment and zone the message already has as made", () => {
    const send = row(atMoment);
    expect(outcomeOf(lost, [send])).toEqual({ kind: "moved", send });
  });

  it("does not take the right instant in another zone for the move", () => {
    const elsewhere = { ...atMoment, scheduled_tz: OTHER_ZONE };
    expect(outcomeOf(lost, [row(elsewhere)])).toEqual(notMoved);
    expect(outcomeOf(lost, [row({ ...elsewhere, version: 4 })])).toEqual({
      kind: "unconfirmed",
      error,
    });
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
    expect(outcomeOf(lost, list)).toEqual({ kind: "unconfirmed", error });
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
