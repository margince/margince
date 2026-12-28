/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { steppedClock } from "../../testing/steppedclock";
import { AiUsageCard } from "./aiusage";

// The reader's zone is an input to this card, so it is injected rather than
// inherited from whatever machine runs the suite — a test that agrees with the
// runner's clock proves nothing about a reader east of it.
const viewer = vi.hoisted(() => ({ zone: "UTC" }));
vi.mock("../../format/timezone", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../format/timezone")>();
  return { ...actual, browserZone: () => viewer.zone };
});

const budget = { monthly_tokens: 1000, spent_tokens: 850, band: "degraded" };

// The card is gated on `ai_diagnostics:read`, which is what `GET /ai/usage`
// asks for — so a stub that answers every request with the usage body leaves the
// caller holding no grant, and the card correctly says it is withheld instead of
// rendering. Routing /me is what makes these tests about the BODY again.
//
// The card asked `automation:update` before the runtime's spend got an object of
// its own: a write verb guarding a GET.
const OPERATOR: GrantSpec = { ai_diagnostics: ["read"] };

function mount(
  body: unknown,
  status = 200,
  allow: GrantSpec = OPERATOR,
  routing: unknown = undefined,
) {
  const seen: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      seen.push(url);
      if (url.endsWith("/v1/me")) {
        return new Response(JSON.stringify(meFixture({ allow })), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.endsWith("/v1/ai/routing")) {
        return new Response(JSON.stringify(routing), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      return new Response(JSON.stringify(body), {
        status,
        headers: { "Content-Type": "application/json" },
      });
    }),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{children}</LocaleProvider>
    </QueryClientProvider>
  );
  render(<AiUsageCard />, { wrapper });
  return { seen };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("renders historical usage without inventing cost or duplicating the live allowance", async () => {
  mount({
    budget,
    days: [
      {
        date: "2026-07-20",
        tasks: [
          {
            task: "enrich",
            tier: "cheap_cloud",
            calls: 2,
            cached_hits: 1,
            tokens_in: 100,
            tokens_out: 20,
          },
        ],
      },
    ],
  });
  expect(await screen.findByText(en["aiTask.name.enrich"])).toBeTruthy();
  expect(screen.queryByText("850 of 1,000 tokens · 85%")).toBeNull();
  // A month nothing priced says so in words: a zero would claim a figure.
  const totals = screen.getByTestId("aiusage-totals");
  expect(within(totals).getByText("Not priced")).toBeTruthy();
  expect(
    screen.queryByRole("columnheader", { name: en["aiusage.col.cost"] }),
  ).toBeNull();
  expect(screen.queryByText(/Costs are estimates/)).toBeNull();
});

it("shows estimated cost when present independently of the current allowance band", async () => {
  mount({
    budget: { ...budget, band: "queued", spent_tokens: 1000, currency: "EUR" },
    days: [
      {
        date: "2026-07-20",
        tasks: [
          {
            task: "enrich",
            tier: "premium",
            calls: 1,
            tokens_in: 10,
            tokens_out: 2,
            cost_est_minor: 123,
          },
        ],
      },
    ],
  });
  expect(await screen.findByText(en["aiTask.name.enrich"])).toBeTruthy();
  const totals = screen.getByTestId("aiusage-totals");
  expect(within(totals).getByText(en["aiusage.col.cost"])).toBeTruthy();
  expect(within(totals).getByText("€1.23")).toBeTruthy();
  // The caveat is its own line under the totals, never glued to the figure.
  const note = screen.getByTestId("aiusage-cost-note");
  expect(note.textContent).toBe(en["aiusage.costNote"]);
  expect(totals.compareDocumentPosition(note)).toBe(
    Node.DOCUMENT_POSITION_FOLLOWING,
  );
});

it("sets every figure against the end of its column", async () => {
  mount({
    budget: { ...budget, currency: "EUR" },
    days: [
      {
        date: "2026-07-20",
        tasks: [
          {
            task: "enrich",
            tier: "premium",
            calls: 1200,
            cached_hits: 3,
            tokens_in: 960,
            tokens_out: 8,
            cost_est_minor: 123,
          },
        ],
      },
    ],
  });
  const row = await screen.findByTestId("spend-enrich-premium");
  const table = row.closest("table");
  if (!table) throw new Error("the spend is not a table");
  for (const header of [
    "Calls",
    "Tokens in / out",
    "Cached",
    "Estimated cost",
  ]) {
    expect(
      within(table).getByRole("columnheader", { name: header }).className,
    ).toContain("datatable-end");
  }
  expect(within(row).getByText("960 / 8").className).toContain("datatable-end");
  expect(within(row).getByText("1,200").className).toContain("datatable-end");
  expect(
    within(table).getByRole("columnheader", { name: "Task" }).className,
  ).not.toContain("datatable-end");
});

it("groups the spend by task, with a line per tier only where a task ran on several", async () => {
  const line = (task: string, tier: string, calls: number) => ({
    task,
    tier,
    calls,
    tokens_in: 10,
    tokens_out: 1,
  });
  mount({
    budget,
    days: [
      {
        date: "2026-07-20",
        tasks: [line("triage", "cheap_cloud", 2), line("enrich", "premium", 1)],
      },
      {
        date: "2026-07-21",
        tasks: [line("triage", "premium", 3)],
      },
    ],
  });
  const total = await screen.findByTestId("spend-triage");
  expect(within(total).getByText("5")).toBeTruthy();
  expect(within(total).getByText("20 / 2")).toBeTruthy();
  const cheap = screen.getByTestId("spend-triage-cheap_cloud");
  const premium = screen.getByTestId("spend-triage-premium");
  expect(cheap.textContent).toContain(en["aiTier.cheap_cloud"]);
  expect(premium.textContent).toContain("Premium");
  expect(total.compareDocumentPosition(cheap)).toBe(
    Node.DOCUMENT_POSITION_FOLLOWING,
  );
  expect(screen.getAllByText("AI task")).toHaveLength(1);
  const single = screen.getByTestId("spend-enrich-premium");
  expect(single.textContent).toContain(en["aiTask.name.enrich"]);
  expect(single.textContent).toContain("Premium");
});

// A total that is SHORT says so, and one that is whole does not.
//
// A call with usage and no configured rate spends real money that lands in the
// token counts and not in the dollar figure beside them. The two totals look
// identical — both are a number — and the partial one is always the smaller,
// which is the direction nobody investigates: an admin budgets from it and an
// operator reconciling against a provider bill finds a gap the product never
// mentioned.
it("says when the cost total covers only the priced calls", async () => {
  mount({
    budget: { ...budget, currency: "EUR" },
    days: [
      {
        date: "2026-07-20",
        tasks: [
          {
            task: "enrich",
            tier: "premium",
            calls: 4,
            tokens_in: 10,
            tokens_out: 2,
            cost_est_minor: 123,
            unpriced_calls: 3,
          },
        ],
      },
    ],
  });
  const note = await screen.findByTestId("aiusage-cost-note");
  // The count, not merely a caveat: "some calls are unpriced" leaves a reader
  // unable to tell one stray call from most of the window.
  expect(note.textContent).toContain(
    "3 calls had no rate and are not in this total.",
  );
});

// The mirror. Without it the case above passes against a card that stamps every
// window as partial, which teaches a reader to skip the sentence — and the one
// window where it is true reads exactly like the rest.
it("says nothing about unpriced calls when every call was priced", async () => {
  mount({
    budget: { ...budget, currency: "EUR" },
    days: [
      {
        date: "2026-07-20",
        tasks: [
          {
            task: "enrich",
            tier: "premium",
            calls: 1,
            tokens_in: 10,
            tokens_out: 2,
            cost_est_minor: 123,
          },
        ],
      },
    ],
  });
  const note = await screen.findByTestId("aiusage-cost-note");
  expect(note.textContent).not.toContain("had no rate");
});

// An empty window and a refused read are different answers, and the card owes
// each its own: "nothing was spent" is a fact about the month, while a 403 is a
// fact about the reader. The refusal reads as catalog copy because that is all a
// 403 has to offer — its detail is the permission sentinel, which says less than
// the code it arrives with.
it("distinguishes an empty window from a refused read", async () => {
  mount({ budget, days: [] });
  expect(await screen.findByText(en["aiusage.empty"])).toBeTruthy();
  cleanup();
  mount(
    {
      title: "Forbidden",
      detail: "your role does not grant update on automation",
      status: 403,
      code: "permission_denied",
    },
    403,
  );
  await waitFor(() =>
    expect(screen.getByText(en["common.permissionDenied"])).toBeTruthy(),
  );
  // The server's sentence about the grant never reaches the reader: that is
  // the authority model's shape, not an explanation.
  expect(
    screen.queryByText(/your role does not grant update on automation/),
  ).toBeNull();
});

it("names each arrow and switches the one table between tasks and days", async () => {
  const user = userEvent.setup();
  mount({
    budget: { ...budget, currency: "EUR" },
    days: [
      {
        date: "2026-07-20",
        tasks: [
          {
            task: "enrich",
            tier: "cheap_cloud",
            calls: 2,
            tokens_in: 100,
            tokens_out: 20,
            cost_est_minor: 50,
          },
          {
            task: "triage",
            tier: "premium",
            calls: 1,
            tokens_in: 7,
            tokens_out: 3,
            cost_est_minor: 25,
          },
        ],
      },
    ],
  });
  expect(
    await screen.findByRole("table", { name: en["aiusage.spendLabel"] }),
  ).toBeTruthy();
  // Each arrow keeps its own name: an icon announces as nothing.
  expect(
    screen.getByRole("button", { name: en["aiusage.prevMonth"] }),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "Next month" })).toBeTruthy();
  expect(
    screen.queryByRole("table", { name: en["aiusage.days.label"] }),
  ).toBeNull();

  const byDay = screen.getByRole("button", { name: "By day" });
  byDay.focus();
  await user.keyboard("{Enter}");
  expect(byDay.getAttribute("aria-pressed")).toBe("true");
  const days = screen.getByRole("table", { name: en["aiusage.days.label"] });
  expect(
    screen.queryByRole("table", { name: en["aiusage.spendLabel"] }),
  ).toBeNull();
  expect(within(days).getByRole("columnheader", { name: "Day" })).toBeTruthy();
  expect(
    within(days).getByRole("columnheader", { name: en["aiusage.col.cost"] }),
  ).toBeTruthy();
  // One line per day, summed over its tasks, in the reader's words.
  const day = screen.getByTestId("spend-day-2026-07-20");
  expect(day.querySelector("time[datetime='2026-07-20']")?.textContent).toBe(
    "20 Jul",
  );
  expect(days.textContent).not.toContain("2026-07-20");
  expect(within(day).getByText("3")).toBeTruthy();
  expect(within(day).getByText("107 / 23")).toBeTruthy();
  expect(within(day).getByText("€0.75")).toBeTruthy();
});

it("keeps the reader's view when they step to another month", async () => {
  const user = userEvent.setup();
  mount({
    budget,
    days: [
      {
        date: "2026-07-20",
        tasks: [
          {
            task: "enrich",
            tier: "premium",
            calls: 1,
            tokens_in: 1,
            tokens_out: 1,
          },
        ],
      },
    ],
  });
  await user.click(await screen.findByRole("button", { name: "By day" }));
  await user.click(
    screen.getByRole("button", { name: en["aiusage.prevMonth"] }),
  );
  expect(
    await screen.findByRole("table", { name: en["aiusage.days.label"] }),
  ).toBeTruthy();
  expect(
    screen.getByRole("button", { name: "By day" }).getAttribute("aria-pressed"),
  ).toBe("true");
});

it("points to the model prices only for a reader who may read them", async () => {
  const body = { budget, days: [] };
  mount(body, 200, { ...OPERATOR, ai_model_rate: ["read"] });
  expect(
    await screen.findByRole("link", { name: en["aiusage.pricesLink"] }),
  ).toHaveProperty("hash", "#/settings/models/prices");
  cleanup();
  mount(body);
  expect(await screen.findByText(en["aiusage.empty"])).toBeTruthy();
  expect(
    screen.queryByRole("link", { name: en["aiusage.pricesLink"] }),
  ).toBeNull();
});

it("keeps historical usage usable when the live allowance band is unknown", async () => {
  mount({ budget: { ...budget, band: "future-band" }, days: [] });
  expect(await screen.findByText(en["aiusage.empty"])).toBeTruthy();
});

it("withholds the spend from a principal without the diagnostics read, and asks the server for nothing", async () => {
  // Withheld, not absent: an absent spend card claims the installation spent
  // nothing. The card keeps its title and says whose figures these are — and the
  // usage read never fires, because the denial is already known.
  const { seen } = mount({ budget, days: [] }, 200, {
    automation: ["read", "update"],
  });

  expect(
    await screen.findByText(
      /only an administrator or operations user can see AI spend/i,
    ),
  ).toBeTruthy();
  expect(screen.getByRole("heading", { name: "AI spend" })).toBeTruthy();
  expect(seen.some((url) => url.includes("/ai/usage"))).toBe(false);
});

// The month window, at the boundary where the reader's calendar and UTC's
// disagree. 2026-08-31T20:00Z is already 1 September in Asia/Ho_Chi_Minh.
//
// The FIRST window is asserted, not just the steps. An unbounded query returns
// the server's UTC month, so a card that let the server choose and then stepped
// from the reader's month would disagree with itself — Previous would land on
// the month already on screen. One reading of "this month" is what is being
// held here, and it takes three assertions to see it: where the card opens,
// where one step back lands, and that there is nothing forward of the month the
// reader is standing in.
it("opens on the READER's month and steps from it, not from UTC's", async () => {
  // A frozen clock, because the wall clock is an INPUT to this card: it decides
  // which month "now" falls in, so a test that let it run would be asking a
  // different question on every run. steppedClock is the house way in — it is
  // what keeps an awaited userEvent from deadlocking against mocked timers, and
  // the reason is written down where that helper lives.
  const user = steppedClock();
  vi.setSystemTime(new Date("2026-08-31T20:00:00Z"));
  viewer.zone = "Asia/Ho_Chi_Minh";
  try {
    const { seen } = mount({ budget, days: [] });

    // September, the month the reader is in — not August, which is where UTC
    // still is and where an unbounded query would have landed.
    await waitFor(() =>
      expect(
        seen.some((url) => url.includes("from=2026-09-01&to=2026-09-30")),
      ).toBe(true),
    );
    // And the card opens on the current month, so there is nothing later.
    expect(
      (await screen.findByLabelText("Next month")).hasAttribute("disabled"),
    ).toBe(true);

    await user.click(screen.getByLabelText(en["aiusage.prevMonth"]));
    await waitFor(() =>
      expect(
        seen.some((url) => url.includes("from=2026-08-01&to=2026-08-31")),
      ).toBe(true),
    );

    // Having stepped off the reader's month, Next is a real destination again.
    await waitFor(() =>
      expect(screen.getByLabelText("Next month").hasAttribute("disabled")).toBe(
        false,
      ),
    );
  } finally {
    vi.useRealTimers();
    viewer.zone = "UTC";
  }
});

it("names the month on screen beside the arrows that step it", async () => {
  const user = steppedClock();
  vi.setSystemTime(new Date("2026-09-15T12:00:00Z"));
  try {
    mount({ budget, days: [] });
    expect(await screen.findByText("September 2026")).toBeTruthy();

    await user.click(screen.getByLabelText(en["aiusage.prevMonth"]));
    expect(await screen.findByText("August 2026")).toBeTruthy();
  } finally {
    vi.useRealTimers();
  }
});

// `decide` is the decision lane's tier, which nobody bound as a tier, so the
// column names it rather than printing the wire value.
it("labels decide as Decision model", async () => {
  const line = (task: string, tier: string, calls: number) => ({
    task,
    task_display_name: task === "triage" ? "Triage mail" : undefined,
    tier,
    calls,
    tokens_in: 10,
    tokens_out: 0,
  });
  mount({
    budget,
    days: [
      {
        date: "2026-07-20",
        tasks: [line("triage", "decide", 2), line("triage", "cheap_cloud", 1)],
      },
      {
        date: "2026-07-21",
        tasks: [line("triage", "decide", 1), line("enrich", "premium", 4)],
      },
    ],
  });

  expect(await screen.findByText(en["aiTier.decide"])).toBeTruthy();
  expect(screen.queryByText("decide")).toBeNull();
});

// The decision model's pass and fallback rates, read from the usage response.
// One consultation of each shape: one decided, three handed to the ladder.
const DECIDING_OPERATOR: GrantSpec = {
  ai_diagnostics: ["read"],
  ai_routing: ["read"],
};
const decisionUsage = {
  budget,
  days: [],
  decisions: [
    {
      task: "site_triage",
      asked: 4,
      decided: 1,
      fallbacks: {
        decision_below_floor: 1,
        decision_error: 1,
        decision_state_too_large: 1,
      },
    },
  ],
};
const unboundRouting = {
  profile: "eu_hosted",
  tiers: {},
  embeddings: { provider: "fake", model: "fake-embed", dimensions: 8 },
};
const boundRouting = {
  ...unboundRouting,
  decisions: { provider: "jev_compatible", model: "typesafe/jev-1.13" },
};

it("shows the decision model's pass rate and a fallback rate that opens its reasons", async () => {
  const user = userEvent.setup();
  mount(decisionUsage, 200, DECIDING_OPERATOR, boundRouting);
  const task = await screen.findByText(en["aiTask.name.site_triage"]);
  const table = task.closest("table");
  if (!table) throw new Error("the decision summary is not a table");
  expect(within(table).getByText("25%")).toBeTruthy();
  expect(within(table).queryByText("Fallbacks by reason")).toBeNull();

  // The rate is a keyboard-focusable button named for what it explains, and the
  // reasons stay out of the page until it is pressed.
  const trigger = within(table).getByRole("button", {
    name: "Fallbacks by reason for 75%",
  });
  expect(trigger.getAttribute("aria-expanded")).toBe("false");
  // The figure wears the evidence mark, so it reads as something to press.
  expect(trigger.classList.contains("evmark-trigger")).toBe(true);
  expect(screen.queryByText(/Decision model failed/)).toBeNull();
  await user.click(trigger);
  expect(trigger.getAttribute("aria-expanded")).toBe("true");

  // One reason per line, and the equal counts fall back to the reason key.
  const reasons = await screen.findByText(
    "Decision model below its confidence floor: 1",
  );
  expect(
    Array.from(reasons.parentElement?.children ?? []).map(
      (line) => line.textContent,
    ),
  ).toEqual([
    "Decision model below its confidence floor: 1",
    "Decision model failed: 1",
    "Input too large for the decision model: 1",
  ]);
  expect(screen.queryByText(/ · /)).toBeNull();

  // Escape closes it and hands focus back to the rate.
  await user.keyboard("{Escape}");
  expect(screen.queryByText(/Decision model failed/)).toBeNull();
  expect(document.activeElement).toBe(trigger);
});

it("orders fallback reasons largest first and draws a rate of nothing as plain text", async () => {
  const user = userEvent.setup();
  mount(
    {
      ...decisionUsage,
      decisions: [
        {
          task: "site_triage",
          asked: 5,
          decided: 0,
          fallbacks: { decision_below_floor: 1, decision_error: 4 },
        },
        { task: "capture_classify", asked: 2, decided: 2, fallbacks: {} },
      ],
    },
    200,
    DECIDING_OPERATOR,
    boundRouting,
  );
  await user.click(
    await screen.findByRole("button", { name: /Fallbacks by reason for 100%/ }),
  );
  const failed = await screen.findByText("Decision model failed: 4");
  expect(failed.nextElementSibling?.textContent).toBe(
    "Decision model below its confidence floor: 1",
  );
  // A task that never fell back has nothing to explain: the figure is text,
  // not a control that opens an empty panel.
  const quiet = screen
    .getByText(en["aiTask.name.capture_classify"])
    .closest("tr");
  if (!quiet) throw new Error("the quiet task has no row");
  expect(within(quiet).getByText("0%")).toBeTruthy();
  expect(
    within(quiet).queryByRole("button", { name: /Fallbacks by reason/ }),
  ).toBeNull();
});

// Rows written while a decision model was bound outlive the binding; once it is
// gone, a rate for a model nobody runs answers a question nobody is asking.
it("hides the decision model's rates when no decision model is bound", async () => {
  const { seen } = mount(decisionUsage, 200, DECIDING_OPERATOR, unboundRouting);
  await waitFor(() =>
    expect(seen.some((url) => url.endsWith("/v1/ai/routing"))).toBe(true),
  );
  expect(await screen.findByText(en["aiusage.empty"])).toBeTruthy();
  expect(screen.queryByText("site_triage")).toBeNull();
  expect(screen.queryByText(en["aiTier.decide"])).toBeNull();
});

// The decision table names its tasks the way the spend table does, so the
// same name opens the same sentence about what the task does.
it("opens a decision task's summary and key from its name", async () => {
  const user = userEvent.setup();
  mount(
    {
      ...decisionUsage,
      days: [
        {
          date: "2026-07-20",
          tasks: [
            {
              task: "site_triage",
              task_display_name: "Website triage",
              task_summary: "Decides what an email domain's website is.",
              tier: "decide",
              calls: 4,
              tokens_in: 10,
              tokens_out: 0,
            },
          ],
        },
      ],
    },
    200,
    DECIDING_OPERATOR,
    boundRouting,
  );
  const asked = await screen.findByRole("columnheader", { name: "Asked" });
  const table = asked.closest("table");
  if (!table) throw new Error("the decision summary is not a table");
  await user.click(
    within(table).getByRole("button", { name: "Website triage: what it does" }),
  );
  expect(
    await screen.findByText("Decides what an email domain's website is."),
  ).toBeTruthy();
  expect(screen.getByText("site_triage").tagName).toBe("CODE");
  expect(within(table).queryByText("site_triage")).toBeNull();
});

it("separates private mail reviews, cache hits and answered decisions from automatic fallbacks even with only Premium bound", async () => {
  const task = "mail_assessment";
  const line = (tier: string, calls: number, cached_hits = 0) => ({
    task,
    tier,
    calls,
    cached_hits,
    tokens_in: 12,
    tokens_out: 0,
  });
  mount(
    {
      budget,
      days: [
        {
          date: "2026-07-20",
          tasks: [line("decide", 7), line("premium", 3, 1)],
        },
        {
          date: "2026-07-21",
          tasks: [line("decide_premium", 8), line("frontier", 2, 1)],
        },
      ],
      decisions: [{ task, asked: 15, decided: 12, fallbacks: {} }],
    },
    200,
    DECIDING_OPERATOR,
    { ...unboundRouting, premium_decisions: boundRouting.decisions },
  );
  const label = en["aiTask.name.mail_assessment"];
  const strip = await screen.findByRole("region", { name: label });
  for (const expected of ["15", "5", "2", "80%"])
    expect(within(strip).getByText(expected)).toBeTruthy();
  expect(screen.queryByRole("columnheader", { name: "Asked" })).toBeNull();
  expect(screen.queryByText(en["aiusage.decisions.empty"])).toBeNull();
});

it("keeps review-only usage visible without routing access", async () => {
  const task = "mail_assessment";
  mount({
    budget,
    days: [
      {
        date: "2026-07-21",
        tasks: [
          { task, tier: "frontier", calls: 4, tokens_in: 24, tokens_out: 8 },
        ],
      },
    ],
  });
  const strip = await screen.findByRole("region", {
    name: en["aiTask.name.mail_assessment"],
  });
  expect(within(strip).getByText("4")).toBeTruthy();
  expect(within(strip).getAllByText("0")).toHaveLength(2);
  expect(screen.queryByText(en["aiTier.decide"])).toBeNull();
});
