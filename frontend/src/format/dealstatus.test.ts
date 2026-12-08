// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { DEAL_STATUS_VALUES, dealOutcomeKind } from "./dealstatus";

describe("a deal outcome's status kind", () => {
  it("reads won as done, and lost and open as neutral", () => {
    expect(
      Object.fromEntries(
        DEAL_STATUS_VALUES.map((status) => [status, dealOutcomeKind(status)]),
      ),
    ).toEqual({ open: "neutral", won: "done", lost: "neutral" });
  });

  it("reads a status this build has no word for as neutral", () => {
    expect(dealOutcomeKind("paused")).toBe("neutral");
  });
});
