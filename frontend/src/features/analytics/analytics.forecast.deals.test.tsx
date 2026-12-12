/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { REPORTING_FIXTURE_ZONE } from "../../testing/reporting.fixtures";
import {
  FORECAST_DEALS_ANCHOR,
  ForecastDeals,
  openForecastDeals,
} from "./analytics.forecast.deals";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function contribution(over: Record<string, unknown> = {}) {
  return {
    deal_id: "018f0000-0000-7000-8000-000000000001",
    deal_name: "Acme renewal",
    base_minor: 1_000_000,
    weighted_minor: 600_000,
    in_won: false,
    in_open: true,
    in_evidence: false,
    probability_source: "stage",
    typed_probability: 20,
    chance_in_use: 60,
    evidence_n: 20,
    signals: [{ code: "no_next_step" }],
    applied_probability: 60,
    ...over,
  };
}

function serve(body: Record<string, unknown>) {
  const fetchMock = vi.fn(
    async (_request: Request) =>
      new Response(
        JSON.stringify({
          period_start: "2026-10-01",
          period_end: "2026-12-31",
          scope_kind: "workspace",
          won_minor: 0,
          evidence_minor: 0,
          likely_threshold: 90,
          by_source: {
            stage: { open_minor: 1_000_000, weighted_minor: 600_000 },
            human: { open_minor: 0, weighted_minor: 0 },
            margince: { open_minor: 0, weighted_minor: 0 },
          },
          open_minor: 1_000_000,
          weighted_minor: 600_000,
          eligible_count: 1,
          priced_count: 1,
          confirmed_date_count: 1,
          fx_missing_count: 0,
          as_of: "2026-10-31T12:00:00Z",
          timezone: REPORTING_FIXTURE_ZONE,
          base_currency: "EUR",
          ...body,
        }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
  );
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

async function openDeals() {
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <ForecastDeals
          scope={{ kind: "workspace", label: "Whole company" }}
          period="quarter"
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  await userEvent.click(
    await screen.findByText(englishCopy["forecast.deals.open"]),
  );
}

describe("ForecastDeals", () => {
  // On a phone the rows fold into cards and the headings leave sight, so each
  // figure carries its own name.
  it("names the amount and the weighted figure for a folded row", async () => {
    serve({ self_correcting: true, contributions: [contribution()] });
    await openDeals();
    expect(
      await screen.findByText("Total we bill over the whole contract €10,000"),
    ).toBeTruthy();
    expect(screen.getByText("€6,000 weighted")).toBeTruthy();
  });

  it("says why an excluded deal adds no money, and keeps a masked one blank", async () => {
    serve({
      self_correcting: true,
      contributions: [
        contribution({
          deal_name: "Unpriced",
          base_minor: undefined,
          weighted_minor: 0,
          exclusion_reason: "unpriced",
        }),
        contribution({
          deal_id: "018f0000-0000-7000-8000-000000000002",
          deal_name: "Foreign",
          base_minor: undefined,
          weighted_minor: 0,
          exclusion_reason: "fx_missing",
        }),
        contribution({
          deal_id: "018f0000-0000-7000-8000-000000000003",
          deal_name: "Masked",
          base_minor: undefined,
        }),
      ],
    });
    await openDeals();
    const row = (name: string) =>
      screen.getByText(name).closest("tr")?.textContent ?? "";
    await screen.findByText("Unpriced");
    expect(row("Unpriced")).toContain("No amount");
    expect(row("Unpriced")).toContain("— weighted");
    expect(row("Unpriced")).not.toContain("€0");
    expect(row("Foreign")).toContain(englishCopy["forecast.fxMissing"]);
    expect(row("Foreign")).not.toContain("€0");
    expect(row("Masked")).toContain("Total we bill over the whole contract —");
    expect(row("Masked")).toContain("€6,000 weighted");
    expect(row("Masked")).not.toMatch(/No amount|Exchange rate missing/);
  });

  it("keeps the absent figure for a reason this build does not know", async () => {
    serve({
      self_correcting: true,
      contributions: [
        contribution({
          deal_name: "Newer reason",
          base_minor: undefined,
          weighted_minor: 0,
          exclusion_reason: "written_off",
        }),
      ],
    });
    await openDeals();
    await screen.findByText("Newer reason");
    const row = screen.getByText("Newer reason").closest("tr")?.textContent;
    expect(row).toContain("Total we bill over the whole contract —");
    expect(row).toContain("— weighted");
    expect(row).not.toMatch(/€0|No amount|Exchange rate missing/);
  });

  it("says how each open deal's weight was made", async () => {
    const fetchMock = serve({
      self_correcting: true,
      contributions: [
        contribution(),
        contribution({
          deal_id: "018f0000-0000-7000-8000-000000000002",
          deal_name: "Already won",
          in_open: false,
          in_won: true,
        }),
      ],
    });
    await openDeals();
    expect(
      await screen.findByText("Typed 20% · 20 recorded outcomes · uses 60%"),
    ).toBeTruthy();
    expect(
      screen.getByText(englishCopy["forecast.signal.no_next_step"]),
    ).toBeTruthy();
    expect(
      screen.queryByText(englishCopy["forecast.deals.limitedTitle"]),
    ).toBeNull();
    expect(screen.queryByText("Already won")).toBeNull();
    expect(fetchMock.mock.calls[0]?.[0].url).toContain("contributions=true");
  });

  it("names the risk-adjusted chance only when an effect moved it", async () => {
    serve({
      self_correcting: true,
      contributions: [contribution({ effect: 0.5, applied_probability: 43 })],
    });
    await openDeals();
    expect(
      await screen.findByText(
        "Typed 20% · 20 recorded outcomes · uses 60% · 43% after risk",
      ),
    ).toBeTruthy();
  });

  // The reason is the server's sentence, which an owner chart limited by the
  // same switch shows too. One no copy holds proves the page words none itself.
  it("says the rows are the reader's own in the server's words", async () => {
    const reason = "The server's one sentence for an owner chart.";
    serve({
      self_correcting: true,
      contributions_limited: true,
      contributions_limited_reason: reason,
      contributions: [contribution()],
    });
    await openDeals();
    expect(
      await screen.findByText(englishCopy["forecast.deals.limitedTitle"]),
    ).toBeTruthy();
    expect(screen.getByText(reason)).toBeTruthy();
  });

  it("states the weighted figure the panel is named for", async () => {
    serve({
      self_correcting: true,
      weighted_minor: 21_000_000,
      contributions: [
        contribution(),
        contribution({ deal_id: "018f0000-0000-7000-8000-000000000002" }),
      ],
    });
    await openDeals();
    expect(
      await screen.findByText("Weighted €210,000 from 2 open deals"),
    ).toBeTruthy();
  });

  it("names no count beside a total that includes colleagues' withheld deals", async () => {
    serve({
      self_correcting: true,
      weighted_minor: 21_000_000,
      contributions_limited: true,
      contributions: [contribution()],
    });
    await openDeals();
    expect(
      await screen.findByText("Weighted €210,000, colleagues’ deals included"),
    ).toBeTruthy();
  });

  it("says no outcome had closed before today when a stage has none recorded", async () => {
    serve({
      self_correcting: true,
      contributions: [
        contribution({
          evidence_n: 0,
          chance_in_use: 20,
          applied_probability: 20,
        }),
      ],
    });
    await openDeals();
    expect(
      await screen.findByText(
        "Typed 20% · no recorded outcome before today · uses 20%",
      ),
    ).toBeTruthy();
  });

  it("says the typed chance is used while self-correction is off", async () => {
    serve({
      self_correcting: false,
      contributions: [
        contribution({
          chance_in_use: 20,
          applied_probability: 20,
          evidence_n: undefined,
          signals: [],
          weighted_minor: 200_000,
        }),
      ],
    });
    await openDeals();
    expect(
      await screen.findByText(englishCopy["forecast.deals.introOff"]),
    ).toBeTruthy();
    expect(screen.getByText("Typed 20% · uses 20%")).toBeTruthy();
  });
});

describe("the way to the deals panel", () => {
  it("moves keyboard focus onto the panel a reading points at", async () => {
    serve({ self_correcting: true, contributions: [contribution()] });
    await openDeals();
    await screen.findByText("Acme renewal");

    openForecastDeals();

    expect(document.activeElement?.id).toBe(FORECAST_DEALS_ANCHOR);
    expect(document.activeElement?.textContent).toContain("Acme renewal");
  });
});
