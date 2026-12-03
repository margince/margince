/** @vitest-environment happy-dom */
import { focusManager } from "@tanstack/react-query";
import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { AnalyticsScreen } from "./analytics";
import { parseDerivationQuery } from "./analytics.explain";
import {
  derivationCellCurrency,
  derivationColumns,
} from "./analytics.explain.cells";
import { REPORT_SCHEMA } from "./analytics.questions.testkit";
import { type ReportsStubOpts, render, reportsStub } from "./analytics.testkit";

// "Explain this number" in both of its hosts: the panel under a report card,
// which resolves the RESULT's handle, and the drawer beside a row, which
// resolves that ROW's. The two share one body, so what each test proves about
// the body holds for both; what is host-specific is which handle is read.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// A row's own handle binds more than the result's does: the report-level link
// the testkit mints carries no pipeline, so a request that names one came from
// the row.
const ROW_HANDLE =
  "/v1/reports/pipeline-current/derivation?by=stage_id&agg=count::deal_count&stage_id=pl-s1&pipeline_id=pl";

const stageRow = (extra: Record<string, unknown> = {}) => ({
  stage_id: "pl-s1",
  raw_minor: 100000,
  deal_count: 2,
  ...extra,
});

const derivation = (extra: Record<string, unknown> = {}) => ({
  report: "pipeline-current",
  definition: "Sum over open deals",
  plan: {},
  columns: ["label"],
  rows: [{ label: "Fleet retrofit" }],
  ...extra,
});

type User = ReturnType<typeof userEvent.setup>;

// The report cards live behind the Deals tab; Forecast is where a reader lands.
async function openPipeline(user: User) {
  await user.click(await screen.findByRole("button", { name: "Pipeline" }));
}

// Every card on the Deals tab carries its own panel toggle. The stage table's
// card is the one the rows below belong to.
async function openPanel(user: User) {
  await openPipeline(user);
  const card = await screen.findByRole("region", {
    name: en["analytics.reportDeals"],
  });
  await user.click(
    await within(card).findByRole("button", { name: en["explain.open"] }),
  );
}

async function openRowDrawer(user: User) {
  await openPipeline(user);
  await user.click(
    await screen.findByRole("button", { name: "Explain Qualify" }),
  );
  return screen.findByRole("dialog");
}

describe("the result's explain panel", () => {
  it("fetches the derivation and renders source rows, not raw JSON", async () => {
    const user = userEvent.setup({ delay: null });
    const derivationUrls: string[] = [];
    vi.stubGlobal(
      "fetch",
      reportsStub({
        onDerivation: (u) => derivationUrls.push(u),
        derivation: derivation(),
      }),
    );
    render(<AnalyticsScreen />);
    await openPanel(user);
    expect(await screen.findByText("Fleet retrofit")).toBeTruthy();
    expect(screen.queryByText(/"plan":/)).toBeNull();
    // The equality predicate from derivation_url must survive to the request —
    // by/agg alone would explain the wrong slice.
    expect(derivationUrls[0]).toContain("stage_id=pl-s1");
    expect(derivationUrls[0]).toContain("by=stage_id");
  });

  // A link minted before the handle carried an instant. The figures were
  // recomputed at a NEW moment, so a rate sheet effective in between makes them
  // disagree with the number they explain.
  it("says the figures were recalculated when the link pinned no instant", async () => {
    const user = userEvent.setup({ delay: null });
    vi.stubGlobal(
      "fetch",
      reportsStub({ derivation: derivation({ as_of_pinned: false }) }),
    );
    render(<AnalyticsScreen />);
    await openPanel(user);
    expect(await screen.findByText(en["explain.mayHaveMoved"])).toBeTruthy();
    // Saying they were recomputed is the fix; withholding them is not.
    expect(screen.getByText("Fleet retrofit")).toBeTruthy();
  });

  // A caveat on every drill-through is a caveat nobody reads.
  it("stays silent when the link pinned the headline's instant", async () => {
    const user = userEvent.setup({ delay: null });
    vi.stubGlobal(
      "fetch",
      reportsStub({ derivation: derivation({ as_of_pinned: true }) }),
    );
    render(<AnalyticsScreen />);
    await openPanel(user);
    expect(await screen.findByText("Fleet retrofit")).toBeTruthy();
    expect(screen.queryByText(en["explain.mayHaveMoved"])).toBeNull();
  });
});

describe("a row's explain drawer", () => {
  it("states the zone of the pinned instant as a name and offset, not the IANA id", async () => {
    const user = userEvent.setup({ delay: null });
    vi.stubGlobal(
      "fetch",
      reportsStub({
        stageRows: [stageRow({ derivation_url: ROW_HANDLE })],
        derivation: derivation({ as_of: "2026-09-05T10:30:00Z" }),
      }),
    );
    render(<AnalyticsScreen />);
    const drawer = within(await openRowDrawer(user));
    expect(
      await drawer.findByText(/12:30.*Central European Summer Time · UTC\+2/),
    ).toBeTruthy();
    expect(drawer.queryByText(/Europe\/Berlin/)).toBeNull();
  });

  it("requests the row's own handle, not the result's", async () => {
    const user = userEvent.setup({ delay: null });
    const derivationUrls: string[] = [];
    vi.stubGlobal(
      "fetch",
      reportsStub({
        stageRows: [stageRow({ derivation_url: ROW_HANDLE })],
        onDerivation: (u) => derivationUrls.push(u),
        derivation: derivation(),
      }),
    );
    render(<AnalyticsScreen />);
    const drawer = await openRowDrawer(user);
    expect(await within(drawer).findByText("Fleet retrofit")).toBeTruthy();
    expect(derivationUrls).toHaveLength(1);
    expect(derivationUrls[0]).toContain("pipeline_id=pl");
    expect(derivationUrls[0]).toContain("stage_id=pl-s1");
    // The drawer names the figure it explains, so the reader who pressed
    // "Explain Qualify" can see that Qualify is what opened.
    expect(within(drawer).getByText("Qualify")).toBeTruthy();
  });

  it("draws no trigger on a row the server sent without a handle", async () => {
    vi.stubGlobal("fetch", reportsStub({ stageRows: [stageRow()] }));
    render(<AnalyticsScreen />);
    await openPipeline(userEvent.setup());
    // The row itself renders, door and all: only the trigger is absent.
    expect(await screen.findByRole("link", { name: /2/ })).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: "Explain Qualify" }),
    ).toBeNull();
  });

  it("puts a trigger on a forecast tile whose row carries a handle", async () => {
    vi.stubGlobal(
      "fetch",
      reportsStub({
        forecastRows: [
          {
            win_probability_band: "90_plus",
            raw_minor: 100000,
            deal_count: 1,
            derivation_url: ROW_HANDLE,
          },
        ],
      }),
    );
    render(<AnalyticsScreen />);
    await openPipeline(userEvent.setup());
    expect(
      await screen.findByRole("button", { name: "Explain 90% or more" }),
    ).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: "Explain 60 to 89%" }),
    ).toBeNull();
    // A tile with no handle draws no source slot at all, not an empty one.
    expect(document.querySelectorAll(".stat-card-source")).toHaveLength(1);
  });

  // A row whose group key is NULL binds it as `isnull`, once per unset key; a
  // client keeping only the last would explain a broader slice than the row.
  it("forwards every unset group key of a no-company, unpriced row", async () => {
    const user = userEvent.setup({ delay: null });
    const derivationUrls: string[] = [];
    vi.stubGlobal(
      "fetch",
      reportsStub({
        companyRows: [
          {
            company_id: null,
            currency: null,
            deal_count: 1,
            derivation_url:
              "/v1/reports/open-deals-per-company/derivation?by=company_id&by=currency&agg=count::deal_count&isnull=company_id&isnull=currency",
          },
        ],
        onDerivation: (u) => derivationUrls.push(u),
        derivation: derivation(),
      }),
    );
    render(<AnalyticsScreen />);
    await openPipeline(user);
    await user.click(
      await screen.findByRole("button", { name: "Explain No company" }),
    );
    await screen.findByText("Fleet retrofit");
    expect(derivationUrls[0]).toContain("isnull=company_id");
    expect(derivationUrls[0]).toContain("isnull=currency");
  });

  it("explains a band tile through its own row's derivation", async () => {
    const user = userEvent.setup({ delay: null });
    const derivationUrls: string[] = [];
    vi.stubGlobal(
      "fetch",
      reportsStub({
        forecastRows: [
          {
            win_probability_band: "zero",
            raw_minor: 100000,
            deal_count: 1,
            derivation_url:
              "/v1/reports/forecast/derivation?by=win_probability_band&agg=count::deal_count",
          },
        ],
        onDerivation: (u) => derivationUrls.push(u),
        derivation: derivation(),
      }),
    );
    render(<AnalyticsScreen />);
    await openPipeline(user);
    await user.click(await screen.findByRole("button", { name: "Explain 0%" }));
    await screen.findByText("Fleet retrofit");
    expect(derivationUrls[0]).toContain("by=win_probability_band");
  });

  // Two no-company rows, one per currency, are two triggers a reader must be
  // able to tell apart; a project with no name still gets a noun.
  it("names each trigger apart, with a noun where the row has no name", async () => {
    vi.stubGlobal(
      "fetch",
      reportsStub({
        companyRows: [
          {
            company_id: null,
            currency: "EUR",
            deal_count: 1,
            derivation_url: ROW_HANDLE,
          },
          {
            company_id: null,
            currency: "USD",
            deal_count: 1,
            derivation_url: ROW_HANDLE,
          },
        ],
        commitmentRows: [
          {
            project_id: "p1",
            name: "",
            phase: "delivering",
            derivation_url: ROW_HANDLE,
          },
        ],
      }),
    );
    render(<AnalyticsScreen />);
    const user = userEvent.setup({ delay: null });
    await openPipeline(user);
    expect(
      await screen.findByRole("button", { name: "Explain No company EUR" }),
    ).toBeTruthy();
    expect(
      screen.getByRole("button", { name: "Explain No company USD" }),
    ).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Delivery" }));
    expect(
      await screen.findByRole("button", { name: "Explain Project" }),
    ).toBeTruthy();
  });

  // The frame travels with the handle: rows opened under EUR stay written in
  // EUR when a refetch reports the installation in another base currency.
  it("keeps the frame it opened with across a refetch", async () => {
    const user = userEvent.setup({ delay: null });
    const opts: ReportsStubOpts = {
      stageRows: [stageRow({ derivation_url: ROW_HANDLE })],
      derivation: derivation({
        columns: ["label", "amount_base_minor"],
        rows: [{ label: "Fleet retrofit", amount_base_minor: 500000 }],
      }),
    };
    let runs = 0;
    opts.onRun = (key) => {
      if (key === "pipeline-current") runs += 1;
    };
    vi.stubGlobal("fetch", reportsStub(opts));
    render(<AnalyticsScreen />);
    const drawer = await openRowDrawer(user);
    expect(await within(drawer).findByText("€5,000")).toBeTruthy();
    opts.baseCurrency = "USD";
    act(() => {
      focusManager.setFocused(false);
      focusManager.setFocused(true);
    });
    await waitFor(() => expect(runs).toBe(2));
    expect(within(drawer).getByText("€5,000")).toBeTruthy();
    expect(within(drawer).queryByText("$5,000.00")).toBeNull();
    act(() => focusManager.setFocused(undefined));
  });

  // The report refetches on focus and mints a new handle with a new instant;
  // an open drawer keeps explaining the figure the reader opened it on.
  it("keeps the handle it opened with across a refetch", async () => {
    const user = userEvent.setup({ delay: null });
    const derivationUrls: string[] = [];
    const rows = [stageRow({ derivation_url: ROW_HANDLE })];
    let runs = 0;
    vi.stubGlobal(
      "fetch",
      reportsStub({
        stageRows: rows,
        onRun: (key) => {
          if (key === "pipeline-current") runs += 1;
        },
        onDerivation: (u) => derivationUrls.push(u),
        derivation: derivation(),
      }),
    );
    render(<AnalyticsScreen />);
    const drawer = await openRowDrawer(user);
    await within(drawer).findByText("Fleet retrofit");
    rows[0] = stageRow({ derivation_url: `${ROW_HANDLE}&as_of=later` });
    act(() => {
      focusManager.setFocused(false);
      focusManager.setFocused(true);
    });
    await waitFor(() => expect(runs).toBe(2));
    expect(derivationUrls.some((u) => u.includes("as_of=later"))).toBe(false);
    expect(within(drawer).getByText("Fleet retrofit")).toBeTruthy();

    // Opened afresh, it takes the handle the row carries now.
    await user.keyboard("{Escape}");
    await user.click(screen.getByRole("button", { name: "Explain Qualify" }));
    await waitFor(() =>
      expect(derivationUrls.some((u) => u.includes("as_of=later"))).toBe(true),
    );
    act(() => focusManager.setFocused(undefined));
  });

  it("closes on Escape and hands focus back to its trigger", async () => {
    const user = userEvent.setup({ delay: null });
    vi.stubGlobal(
      "fetch",
      reportsStub({
        stageRows: [stageRow({ derivation_url: ROW_HANDLE })],
        derivation: derivation(),
      }),
    );
    render(<AnalyticsScreen />);
    const drawer = await openRowDrawer(user);
    await within(drawer).findByText("Fleet retrofit");
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Explain Qualify" }),
    );
  });
});

// The body both hosts share: what a mask took out, and what a cap left off.
describe("what the explanation owns up to", () => {
  async function drawerWith(
    extra: Record<string, unknown>,
    settled = "Fleet retrofit",
  ) {
    const user = userEvent.setup({ delay: null });
    vi.stubGlobal(
      "fetch",
      reportsStub({
        stageRows: [stageRow({ derivation_url: ROW_HANDLE })],
        derivation: derivation(extra),
      }),
    );
    render(<AnalyticsScreen />);
    const drawer = await openRowDrawer(user);
    await within(drawer).findByText(settled);
    return drawer;
  }

  it("says how many records a field mask left out of the figure", async () => {
    const drawer = await drawerWith({ excluded_by_permission: 2 });
    expect(
      within(drawer).getByText(
        en["explain.excluded_other"].replace("{count}", "2"),
      ),
    ).toBeTruthy();
  });

  // Zero means a mask applied and took nothing: there is nothing to own up to.
  it("says nothing when the mask excluded no record", async () => {
    const drawer = await drawerWith({ excluded_by_permission: 0 });
    expect(within(drawer).queryByText(/left out of this number/)).toBeNull();
  });

  // Null is "no mask applied", which is further still from anything excluded.
  it("says nothing when no mask applied", async () => {
    const drawer = await drawerWith({ excluded_by_permission: null });
    expect(within(drawer).queryByText(/left out of this number/)).toBeNull();
  });

  // A capped answer that returned no rows still matched some: "none" is false.
  it("counts what the cap left off even when no row came back", async () => {
    const drawer = await drawerWith(
      { rows: [], total_rows: 5 },
      en["state.partialCount"].replace("{count}", "5"),
    );
    expect(within(drawer).queryByText(en["common.empty"])).toBeNull();
  });

  // The label names the record a row stands for, and that is the report's kind.
  it("heads the record column Deal for a deal report", async () => {
    const drawer = await drawerWith({
      columns: ["label"],
      rows: [{ label: "Fleet retrofit" }],
    });
    expect(
      within(drawer).getByRole("columnheader", { name: "Deal" }),
    ).toBeTruthy();
  });

  it("heads the record column Project for a delivery report", async () => {
    const drawer = await drawerWith({
      report: "project-commitments",
      columns: ["label"],
      rows: [{ label: "Fleet retrofit" }],
    });
    expect(
      within(drawer).getByRole("columnheader", { name: "Project" }),
    ).toBeTruthy();
  });

  it("heads the partner column apart from the company column", async () => {
    const drawer = await drawerWith({
      columns: ["label", "company_id", "partner_company_id"],
      rows: [{ label: "Fleet retrofit" }],
    });
    const headers = within(drawer)
      .getAllByRole("columnheader")
      .map((header) => header.textContent);
    expect(headers).toEqual([
      "Deal",
      "Company",
      en["analytics.field.partner_company_id"],
    ]);
  });

  // The row's `currency` is the deal's own, so a converted column says it is not.
  it("names the base currency over converted money and only there", async () => {
    const drawer = await drawerWith({
      columns: ["label", "amount_base_minor", "amount_minor", "currency"],
      rows: [
        {
          label: "Fleet retrofit",
          amount_base_minor: 736000,
          amount_minor: 800000,
          currency: "USD",
        },
      ],
    });
    const headers = within(drawer)
      .getAllByRole("columnheader")
      .map((header) => header.textContent);
    expect(headers).toEqual([
      "Deal",
      "Deal value (EUR)",
      "Deal value",
      "Currency",
    ]);
  });

  // The server caps the rows and still counts them all; a capped list that
  // did not say so would read as the whole set.
  it("states the rows the cap left off", async () => {
    const drawer = await drawerWith({ total_rows: 1201 });
    expect(
      within(drawer).getByText(
        en["state.partialCount"].replace("{count}", "1,200"),
      ),
    ).toBeTruthy();
  });

  // The server's sentence names aggregate aliases and wire keys, in English.
  const plan = (predicates: Record<string, string>) => ({
    aggregates: [
      { fn: "sum", field: "amount_base_minor", as: "raw_minor" },
      { fn: "count", as: "deal_count" },
    ],
    predicates,
  });
  const SERVER_SENTENCE =
    "Over open deals: the sum of amount_base_minor as raw_minor.";

  it("says what the figure counts in the reader's words, from the plan", async () => {
    const drawer = await drawerWith({
      definition: SERVER_SENTENCE,
      plan: plan({ close_month: "2026-12" }),
    });
    expect(
      within(drawer).getByText(
        `${en["analytics.reportDeals"]}: Sum (Converted amount), Count.`,
      ),
    ).toBeTruthy();
    expect(within(drawer).getByText(/Close month: 2026-12/)).toBeTruthy();
    expect(within(drawer).queryByText(/raw_minor/)).toBeNull();
  });

  it("keeps the server's sentence for a plan naming a field it has no words for", async () => {
    const drawer = await drawerWith({
      definition: SERVER_SENTENCE,
      plan: plan({ mystery_key: "x" }),
    });
    expect(within(drawer).getByText(SERVER_SENTENCE)).toBeTruthy();
  });

  it("shows no source-row column it has no name for", async () => {
    const drawer = await drawerWith({
      columns: ["label", "close_month", "mystery_key"],
      rows: [
        { label: "Fleet retrofit", close_month: "2026-12", mystery_key: "x" },
      ],
    });
    const headers = within(drawer)
      .getAllByRole("columnheader")
      .map((header) => header.textContent);
    expect(headers).toEqual(["Deal", "Close month"]);
  });
});

describe("parseDerivationQuery", () => {
  it("pulls by/agg + predicate params from a derivation_url", () => {
    const q = parseDerivationQuery(
      "/v1/reports/deals-by-stage/derivation?by=stage_id&agg=sum:amount_minor:raw&stage_id=s1",
    );
    expect(q.by).toEqual(["stage_id"]);
    expect(q.agg).toEqual(["sum:amount_minor:raw"]);
    expect(q.stage_id).toBe("s1");
  });

  it("keeps every value of a repeated predicate", () => {
    const q = parseDerivationQuery(
      "/v1/reports/x/derivation?by=a&by=b&isnull=a&isnull=b&stage_id=s1",
    );
    expect(q.isnull).toEqual(["a", "b"]);
    expect(q.stage_id).toBe("s1");
  });
});

// A drill-through row carries money in two different currencies at once, and
// which one a cell is written in depends on the COLUMN.
//
// `pipeline-current` converts server-side and exposes `amount_base_minor`, in
// the installation's base currency. The forecast does not convert: it exposes
// the deal's own `amount_minor` with the currency it was written in on the
// same row. Formatting both against the base currency puts a euro sign on a
// dollar deal — a wrong number wearing a right-looking symbol.
describe("drill-through money", () => {
  // What the server marks each column as, across the deal and project reports.
  const MONEY = Object.assign(
    {},
    ...REPORT_SCHEMA.entities.map((entity) => entity.money),
  );

  it("writes a converted measure in the base currency", () => {
    const row = { amount_base_minor: 500000, currency: "USD" };
    expect(derivationCellCurrency("amount_base_minor", row, "EUR", MONEY)).toBe(
      "EUR",
    );
  });

  it("writes an unconverted measure in the deal's own currency", () => {
    const row = { amount_minor: 500000, currency: "USD" };
    expect(derivationCellCurrency("amount_minor", row, "EUR", MONEY)).toBe(
      "USD",
    );
  });

  // The two project measures are named `_minor` and are already folded into
  // the base currency. The name says native and the served mark says
  // converted.
  //
  // The served mark is the one that is right. A row carrying a currency beside
  // them would otherwise stamp it on a converted total.
  it("writes a converted measure named _minor in the base currency", () => {
    const row = { open_deal_value_minor: 500000, currency: "USD" };
    expect(
      derivationCellCurrency("open_deal_value_minor", row, "EUR", MONEY),
    ).toBe("EUR");
    expect(
      derivationCellCurrency("won_deal_value_minor", row, "EUR", MONEY),
    ).toBe("EUR");
  });

  // A row that names no currency has nothing to write the figure in. Falling
  // back to the base currency would be a guess presented as a fact.
  it("names no currency for an unconverted measure on a row without one", () => {
    expect(derivationCellCurrency("amount_minor", {}, "EUR", MONEY)).toBeNull();
    expect(
      derivationCellCurrency("amount_minor", { currency: "" }, "EUR", MONEY),
    ).toBeNull();
  });
});

// The id is noise beside a name — but only when every row HAS one. Labelling
// is per row, so a reader who may not read one record gets a label column
// with a gap in it.
describe("drill-through columns", () => {
  const shaped = (columns: string[], rows: Record<string, unknown>[]) =>
    ({ columns, rows }) as unknown as Parameters<typeof derivationColumns>[0];

  it("drops the id once every row is named", () => {
    expect(
      derivationColumns(
        shaped(
          ["id", "label", "amount_minor"],
          [
            { id: "a", label: "Acme" },
            { id: "b", label: "Globex" },
          ],
        ),
      ),
    ).toEqual(["label", "amount_minor"]);
  });

  // The row whose name was withheld is the one a reader can least account
  // for. Dropping the id here would leave it showing a blank and nothing else.
  it("keeps the id when any row's name was withheld", () => {
    expect(
      derivationColumns(
        shaped(
          ["id", "label", "amount_minor"],
          [{ id: "a", label: "Acme" }, { id: "b" }],
        ),
      ),
    ).toEqual(["label", "id", "amount_minor"]);
  });

  // A plan may select the name after every measure; the reader still needs to
  // know which record a row is before what it is worth.
  it("leads with the record's name whatever order the plan selected", () => {
    expect(
      derivationColumns(
        shaped(
          ["currency", "owner_id", "amount_base_minor", "label"],
          [{ label: "Acme" }],
        ),
      ),
    ).toEqual(["label", "currency", "owner_id", "amount_base_minor"]);
  });

  it("puts the deal's own company right after the record", () => {
    expect(
      derivationColumns(
        shaped(
          [
            "id",
            "label",
            "close_month",
            "currency",
            "partner_company_id",
            "company_id",
            "amount_base_minor",
          ],
          [{ id: "a", label: "Acme" }],
        ),
      ),
    ).toEqual([
      "label",
      "company_id",
      "close_month",
      "currency",
      "partner_company_id",
      "amount_base_minor",
    ]);
  });

  it("keeps the id when no row could be named", () => {
    expect(
      derivationColumns(shaped(["id", "amount_minor"], [{ id: "a" }])),
    ).toEqual(["id", "amount_minor"]);
  });
});
