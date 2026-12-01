/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { afterEach, describe, expect, it, vi } from "vitest";
import { stable } from "../format/collate";
import { listMembersAmong } from "./lists.queries";

afterEach(() => {
  vi.restoreAllMocks();
});

const idOf = (n: number) =>
  `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;

describe("listMembersAmong", () => {
  it("sends 200 ids as two requests of 100 and merges every member", async () => {
    const asked: number[] = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      const ids = new URL(new Request(input).url).searchParams.getAll(
        "entity_id",
      );
      asked.push(ids.length);
      return Response.json({
        data: ids.map((entity_id) => ({ entity_id })),
        page: { has_more: false, next_cursor: null },
      });
    });
    const ids = Array.from({ length: 200 }, (_, n) => idOf(n));

    const members = await listMembersAmong("list-1", ids);

    expect(asked).toEqual([100, 100]);
    expect([...members.keys()].sort(stable)).toEqual([...ids].sort(stable));
  });

  it("hands the caller's signal to every chunk request", async () => {
    const signals: AbortSignal[] = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
      signals.push(new Request(input).signal);
      return Response.json({ data: [], page: { has_more: false } });
    });
    const caller = new AbortController();
    const ids = Array.from({ length: 200 }, (_, n) => idOf(n));

    const reading = listMembersAmong("list-1", ids, caller.signal);
    caller.abort();
    await reading.catch(() => undefined);

    expect(signals).toHaveLength(2);
    expect(signals.every((sent) => sent.aborted)).toBe(true);
  });

  it("makes no request for no ids", async () => {
    const fetchSpy = vi.spyOn(globalThis, "fetch");
    expect((await listMembersAmong("list-1", [])).size).toBe(0);
    expect(fetchSpy).not.toHaveBeenCalled();
  });
});
