// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { HOME_ROWS_PER_REQUEST, homeRowChunks } from "./homedeals";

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
