/** @vitest-environment happy-dom */
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import { emptyRollup, jsonResponse } from "../../testing/company.fixtures";
import { renderWithQueryClient } from "../../testing/queryrender";
import { StoryProviders, storyQueryClient } from "../../testing/story-utils";
import { GroupTotalsPanel } from "./companies.hierarchy";

type Rollup = components["schemas"]["CompanyHierarchyRollup"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// The server answers each period with its own won total and window. The
// pipeline is the same figure under every period, as the server sends it.
function answerFor(params: URLSearchParams): Rollup {
  const base = { ...emptyRollup, aggregated_account_count: 3 } as Rollup;
  const pipeline = { amount_minor: 480_000, currency: "EUR" };
  if (params.has("period_year")) {
    return {
      ...base,
      weighted_pipeline: pipeline,
      closed_won: { amount_minor: 9_000_000, currency: "EUR" },
      closed_won_period: {
        ...base.closed_won_period,
        grain: "year",
        label: "2026",
        chosen: true,
        previous: "2025",
      },
    };
  }
  if (params.get("period_quarter") === "2026-Q1") {
    return {
      ...base,
      weighted_pipeline: pipeline,
      closed_won: { amount_minor: 300_000, currency: "EUR" },
      closed_won_period: {
        ...base.closed_won_period,
        label: "2026-Q1",
        chosen: true,
        previous: "2025-Q4",
        next: "2026-Q2",
      },
    };
  }
  return {
    ...base,
    weighted_pipeline: pipeline,
    closed_won: { amount_minor: 120_000, currency: "EUR" },
  };
}

function stubRollup(): URLSearchParams[] {
  const asked: URLSearchParams[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const url = new URL(request.url);
      if (url.pathname.endsWith("/hierarchy-rollup")) {
        asked.push(url.searchParams);
        return jsonResponse(answerFor(url.searchParams));
      }
      return jsonResponse({});
    }),
  );
  return asked;
}

describe("GroupTotalsPanel periods", () => {
  it("reads the quarter under way by default and says the pipeline is today's", async () => {
    const asked = stubRollup();
    renderWithQueryClient(<GroupTotalsPanel companyId="o-1" />);

    await waitFor(() => expect(screen.getByText("€1,200")).toBeTruthy());
    expect(screen.getByText(englishCopy["rollup.closedWon"])).toBeTruthy();
    expect(
      screen.getByText(englishCopy["rollup.weightedPipeline"]),
    ).toBeTruthy();
    expect(
      screen.getByText(
        /^Won in Q2 2026 by the day of the win\. Weighted deal value covers the open deals today\./,
      ),
    ).toBeTruthy();
    expect([...asked[0].keys()]).toEqual(["scope"]);
  });

  it("asks for the year under way by the server's own label and moves only the won figure", async () => {
    const asked = stubRollup();
    const user = userEvent.setup();
    renderWithQueryClient(<GroupTotalsPanel companyId="o-1" />);
    await waitFor(() => expect(screen.getByText("€1,200")).toBeTruthy());

    await user.click(
      screen.getByRole("combobox", {
        name: englishCopy["rollup.period.label"],
      }),
    );
    await user.click(screen.getByRole("option", { name: "Year" }));

    await waitFor(() => expect(screen.getByText("Won in 2026")).toBeTruthy());
    expect(screen.getByText("€90,000")).toBeTruthy();
    expect(screen.getByText("€4,800")).toBeTruthy();
    expect(asked.at(-1)?.get("period_year")).toBe("2026");
  });

  it("steps back to the period before and refuses a step past the one under way", async () => {
    const asked = stubRollup();
    const user = userEvent.setup();
    renderWithQueryClient(<GroupTotalsPanel companyId="o-1" />);
    await waitFor(() => expect(screen.getByText("€1,200")).toBeTruthy());
    const forward = screen.getByRole("button", {
      name: englishCopy["rollup.period.next"],
    });
    expect(forward.getAttribute("aria-disabled")).toBe("true");

    await user.click(screen.getByRole("button", { name: "Show Q1 2026" }));

    await waitFor(() =>
      expect(screen.getByText("Won in Q1 2026")).toBeTruthy(),
    );
    expect(asked.at(-1)?.get("period_quarter")).toBe("2026-Q1");
    expect(screen.getByRole("button", { name: "Show Q2 2026" })).toBeTruthy();
  });
});

describe("GroupTotalsPanel partial won figure", () => {
  it("marks the won figure partial and names the deals it leaves out", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) =>
        jsonResponse(
          new URL(request.url).pathname.endsWith("/hierarchy-rollup")
            ? {
                ...answerFor(new URL(request.url).searchParams),
                closed_won_coverage: {
                  aggregates: ["closed_won"],
                  partial: true,
                  no_value_deals: 1,
                  no_rate_deals: 2,
                  missing_currencies: ["JPY"],
                },
              }
            : {},
        ),
      ),
    );
    renderWithQueryClient(<GroupTotalsPanel companyId="o-1" />);

    await waitFor(() => expect(screen.getByText("Partial")).toBeTruthy());
    expect(
      screen.getByText("2 deals have no exchange rate (JPY)"),
    ).toBeTruthy();
  });
});

describe("GroupTotalsPanel while a new grain loads", () => {
  it("holds the arrows until the answer for the picked grain arrives", async () => {
    let release: () => void = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    const asked: URLSearchParams[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const url = new URL(request.url);
        if (!url.pathname.endsWith("/hierarchy-rollup")) {
          return jsonResponse({});
        }
        asked.push(url.searchParams);
        if (url.searchParams.has("period_year")) {
          await held;
        }
        return jsonResponse(answerFor(url.searchParams));
      }),
    );
    const user = userEvent.setup();
    renderWithQueryClient(<GroupTotalsPanel companyId="o-1" />);
    await waitFor(() => expect(screen.getByText("€1,200")).toBeTruthy());

    await user.click(
      screen.getByRole("combobox", {
        name: englishCopy["rollup.period.label"],
      }),
    );
    await user.click(screen.getByRole("option", { name: "Year" }));
    const back = screen.getByRole("button", { name: "Show Q1 2026" });
    await waitFor(() => expect(back.getAttribute("aria-busy")).toBe("true"));
    await user.click(back);
    expect(asked.some((params) => params.has("period_quarter"))).toBe(false);

    release();
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Show 2025" })).toBeTruthy(),
    );
  });
});

describe("GroupTotalsPanel for a company alone", () => {
  function answering(answer: () => Response | Promise<Response>) {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => answer()),
    );
    return renderWithQueryClient(<GroupTotalsPanel companyId="o-1" />);
  }

  it("draws nothing when no other company is under it", async () => {
    const client = storyQueryClient();
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse(emptyRollup)),
    );
    const { container } = render(
      <StoryProviders client={client}>
        <div data-testid="around">
          <GroupTotalsPanel companyId="o-1" />
        </div>
      </StoryProviders>,
    );
    await waitFor(() =>
      expect(client.getQueryState(["rollup", "o-1", null])?.status).toBe(
        "success",
      ),
    );
    expect(container.querySelector("[data-testid='around']")?.textContent).toBe(
      "",
    );
  });

  it("draws nothing while the read is under way", () => {
    const { container } = answering(() => new Promise<Response>(() => {}));
    expect(container.textContent).toBe("");
  });

  it("says a failed read inside its own card, with a retry", async () => {
    answering(() =>
      jsonResponse({ title: "x", status: 503, code: "unavailable" }, 503),
    );
    expect(
      await screen.findByRole("button", { name: englishCopy["common.retry"] }),
    ).toBeTruthy();
    expect(screen.getByText(englishCopy["co.groupTotals.title"])).toBeTruthy();
  });
});

describe("GroupTotalsPanel hidden companies and failed periods", () => {
  it("counts the companies it had to leave out", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) =>
        jsonResponse({
          ...answerFor(new URL(request.url).searchParams),
          restricted_excluded: [
            { id: "o-8", display_name: "Hidden one" },
            { id: "o-9", display_name: "Hidden two" },
          ],
        }),
      ),
    );
    renderWithQueryClient(<GroupTotalsPanel companyId="o-1" />);
    expect(
      await screen.findByText(/^2 hidden companies are not included\./),
    ).toBeTruthy();
    expect(screen.queryByText(/Hidden one/)).toBeNull();
  });

  it("keeps the period control when a picked period fails", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const { searchParams } = new URL(request.url);
        return searchParams.has("period_quarter")
          ? jsonResponse({ title: "x", status: 503, code: "unavailable" }, 503)
          : jsonResponse(answerFor(searchParams));
      }),
    );
    const user = userEvent.setup();
    renderWithQueryClient(<GroupTotalsPanel companyId="o-1" />);
    await user.click(
      await screen.findByRole("button", { name: "Show Q1 2026" }),
    );
    expect(
      await screen.findByRole("button", { name: englishCopy["common.retry"] }),
    ).toBeTruthy();
    expect(screen.queryByText("€1,200")).toBeNull();
    expect(
      screen.getByRole("combobox", {
        name: englishCopy["rollup.period.label"],
      }),
    ).toBeTruthy();
  });
});
