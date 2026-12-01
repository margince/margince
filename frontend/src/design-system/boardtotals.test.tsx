// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { formatDate } from "../format/format";
import { UTC_ZONE } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { largestStageTotal } from "./boardtotals";
import { type BoardMoneyColumn, PipelineBoard } from "./pipelineboard";

afterEach(cleanup);

function stage(
  id: string,
  rawMinor: number | null,
  more: Partial<BoardMoneyColumn> = {},
): BoardMoneyColumn {
  return {
    stage: id,
    label: id,
    probabilityPct: 50,
    rawMinor,
    weightedMinor: rawMinor == null ? null : rawMinor / 2,
    currency: "EUR",
    deals: [],
    ...more,
  };
}

function board(columns: BoardMoneyColumn[]) {
  return render(
    <LocaleProvider initial="en">
      <PipelineBoard
        columns={columns}
        cardHref={(deal) => `#/deals/${deal.id}`}
        zone={UTC_ZONE}
      />
    </LocaleProvider>,
  );
}

function fills(container: HTMLElement): string[] {
  return Array.from(
    container.querySelectorAll<HTMLElement>(".meterbar > span"),
  ).map((fill) => fill.style.width);
}

describe("the stage totals at the head of a board column", () => {
  it("draws each stage's bar against the largest stage on the board", () => {
    const { container } = board([stage("a", 400_000), stage("b", 100_000)]);
    expect(fills(container)).toEqual(["100%", "25%"]);
  });

  it("fills the weighted share inside the stage's own bar", () => {
    const { container } = board([
      stage("a", 400_000, { weightedMinor: 100_000 }),
    ]);
    const part = container.querySelector<HTMLElement>(".meterbar-part");
    expect(part?.style.width).toBe("25%");
  });

  // A bar is a length on one scale, and euros and dollars share none.
  it("draws no bars when the stage totals name two currencies", () => {
    const columns = [stage("a", 400_000), stage("b", 100_000)];
    columns[1] = { ...columns[1], currency: "USD" };
    expect(largestStageTotal(columns)).toBe(0);
    expect(fills(board(columns).container)).toEqual([]);
  });

  it("leaves a withheld or absent total out of the scale", () => {
    const columns = [
      stage("a", 900_000, { sumHidden: true }),
      stage("b", null),
      stage("c", 200_000),
    ];
    expect(largestStageTotal(columns)).toBe(200_000);
  });

  it("marks both the total and the weighted figure as partial", () => {
    board([
      stage("a", 100_000, {
        weightedMinor: 40_000,
        coverage: { partial: true, noValue: 1, noRate: 0, rateCurrencies: [] },
      }),
    ]);
    expect(screen.getAllByText("Partial")).toHaveLength(2);
  });

  it("writes the exchange-rate note under the total, not only in its tip", () => {
    board([
      stage("a", 26_500_000, {
        coverage: {
          partial: true,
          noValue: 0,
          noRate: 6,
          rateCurrencies: ["JPY"],
        },
      }),
    ]);
    expect(
      screen.getByText("6 deals have no exchange rate (JPY)"),
    ).not.toBeNull();
  });

  // The figures are rounded, so the exact amounts must be one focus away.
  it("spells out the exact amounts and the notes in the total's tip", () => {
    board([
      stage("a", 106_254_800, {
        weightedMinor: 10_625_480,
        probabilityPct: 10,
        coverage: {
          partial: true,
          noValue: 0,
          noRate: 6,
          rateCurrencies: ["JPY"],
        },
        asOf: "2026-11-03T08:00:00Z",
      }),
    ]);
    const total = screen.getByText(/^€1\.06m$/i);
    expect(total.tabIndex).toBe(0);
    fireEvent.focus(total);
    const tip = screen.getByRole("tooltip").textContent ?? "";
    // The server weighs each deal by its own probability, so the tip names no
    // single percentage for the stage.
    expect(tip).toContain(
      "€1,062,548.00 open, €106,254.80 weighted by each deal’s probability.",
    );
    expect(tip).not.toContain("10%");
    expect(tip).toContain(englishCopy["coverage.partialTip"]);
    expect(tip).toContain("6 deals have no exchange rate (JPY).");
    expect(tip).toContain(
      `Converted at exchange rates as of ${formatDate("2026-11-03T08:00:00Z", "en", UTC_ZONE)}.`,
    );
  });
});
