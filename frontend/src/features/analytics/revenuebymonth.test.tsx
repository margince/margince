// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
/** @vitest-environment happy-dom */
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { renderDerivationCell } from "./analytics.explain.cells";
import { RevenueByMonth } from "./revenuebymonth";

const report = {
  base_currency: "EUR",
  months: ["2026-03-01", "2026-04-01"],
  rows: [
    {
      deal_id: "deal-1",
      name: "Service",
      status: "open",
      close_date_used: true,
      amounts: [5000, 10000],
    },
  ],
  totals: [5000, 10000],
  cannot_spread_count: 250,
  cannot_spread: [
    {
      deal_id: "legacy",
      name: "Typed estimate",
      status: "open",
      close_date_used: false,
      amounts: [],
      amount_minor: 40000,
      reason: "no_lines",
    },
    {
      deal_id: "editable",
      name: "With products",
      status: "open",
      writable: true,
      close_date_used: false,
      amounts: [],
      reason: "no_lines",
    },
  ],
};
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});
it("reads billing on request, shows the fallback and missing lines, and downloads the same range", async () => {
  const requests: URL[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const url = new URL(request.url);
      requests.push(url);
      return url.searchParams.get("format") === "csv"
        ? new Response("Deal,2026-03,2026-04\nService,50.00,100.00", {
            headers: { "Content-Type": "text/csv" },
          })
        : Response.json(report);
    }),
  );
  vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:revenue");
  vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <RevenueByMonth />
      </LocaleProvider>
    </QueryClientProvider>,
  );

  const table = await screen.findByRole("table", {
    name: englishCopy["revenue.title"],
  });
  expect(within(table).getByText("Service")).toBeTruthy();
  expect(
    within(table).getByText(englishCopy["revenue.closeUsed"], { exact: false }),
  ).toBeTruthy();
  expect(within(table).getByText("Total")).toBeTruthy();
  const reasons = screen.getAllByText(englishCopy["revenue.reason.no_lines"]);
  expect(reasons).toHaveLength(2);
  expect(reasons[0]?.closest("a")).toBeNull();
  expect(reasons[1]?.closest("a")?.getAttribute("href")).toContain(
    "editable?edit=products",
  );
  expect(screen.getByText(/Showing 2 of 250/)).toBeTruthy();
  await userEvent
    .setup()
    .click(screen.getByRole("button", { name: englishCopy["revenue.csv"] }));
  expect(
    requests.some(
      (url) =>
        url.pathname.endsWith("/forecast/revenue-by-month") &&
        url.searchParams.get("format") === "csv",
    ),
  ).toBe(true);
});

it("names an imported stage in the reader language in the breakdown", async () => {
  installFetchStub({
    "GET /pipelines/p1": () =>
      jsonResponse({
        id: "p1",
        name: "Sales",
        stages: [
          {
            id: "s1",
            name: "Closed Lost",
            name_translations: { vi: "Thất bại" },
          },
        ],
      }),
  });
  render(
    <StoryProviders locale="vi">
      {renderDerivationCell(
        "stage_id",
        { pipeline_id: "p1", stage_id: "s1" },
        { locale: "vi", baseCurrency: null, money: {} },
      )}
    </StoryProviders>,
  );
  expect(await screen.findByText("Thất bại")).toBeTruthy();
});
