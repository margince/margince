// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { isValidElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ListTable, PendingCell } from "../../design-system/listtable";
import { LocaleProvider, type Translator, translate, useT } from "../../i18n";
import { en } from "../../i18n/en";
import { companyNamesAnswer } from "../../testing/companynames.testkit";
import { phoneRowOf, stubWindowWidth } from "../../testing/phonerow.testkit";
import type { Deal } from "./deals";
import { dealColumns } from "./deals.columns";

// `stagesLoading` builds the table before the pipeline's stages have arrived.
function columnOf(key: string, stagesLoading = false) {
  const t: Translator = (each: string) => each;
  const stageName = stagesLoading ? undefined : new Map([["s1", "Proposal"]]);
  const column = dealColumns(t, "en", "UTC", stageName).find(
    (candidate) => candidate.key === key,
  );
  if (!column) {
    throw new Error(`the deals table has no ${key} column`);
  }
  return column;
}

const closeColumn = () => columnOf("close");

// Before every forecast day these tests name, so no close day is missed unless
// a test moves the clock past it.
const BEFORE_CLOSE = new Date("2026-02-20T12:00:00Z");

function useFixedClock(at: Date) {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(at);
  });
  afterEach(() => {
    vi.useRealTimers();
  });
}

function cellText(cell: ReactNode): string {
  const { container } = render(
    <LocaleProvider initial="en">{cell}</LocaleProvider>,
  );
  const text = container.textContent ?? "";
  cleanup();
  return text;
}

describe("the deals table close column", () => {
  useFixedClock(BEFORE_CLOSE);
  const dates = {
    closed_at: "2026-08-20T12:00:00Z",
    expected_close_date: "2026-03-02",
  };
  const deal = (status: Deal["status"]): Deal => ({
    id: "d1",
    name: "Renewal",
    pipeline_id: "p1",
    stage_id: "s1",
    source: "manual",
    captured_by: "user:u1",
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    ...dates,
    status,
  });

  it("sorts by the close day the cell shows", () => {
    expect(closeColumn().sort).toBe("close_day");
  });

  it("shows a closed deal's closed day, not its forecast", () => {
    const cell = closeColumn().cell(deal("won"));
    expect(cell).toBe("20 Aug 2026");
  });

  it("shows an open deal's forecast", () => {
    const cell = closeColumn().cell(deal("open"));
    expect(cell).toBe("2 Mar 2026");
  });
});

describe("the deals table amount column", () => {
  it("heads the column with a short label and sorts under the full contract label", () => {
    const amount = columnOf("amount");
    expect(amount.header).toBe("deals.amountColumn");
    expect(amount.sortLabel).toBe("deals.amount");
  });
});

describe("the deals table value column", () => {
  const unpriced: Deal = {
    id: "d1",
    name: "Fleet retrofit",
    pipeline_id: "p1",
    stage_id: "s1",
    source: "manual",
    captured_by: "user:u1",
    status: "open",
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    amount_minor: 8_000_000,
    currency: "USD",
  };
  const usd: Deal = {
    ...unpriced,
    amount_base_minor: 7_200_000,
    amount_base_currency: "EUR",
    amount_base_rate_date: "2026-12-10",
  };
  const valueText = (deal: Deal) => {
    const t: Translator = (key, params) => translate("en", key, params);
    const column = dealColumns(t, "en", "UTC", new Map()).find(
      (candidate) => candidate.key === "amount",
    );
    return cellText(column?.cell(deal));
  };

  it("captions a deal in another currency with the figure the sort orders by", () => {
    expect(valueText(usd)).toBe("US$80,000About €72,000");
  });

  it("adds nothing under a deal in the base currency", () => {
    expect(
      valueText({
        ...usd,
        currency: "EUR",
        amount_minor: 7_200_000,
      }),
    ).toBe("€72,000");
  });

  it("adds nothing for a deal the rate sheet cannot price or whose amount is withheld", () => {
    expect(valueText(unpriced)).toBe("US$80,000");
    expect(
      valueText({
        ...unpriced,
        amount_minor: null,
        masked_fields: ["amount_minor"],
      }),
    ).toBe(en["state.withheld"]);
  });
});

describe("a deal's row on a phone", () => {
  useFixedClock(BEFORE_CLOSE);
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  const deal: Deal = {
    id: "d1",
    name: "Fleet retrofit",
    pipeline_id: "p1",
    stage_id: "s1",
    company_id: "c-1",
    amount_minor: 4_800_000,
    currency: "EUR",
    expected_close_date: "2026-03-02",
    status: "open",
    source: "manual",
    captured_by: "user:u1",
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  };

  function DealTable({ rows }: Readonly<{ rows: readonly Deal[] }>) {
    const t = useT();
    return (
      <ListTable
        rows={rows}
        columns={dealColumns(t, "en", "UTC", new Map([["s1", "Proposal"]]))}
        rowKey={(row) => row.id}
        unit="deals"
      />
    );
  }

  function renderTable(rows: readonly Deal[]) {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async (input: RequestInfo | URL) =>
          companyNamesAnswer(
            input instanceof Request ? input.url : String(input),
            { "c-1": "Acme GmbH" },
          ) ?? new Response("{}", { status: 404 }),
      ),
    );
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    render(
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <DealTable rows={rows} />
        </LocaleProvider>
      </QueryClientProvider>,
    );
  }

  it("ends line one in the amount, then company, stage, close date and signal", async () => {
    stubWindowWidth(390);
    renderTable([deal]);
    await screen.findByText("Acme GmbH");
    const row = await phoneRowOf("Fleet retrofit");
    expect(row.end).toEqual(["€48,000"]);
    expect(row.caption).toEqual([
      "Acme GmbH",
      "Proposal",
      "2 Mar 2026",
      en["deals.lastSignalNone"],
    ]);
  });

  it("leaves out an amount, a company and a stage name it does not have", async () => {
    stubWindowWidth(390);
    renderTable([
      {
        ...deal,
        amount_minor: null,
        company_id: null,
        stage_id: "s-unnamed",
      },
    ]);
    const row = await phoneRowOf("Fleet retrofit");
    expect(row.end).toEqual([]);
    expect(row.caption).toEqual(["2 Mar 2026", en["deals.lastSignalNone"]]);
  });

  // A phone row has no column for a mark to hold, so a withheld value leaves
  // it as a missing one does.
  it("leaves out a withheld amount and company", async () => {
    stubWindowWidth(390);
    renderTable([
      {
        ...deal,
        amount_minor: null,
        company_id: null,
        masked_fields: ["amount_minor", "company_id"],
      },
    ]);
    const row = await phoneRowOf("Fleet retrofit");
    expect(row.end).toEqual([]);
    expect(row.caption).toEqual([
      "Proposal",
      "2 Mar 2026",
      en["deals.lastSignalNone"],
    ]);
  });

  it("leaves out an amount whose currency alone is withheld", async () => {
    stubWindowWidth(390);
    renderTable([{ ...deal, currency: null, masked_fields: ["currency"] }]);
    const row = await phoneRowOf("Fleet retrofit");
    expect(row.end).toEqual([]);
  });
});

describe("the deals table's warnings", () => {
  const open: Deal = {
    id: "d1",
    name: "Renewal",
    pipeline_id: "p1",
    stage_id: "s1",
    source: "manual",
    captured_by: "user:u1",
    status: "open",
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    last_activity_at: "2026-11-17T09:00:00Z",
    expected_close_date: "2026-12-06",
  };
  useFixedClock(new Date("2026-12-11T12:00:00Z"));
  afterEach(cleanup);

  it("leads a missed close day with the warning, and puts no warning under Signal", () => {
    expect(cellText(closeColumn().cell(open))).toBe("Overdue 5d6 Dec 2026");
    expect(cellText(columnOf("last_signal").cell(open))).toBe(
      "Touched 24d ago",
    );
  });

  it("states a stall under Signal as idle time, and the missed day beside the close date", () => {
    const stalled = { ...open, stalled: true };
    expect(cellText(columnOf("last_signal").cell(stalled))).toBe(
      "Stalled · 24d idle",
    );
    expect(cellText(closeColumn().cell(stalled))).toBe("Overdue 5d6 Dec 2026");
  });

  it("says no signal yet for a deal nothing has happened on", () => {
    expect(
      cellText(
        columnOf("last_signal").cell({ ...open, last_activity_at: null }),
      ),
    ).toBe(en["deals.lastSignalNone"]);
  });

  it("waits on a stage name still loading, since every deal has a stage", () => {
    const cell = columnOf("stage", true).cell({
      ...open,
      stage_id: "s-later",
    });
    expect(isValidElement(cell) && cell.type === PendingCell).toBe(true);
  });

  it("leaves a stage its loaded pipeline does not name to the table", () => {
    expect(
      columnOf("stage").cell({ ...open, stage_id: "s-later" }),
    ).toBeUndefined();
  });
});
