// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { day, renderWorklist, row, stub } from "../../testing/worklist.testkit";
import { pressInRowMenu, rowMenuLines } from "./worklist.row.testing";

// An earlier assessment of a deal, opened from the row's menu.

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  vi.setSystemTime(new Date("2026-10-12T09:00:00Z"));
});

afterEach(() => {
  cleanup();
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

function dealRow(verdict: unknown) {
  return row({
    id: "deal-row",
    source: "deal_at_risk",
    category: "deals_at_risk",
    level: 3,
    consequence: "deal_drifts",
    title: "Fleet retrofit",
    because: [{ kind: "quiet_days", value: { kind: "days", days: 41 } }],
    subject: { type: "deal", id: "11111111-1111-7111-8111-111111111111" },
    ...(verdict ? { verdict } : {}),
  } as Parameters<typeof row>[0]);
}

describe("the standing beside the step", () => {
  it("keeps the standing and the sentence behind a dated earlier assessment", async () => {
    stub(
      day({
        queue: [
          dealRow({
            standing: "blocked",
            line: "Legal has not returned the DPA.",
            source: "deal_status",
            as_of: "2026-08-31T06:42:00Z",
          }),
        ],
      }),
    );
    renderWorklist();
    await screen.findByText("no activity for 41 days");
    expect(screen.queryByText("Blocked")).toBeNull();
    await pressInRowMenu(/^Earlier assessment · .*31/);

    expect(await screen.findByText("Blocked")).toBeTruthy();
    expect(
      screen
        .getByText("Blocked")
        .closest(".badge")
        ?.classList.contains("badge-danger"),
    ).toBe(false);
    expect(screen.getByText("Legal has not returned the DPA.")).toBeTruthy();
    await pressInRowMenu(englishCopy["worklist.verdict.hide"]);
    expect(screen.queryByText("Blocked")).toBeNull();
  });

  // The night's finding is prose about the deal and carries no standing word.
  // Drawing an invented one would put a judgement on the row that nobody made.
  it("draws a brief finding as a sentence with no standing badge", async () => {
    stub(
      day({
        queue: [
          dealRow({
            line: "The buyer asked for pricing and nobody answered.",
            source: "brief_finding",
          }),
        ],
      }),
    );
    renderWorklist();
    await pressInRowMenu(englishCopy["worklist.verdict.believes"]);

    expect(
      await screen.findByText(
        "The buyer asked for pricing and nobody answered.",
      ),
    ).toBeTruthy();
    for (const word of ["Live", "Drifting", "Blocked", "Cold"]) {
      expect(screen.queryByText(word)).toBeNull();
    }
  });

  // THE case the source field exists for. A row with no verdict still explains
  // itself, through the typed reason the client phrases — and that explanation
  // must not arrive wearing a label that says Margince read the deal.
  it("labels no reading as Margince's when the server sent no verdict", async () => {
    stub(day({ queue: [dealRow(null)] }));
    renderWorklist();

    await screen.findByText(/has gone quiet/);
    expect(
      (await rowMenuLines()).filter((line) =>
        line.startsWith(englishCopy["worklist.verdict.believes"]),
      ),
    ).toEqual([]);
    // The deterministic explanation is still there.
    expect(screen.getByText(/41/)).toBeTruthy();
  });
});
