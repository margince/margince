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
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { installFetchStub } from "../../testing/story-utils";
import { BackfillPanel } from "./backfill";

// The panel is the import dialog's body; these cases are about what it draws,
// and the ones about leaving it pass their own onClose.
const noop = () => undefined;

// The connect-time backfill is the coldstart payoff: the scope must auto-load
// (honest scope before any click), the spend must still wait for the explicit
// start (ADR-0020 preview-before-spend), and the run must render the three
// headline figures — captured mail, contacts, companies — from real persisted
// counts as they climb. Every number here is a server number.

type BackfillStatus = components["schemas"]["BackfillStatus"];
type BackfillPreview = components["schemas"]["BackfillPreview"];

const previewOf = (messages: number): BackfillPreview => ({
  window: "6m",
  estimated_messages: messages,
  computed_at: "2026-07-23T10:00:00Z",
});

const statusNone: BackfillStatus = { state: "none" };

function countsStatus(
  state: BackfillStatus["state"],
  counts: NonNullable<BackfillStatus["counts"]>,
  estimated = 400,
): BackfillStatus {
  return {
    state,
    backfill_id: "018f3a1b-0000-7000-8000-0000000000b1",
    window: "6m",
    estimated_messages: estimated,
    counts,
  };
}

type StubOptions = {
  /** Status rows served per GET, consumed one at a time (last repeats). */
  statuses: BackfillStatus[];
  preview?: BackfillPreview;
  /** The preview POST's own answer, for the cases that are about an estimate
   *  which never lands or never comes — where a `preview` row cannot say it. */
  previewRoute?: () => Response | Promise<Response>;
  /** The status the start POST flips the next GET to. */
  onStart?: BackfillStatus;
};

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function stubApi(options: StubOptions) {
  const calls: Request[] = [];
  const statuses = [...options.statuses];
  let started = false;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      calls.push(request);
      const url = new URL(request.url);
      const path = url.pathname;
      if (path.endsWith("/backfill/preview")) {
        return options.previewRoute
          ? options.previewRoute()
          : jsonResponse(options.preview ?? previewOf(400));
      }
      if (path.endsWith("/backfill") && request.method === "POST") {
        started = true;
        return jsonResponse(options.onStart ?? statusNone, 202);
      }
      if (path.endsWith("/backfill") && request.method === "DELETE") {
        // Cancelling advances the polled status to the next row (the
        // cancelled snapshot the test queued after the running one).
        if (statuses.length > 1) {
          statuses.shift();
        }
        return jsonResponse(statuses[0]);
      }
      if (path.endsWith("/backfill") && request.method === "GET") {
        if (started && options.onStart) {
          const row = statuses.length > 1 ? statuses.shift() : statuses[0];
          return jsonResponse(row ?? options.onStart);
        }
        return jsonResponse(statuses[0] ?? statusNone);
      }
      throw new Error(`unstubbed: ${request.method} ${path}`);
    }),
  );
  return calls;
}

function render(ui: ReactNode) {
  return rtlRender(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

function requestsTo(calls: Request[], suffix: string, method: string) {
  return calls.filter(
    (r) => new URL(r.url).pathname.endsWith(suffix) && r.method === method,
  );
}

// The live figures count UP over a second of real time, and these cases are
// about the number rather than the climb. Reduced motion renders the end state
// at once, which is both the honest thing for the component to do and the only
// way to assert on a figure without a test whose cost is wall-clock.
function preferNoMotion() {
  vi.stubGlobal("matchMedia", ((query: string) => ({
    matches: query.includes("prefers-reduced-motion"),
    media: query,
    onchange: null,
    addEventListener: () => {},
    removeEventListener: () => {},
    addListener: () => {},
    removeListener: () => {},
    dispatchEvent: () => false,
  })) as typeof window.matchMedia);
}

let user: ReturnType<typeof userEvent.setup>;
beforeEach(() => {
  user = userEvent.setup();
  preferNoMotion();
  vi.stubGlobal("scrollTo", vi.fn());
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the connect-time backfill payoff", () => {
  it("restarts an unknown server window with a named supported default", async () => {
    installFetchStub({
      "GET /connectors/gmail/backfill": () =>
        jsonResponse({ state: "cancelled", window: "180m" }),
      "POST /connectors/gmail/backfill/preview": () =>
        jsonResponse(previewOf(400)),
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);
    await user.click(
      await screen.findByRole("button", { name: /Start a new import/ }),
    );
    const picker = await screen.findByRole("combobox", {
      name: englishCopy["backfill.windowLabel"],
    });
    expect(picker.textContent).toContain("6 months");
    expect(screen.queryByText(/imports undefined/)).toBeNull();
  });

  // The multi-year reach (ADR-0106) is only real if the picker offers it and
  // the chosen value reaches the server: the window set is stated in five
  // places, and this is the one a human touches.
  it("offers the whole window set, and previews the multi-year one against the server", async () => {
    const calls = stubApi({
      statuses: [statusNone],
      preview: previewOf(90210),
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);
    const picker = await screen.findByRole("combobox", {
      name: englishCopy["backfill.windowLabel"],
    });
    expect(picker.textContent).toContain("6 months");
    await user.click(picker);
    for (const label of [
      "3 months",
      "6 months",
      "1 year",
      "2 years",
      "3 years",
      "5 years",
      "7 years",
      "10 years",
    ]) {
      expect(
        within(screen.getByRole("listbox")).getByRole("option", {
          name: label,
        }),
      ).toBeTruthy();
    }
    await user.click(
      within(screen.getByRole("listbox")).getByRole("option", {
        name: "10 years",
      }),
    );
    await waitFor(async () => {
      const previews = requestsTo(calls, "/backfill/preview", "POST");
      const last = previews.at(-1);
      expect(last).toBeTruthy();
      expect(await last?.clone().json()).toMatchObject({ window: "120m" });
    });
  });

  // A capped count is a FLOOR, and shown as a count it is short by multiples on
  // exactly the mailboxes where the cap binds — five years of a routine
  // business mailbox crosses the limit. A reader has no way to tell the two
  // kinds of number apart, and this is the number they are consenting to.
  it("says 'at least' when the provider stopped counting", async () => {
    stubApi({
      statuses: [statusNone],
      preview: { ...previewOf(20000), estimate_is_floor: true },
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    expect(await screen.findByText(/20,000 emails or more/)).toBeTruthy();
    // And not as a plain count, which is the statement this replaces.
    expect(screen.queryByText(/^20,000 emails in that time/)).toBeNull();
  });

  it("auto-loads the scope estimate without a click, and does not spend until start", async () => {
    const calls = stubApi({ statuses: [statusNone], preview: previewOf(1234) });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    // The scope appears with no user interaction, and the WINDOW leads it: the
    // period of their own mailbox is what the mailbox owner agrees to, and the count
    // describes that period.
    expect(await screen.findByText(/Goes back 6 months/)).toBeTruthy();
    expect(await screen.findByText(/1,234 emails in that time/)).toBeTruthy();
    expect(requestsTo(calls, "/backfill/preview", "POST").length).toBe(1);
    // But nothing has been imported: no start POST fired on its own.
    expect(requestsTo(calls, "/backfill", "POST").length).toBe(0);
  });

  // The estimate is what the reader consents to SPEND, so the unit printed on
  // it has to be the unit the server priced in. The contract pins v1 estimates
  // to USD minor units and leaves `currency` optional, which is why the
  // onboarding step of this same read falls back to USD — one field labelled
  // two ways by two screens means one of them is telling the reader the wrong
  // price.
  it("prices an unlabelled estimate in the contract's own unit, never in euro", async () => {
    stubApi({
      statuses: [statusNone],
      preview: { ...previewOf(400), estimated_cost_minor: 250 },
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    expect(await screen.findByText(/about US\$2\.50/)).toBeTruthy();
    expect(screen.queryByText(/EUR/)).toBeNull();
  });

  it("shows the cost per 1,000 emails, so a wrong divisor is visible at once", async () => {
    stubApi({
      statuses: [statusNone],
      preview: { ...previewOf(400), estimated_cost_minor: 250 },
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    expect(
      await screen.findByText(/per 1,000 emails: about US\$6\.25/),
    ).toBeTruthy();
  });

  it("never shows a flat zero rate when the cost rounds to under one cent", async () => {
    stubApi({
      statuses: [statusNone],
      preview: { ...previewOf(400_000), estimated_cost_minor: 1 },
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    expect(
      await screen.findByText(/per 1,000 emails: under US\$0\.01/),
    ).toBeTruthy();
  });

  it("starts the import only on the explicit consent click", async () => {
    const calls = stubApi({
      statuses: [statusNone],
      preview: previewOf(400),
      onStart: countsStatus("running", { captured: 0 }),
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    await screen.findByText(/400 emails in that time/);
    await user.click(screen.getByRole("button", { name: /Start import/ }));

    await waitFor(() =>
      expect(requestsTo(calls, "/backfill", "POST").length).toBe(1),
    );
  });

  it("steps aside once the server has accepted the start", async () => {
    stubApi({
      statuses: [statusNone],
      preview: previewOf(400),
      onStart: countsStatus("queued", { captured: 0 }),
    });
    const onClose = vi.fn();
    render(<BackfillPanel onClose={onClose} provider="gmail" />);

    await screen.findByText(/400 emails in that time/);
    expect(onClose).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: /Start import/ }));

    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
  });

  it("leaves without starting anything on Not now", async () => {
    const calls = stubApi({ statuses: [statusNone], preview: previewOf(400) });
    const onClose = vi.fn();
    render(<BackfillPanel onClose={onClose} provider="gmail" />);

    await screen.findByText(/400 emails in that time/);
    await user.click(screen.getByRole("button", { name: "Not now" }));

    expect(onClose).toHaveBeenCalledTimes(1);
    expect(requestsTo(calls, "/backfill", "POST")).toHaveLength(0);
  });

  // The estimate describes the window; the window is what the reader picked
  // and what bounds the run. So the verb stands while the count is still
  // running — the card used to appear only once an estimate landed, which took
  // the start off screen for exactly the mailboxes slow enough to count.
  it("offers the start while the scope is still being counted", async () => {
    const calls = stubApi({
      statuses: [statusNone],
      // Never settles: the case is what the reader can do meanwhile.
      previewRoute: () => new Promise<Response>(() => {}),
      onStart: countsStatus("running", { captured: 0 }),
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    expect(
      await screen.findByText(englishCopy["backfill.previewLoading"]),
    ).toBeTruthy();
    await user.click(screen.getByRole("button", { name: /Start import/ }));

    await waitFor(() =>
      expect(requestsTo(calls, "/backfill", "POST").length).toBe(1),
    );
  });

  // An estimator that refused left this card unrendered, so the only way to
  // import a mailbox whose scope could not be counted was to stop offering to.
  it("offers the start when the estimate was refused", async () => {
    const calls = stubApi({
      statuses: [statusNone],
      previewRoute: () =>
        Response.json(
          { code: "provider_unreachable", detail: "No answer from Gmail." },
          {
            status: 502,
            headers: { "Content-Type": "application/problem+json" },
          },
        ),
      onStart: countsStatus("running", { captured: 0 }),
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    expect(await screen.findByText(/No answer from Gmail\./)).toBeTruthy();
    await user.click(screen.getByRole("button", { name: /Start import/ }));

    await waitFor(() =>
      expect(requestsTo(calls, "/backfill", "POST").length).toBe(1),
    );
  });

  it("renders the three headline figures — captured, contacts, companies — from the run counts", async () => {
    stubApi({
      statuses: [
        countsStatus("running", {
          captured: 128,
          contacts_created: 47,
          companies_created: 12,
          messages_scanned: 150,
        }),
      ],
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    expect(await screen.findByText("128")).toBeTruthy();
    expect(screen.getByText("47")).toBeTruthy();
    expect(screen.getByText("12")).toBeTruthy();
    expect(screen.getByText(englishCopy["backfill.statEmails"])).toBeTruthy();
    expect(screen.getByText(englishCopy["backfill.statContacts"])).toBeTruthy();
    // "to check", not created: the count is domains this run raised a company
    // question for, and a domain becomes a company only if its site says so.
    expect(
      screen.getByText(englishCopy["backfill.statCompanies"]),
    ).toBeTruthy();
  });

  it("shows the celebratory done state when the run completes", async () => {
    stubApi({
      statuses: [
        countsStatus("done", {
          captured: 512,
          contacts_created: 90,
          companies_created: 20,
          messages_scanned: 600,
        }),
      ],
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    expect(await screen.findByText(/Old emails imported/i)).toBeTruthy();
    expect(screen.getByText("512")).toBeTruthy();
  });

  it("names the folders the preview counted", async () => {
    stubApi({
      statuses: [statusNone],
      preview: {
        ...previewOf(8),
        folders: [
          { name: "Inbox", count: 5 },
          { name: "Archive/Projects", count: 3 },
        ],
      },
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    expect(
      await screen.findByText("Counted: Inbox (5), Archive/Projects (3)."),
    ).toBeTruthy();
  });

  it("lets the user stop a running import and reflects the cancelled state", async () => {
    const calls = stubApi({
      statuses: [
        countsStatus("running", { captured: 20, messages_scanned: 40 }),
        countsStatus("cancelled", { captured: 20, messages_scanned: 40 }),
      ],
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    await user.click(await screen.findByRole("button", { name: /^Stop$/ }));
    await waitFor(() =>
      expect(requestsTo(calls, "/backfill", "DELETE").length).toBe(1),
    );
    expect(await screen.findByText(/You stopped the import/)).toBeTruthy();
  });

  // Stopping an import is a decision about the run, not about the mailbox: the
  // panel used to draw the stopped run forever, so a reader who pressed stop
  // could never import again — disconnecting and reconnecting did not help,
  // because the run rows belong to the connection that survives both.
  it("offers another import once a run has stopped, opening on the window that ran", async () => {
    const calls = stubApi({
      statuses: [
        {
          state: "cancelled",
          backfill_id: "018f3a1b-0000-7000-8000-0000000000b1",
          window: "12m",
          estimated_messages: 400,
          counts: { captured: 20, messages_scanned: 40 },
        },
      ],
      preview: previewOf(1234),
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    await user.click(
      await screen.findByRole("button", { name: /Start a new import/ }),
    );
    // Opened on the window this mailbox already ran, because the server only
    // ever widens — a picker that opens on a refusal wastes the first press.
    expect(
      (
        await screen.findByRole("combobox", {
          name: englishCopy["backfill.windowLabel"],
        })
      ).textContent,
    ).toContain("1 year");

    await user.click(
      await screen.findByRole("button", { name: /Start import/ }),
    );
    await waitFor(async () => {
      const starts = requestsTo(calls, "/backfill", "POST");
      expect(starts.length).toBe(1);
      expect(await starts[0]?.clone().json()).toMatchObject({ window: "12m" });
    });
  });

  it("continues a run that stopped on an error, from where it stopped", async () => {
    const calls = stubApi({
      statuses: [
        {
          ...countsStatus("error", {
            messages_scanned: 6800,
            captured: 40,
            failed: 3,
          }),
          resumable: true,
        },
      ],
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    expect(
      await screen.findByText("The last import stopped after 6,800 emails."),
    ).toBeTruthy();
    expect(
      screen.getByText("3 emails could not be added and were left out."),
    ).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Continue" }));
    await waitFor(async () => {
      const starts = requestsTo(calls, "/backfill", "POST");
      expect(starts.length).toBe(1);
      // No start_over: the server continues the stopped run with its counts.
      expect(await starts[0]?.clone().json()).toEqual({ window: "6m" });
    });
  });

  it("starts over from the top only when the reader asks to", async () => {
    const calls = stubApi({
      statuses: [
        {
          ...countsStatus("error", { messages_scanned: 6800, captured: 40 }),
          resumable: true,
        },
      ],
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    await user.click(await screen.findByRole("button", { name: "Start over" }));
    await user.click(
      await screen.findByRole("button", { name: /Start import/ }),
    );
    await waitFor(async () => {
      const starts = requestsTo(calls, "/backfill", "POST");
      expect(starts.length).toBe(1);
      expect(await starts[0]?.clone().json()).toEqual({
        window: "6m",
        start_over: true,
      });
    });
  });

  it("surfaces an honest error class without hiding the counts captured so far", async () => {
    stubApi({
      statuses: [countsStatus("error", { captured: 40, contacts_created: 9 })],
    });
    render(<BackfillPanel onClose={noop} provider="gmail" />);

    expect(await screen.findByText("40")).toBeTruthy();
    expect(
      screen.getByText(/everything imported so far is kept/i),
    ).toBeTruthy();
  });
});

// The connections-card mount (connectors.tsx) seeds the panel from
// CaptureConnection.backfill, already embedded in GET /connectors — these
// exercise the honest branches that seed unlocks: a provider with no
// Backfiller, a run whose updated_at stopped moving, a null estimate, and a
// refused window narrowing. Real installFetchStub route-map stubs throughout.
describe("honest capability and staleness", () => {
  it("renders an unsupported source as a capability statement, not an error", async () => {
    installFetchStub({
      "POST /connectors/imap/backfill/preview": () =>
        jsonResponse({ code: "connector_unsupported" }, 422),
    });
    render(
      <BackfillPanel
        onClose={noop}
        provider="imap"
        initial={{ state: "none" }}
      />,
    );

    expect(await screen.findByText(/cannot import old emails/i)).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
    // Not a retryable error state: no window picker offered for a provider
    // that structurally can't run this op.
    expect(screen.queryByRole("group")).toBeNull();
  });

  // The estimate is a floor: Gmail's exact count is capped at a page budget,
  // and a multi-year window reaches that cap far more often. A run that scans
  // past its own denominator has no percentage to show, and a full bar over a
  // still-running import would be the one number on this screen that lies.
  // An overrun used to mean one thing because the estimate always was a floor.
  // It is now two, and they read differently: a mailbox that grew past an EXACT
  // count leaves a run at its end, while a FLOOR that has been passed leaves
  // nobody knowing how much is left.
  it("drops the percentage once a run scans past a FLOOR it cannot see beyond", () => {
    render(
      <BackfillPanel
        onClose={noop}
        provider="gmail"
        initial={{
          ...countsStatus("running", { captured: 900, messages_scanned: 900 }),
          estimated_messages: 500,
          estimate_is_floor: true,
        }}
      />,
    );

    expect(screen.queryByRole("progressbar")).toBeNull();
    // The absolute counts stay: scanned and captured, both past the bound.
    expect(screen.getAllByText(/900/).length).toBeGreaterThan(0);
  });

  it("keeps the bar full when an EXACT estimate was overrun by a growing mailbox", () => {
    render(
      <BackfillPanel
        onClose={noop}
        provider="gmail"
        initial={{
          ...countsStatus("running", { captured: 900, messages_scanned: 900 }),
          estimated_messages: 500,
        }}
      />,
    );

    // Drawn rather than dropped: the provider counted every message in the
    // window, so what is left is the handful that arrived during the import —
    // and withholding the bar there would say the run's progress is unknowable
    // when it is nearly finished.
    const bar = screen.getByRole("progressbar");
    expect(bar.getAttribute("aria-valuenow")).toBe(
      bar.getAttribute("aria-valuemax"),
    );
  });

  it("does not animate a running run whose updated_at is stale", () => {
    const staleUpdatedAt = new Date(Date.now() - 20 * 60_000).toISOString();
    render(
      <BackfillPanel
        onClose={noop}
        provider="gmail"
        initial={{
          ...countsStatus("running", { captured: 40, messages_scanned: 40 }),
          updated_at: staleUpdatedAt,
        }}
      />,
    );

    expect(screen.getByText(/no progress for 20m/i)).toBeTruthy();
    expect(screen.queryByText(/0\s*h/)).toBeNull();
    expect(screen.queryByRole("progressbar")).toBeNull();
  });

  it("shows absolute counts and no percentage when estimated_messages is null", () => {
    render(
      <BackfillPanel
        onClose={noop}
        provider="gmail"
        initial={{
          state: "running",
          estimated_messages: null,
          counts: { captured: 12 },
        }}
      />,
    );

    expect(screen.getByText("12")).toBeTruthy();
    expect(screen.queryByText(/%/)).toBeNull();
    expect(screen.queryByRole("progressbar")).toBeNull();
  });

  it("explains a refused narrowing instead of failing generically", async () => {
    installFetchStub({
      "POST /connectors/gmail/backfill/preview": () =>
        jsonResponse(previewOf(400)),
      "POST /connectors/gmail/backfill": () =>
        jsonResponse({ code: "window_narrowing" }, 409),
    });
    render(
      <BackfillPanel
        onClose={noop}
        provider="gmail"
        initial={{ state: "none" }}
      />,
    );

    await user.click(
      await screen.findByRole("button", { name: /Start import/ }),
    );

    expect(await screen.findByText(/same time or longer/i)).toBeTruthy();
  });
});

// What the panel PUTS ON THE SCREEN for a failure, which is the half a reader
// ever sees. Keeping the same failure readable on the console belongs to the
// client's mutation sink and is pinned once against it (app/queryclient.test).
describe("a failure nobody wrote for a reader", () => {
  it("shows the shared line and never the transport wording", async () => {
    installFetchStub({
      "POST /connectors/gmail/backfill/preview": () =>
        jsonResponse(previewOf(400)),
      "POST /connectors/gmail/backfill": () => {
        throw new TypeError("ECONNREFUSED: connection refused");
      },
    });
    render(
      <BackfillPanel
        onClose={noop}
        provider="gmail"
        initial={{ state: "none" }}
      />,
    );

    await user.click(
      await screen.findByRole("button", { name: /Start import/ }),
    );

    expect(
      await screen.findByText(englishCopy["common.errorNoCause"]),
    ).toBeTruthy();
    // The wording nobody wrote for a user stays off the screen entirely.
    expect(screen.queryByText(/ECONNREFUSED/)).toBeNull();
  });

  it("shows the server's own cause when the server composed one", async () => {
    installFetchStub({
      "POST /connectors/gmail/backfill/preview": () =>
        jsonResponse(previewOf(400)),
      "POST /connectors/gmail/backfill": () =>
        jsonResponse(
          {
            code: "backfill_running",
            detail: "A backfill is already running for this mailbox.",
          },
          409,
        ),
    });
    render(
      <BackfillPanel
        onClose={noop}
        provider="gmail"
        initial={{ state: "none" }}
      />,
    );

    await user.click(
      await screen.findByRole("button", { name: /Start import/ }),
    );

    expect(
      await screen.findByText(
        "A backfill is already running for this mailbox.",
      ),
    ).toBeTruthy();
  });
});

describe("internal history consent", () => {
  const internalPreview: BackfillPreview = {
    ...previewOf(400),
    internal_mail: {
      preview_token: "authorized-source-window",
      received_after: "2026-06-01T00:00:00Z",
      folders: ["Customer Operations"],
    },
  };
  it("excludes internal history until the owner explicitly includes the previewed scope", async () => {
    const calls = stubApi({ statuses: [statusNone], preview: internalPreview });
    const user = userEvent.setup();
    render(<BackfillPanel onClose={noop} provider="gmail" />);
    const consent = await screen.findByRole("checkbox", {
      name: englishCopy["internalMail.includeHistory"],
    });
    expect(consent).toHaveProperty("checked", false);
    expect(screen.getByText(/Customer Operations/)).toBeTruthy();
    await user.click(
      screen.getByRole("button", { name: englishCopy["backfill.startCta"] }),
    );
    await waitFor(() =>
      expect(requestsTo(calls, "/backfill", "POST")).toHaveLength(1),
    );
    expect(
      await requestsTo(calls, "/backfill", "POST")[0]?.clone().json(),
    ).toEqual({ window: "6m" });
  });
  it("sends the current preview token only after an explicit owner choice", async () => {
    const calls = stubApi({ statuses: [statusNone], preview: internalPreview });
    const user = userEvent.setup();
    render(<BackfillPanel onClose={noop} provider="gmail" />);
    await user.click(
      await screen.findByRole("checkbox", {
        name: englishCopy["internalMail.includeHistory"],
      }),
    );
    await user.click(
      screen.getByRole("button", { name: englishCopy["backfill.startCta"] }),
    );
    await waitFor(() =>
      expect(requestsTo(calls, "/backfill", "POST")).toHaveLength(1),
    );
    expect(
      await requestsTo(calls, "/backfill", "POST")[0]?.clone().json(),
    ).toEqual({
      window: "6m",
      internal_mail_preview_token: "authorized-source-window",
    });
  });

  it("lists a newly eligible folder when setup is opened again", async () => {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    let offered: components["schemas"]["BackfillFolder"][] = [];
    installFetchStub({
      "GET /connectors/gmail/backfill": () => jsonResponse(statusNone),
      "POST /connectors/gmail/backfill/preview": () =>
        jsonResponse(previewOf(400)),
      "GET /connectors/gmail/backfill/folders": () =>
        jsonResponse({ folders: offered, partial: false }),
    });
    const open = () =>
      rtlRender(
        <QueryClientProvider client={client}>
          <LocaleProvider initial="en">
            <BackfillPanel onClose={noop} provider="gmail" />
          </LocaleProvider>
        </QueryClientProvider>,
      );
    open();
    await screen.findByRole("button", {
      name: englishCopy["backfill.startCta"],
    });
    cleanup();

    offered = [
      { id: "f-new", path: "Customers/Newly Eligible", message_count: 3 },
    ];
    open();
    expect(
      await screen.findByRole("checkbox", {
        name: /Customers\/Newly Eligible/,
      }),
    ).toBeTruthy();
  });
});
