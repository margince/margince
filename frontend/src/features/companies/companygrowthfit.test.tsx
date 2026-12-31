/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CACHE_ANSWER_GRACE_MS } from "../../api/client";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { company } from "./company360.testkit";
import { GrowthFitChapter } from "./companygrowthfit";

// `unknown` means "we could not judge", and a reader must never take it for "a
// poor fit". Each state also has one cause and at most one action.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type GrowthFit = components["schemas"]["CompanyGrowthFit"];
type GrowthFitInput = components["schemas"]["GrowthFitInput"];

const INPUTS: GrowthFitInput[] = [
  "offer_summary",
  "icp",
  "industry",
  "buying_center",
  "buying_intents",
  "employee_range",
  "technology",
];

// Every input in the server's order, the named ones not counting.
function states(missing: readonly GrowthFitInput[]) {
  return INPUTS.map((input) => ({ input, present: !missing.includes(input) }));
}

const recorded = (missing: readonly GrowthFitInput[]) => ({
  present: 7 - missing.length,
  expected: 7,
  needed: 4,
  inputs: states(missing),
  missing: [...missing],
});

const TOO_FEW: GrowthFit = {
  company_id: "o-1",
  band: "unknown",
  data_completeness: recorded([
    "icp",
    "industry",
    "buying_intents",
    "employee_range",
    "technology",
  ]),
  next_step: "gather_inputs",
  generated_at: "2026-08-08T09:00:00Z",
  generated_by: "deterministic",
};

const NOT_WRITTEN: GrowthFit = {
  ...TOO_FEW,
  data_completeness: recorded(["icp"]),
  next_step: "retry_later",
};

const JUDGED: GrowthFit = {
  ...TOO_FEW,
  band: "strong",
  data_completeness: recorded([]),
  next_step: undefined,
  generated_by: "model",
};

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });

type Answer = () => Response | Promise<Response>;

// The routes the chapter reads. `fit` answers per company and method, so a
// test can hold one answer back.
function serving(
  fit: GrowthFit | ((request: Request) => Response | Promise<Response>),
  { aiConnected = true }: Readonly<{ aiConnected?: boolean }> = {},
) {
  const others: Record<string, Answer> = {
    "/me": () => json(meFixture({ allow: { company: ["read", "update"] } })),
    "/installation/setup": () =>
      json({
        steps: [
          { step: "ai_models", configured: aiConnected, blocking: false },
        ],
      }),
    "/profile-fields": () => json({ data: [] }),
    "/facts": () => json({ data: [] }),
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const { pathname } = new URL(request.url);
      if (pathname.endsWith("/growth-fit")) {
        return typeof fit === "function" ? fit(request) : json(fit);
      }
      const route = Object.keys(others).find((path) => pathname.endsWith(path));
      return route ? others[route]() : json({ data: [] });
    }),
  );
}

function chapter(client: QueryClient, companyId = "o-1") {
  return (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <GrowthFitChapter
          company={{ ...company, id: companyId, industry: null }}
          onOpenReceipt={() => {}}
        />
      </LocaleProvider>
    </QueryClientProvider>
  );
}

const quietClient = () =>
  new QueryClient({ defaultOptions: { queries: { retry: false } } });

async function show(
  fit: GrowthFit,
  options: Readonly<{ aiConnected?: boolean }> = {},
) {
  serving(fit, options);
  const view = render(chapter(quietClient()));
  await screen.findByText(/inputs recorded/);
  return view;
}

function showPending() {
  serving(() => new Promise<Response>(() => {}));
  return render(chapter(quietClient()));
}

const assess = () =>
  screen.queryByRole("button", { name: en["co.growthFit.assess"] });
const assessAgain = () =>
  screen.queryByRole("button", { name: en["co.growthFit.reassess"] });

describe("the wait for the assessment", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  // A stored assessment answers inside the grace, so a wait that short is a
  // load and says nothing about a model at work.
  it("waits as a plain load while a stored answer could still arrive", () => {
    vi.useFakeTimers();
    const { container } = showPending();
    const live = container.querySelector("[role='status'][aria-busy='true']");
    expect(live?.textContent).toContain(en["state.loading"]);
    expect(screen.queryByText(/Assessing this company/)).toBeNull();
  });

  it("says the assessment is being written once the wait outlasts a stored answer", () => {
    vi.useFakeTimers();
    const { container } = showPending();
    act(() => {
      vi.advanceTimersByTime(CACHE_ANSWER_GRACE_MS);
    });
    const live = container.querySelector("[role='status'][aria-busy='true']");
    expect(live?.textContent).toContain("Assessing this company");
    expect(screen.queryByText(en["co.growthFit.notAssessed"])).toBeNull();
  });

  it("stamps a stored assessment with its age and a new one as just written", async () => {
    await show({ ...JUDGED, served_from: "cache" });
    expect(screen.getByText(/^as of /)).toBeTruthy();
    expect(screen.queryByText(en["co.assembly.writtenNow"])).toBeNull();
    cleanup();
    await show({ ...JUDGED, served_from: "generated" });
    expect(screen.getByText(en["co.assembly.writtenNow"])).toBeTruthy();
    expect(screen.queryByText(/^as of /)).toBeNull();
  });
});

describe("a fit that is not judged", () => {
  it("says it is not assessed, with no band, AI mark or date", async () => {
    await show(TOO_FEW);
    expect(
      screen.getByRole("heading", { name: en["co.growthFit.notAssessed"] }),
    ).toBeTruthy();
    for (const band of ["strong", "moderate", "weak"] as const) {
      expect(screen.queryByText(en[`co.growthFit.band.${band}`])).toBeNull();
    }
    expect(screen.queryByText(/^as of /)).toBeNull();
    expect(screen.queryByText(en["aiBadge.ai"])).toBeNull();
  });

  it("asks for inputs below the floor, and offers no assessment that cannot work", async () => {
    await show(TOO_FEW);
    expect(screen.getByText("2 of 7 inputs recorded")).toBeTruthy();
    expect(
      screen.getByText("At least 4 of 7 inputs are needed to judge the fit."),
    ).toBeTruthy();
    expect(assess()).toBeNull();
    expect(assessAgain()).toBeNull();
  });

  it("points at the AI settings when no AI is connected", async () => {
    await show(NOT_WRITTEN, { aiConnected: false });
    expect(
      await screen.findByRole("link", { name: en["connectAi.link"] }),
    ).toBeTruthy();
    expect(assess()).toBeNull();
  });

  it("offers Assess fit when an AI is connected and nothing was written", async () => {
    await show(NOT_WRITTEN);
    expect(assess()).toBeTruthy();
    expect(screen.getByText(en["co.growthFit.notWritten"])).toBeTruthy();
    expect(
      screen.queryByRole("link", { name: en["connectAi.link"] }),
    ).toBeNull();
  });
});

describe("a judged fit", () => {
  it("shows its band and AI mark, and offers to assess again", async () => {
    await show(JUDGED);
    expect(
      screen.getByRole("heading", { name: en["co.growthFit.band.strong"] }),
    ).toBeTruthy();
    expect(screen.getByText(en["aiBadge.ai"])).toBeTruthy();
    expect(assessAgain()).toBeTruthy();
  });

  it("offers no reassessment without an AI to run it", async () => {
    await show(JUDGED, { aiConnected: false });
    await waitFor(() => expect(assessAgain()).toBeNull());
  });

  it("says why a band was held back and links to the profile that lifts it", async () => {
    await show({
      ...JUDGED,
      band: "moderate",
      band_capped_reason: "what your company sells is not confirmed yet",
      next_step: "confirm_offering",
    });
    expect(
      screen.getByText(/^Held back: what your company sells is not confirmed/),
    ).toBeTruthy();
    expect(
      screen.getByRole("link", { name: en["health.openCompanyProfile"] }),
    ).toBeTruthy();
    expect(assessAgain()).toBeNull();
  });

  it("names no kind before a sentence under the one AI mark, and cites each", async () => {
    await show({
      ...JUDGED,
      positive_factors: [
        {
          text: "They run SAP.",
          nature: "fact",
          evidence: [{ entity_type: "fact", entity_id: "f-1" }],
        },
        {
          text: "Their stack matches who we sell to.",
          nature: "assessment",
          evidence: [{ entity_type: "company", entity_id: "o-1" }],
        },
      ],
    });
    expect(screen.getByText(en["co.growthFit.positive"])).toBeTruthy();
    expect(screen.queryByText(en["co.growthFit.negative"])).toBeNull();
    const said = [...document.querySelectorAll("[data-voice]")];
    expect(said).toHaveLength(2);
    for (const bubble of said) {
      expect(bubble.querySelector(".voice-name")).toBeNull();
      expect(bubble.querySelector(".co-brief-nature")).toBeNull();
      expect(bubble.querySelector(".co-brief-cites")).not.toBeNull();
    }
  });
});

describe("a read that failed", () => {
  it("tells a payload it cannot read from a company it knows nothing about", async () => {
    serving(() => json({ company_id: "o-1" }));
    render(chapter(quietClient()));
    expect(
      await screen.findByText(en["co.growthFit.unavailable"]),
    ).toBeTruthy();
    expect(screen.queryByText(/inputs recorded/)).toBeNull();
  });

  it("recovers on Retry", async () => {
    const user = userEvent.setup();
    serving(() => json({ title: "x", status: 503, code: "unavailable" }, 503));
    render(chapter(quietClient()));
    const retry = await screen.findByRole("button", {
      name: en["common.retry"],
    });
    serving(JUDGED);
    await user.click(retry);
    expect(
      await screen.findByText(en["co.growthFit.band.strong"]),
    ).toBeTruthy();
  });
});

// The status region is mounted before the press, so wait for its text.
async function announced(): Promise<string> {
  const region = screen.getByRole("status");
  await waitFor(() => expect(region.textContent).not.toBe(""));
  return region.textContent ?? "";
}

describe("Assess again", () => {
  async function press(next: GrowthFit) {
    const user = userEvent.setup();
    await show(JUDGED);
    expect(screen.getByRole("status").textContent).toBe("");
    serving(next);
    await user.click(
      screen.getByRole("button", { name: en["co.growthFit.reassess"] }),
    );
    return announced();
  }

  it("calls a reading unchanged when only the run's time moved", async () => {
    expect(
      await press({ ...JUDGED, generated_at: "2026-08-09T10:00:00Z" }),
    ).toBe(
      "Assessed again. Result unchanged: Strong fit, 7 of 7 inputs recorded.",
    );
  });

  it("calls a reading new when the count holds and the reasons moved", async () => {
    expect(
      await press({
        ...JUDGED,
        sub_scores: [
          { dimension: "access", score: 20, reason: "No route in yet." },
        ],
      }),
    ).toMatch(/^Assessed again\. New result: Strong fit/);
  });

  it("names the new band when the reading moved", async () => {
    expect(
      await press({
        ...JUDGED,
        band: "weak",
        data_completeness: recorded(["icp", "technology"]),
      }),
    ).toBe("Assessed again. New result: Weak fit, 5 of 7 inputs recorded.");
  });

  it("keeps a late answer with the company it was asked for", async () => {
    const user = userEvent.setup();
    let release: (answer: Response) => void = () => {};
    serving((request) =>
      request.method === "POST"
        ? new Promise<Response>((resolve) => {
            release = resolve;
          })
        : json({
            ...JUDGED,
            company_id: request.url.includes("o-2") ? "o-2" : "o-1",
          }),
    );
    const client = quietClient();
    const { rerender } = render(chapter(client));
    await user.click(
      await screen.findByRole("button", { name: en["co.growthFit.reassess"] }),
    );
    rerender(chapter(client, "o-2"));
    await screen.findByText(/inputs recorded/);
    release(json({ ...JUDGED, band: "weak" }));

    await waitFor(() =>
      expect(client.getQueryData(["company-growth-fit", "o-1"])).toMatchObject({
        band: "weak",
      }),
    );
    expect(client.getQueryData(["company-growth-fit", "o-2"])).toMatchObject({
      band: "strong",
    });
    expect(screen.getByRole("status").textContent).toBe("");
  });
});
