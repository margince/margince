/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  fireEvent,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { companyBackstop, jsonResponse } from "../../testing/company.fixtures";
import { stubFetch } from "../../testing/company.testkit";
import { RecordShell } from "../../testing/recordshell.testkit";
import { CompanyScreen } from "./companies";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

// The record's context column belongs to the SHELL, not the record, and the
// record fills it through a portal — so this carries the real region rather
// than a stand-in. A test that supplied its own column would prove nothing
// about the one the product draws.
function render(ui: ReactNode) {
  // The research offer is on the Profile tab, which the page reads off the URL.
  window.location.hash ||= "#/companies/o-1/profile";
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <RecordShell>{ui}</RecordShell>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

// The deep read (A102/R2): one click starts a background whole-site crawl and
// the card polls the read report until it lands on a terminal status. The
// report is the transparency surface — a partial crawl must SAY it stopped
// early and name every skipped page's reason, and staged proposals point at
// the approvals inbox.
const runningRead = {
  read_id: "rd-1",
  company_id: "o-1",
  seed_url: "https://brandt.example",
  status: "running",
  status_code: null,
  status_detail: null,
  next_attempt_at: null,
  pages: [
    { url: "https://brandt.example/", kind: "home" },
    { url: "https://brandt.example/team", kind: "team" },
  ],
  skipped: [],
  proposal_ids: [],
  created_at: "2026-07-17T08:00:00Z",
};

function stubDeepRead(options: {
  post?: () => Response;
  // Takes the polled path so a suite can tell one read's report apart from
  // another's. The second-read tests need that to prove the new read's own
  // poll drove an assertion, not one already in flight before it.
  report?: (pathname: string) => Response;
  /**
   * What `/site-reads/latest` answers before anything is started. The default
   * is 204 (this account has never been read), the state the offer is written
   * for. It decides whether the panel pitches the capability or reports on a
   * read that already ran.
   */
  latest?: () => Response | Promise<Response>;
}) {
  // Only the requests this suite answers itself are recorded: what the deep read
  // does is a sequence of POSTs and report polls, and the page-shell reads the
  // shared backstop serves are not part of that sequence.
  const calls: string[] = [];
  stubFetch(async (url, method) => {
    const { pathname } = new URL(url);
    calls.push(`${method} ${pathname}`);
    if (method === "POST" && pathname.endsWith("/deep-read")) {
      return (
        options.post ??
        (() => jsonResponse({ read_id: "rd-1", status: "queued" }, 202))
      )();
    }
    if (pathname.endsWith("/site-reads/latest")) {
      return (options.latest ?? (() => new Response(null, { status: 204 })))();
    }
    if (pathname.includes("/site-reads/")) {
      return (options.report ?? (() => jsonResponse(runningRead)))(pathname);
    }
    return companyBackstop(url);
  });
  return { calls };
}

async function startDeepRead(calls: string[]) {
  await waitFor(() =>
    expect(screen.getByText("Brandt Automotive GmbH")).toBeTruthy(),
  );
  // The offer stands on the Profile tab, where render() opens the page.
  await userEvent.click(
    screen.getByRole("button", { name: englishCopy["deepread.cta"] }),
  );
  await waitFor(() =>
    expect(
      calls.some(
        (call) =>
          call.startsWith("POST") && call.endsWith("/companies/o-1/deep-read"),
      ),
    ).toBe(true),
  );
}

describe("company-360 deep read", () => {
  it("POSTs deep-read on click and polls the read report every 3s while running", async () => {
    const { calls } = stubDeepRead({});
    const reportCalls = () =>
      calls.filter((call) => call.endsWith("/companies/o-1/site-reads/rd-1"))
        .length;
    // The whole flow runs on fake timers so react-query's 3s poll interval is
    // scheduled on the fake clock (a poll timer armed on the real clock could
    // not be advanced). Each advance flushes due timers plus the microtask
    // chains behind the stubbed fetches.
    const flush = () =>
      act(async () => {
        await vi.advanceTimersByTimeAsync(1);
      });
    vi.useFakeTimers();
    try {
      render(<CompanyScreen id="o-1" />);
      await flush();
      await flush();
      fireEvent.click(
        screen.getByRole("button", { name: englishCopy["deepread.cta"] }),
      );
      await flush();
      await flush();
      expect(
        calls.some(
          (call) =>
            call.startsWith("POST") &&
            call.endsWith("/companies/o-1/deep-read"),
        ),
      ).toBe(true);
      // A running report renders pages-so-far progress…
      expect(reportCalls()).toBe(1);
      expect(screen.getByText("2 pages read so far")).toBeTruthy();
      // …and keeps polling: the 3s interval fires another report fetch.
      await act(async () => {
        await vi.advanceTimersByTimeAsync(3000);
      });
      expect(reportCalls()).toBe(2);
    } finally {
      vi.useRealTimers();
    }
  });

  it.each([
    {
      reason: "budget",
      label: "Waiting for AI budget",
      explanation: /This work resumes automatically when budget is available/,
    },
    {
      reason: "provider",
      label: "Waiting for AI provider",
      explanation: /This work resumes automatically when it recovers/,
    },
  ])(
    "explains a $reason deferral and its automatic retry",
    async ({ reason, label, explanation }) => {
      const { calls } = stubDeepRead({
        report: () =>
          jsonResponse({
            ...runningRead,
            status: "deferred",
            status_code: "budget_deferred",
            deferral_reason: reason,
            status_detail:
              "AI budget reached its current limit. This website read will resume automatically.",
            next_attempt_at: "2026-08-01T00:00:00Z",
          }),
      });
      render(<CompanyScreen id="o-1" />);
      await startDeepRead(calls);

      await waitFor(() => expect(screen.getByText(label)).toBeTruthy());
      expect(screen.getByText(explanation)).toBeTruthy();
      expect(screen.getByText(/Resumes automatically/)).toBeTruthy();
      expect(screen.queryByText("Failed")).toBeNull();
    },
  );

  it("a page cap reads as the size the read was given, not as a fault", async () => {
    const { calls } = stubDeepRead({
      report: () =>
        jsonResponse({
          ...runningRead,
          status: "partial",
          stopped_reason: "page_cap",
          fact_count: 6,
          skipped: [
            { url: "https://brandt.example/careers", reason: "robots" },
            { url: "https://elsewhere.example/profile", reason: "off_domain" },
          ],
          finished_at: "2026-07-17T08:04:00Z",
        }),
    });
    render(<CompanyScreen id="o-1" />);
    await startDeepRead(calls);

    // The page cap is the size this read was CONFIGURED for, so it is stated as
    // what the read did rather than as a warning about what it did not: no
    // "Stopped early" anywhere, and no warning badge repeating the cap underneath.
    await waitFor(() =>
      expect(
        screen.getByText(englishCopy["deepread.statusPageCapped"]),
      ).toBeTruthy(),
    );
    expect(screen.queryByText(/Stopped early/)).toBeNull();
    expect(screen.getByText("6 facts with evidence staged")).toBeTruthy();
    // The crawl's own URL lists are debug output, not something a contact
    // reading a company record has any use for.
    expect(screen.queryByText("Pages skipped")).toBeNull();
    expect(screen.queryByText("brandt.example/careers")).toBeNull();
  });

  it("a budget stop keeps its warning, because a later run may get further", async () => {
    // The other half of the page-cap rule. Losing the model budget is not a
    // size this read was given, so it stays a warning: re-running it later is
    // a thing a rep can usefully do, which a page cap never is.
    const { calls } = stubDeepRead({
      report: () =>
        jsonResponse({
          ...runningRead,
          status: "partial",
          stopped_reason: "budget",
          fact_count: 3,
          finished_at: "2026-07-17T08:04:00Z",
        }),
    });
    render(<CompanyScreen id="o-1" />);
    await startDeepRead(calls);

    await waitFor(() =>
      expect(screen.getByText("Stopped early: model budget")).toBeTruthy(),
    );
    expect(
      screen.queryByText(englishCopy["deepread.statusPageCapped"]),
    ).toBeNull();
  });

  it("a failed read says why, in the reader's words for the recorded cause", async () => {
    const { calls } = stubDeepRead({
      report: () =>
        jsonResponse({
          ...runningRead,
          status: "failed",
          status_code: "internal",
          status_detail:
            "The read failed inside this system rather than at the site.",
          pages: [],
          fact_count: 0,
          finished_at: "2026-07-17T08:00:02Z",
        }),
    });
    render(<CompanyScreen id="o-1" />);
    await startDeepRead(calls);

    await waitFor(() => expect(screen.getByText("Failed")).toBeTruthy());
    expect(
      screen.getByText(englishCopy["deepread.failure.internal"]),
    ).toBeTruthy();
  });

  it("a read with no AI model to ask links to where one is connected", async () => {
    const { calls } = stubDeepRead({
      report: () =>
        jsonResponse({
          ...runningRead,
          status: "failed",
          status_code: "ai_not_configured",
          status_detail:
            "No AI model is connected, so the pages were not read. Connect one under Settings, AI.",
          pages: [],
          fact_count: 0,
          finished_at: "2026-07-17T08:00:02Z",
        }),
    });
    render(<CompanyScreen id="o-1" />);
    await startDeepRead(calls);

    await waitFor(() => expect(screen.getByText("Failed")).toBeTruthy());
    expect(screen.getByText(englishCopy["connectAi.first"])).toBeTruthy();
    expect(
      screen.getByRole("link", { name: englishCopy["connectAi.link"] }),
    ).toBeTruthy();
  });

  it("pitches the research offer only until a read exists", async () => {
    // The panel does two jobs and must not do both at once: it explains a
    // capability nobody here has used, then reports on the read that answered
    // the offer. A pitch drawn over a finished read tells a rep the site was
    // never looked at.
    const settled = {
      ...runningRead,
      status: "done",
      fact_count: 9,
      finished_at: "2026-07-17T08:05:00Z",
    };
    // Both endpoints answer the SAME settled read. The report poll defaulting
    // to a running one would leave it ambiguous which state the assertions
    // below were actually reading.
    stubDeepRead({
      latest: () => jsonResponse(settled),
      report: () => jsonResponse(settled),
    });
    // Opened on the Overview, where the offer must be absent.
    window.location.hash = "#/companies/o-1";
    render(<CompanyScreen id="o-1" />);

    // On Profile, because an account that has been read no longer leads its
    // Overview with the offer. offerResearchOnOverview stands it down. The
    // panel is on the tab holding the record's other tools.
    await waitFor(() =>
      expect(screen.getByText("Brandt Automotive GmbH")).toBeTruthy(),
    );
    expect(screen.queryByText(englishCopy["deepread.title"])).toBeNull();
    await userEvent.click(
      await screen.findByRole("button", { name: "Profile" }),
    );

    // Waits for content only the SETTLED read produces. "Website research" is
    // the panel's own title and would be there for a read still loading, so
    // waiting on it alone could pass without the report ever arriving.
    await waitFor(() =>
      expect(screen.getByText("9 facts with evidence staged")).toBeTruthy(),
    );
    expect(
      screen.getByText(englishCopy["aiTask.name.site_extract"]),
    ).toBeTruthy();
    expect(screen.queryByText(englishCopy["deepread.title"])).toBeNull();
    expect(screen.queryByText(/It reads the company's website/)).toBeNull();
    expect(
      screen.getByRole("button", { name: englishCopy["deepread.ctaAgain"] }),
    ).toBeTruthy();
  });

  it("keeps offering while the last-read lookup is still unanswered", async () => {
    // A pitch is the safe thing to draw when nothing is known yet. One extra
    // sentence costs a reader nothing. A "Website research" header over a
    // panel with no report promises something that never arrives.
    //
    // The lookup is held open rather than failed, because that state tells the
    // two rules apart. A settled failure and a settled 204 both leave the query
    // idle. Only a request still in flight separates "no read exists" from "we
    // have not asked yet".
    let answerLatest: (() => void) | undefined;
    const held = new Promise<void>((resolve) => {
      answerLatest = resolve;
    });
    stubDeepRead({
      latest: async () => {
        await held;
        return new Response(null, { status: 204 });
      },
    });
    render(<CompanyScreen id="o-1" />);

    await waitFor(() =>
      expect(screen.getByText(englishCopy["deepread.title"])).toBeTruthy(),
    );
    expect(
      screen.getByRole("button", { name: englishCopy["deepread.cta"] }),
    ).toBeTruthy();
    expect(
      screen.queryByText(englishCopy["aiTask.name.site_extract"]),
    ).toBeNull();

    // Released so the test leaves no request hanging behind it.
    answerLatest?.();
    await waitFor(() =>
      expect(screen.getByText(englishCopy["deepread.title"])).toBeTruthy(),
    );
  });

  it("names the ceiling a read actually spent, not whichever came first", async () => {
    // page_cap and byte_cap are both budgets the read was given, but a crawl
    // stopped by the byte cap never reached a page limit — one sentence for
    // both would be wrong about which one ran out.
    const { calls } = stubDeepRead({
      report: () =>
        jsonResponse({
          ...runningRead,
          status: "partial",
          stopped_reason: "byte_cap",
          fact_count: 4,
          finished_at: "2026-07-17T08:04:00Z",
        }),
    });
    render(<CompanyScreen id="o-1" />);
    await startDeepRead(calls);

    await waitFor(() =>
      expect(
        screen.getByText(englishCopy["deepread.statusByteCapped"]),
      ).toBeTruthy(),
    );
    expect(
      screen.queryByText(englishCopy["deepread.statusPageCapped"]),
    ).toBeNull();
    expect(screen.queryByText(/Stopped early/)).toBeNull();
  });

  it("a done report links staged leads to the inbox and lists no crawl URLs", async () => {
    const { calls } = stubDeepRead({
      report: () =>
        jsonResponse({
          ...runningRead,
          status: "done",
          fact_count: 9,
          proposal_ids: ["ap-1", "ap-2"],
          finished_at: "2026-07-17T08:05:00Z",
        }),
    });
    render(<CompanyScreen id="o-1" />);
    await startDeepRead(calls);

    await waitFor(() =>
      expect(screen.getByText("2 proposals awaiting review")).toBeTruthy(),
    );
    // A complete crawl carries no stopped-early banner.
    expect(screen.queryByText(/Stopped early:/)).toBeNull();
    expect(screen.queryByText("Pages read")).toBeNull();
    expect(screen.queryByText("brandt.example/team")).toBeNull();

    await userEvent.click(
      screen.getByRole("button", {
        name: englishCopy["analytics.sdrOpenWorklist"],
      }),
    );
    expect(window.location.hash).toBe("#/worklist");
  });

  it("refreshes the facts and technical panels once an in-page read reaches a terminal status", async () => {
    // Both panels read the SAME query key (`factsKey`, exported from
    // companyfactspanel.tsx and imported here and by companytechnical.tsx),
    // so one shared fetch count proves both refresh without a reload.
    //
    // Two distinct read ids: `rd-1` is the already-finished read the account
    // carries on mount (it is what puts the panel on Profile with a "Read the
    // website again" button, rather than on Overview still pitching the
    // offer), and `rd-2` is the SECOND read this test starts and watches
    // live. Keying the report responder on the polled path, rather than a
    // bare call counter, is what makes rd-2's own running→done transition —
    // not a leftover poll of rd-1 — the thing this test's assertion depends
    // on.
    //
    // Fake timers run for the whole test, not just the poll advance: the
    // report query's `refetchInterval` schedules its next poll with
    // whichever `setTimeout` is live at that moment, so switching clocks
    // mid-test would leave that poll armed on a clock nothing here advances.
    let secondReadPollCount = 0;
    const firstRead = {
      ...runningRead,
      status: "done",
      fact_count: 9,
      finished_at: "2026-07-17T08:05:00Z",
    };
    const { calls } = stubDeepRead({
      post: () => jsonResponse({ read_id: "rd-2", status: "queued" }, 202),
      latest: () => jsonResponse(firstRead),
      report: (pathname) => {
        if (pathname.endsWith("/site-reads/rd-1")) {
          return jsonResponse(firstRead);
        }
        secondReadPollCount += 1;
        return secondReadPollCount === 1
          ? jsonResponse({ ...runningRead, read_id: "rd-2", status: "running" })
          : jsonResponse({
              ...runningRead,
              read_id: "rd-2",
              status: "done",
              fact_count: 12,
              finished_at: "2026-07-17T09:00:00Z",
            });
      },
    });
    const factsCallCount = () =>
      calls.filter((call) => call.endsWith("/companies/o-1/facts")).length;
    const flush = () =>
      act(async () => {
        await vi.advanceTimersByTimeAsync(1);
      });
    // Ticks the fake clock until `probe` finds something, rather than a fixed
    // flush count: the query-driven renders this test waits through (the
    // company load, then the already-terminal rd-1 report resolving and
    // invalidating facts on mount) settle over a number of microtask turns
    // that a magic constant would just be guessing at.
    const flushUntil = async (probe: () => unknown, limit = 40) => {
      for (let i = 0; i < limit; i += 1) {
        if (probe()) {
          return;
        }
        await flush();
      }
      throw new Error("flushUntil: condition never became true");
    };

    // ADDRESSED rather than clicked. The tab is read off the URL, and a click
    // reaches it through a hashchange — an event, not a timer, so nothing this
    // test can advance delivers it while the fake clock is installed. Clicked
    // under fake timers the page stayed on Overview, where neither panel this
    // case is about is even mounted, and the button below was never drawn.
    window.location.hash = "#/companies/o-1/profile";
    vi.useFakeTimers();
    try {
      render(<CompanyScreen id="o-1" />);
      await flushUntil(() =>
        screen.queryByRole("button", {
          name: englishCopy["deepread.ctaAgain"],
        }),
      );
      const beforeSecondRead = factsCallCount();
      expect(beforeSecondRead).toBeGreaterThan(0);

      fireEvent.click(
        screen.getByRole("button", { name: englishCopy["deepread.ctaAgain"] }),
      );
      await flushUntil(() => secondReadPollCount > 0);
      // rd-2 is still running: nothing has finished, so nothing should have
      // told the facts panel to refetch yet.
      expect(factsCallCount()).toBe(beforeSecondRead);

      // rd-2's 3s poll lands on `done`.
      await act(async () => {
        await vi.advanceTimersByTimeAsync(3000);
      });
      await flushUntil(() => factsCallCount() > beforeSecondRead);
      // Reaching a terminal status invalidates the facts query, and it is
      // still mounted (the reader stayed on the page), so it refetches on
      // its own.
      expect(factsCallCount()).toBeGreaterThan(beforeSecondRead);
    } finally {
      vi.useRealTimers();
    }
  });

  it("renders the honest 422 detail when the company has no website on file", async () => {
    stubDeepRead({
      post: () =>
        jsonResponse(
          { title: "Unprocessable", detail: "no website on file" },
          422,
        ),
    });
    render(<CompanyScreen id="o-1" />);
    await waitFor(() =>
      expect(screen.getByText("Brandt Automotive GmbH")).toBeTruthy(),
    );
    await userEvent.click(
      screen.getByRole("button", { name: englishCopy["deepread.cta"] }),
    );
    await waitFor(() =>
      expect(screen.getByText("no website on file")).toBeTruthy(),
    );
  });

  it("names the unwired seam on a 501 instead of a generic failure", async () => {
    stubDeepRead({
      post: () => jsonResponse({ title: "Not Implemented" }, 501),
    });
    render(<CompanyScreen id="o-1" />);
    await waitFor(() =>
      expect(screen.getByText("Brandt Automotive GmbH")).toBeTruthy(),
    );
    await userEvent.click(
      screen.getByRole("button", { name: englishCopy["deepread.cta"] }),
    );
    await waitFor(() =>
      expect(
        screen.getByText(englishCopy["deepread.unavailable"]),
      ).toBeTruthy(),
    );
  });
});
