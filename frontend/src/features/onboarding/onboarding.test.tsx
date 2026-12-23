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
import {
  ASYNC_UTIL_TIMEOUT_MS,
  SLOWEST_MEASURED_TEST_MS,
} from "../../../vitest.budget";
import type { components } from "../../api/schema";
import { stable } from "../../format/collate";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import {
  CUSTOMER_FIELDS,
  EMPTY_DRAFT,
  LEGAL_IDENTITY_FIELDS,
  OFFER_FIELDS,
  OnboardingScreen,
  onboardingDraftPayload,
  SALES_FIELDS,
} from "./onboarding";
import { READ_POLL_MS } from "./onboarding-conversation/use-company-read";

// The onboarding invariants that survived the conversational flip, driven
// through the ONE onboarding surface (the conversational shell): honest
// source choice, the manual interview's required gate, whitespace-is-missing,
// typing outranking a newer dossier, the fact-selection cap, honest failure
// and deferral, and exact run transparency with apply-only-after-approval.

type CompanySiteRead = components["schemas"]["CompanySiteRead"];
type Proposal = components["schemas"]["OnboardingCompanyProposal"];
type MessageReply = components["schemas"]["OnboardingCompanyMessageReply"];
type ColdField = components["schemas"]["ColdStartField"];

const READ_ID = "018f3a1b-0000-7000-8000-0000000000b2";

const savedProfile = {
  company_id: "018f3a1b-0000-7000-8000-0000000000a1",
  display_name: "Gradion",
  website: "gradion.com",
  legal_name: "Gradion GmbH",
  registered_address: "Hauptstrasse 1, 10115 Berlin",
  register_vat: "DE123456789",
  industry: "Robotics",
  offer_summary: "Revenue software for manufacturers",
  icp: "Mid-market manufacturers",
};

function grounded(
  field: ColdField["field"],
  value: string,
  snippet: string,
): ColdField {
  return {
    field,
    value,
    evidence_snippet: snippet,
    source_kind: "url",
    source_url: "https://gradion.com",
    confidence: 0.9,
  };
}

const readingRead = {
  id: READ_ID,
  target_kind: "onboarding",
  company_id: null,
  root_url: "https://gradion.com",
  status: "reading",
  status_code: null,
  status_detail: null,
  next_attempt_at: null,
  phase: "crawling",
  pages_read: 1,
  pages: [{ url: "https://gradion.com", status: "fetched", kind: "home" }],
  profile_fields: [
    grounded("legal_name", "Gradion GmbH", "© 2026 Gradion GmbH"),
  ],
  facts: [],
  comparisons: [],
  contacts: [],
  legal_entities: [],
  warnings: [],
  draft_version: 1,
  proposal_hash: "proposal-1",
  created_at: "2026-07-22T08:00:00Z",
  updated_at: "2026-07-22T08:00:01Z",
} as const satisfies CompanySiteRead;

const readyRead = {
  ...readingRead,
  status: "ready",
  phase: null,
  pages_read: 3,
  draft_version: 2,
  proposal_hash: "proposal-2",
  profile_fields: [
    grounded("legal_name", "Gradion GmbH", "© 2026 Gradion GmbH"),
    grounded("display_name", "Gradion", "Gradion"),
    grounded(
      "offer_summary",
      "Revenue software for manufacturers",
      "We build revenue software",
    ),
    grounded("icp", "Mid-market manufacturers", "We serve manufacturers"),
  ],
  facts: [
    {
      category: "company",
      field: "founded_year",
      value: "2021",
      value_key: "founded_year:2021",
      evidence_snippet: "Founded in 2021",
      evidence_url: "https://gradion.com/about",
      confidence: 0.88,
    },
  ],
} as const satisfies CompanySiteRead;

const manyFactsRead = {
  ...readyRead,
  facts: Array.from({ length: 101 }, (_, index) => ({
    ...readyRead.facts[0],
    value: `Fact ${index}`,
    value_key: `founded_year:fact-${index}`,
  })),
} satisfies CompanySiteRead;

function proposalFor(read: CompanySiteRead): Proposal {
  return {
    ready: true,
    fields: read.profile_fields.map((field) => ({
      field: field.field,
      value: field.value,
      confidence: field.confidence,
      evidence_snippet: field.evidence_snippet,
      source_url: field.source_url ?? "https://gradion.com",
    })),
    facts: [...read.facts],
    open_questions: [],
    remaining_required_fields: [],
    draft_version: read.draft_version,
    proposal_hash: read.proposal_hash,
  };
}

const zeroRuntime: MessageReply["ai_runtime"] = {
  currency: "USD",
  call_attempts: 1,
  tokens_in: 100,
  tokens_out: 20,
  latency_ms: 500,
  estimated_cost_microusd: 0,
  unpriced_calls: 0,
  models: [],
};

const defaultReply: MessageReply = {
  kind: "answer",
  act: "company",
  message: "Noted.",
  proposed_changes: [],
  citations: [],
  remaining_required_fields: [],
  available_action: "confirm_company",
  ai_runtime: zeroRuntime,
};

type StubOptions = {
  /** POST /company/site-reads reply; defaults to the reading snapshot. */
  startRead?: CompanySiteRead;
  /** GET of one site read; a sequence serves successive polls. */
  read?: CompanySiteRead;
  readSequence?: CompanySiteRead[];
  readStartError?: { detail: string; status: number };
  proposal?: Proposal;
  messageReply?: MessageReply;
  saveError?: { detail: string; status: number };
  /** GET /me grants; none unless the case says otherwise. */
  allow?: GrantSpec;
};

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function stubApi(options: StubOptions = {}) {
  const calls: Request[] = [];
  let version = 0;
  let readIndex = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      calls.push(request);
      const path = new URL(request.url).pathname;
      if (path.endsWith("/ai/profile")) {
        return jsonResponse({
          name: "Margince",
          kind: "ai",
          state: "configured",
          inference_mode: "cloud",
          providers: ["gemini"],
          configured_models: [
            {
              tier: "cheap_cloud",
              provider: "gemini",
              model: "gemini-3.5-flash",
            },
          ],
        });
      }
      if (path.endsWith("/company/context/capabilities")) {
        return jsonResponse({
          onboarding_enabled: true,
          read_enabled: true,
          rollout: "ga",
        });
      }
      if (path.endsWith("/onboarding/state") && request.method === "GET") {
        return new Response(null, { status: 204 });
      }
      if (path.endsWith("/onboarding/state") && request.method === "PUT") {
        const body = (await request.clone().json()) as Record<string, unknown>;
        version += 1;
        return jsonResponse({
          ...body,
          path: "creator",
          version,
          completed_at: null,
          created_at: "2026-07-22T08:00:00Z",
          updated_at: "2026-07-22T08:01:00Z",
        });
      }
      if (path.endsWith("/onboarding/company/proposal")) {
        return jsonResponse(
          options.proposal ??
            proposalFor(
              options.readSequence?.at(-1) ?? options.read ?? readyRead,
            ),
        );
      }
      if (
        path.endsWith("/onboarding/company/messages") &&
        request.method === "POST"
      ) {
        return jsonResponse(options.messageReply ?? defaultReply);
      }
      if (path.endsWith("/company/site-reads") && request.method === "POST") {
        if (options.readStartError) {
          return jsonResponse(
            { detail: options.readStartError.detail },
            options.readStartError.status,
          );
        }
        return jsonResponse(options.startRead ?? readingRead, 202);
      }
      if (path.includes("/company/site-reads/") && path.endsWith("/confirm")) {
        return jsonResponse(savedProfile);
      }
      if (path.includes("/company/site-reads/") && request.method === "GET") {
        const sequence = options.readSequence;
        if (sequence && sequence.length > 0) {
          const read = sequence[Math.min(readIndex, sequence.length - 1)];
          readIndex += 1;
          return jsonResponse(read);
        }
        return jsonResponse(options.read ?? readyRead);
      }
      // GET /company answers only an admin, so the journey's session is one.
      if (path.endsWith("/me") && request.method === "GET") {
        return jsonResponse(meFixture({ allow: options.allow }));
      }
      if (path.endsWith("/company") && request.method === "GET") {
        return new Response(null, { status: 204 });
      }
      if (path.endsWith("/company") && request.method === "PUT") {
        if (options.saveError) {
          return jsonResponse(
            { detail: options.saveError.detail },
            options.saveError.status,
          );
        }
        return jsonResponse(savedProfile);
      }
      throw new Error(`unstubbed request: ${request.method} ${request.url}`);
    }),
  );
  return calls;
}

function render(
  ui: ReactNode,
  client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  }),
) {
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

async function submitWebsite() {
  const composer = await screen.findByRole("textbox", {
    name: /Website address/,
  });
  await userEvent.type(composer, "gradion.com{Enter}");
}

async function chooseManual() {
  await userEvent.click(
    await screen.findByRole("button", {
      name: /Enter details manually/,
    }),
  );
  await screen.findByRole("textbox", {
    name: /What is the full registered legal name/,
  });
}

// The board asks one question at a time, so its answer box is the only text
// entry on screen — found by what it IS rather than by the class it wears.
async function answerManual(value: string) {
  await userEvent.type(screen.getByRole("textbox"), value);
  await userEvent.click(screen.getByRole("button", { name: /Next question/ }));
}

async function skipManual() {
  await userEvent.click(screen.getByRole("button", { name: /Add later/ }));
}

async function completeManualInterview() {
  await answerManual("Gradion GmbH");
  await answerManual("GmbH");
  await answerManual("Hauptstrasse 1, 10115 Berlin");
  await answerManual("Amtsgericht Charlottenburg");
  await answerManual("HRB 12345 B");
  await answerManual("DE123456789");
  // The brand question opens on the legal name without its form, so the
  // writer confirms it rather than types it again.
  expect((screen.getByRole("textbox") as HTMLInputElement).value).toBe(
    "Gradion",
  );
  await userEvent.click(
    screen.getByRole("button", { name: englishCopy["ob.manualNext"] }),
  );
  await answerManual("Revenue software for manufacturers");
  await answerManual("Mid-market manufacturers");
  await skipManual();
  await skipManual();
  await skipManual();
  await skipManual();
  await skipManual();
  await skipManual();
  await skipManual();
  await skipManual();
  await skipManual();
  await userEvent.click(screen.getByRole("button", { name: /Review answers/ }));
  await screen.findByLabelText(/Company name/);
}

function requestTo(calls: Request[], path: string, method: string) {
  return calls.find(
    (request) => request.url.includes(path) && request.method === method,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

beforeEach(() => {
  vi.stubGlobal("scrollTo", vi.fn());
});

// The second dossier is the whole point of the case below: the first poll
// carries the reading snapshot, the second the completed one that must not
// clobber what the administrator typed.
const EXPECTED_READS = 2;

// The dossier case below waits out the whole poll cadence: five rounds of
// EXPECTED_READS at READ_POLL_MS. It also runs five default waiters. A test
// may spend the SUM of its waiters' budgets without any one of them failing,
// so its own ceiling has to cover that. The suite's is derived for tests that
// wait at the default. The allowance for the work between the waits is the one
// the suite ceiling uses, so both rest on one measurement.
const DOSSIER_TEST_MS =
  READ_POLL_MS * EXPECTED_READS * 5 +
  ASYNC_UTIL_TIMEOUT_MS * 5 +
  SLOWEST_MEASURED_TEST_MS;

/**
 * Walk from the deck to the board that ticks facts and edits every row.
 *
 * Reading the whole record and picking its facts are separate acts with
 * separate doors, so a test that acts on the board goes through both rather
 * than assuming the board is what a review opens on.
 */
async function openTheEditingBoard(): Promise<void> {
  await userEvent.click(
    await screen.findByRole("button", {
      name: englishCopy["ob.deck.readWhole"],
    }),
  );
  await userEvent.click(
    await screen.findByRole("button", {
      name: englishCopy["ob.digest.pickFacts"],
    }),
  );
}

describe("the conversational company act", () => {
  it("loads the detailed AI profile after the public login profile was cached", async () => {
    const calls = stubApi({ allow: { automation: ["update"] } });
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    client.setQueryData(["assistant-profile"], {
      name: "Margince",
      kind: "ai",
      state: "configured",
      inference_mode: "cloud",
      providers: ["gemini"],
    });

    render(<OnboardingScreen />, client);

    expect(await screen.findByText(/gemini\/gemini-3\.5-flash/)).toBeTruthy();
    expect(requestTo(calls, "/ai/profile", "GET")).toBeTruthy();
  });

  // GET /ai/profile is gated on automation:update, so a seat without it names
  // no model rather than drawing a 403 on every journey screen.
  it("does not read the AI profile for a seat without automation update", async () => {
    const calls = stubApi();
    render(<OnboardingScreen />);

    expect(await screen.findByLabelText(/Website address/)).toBeTruthy();
    await waitFor(() => expect(requestTo(calls, "/me", "GET")).toBeTruthy());
    expect(requestTo(calls, "/ai/profile", "GET")).toBeUndefined();
    expect(screen.queryByText(/Runtime details unavailable/)).toBeNull();
    expect(screen.queryByText(englishCopy["ob.scan.transparency"])).toBeNull();
  });

  it("offers an honest choice between website reading and telling directly", async () => {
    stubApi();
    render(<OnboardingScreen />);

    expect(await screen.findByLabelText(/Website address/)).toBeTruthy();
    expect(
      screen.getByRole("button", { name: /Enter details manually/ }),
    ).toBeTruthy();
    expect(screen.queryByLabelText(/Company name/)).toBeNull();
  });

  it(
    "preserves administrator typing when a newer streamed dossier arrives",
    async () => {
      const completedRead = {
        ...readyRead,
        profile_fields: readyRead.profile_fields.map((field) =>
          field.field === "icp"
            ? { ...field, value: "Enterprise manufacturers" }
            : field,
        ),
      } as const satisfies CompanySiteRead;
      const calls = stubApi({ readSequence: [readingRead, completedRead] });
      render(<OnboardingScreen />);

      await submitWebsite();
      // The deck is the review's front door and asks one thing at a time, so
      // the board every field is inline-editable on is two doors in: the whole
      // record is read first, and editing it is its own act. Every field is
      // still editable in place once there, with no mode to switch into beyond
      // the collapsed row's own summary.
      await openTheEditingBoard();
      await screen.findByRole("heading", {
        name: englishCopy["ob.conv.review.title"],
      });
      const icpRow = document.getElementById("ob-triage-row-icp");
      if (icpRow === null) {
        throw new Error("expected the icp row to exist");
      }
      await userEvent.click(within(icpRow).getByRole("button"));
      const icp = (await screen.findByLabelText(
        /Ideal customer/,
      )) as HTMLTextAreaElement;
      await userEvent.clear(icp);
      await userEvent.type(icp, "Owner-led manufacturers");

      // This waits for a COUNT of polls, not for a condition the render reaches,
      // so it cannot succeed before the cadence has run EXPECTED_READS times
      // however fast the machine is. The budget is therefore a multiple of that
      // floor rather than a number of its own: four cadence periods of headroom
      // over the two it must outlast, which is what a loaded runner spends on
      // scheduling. A budget written independently of the cadence cannot be seen
      // to disagree with it.
      await waitFor(
        () => {
          const reads = calls.filter(
            (request) =>
              request.method === "GET" &&
              request.url.includes("/company/site-reads/"),
          );
          expect(reads.length).toBeGreaterThanOrEqual(EXPECTED_READS);
        },
        { timeout: READ_POLL_MS * EXPECTED_READS * 5 },
      );
      expect(icp.value).toBe("Owner-led manufacturers");
    },
    DOSSIER_TEST_MS,
  );

  it("caps the fact selection the confirmation sends at the server limit", async () => {
    const calls = stubApi({
      startRead: manyFactsRead,
      read: manyFactsRead,
      proposal: proposalFor(manyFactsRead),
    });
    render(<OnboardingScreen />);

    await submitWebsite();
    // The fact selection this caps belongs to the editing board, not the deck.
    await openTheEditingBoard();
    const accept = (await screen.findByRole("button", {
      name: /Continue/,
    })) as HTMLButtonElement;
    await waitFor(() => {
      expect(accept.disabled).toBe(false);
    });
    await userEvent.click(accept);

    await waitFor(() => {
      expect(requestTo(calls, "/confirm", "POST")).toBeTruthy();
    });
    const body = (await (requestTo(calls, "/confirm", "POST") as Request)
      .clone()
      .json()) as Record<string, unknown>;
    expect(body.selected_fact_keys).toHaveLength(100);
  });

  it("keeps the manual path available when the read cannot start", async () => {
    stubApi({
      readStartError: { detail: "site blocked automated access", status: 422 },
    });
    render(<OnboardingScreen />);

    await submitWebsite();

    // The server's own detail reaches the reader, now inside the gate's
    // sentence rather than as a bare line of its own.
    expect(
      await screen.findByText(/site blocked automated access/),
    ).toBeTruthy();
    await chooseManual();
  });

  it("shows a deferred read as scheduled work and keeps the manual path available", async () => {
    stubApi({
      read: {
        ...readingRead,
        status: "deferred",
        phase: null,
        status_code: "budget_deferred",
        status_detail:
          "AI budget reached its current limit. This website read will resume automatically.",
        next_attempt_at: "2026-08-01T00:00:00Z",
        profile_fields: [],
        facts: [],
      },
    });
    render(<OnboardingScreen />);

    await submitWebsite();

    // A deferral is scheduled work, not a failure: it arrives as a status and
    // carries the server's own explanation of when it resumes.
    const paused = await screen.findByRole("status");
    expect(paused.textContent).toContain("The read is paused.");
    expect(paused.textContent).toContain(
      "This website read will resume automatically.",
    );
    expect(screen.queryByRole("alert")).toBeNull();
    expect(
      screen.getByRole("button", { name: /Enter details manually/ }),
    ).toBeTruthy();
  });

  it("shows exact run transparency for the finished read", async () => {
    const runtimeRead = {
      ...readyRead,
      ai_runtime: {
        currency: "USD",
        call_attempts: 41,
        tokens_in: 100_000,
        tokens_out: 7_931,
        latency_ms: 80_809,
        estimated_cost_microusd: 79_529,
        unpriced_calls: 0,
        models: [
          {
            task: "site_fact_extract",
            tier: "cheap_cloud",
            provider: "gemini",
            configured_model: "gemini-3.1-flash-lite",
            served_model: "gemini-3.1-flash-lite-2026-07",
            call_attempts: 40,
            tokens_in: 100_000,
            tokens_out: 7_931,
            cached_tokens: 0,
            cache_write_tokens: 0,
            reasoning_tokens: 0,
            latency_ms: 80_809,
            estimated_cost_microusd: 79_529,
            unpriced_calls: 0,
            last_used_at: "2026-07-19T08:00:03Z",
          },
        ],
      },
    } as const satisfies CompanySiteRead;
    stubApi({ startRead: runtimeRead, read: runtimeRead });
    render(<OnboardingScreen />);

    await submitWebsite();
    expect(
      await screen.findByText("gemini-3.1-flash-lite-2026-07"),
    ).toBeTruthy();
    // The run's spend appears twice on purpose: unlabelled on the always-visible
    // chip, and again as a labelled row inside the disclosure. Assert the
    // labelled one, so this stays a test of "the cost is disclosed" rather than
    // of how many places repeat it.
    const costRow = screen
      .getByText(englishCopy["ob.ai.estimatedCost"])
      .closest(".mw-aistat-r");
    expect(costRow?.querySelector("dd")?.textContent).toContain("$0.079529");
    // The rail takes no free text — this transparency lives beside a chip
    // and jump-link surface, never a composer that could ask it a question.
    expect(screen.queryByRole("button", { name: /^send\b/i })).toBeNull();
  });
});

describe("the mandatory company minimum", () => {
  it("saves a manually entered company without requiring a website", async () => {
    const calls = stubApi();
    render(<OnboardingScreen />);
    await screen.findByLabelText(/Website address/);
    await chooseManual();
    await completeManualInterview();

    await userEvent.click(
      screen.getByRole("button", { name: /Confirm and save company/ }),
    );

    await waitFor(() =>
      expect(requestTo(calls, "/company", "PUT")).toBeTruthy(),
    );
    const body = (await (requestTo(calls, "/company", "PUT") as Request)
      .clone()
      .json()) as Record<string, string>;
    expect(body.display_name).toBe("Gradion");
    expect(body.legal_name).toBe("Gradion GmbH");
    expect(body.registered_address).toBe("Hauptstrasse 1, 10115 Berlin");
    expect(body.register_vat).toBe("DE123456789");
    expect(body.register_number).toBe("HRB 12345 B");
    expect(body.offer_summary).toBe("Revenue software for manufacturers");
    expect(body.icp).toBe("Mid-market manufacturers");
    expect(calls.some((request) => request.url.includes("site-reads"))).toBe(
      false,
    );
  });

  it("starts with legal identity and does not advance without the required company name", async () => {
    const calls = stubApi();
    render(<OnboardingScreen />);
    await screen.findByLabelText(/Website address/);
    await chooseManual();

    expect(screen.getByText(englishCopy["ob.manualChapterLegal"])).toBeTruthy();
    // Past the six optional legal facts to display_name, the one question in
    // this chapter that blocks the interview until it is answered.
    await skipManual();
    await skipManual();
    await skipManual();
    await skipManual();
    await skipManual();
    await skipManual();
    const answer = screen.getByRole("textbox");
    await userEvent.click(
      screen.getByRole("button", { name: /Next question/ }),
    );
    expect(screen.getByText(englishCopy["record.fieldRequired"])).toBeTruthy();
    expect(document.activeElement).toBe(answer);
    expect(requestTo(calls, "/company", "PUT")).toBeUndefined();
  });

  it("treats whitespace as missing and keeps a failed save editable", async () => {
    stubApi({ saveError: { detail: "database unavailable", status: 503 } });
    render(<OnboardingScreen />);
    await screen.findByLabelText(/Website address/);
    await chooseManual();
    await completeManualInterview();

    await userEvent.clear(screen.getByLabelText(/Products and services/));
    await userEvent.type(screen.getByLabelText(/Products and services/), "   ");
    expect(
      screen.getByText(
        "Complete these fields to continue: Products and services",
      ),
    ).toBeTruthy();
    expect(
      (
        screen.getByRole("button", {
          name: /Confirm and save company/,
        }) as HTMLButtonElement
      ).disabled,
    ).toBe(true);

    await userEvent.clear(screen.getByLabelText(/Products and services/));
    await userEvent.type(
      screen.getByLabelText(/Products and services/),
      "Revenue software",
    );
    await userEvent.click(
      screen.getByRole("button", { name: /Confirm and save company/ }),
    );
    // Announced, and in the sticky bar the reader pressed Confirm in, not at
    // the top of a form they may have scrolled past.
    const refusal = await screen.findByRole("alert");
    expect(refusal.textContent).toContain("database unavailable");
    expect(
      refusal
        .closest(".mw-confirm-company")
        ?.contains(
          screen.getByRole("button", { name: /Confirm and save company/ }),
        ),
    ).toBe(true);
    expect(
      (screen.getByLabelText(/Products and services/) as HTMLTextAreaElement)
        .value,
    ).toBe("Revenue software");
  });
});

// onboardingDraftPayload serializes the interview's answers for BOTH the
// /onboarding/state checkpoint and the conversational company_draft, so a
// field it forgets is a field the reader answers and then gets asked for
// again on resume. It is a hand-listed mirror of the four field groups and
// nothing else fails when it falls short of them — a profile field shipped
// missing from it exactly this way.
describe("the onboarding draft payload", () => {
  it("carries every field the interview can collect", () => {
    const collected = [
      ...LEGAL_IDENTITY_FIELDS,
      ...OFFER_FIELDS,
      ...CUSTOMER_FIELDS,
      ...SALES_FIELDS,
    ];
    // EMPTY_DRAFT.values is the form's own blank shape, so this asks the
    // question of the real type rather than of a literal assembled here.
    // `website` rides along in it and is the one form key the payload owes
    // nothing for: it is the address a read starts from, not a profile fact.
    const serialized = Object.keys(onboardingDraftPayload(EMPTY_DRAFT.values));

    expect([...collected].sort(stable)).toEqual(serialized.sort(stable));
  });
});
