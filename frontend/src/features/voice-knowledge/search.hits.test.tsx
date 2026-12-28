// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { SearchRoute, SearchScreen } from "./search";
import { echoedQuery } from "./searchecho";

type EmailSummary = components["schemas"]["EmailSummary"];
type SearchResult = components["schemas"]["SearchResult"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  window.location.hash = "";
});

const render = (ui: ReactNode) => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(["me"], meFixture({ rowScope: "all" }));
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
};

/** Answers every search with these hits, and records what was asked. */
function serve(hits: readonly unknown[]): string[] {
  const asked: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const url = input instanceof Request ? input.url : String(input);
      asked.push(url);
      return Response.json({
        data: hits,
        page: { next_cursor: null, has_more: false },
      });
    }),
  );
  return asked;
}

const deal = {
  type: "deal",
  id: "00000000-0000-4000-8000-0000000000d1",
  title: "Fleet retrofit",
  standing: {
    state: "open",
    stage: "Proposal",
    amount_minor: 1_200_000,
    currency: "EUR",
  },
};

const task = {
  type: "activity",
  id: "00000000-0000-4000-8000-0000000000a1",
  title: "Follow up with the new lead",
  snippet: "Ask about the second site",
};

// Deals and activities stand in the same row as a contact, with what the hit
// carries to tell look-alikes apart.
describe("deal and activity hits", () => {
  it("draws a deal in a result row with its stage and amount", async () => {
    serve([deal]);
    render(<SearchScreen q="fleet" />);
    const link = await screen.findByRole("link", { name: /Fleet retrofit/ });
    const card = link.closest(".search-row");
    if (!(card instanceof HTMLElement)) throw new Error("no result row");
    expect(within(card).getByText("Proposal")).toBeTruthy();
    expect(card.textContent).toMatch(/12,000/);
  });

  it("draws an activity in a result row, opening its panel", async () => {
    serve([task]);
    render(<SearchScreen q="follow" />);
    const open = await screen.findByRole("button", {
      name: /Follow up with the new lead/,
    });
    expect(open.closest(".search-row")).not.toBeNull();
    expect(open.getAttribute("aria-haspopup")).toBe("dialog");
    expect(screen.getByText("“Ask about the second site”")).toBeTruthy();
  });

  it("tells two same-titled tasks apart by their kind, day and record", async () => {
    const on = (id: string, name: string) => ({
      ...task,
      id,
      snippet: undefined,
      activity: {
        kind: "task",
        occurred_at: "2026-11-28T12:00:00Z",
        occurred_precision: "day",
        linked: { entity_type: "company", id: `${id}c`, name },
      },
    });
    serve([
      on("00000000-0000-4000-8000-0000000000a2", "Brandt Automotive GmbH"),
      on("00000000-0000-4000-8000-0000000000a3", "Kiel Werft"),
    ]);
    render(<SearchScreen q="follow" />);
    const cards = await screen.findAllByRole("button", {
      name: /Follow up with the new lead/,
    });
    const lines = cards.map((open) => open.closest(".search-row")?.textContent);
    expect(lines[0]).toMatch(/Task · 28 Nov( 2026)? · Brandt Automotive GmbH/);
    expect(lines[1]).toMatch(/Task · 28 Nov( 2026)? · Kiel Werft/);
  });

  it("draws no facts row for a deal or an activity with nothing to say", async () => {
    serve([
      { type: "deal", id: deal.id, title: "Fleet retrofit" },
      { type: "activity", id: task.id, title: "Follow up with the new lead" },
    ]);
    render(<SearchScreen q="retrofit" />);
    const dealLink = await screen.findByRole("link", {
      name: /Fleet retrofit/,
    });
    const activity = screen.getByRole("button", {
      name: /Follow up with the new lead/,
    });
    for (const hit of [dealLink, activity]) {
      expect(hit.closest(".search-row")?.querySelector(".sub")).toBeNull();
    }
  });

  it("marks a task past its due day with the late badge", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2025-12-05T12:00:00Z"));
    serve([
      {
        ...task,
        activity: {
          kind: "task",
          occurred_at: "2025-11-28T12:00:00Z",
          occurred_precision: "day",
          due_at: "2025-12-03T12:00:00Z",
          due_has_time: false,
          is_done: false,
        },
      },
    ]);
    render(<SearchScreen q="follow" />);
    const open = await screen.findByRole("button", {
      name: /Follow up with the new lead/,
    });
    const card = open.closest(".search-row");
    if (!(card instanceof HTMLElement)) throw new Error("no result row");
    expect(within(card).getByText("2 days late")).toBeTruthy();
    expect(card.textContent).toContain("Task · Due 3 Dec");
  });

  it("draws an activity by its kind's icon", async () => {
    const iconOf = async (kind: string) => {
      serve([
        {
          ...task,
          activity: {
            kind,
            occurred_at: "2026-11-28T09:30:00Z",
            occurred_precision: "instant",
          },
        },
      ]);
      render(<SearchScreen q="follow" />);
      const open = await screen.findByRole("button", {
        name: /Follow up with the new lead/,
      });
      const icon = open
        .closest(".search-row")
        ?.querySelector("svg")
        ?.getAttribute("data-icon");
      cleanup();
      return icon;
    };
    const call = await iconOf("call");
    const note = await iconOf("note");
    expect(call).toMatch(/phone/);
    expect(note).not.toBe(call);
  });

  // A connector's activity says where it came from, as any other hit does; an
  // ordinary one carries no badge.
  it.each([
    ["external", "search.tier.mirrored"],
    ["unverified", "search.tier.unverified"],
  ] as const)("marks a %s activity with its tier", async (tier, key) => {
    serve([{ ...task, trust_tier: tier }]);
    render(<SearchScreen q="follow" />);
    const open = await screen.findByRole("button", {
      name: /Follow up with the new lead/,
    });
    const card = open.closest(".search-row");
    if (!(card instanceof HTMLElement)) throw new Error("no result row");
    expect(within(card).getByText(en[key])).toBeTruthy();
  });

  it("gives an ordinary activity no tier badge", async () => {
    serve([{ ...task, trust_tier: "authoritative" }]);
    render(<SearchScreen q="follow" />);
    const open = await screen.findByRole("button", {
      name: /Follow up with the new lead/,
    });
    expect(open.closest(".search-row")?.querySelector(".badge")).toBeNull();
  });
});

describe("a mail hit's time", () => {
  const mail = (over: Partial<EmailSummary>): SearchResult => ({
    type: "activity",
    id: "m-1",
    title: "Acme renewal terms",
    score: 8,
    trust_tier: "authoritative",
    email_summary: {
      activity_id: "m-1",
      occurred_at: "2026-09-03T09:15:00Z",
      occurred_precision: "instant",
      version: 1,
      subject: "Acme renewal terms",
      preview: "Acme asked again about the renewal terms.",
      counterparty: "Dana Buyer",
      direction: "inbound",
      display_status: "team",
      move: "needs_reply",
      attachment_count: 0,
      ...over,
    },
  });
  const entry = async (hit: SearchResult) => {
    serve([hit]);
    render(<SearchScreen q="acme" />);
    return screen.findByRole("button", { name: /Acme renewal terms/ });
  };

  it("names the clock time of a message logged at an instant", async () => {
    expect((await entry(mail({}))).textContent).toMatch(/\d{1,2}:\d{2}/);
  });

  it("names only the date of a message logged by its day", async () => {
    const hit = mail({
      occurred_at: "2026-09-03T12:00:00Z",
      occurred_precision: "day",
    });
    expect((await entry(hit)).textContent).not.toMatch(/\d{1,2}:\d{2}/);
  });
});

describe("the search address", () => {
  it("reads the term from ?q= when the path carries none", async () => {
    const asked = serve([]);
    window.location.hash = "#/search?q=alice";
    render(<SearchRoute />);
    expect(await screen.findByText("No matches for “alice”.")).toBeTruthy();
    expect(asked.some((url) => url.includes("q=alice"))).toBe(true);
  });

  // A link that changes only `?q=` is a new search, so the page answers the
  // new term instead of the one the reader arrived with.
  it("searches the new term when only ?q= changes", async () => {
    const asked = serve([]);
    window.location.hash = "#/search?q=alice";
    render(<SearchRoute />);
    expect(await screen.findByText("No matches for “alice”.")).toBeTruthy();
    act(() => {
      window.location.hash = "#/search?q=bob";
    });
    expect(await screen.findByText("No matches for “bob”.")).toBeTruthy();
    expect(asked.some((url) => url.includes("q=bob"))).toBe(true);
  });

  it("draws nothing before the first search, and again once the term is cleared", async () => {
    const asked = serve([]);
    window.location.hash = "#/search";
    const { container } = render(<SearchRoute />);
    expect(container.innerHTML).toBe("");
    expect(asked).toEqual([]);

    act(() => {
      window.location.hash = "#/search?q=alice";
    });
    expect(await screen.findByText("No matches for “alice”.")).toBeTruthy();

    act(() => {
      window.location.hash = "#/search";
    });
    await waitFor(() => expect(container.innerHTML).toBe(""));
  });

  // A lone "All" offers no choice, so nothing found unnarrowed shows no pills.
  it("shows no pills when the unnarrowed search finds nothing", async () => {
    serve([]);
    window.location.hash = "#/search/zzz";
    render(<SearchScreen q="zzz" />);
    expect(await screen.findByText("No matches for “zzz”.")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "All" })).toBeNull();
  });

  it("repeats a long term cut short, so the sentence stays a sentence", async () => {
    serve([]);
    const long = "x".repeat(400);
    render(<SearchScreen q={long} />);
    const said = await screen.findByText(/^No matches for/);
    expect(said.textContent).toBe(`No matches for “${"x".repeat(80)}…”.`);
  });
});

it("shows a best identifier match and retains the lead in its group", async () => {
  serve([
    { type: "company", id: "o1", title: "Example" },
    {
      type: "lead",
      id: "l1",
      title: "Lena",
      identifier_match: "prefix",
      score: 8,
    },
  ]);
  render(<SearchScreen q="lena@exam" />);
  await screen.findByRole("heading", { name: "Best match" });
  const lena = screen.getAllByRole("link", { name: /^Lena/ });
  expect(lena).toHaveLength(2);
  await userEvent.setup().click(lena[0]);
  expect(window.location.hash).toBe("#/leads/l1");
});

describe("echoedQuery", () => {
  it("keeps a short term whole and never splits a character", () => {
    expect(echoedQuery("acme")).toBe("acme");
    expect(echoedQuery("ü".repeat(81))).toBe(`${"ü".repeat(80)}…`);
  });
});
