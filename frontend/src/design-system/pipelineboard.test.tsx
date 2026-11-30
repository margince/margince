/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import {
  type BoardColumn,
  type BoardMoneyColumn,
  type BoardRecord,
  PipelineBoard,
} from "./pipelineboard";

afterEach(cleanup);

const stage = (
  key: string,
  label: string,
  deals: BoardMoneyColumn["deals"],
): BoardMoneyColumn => ({
  stage: key,
  label,
  probabilityPct: 10,
  rawMinor: 61_000,
  weightedMinor: 6_100,
  currency: "EUR",
  deals,
});

function money(columns: BoardMoneyColumn[]) {
  return render(
    <LocaleProvider initial="en">
      <PipelineBoard
        columns={columns}
        cardHref={(d) => `#/deals/${d.id}`}
        zone="Europe/Berlin"
      />
    </LocaleProvider>,
  );
}

describe("PipelineBoard", () => {
  it("states no count for a stage whose count is not yet known", () => {
    money([{ ...stage("discovery", "Discovery", []), count: null }]);
    const discovery = screen.getByRole("region", { name: "Discovery" });

    expect(
      discovery.querySelector(".board-col-count:not([hidden])"),
    ).toBeNull();
    expect(
      discovery.querySelector(".board-col-sub > .sr-only"),
    ).toHaveAttribute("hidden");
  });

  it("drops the figure of a withheld count and says why", () => {
    const columns: BoardColumn<BoardRecord>[] = [
      {
        stage: "promoted",
        label: "Qualified",
        count: 0,
        sumHidden: true,
        sumHiddenReason: "No count while a score filter is on.",
        collapsed: true,
        deals: [],
      },
    ];
    render(
      <LocaleProvider initial="en">
        <PipelineBoard
          variant="plain"
          columns={columns}
          renderCard={(record) => <span>{record.name}</span>}
          onToggleColumn={() => undefined}
        />
      </LocaleProvider>,
    );
    const qualified = screen.getByRole("region", { name: "Qualified" });

    expect(qualified).toHaveTextContent(
      englishCopy["lead.boardCountsNoScoreFilter"],
    );
    expect(
      qualified.querySelector(".board-col-count:not([hidden])"),
    ).toBeNull();
  });
});
