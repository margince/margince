/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { CompanyFinanceCard } from "./companyfinance";

const ADMIN: GrantSpec = {
  integrations: ["read", "update"],
  company: ["read", "update"],
  finance: ["read"],
};

const SUGGESTION = {
  external_id: "DOM-1",
  display_name: "Zebra Holdings",
  domain: "northwind.example",
  company: { id: "o-1", display_name: "Northwind Traders" },
  reason: "domain",
};

type Call = { method: string; path: string; body: unknown };

function json(body: unknown) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "content-type": "application/json" },
  });
}

// The backend at the HTTP boundary for an unmapped company, recording what the
// card sends.
function backend(
  allow: GrantSpec,
  suggestions: unknown[] = [SUGGESTION],
  answers: Readonly<{
    summary?: () => unknown;
    confirm?: () => Response;
  }> = {},
) {
  const calls: Call[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname.replace(/^\/v1/, "");
      const text = await request.clone().text();
      calls.push({
        method: request.method,
        path,
        body: text ? JSON.parse(text) : null,
      });
      if (path === "/me") return json(meFixture({ allow }));
      if (path === "/companies/o-1/finance-summary")
        return json(
          answers.summary?.() ?? { company_id: "o-1", state: "unmapped" },
        );
      if (path === "/companies/o-1/finance-matches")
        return json({ data: suggestions });
      if (request.method === "POST" && path === "/finance/source/matches")
        return answers.confirm?.() ?? json({ data: [SUGGESTION] });
      return json({ data: [], page: { has_more: false, next_cursor: null } });
    }),
  );
  return calls;
}

function render(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("an unmapped company's Finance tab offers a match", () => {
  it("links the suggested customer onto this company and reads the tab again", async () => {
    const calls = backend(ADMIN);
    const user = userEvent.setup();
    render(<CompanyFinanceCard companyId="o-1" lifecycle="customer" />);

    await user.click(await screen.findByTestId("finance-match-open"));
    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByText("Same domain: northwind.example"),
    ).toBeTruthy();
    await user.click(within(dialog).getByTestId("finance-match-DOM-1"));

    await waitFor(() =>
      expect(calls.find((c) => c.method === "POST")?.body).toEqual({
        matches: [{ external_id: "DOM-1", company_id: "o-1" }],
      }),
    );
    await waitFor(() =>
      expect(
        calls.filter((c) => c.path === "/companies/o-1/finance-summary"),
      ).toHaveLength(2),
    );
  });

  it("points to the accounting settings when nothing is suggested", async () => {
    backend(ADMIN, []);
    const user = userEvent.setup();
    render(<CompanyFinanceCard companyId="o-1" lifecycle="customer" />);

    await user.click(await screen.findByTestId("finance-match-open"));
    expect(
      await screen.findByText(englishCopy["finance.matchNone"]),
    ).toBeTruthy();
    expect(
      screen.getByRole("link", { name: englishCopy["finance.matchSettings"] }),
    ).toBeTruthy();
  });

  it("offers no match to a reader who cannot link customers", async () => {
    const calls = backend({ company: ["read"], finance: ["read"] });
    render(<CompanyFinanceCard companyId="o-1" lifecycle="customer" />);

    expect(
      await screen.findByText(englishCopy["finance.unmapped"]),
    ).toBeTruthy();
    await waitFor(() => expect(calls.some((c) => c.path === "/me")).toBe(true));
    expect(screen.queryByTestId("finance-match-open")).toBeNull();
  });

  it("shows the figures once the sync the link queued lands, without a reload", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let phase: "unmapped" | "linked" | "synced" = "unmapped";
    const before = "2026-11-01T09:00:00Z";
    backend(ADMIN, [SUGGESTION], {
      summary: () =>
        phase === "unmapped"
          ? { company_id: "o-1", state: "unmapped", last_synced_at: before }
          : phase === "linked"
            ? { company_id: "o-1", state: "connected", last_synced_at: before }
            : {
                company_id: "o-1",
                state: "connected",
                last_synced_at: "2026-11-01T09:05:00Z",
                net_invoiced: { amount_minor: 18642000, currency: "EUR" },
              },
      confirm: () => {
        phase = "linked";
        return json({ data: [SUGGESTION] });
      },
    });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    render(<CompanyFinanceCard companyId="o-1" lifecycle="customer" />);

    await user.click(await screen.findByTestId("finance-match-open"));
    await user.click(await screen.findByTestId("finance-match-DOM-1"));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(screen.queryByText("€186,420")).toBeNull();

    phase = "synced";
    await vi.advanceTimersByTimeAsync(3_000);
    expect(await screen.findByText("€186,420")).toBeTruthy();
  });

  it("stops reading again once the queued sync fails after a healthy reading", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    let state = "unmapped";
    const calls = backend(ADMIN, [SUGGESTION], {
      summary: () => {
        const reading = {
          company_id: "o-1",
          state,
          last_synced_at: "2026-11-01T09:00:00Z",
        };
        if (state === "connected") state = "error";
        return reading;
      },
      confirm: () => {
        state = "connected";
        return json({ data: [SUGGESTION] });
      },
    });
    const reads = () =>
      calls.filter((c) => c.path === "/companies/o-1/finance-summary").length;
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    render(<CompanyFinanceCard companyId="o-1" lifecycle="customer" />);

    await user.click(await screen.findByTestId("finance-match-open"));
    await user.click(await screen.findByTestId("finance-match-DOM-1"));
    await waitFor(() => expect(reads()).toBe(2));
    await vi.advanceTimersByTimeAsync(3_000);
    await waitFor(() => expect(reads()).toBe(3));
    await vi.advanceTimersByTimeAsync(30_000);
    expect(reads()).toBe(3);
  });

  it("says a customer linked meanwhile was not linked, and reads the list again", async () => {
    const calls = backend(ADMIN, [SUGGESTION], {
      confirm: () =>
        new Response(
          JSON.stringify({ code: "conflict", message: "linked meanwhile" }),
          {
            status: 409,
            headers: { "content-type": "application/problem+json" },
          },
        ),
    });
    const user = userEvent.setup();
    render(<CompanyFinanceCard companyId="o-1" lifecycle="customer" />);

    await user.click(await screen.findByTestId("finance-match-open"));
    await user.click(await screen.findByTestId("finance-match-DOM-1"));
    expect(
      await screen.findByText(englishCopy["financeSource.matchesStale"]),
    ).toBeTruthy();
    await waitFor(() =>
      expect(
        calls.filter((c) => c.path === "/companies/o-1/finance-matches"),
      ).toHaveLength(2),
    );
  });
});
