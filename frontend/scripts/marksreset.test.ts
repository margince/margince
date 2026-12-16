// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// That every case starts on an empty performance timeline. vitest.setup.ts
// clears it, and this fails if that stops. Without it, the next case reads the
// marks one case leaves, and so does the next file in a vm-pool worker.

import { expect, it } from "vitest";

const MARK = "margince:left-by-the-case-before";

it("leaves a mark behind on purpose", () => {
  performance.mark(MARK);

  expect(performance.getEntriesByName(MARK, "mark")).toHaveLength(1);
});

it("starts on a timeline the case before it did not leave behind", () => {
  expect(performance.getEntriesByType("mark")).toEqual([]);
});
