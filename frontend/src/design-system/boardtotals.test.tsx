// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { formatDate } from "../format/format";
import { UTC_ZONE } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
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

describe("the value band under a board column's head", () => {
  it("fills the expected share of the stage's own open value", () => {
    const { container } = board([
      stage("a", 400_000, { weightedMinor: 100_000 }),
      stage("b", 100_000, { weightedMinor: 100_000 }),
    ]);
    // Each band is its own scale: the track is the stage's open value.
    expect(fills(container)).toEqual(["100%", "100%"]);
    const parts = Array.from(
      container.querySelectorAll<HTMLElement>(".meterbar-part"),
    ).map((part) => part.style.width);
    expect(parts).toEqual(["25%", "100%"]);
  });

  it("names the open value and what the reader can expect of it", () => {
    board([stage("a", 400_000, { weightedMinor: 100_000 })]);
    expect(screen.getByText("Open value")).not.toBeNull();
    expect(screen.getByText("€4,000")).not.toBeNull();
    expect(screen.getByText("€1,000")).not.toBeNull();
    expect(screen.getByText(/expected/)).not.toBeNull();
    expect(screen.getByText("50% chance")).not.toBeNull();
  });

  // A closed stage holds no chance: what it holds is landed, or lost.
  it("states a won stage's deals instead of a chance", () => {
    const { container } = board([
      stage("won", 300_000, { closed: "won", count: 2 }),
    ]);
    expect(screen.getByText("Won")).not.toBeNull();
    expect(screen.getByText("2 deals won")).not.toBeNull();
    expect(screen.queryByText(/chance/)).toBeNull();
    expect(screen.queryByText(/expected/)).toBeNull();
    const part = container.querySelector<HTMLElement>(".meterbar-part");
    expect(part?.style.width).toBe("100%");
  });

  it("names the narrowed figure with the label its caller gives", () => {
    render(
      <LocaleProvider initial="en">
        <PipelineBoard
          columns={[stage("a", 100_000)]}
          cardHref={(deal) => `#/deals/${deal.id}`}
          zone={UTC_ZONE}
          valueLabel="Needs attention"
        />
      </LocaleProvider>,
    );
    expect(screen.getByText("Needs attention")).not.toBeNull();
    expect(screen.queryByText("Open value")).toBeNull();
  });

  // A board in one currency converts nothing, so the rates day says nothing.
  it("writes the exchange-rate day only when a deal was converted", () => {
    const asOf = "2026-11-03T08:00:00Z";
    const priced = (currency: string) => ({
      id: currency,
      name: currency,
      company: "",
      companyId: "",
      valueMinor: 100,
      currency,
      idleSince: asOf,
      measuredAt: 0,
    });
    board([stage("a", 100_000, { asOf, deals: [priced("EUR")] })]);
    expect(screen.queryByText(/^Exchange rates/)).toBeNull();
    cleanup();
    board([stage("a", 100_000, { asOf, deals: [priced("USD")] })]);
    expect(screen.getByText(/^Exchange rates/)).not.toBeNull();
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

  // What "expected" means, and the notes, are one focus away.
  // Bands line up across the board only if every band has the same rows.
  it("keeps the notes line in every band, noted or not", () => {
    const { container } = board([
      stage("noted", 400_000, {
        coverage: { partial: true, noValue: 2, noRate: 0, rateCurrencies: [] },
      }),
      stage("plain", 100_000),
      stage("empty", null),
      stage("won", 300_000, { closed: "won", count: 2 }),
    ]);
    const notes = Array.from(
      container.querySelectorAll(".board-band"),
      (band) => band.querySelector(".board-col-notes")?.textContent,
    );
    expect(notes).toEqual(["2 deals have no value", "", "", ""]);
  });

  it("spells out the expected figure and the notes in the total's tip", () => {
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
    const total = screen.getByText(/^€1,062,548$/);
    expect(total.tabIndex).toBe(0);
    fireEvent.focus(total);
    const tip = screen.getByRole("tooltip").textContent ?? "";
    // The server weighs each deal by its own probability, so the tip names no
    // single percentage for the stage.
    expect(tip).toContain(
      "€1,062,548.00 open. €106,254.80 expected: each deal’s value times its chance of winning.",
    );
    expect(tip).not.toContain("10%");
    expect(tip).toContain(englishCopy["coverage.partialTip"]);
    expect(tip).toContain("6 deals have no exchange rate (JPY).");
    expect(tip).toContain(
      `Converted at exchange rates as of ${formatDate("2026-11-03T08:00:00Z", "en", UTC_ZONE)}.`,
    );
  });
});
