// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import {
  HOME_ROWS_PER_REQUEST,
  homeRowChunks,
  untilNextDue,
  untilNextHomeDue,
} from "./homedeals";
import { HOME_DAY_FRESH_MS } from "./workkeys";

it("asks nothing for a board with no open card", () => {
  expect(homeRowChunks([])).toEqual([]);
});

it("names every deal once, in one request, up to the contract's cap", () => {
  const ids = Array.from({ length: HOME_ROWS_PER_REQUEST }, (_, i) => `d${i}`);
  const chunks = homeRowChunks([...ids, ...ids]);
  expect(chunks).toHaveLength(1);
  expect(chunks[0]).toHaveLength(HOME_ROWS_PER_REQUEST);
});

it("splits a larger board into requests of at most the cap", () => {
  const ids = Array.from(
    { length: HOME_ROWS_PER_REQUEST * 2 + 1 },
    (_, i) => `d${i}`,
  );
  expect(homeRowChunks(ids).map((chunk) => chunk.length)).toEqual([
    HOME_ROWS_PER_REQUEST,
    HOME_ROWS_PER_REQUEST,
    1,
  ]);
});

it("keeps a request's ids in the same order however the cards load", () => {
  expect(homeRowChunks(["b", "a"])).toEqual(homeRowChunks(["a", "b"]));
});

const NOW = Date.parse("2030-01-15T10:00:00Z");

it("reads the rows again just after a timed boundary, as Home does", () => {
  const due = "2030-01-15T10:03:00Z";
  expect(untilNextDue([due, undefined], NOW)).toBe(3 * 60_000 + 2_000);
});

it("waits no longer than the freshness window for a date-only boundary", () => {
  const endOfTomorrow = "2030-01-16T23:59:59Z";
  expect(untilNextDue([endOfTomorrow], NOW)).toBe(HOME_DAY_FRESH_MS);
});

it("shares the boundary with Home's own read", () => {
  const due = "2030-01-15T10:01:00Z";
  const home = {
    deals: [{ due: { at: due } }],
    other_work: [],
    leads: { rows: [] },
  };
  expect(untilNextHomeDue(home as never, NOW)).toBe(untilNextDue([due], NOW));
});
