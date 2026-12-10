/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { pickOption } from "../../design-system/select-testing";
import { en } from "../../i18n/en";
import { LocaleProvider } from "../../i18n/index";
import { installFetchStub, jsonResponse } from "../../testing/story-utils";
import { BackreadPanel, useOnboardingBackread } from "./onboarding-backread";
import { ConnectedWayOnward } from "./onboarding-conversation/connect-connected";

// The mailbox backread step. Two invariants carry most of the weight here and
// both are about honesty rather than layout: a count the wire did not send is
// omitted (never printed as 0), and progress is a fraction only when the server
// supplied the denominator. The rest pins the request bodies, the failure
// sentences, and that polling stops the moment the run reaches a terminal state.

type BackfillStatus = components["schemas"]["BackfillStatus"];

const STATUS_ROUTE = "GET /connectors/gmail/backfill";
const PREVIEW_ROUTE = "POST /connectors/gmail/backfill/preview";
const START_ROUTE = "POST /connectors/gmail/backfill";
const CANCEL_ROUTE = "DELETE /connectors/gmail/backfill";

// The choice as the connect step composes it: the panel, and the step footer
// that starts the import or leaves without one.
function Backread({
  initial,
  held,
  onFinish,
}: Readonly<{
  initial: BackfillStatus | undefined;
  held: boolean;
  onFinish: () => void;
}>) {
  const choice = useOnboardingBackread({ provider: "gmail", initial });
  return (
    <>
      <BackreadPanel choice={choice} />
      <ConnectedWayOnward
        choice={choice}
        caption=""
        held={held}
        finishing={false}
        finishFailed={false}
        onFinish={onFinish}
      />
    </>
  );
}

function render(initial: BackfillStatus | undefined, held = false) {
  const onDone = vi.fn();
  const view = rtlRender(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <Backread initial={initial} held={held} onFinish={onDone} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { ...view, onDone };
}

const START = { name: /^Import .+ and continue$/ };

const previewOf = (body: Record<string, unknown>) =>
  jsonResponse({
    window: "6m",
    estimated_messages: 1234,
    computed_at: "2026-07-31T10:00:00Z",
    ...body,
  });

let user: ReturnType<typeof userEvent.setup>;
beforeEach(() => {
  user = userEvent.setup();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("the scope preview", () => {
  it("previews and starts ten years, naming the date and the capped estimate", async () => {
    const starts: unknown[] = [];
    installFetchStub({
      [PREVIEW_ROUTE]: (body) =>
        previewOf({
          ...(typeof body === "object" && body !== null ? body : {}),
          after_date: "2016-07-31",
          estimated_messages: 20000,
          estimate_is_floor: true,
          estimated_cost_minor: 300,
          currency: "USD",
        }),
      [START_ROUTE]: (body) => {
        starts.push(body);
        return jsonResponse({ state: "queued", window: "120m" }, 202);
      },
    });
    render({ state: "none" });
    await screen.findByRole("combobox", { name: en["backfill.windowLabel"] });
    await pickOption(
      user,
      screen.getByRole("combobox", { name: en["backfill.windowLabel"] }),
      "10 years",
    );
    await screen.findByText(/Emails since/);
    expect(screen.getByText(/At least 20,000 messages/)).toBeInTheDocument();
    expect(
      screen.getByText(/cost can be higher if there are more emails/),
    ).toBeInTheDocument();
    expect(starts).toEqual([]);
    await user.click(screen.getByRole("button", START));
    await waitFor(() => expect(starts).toEqual([{ window: "120m" }]));
  });

  it("previews the default window, then the window the user picks", async () => {
    const windows: unknown[] = [];
    installFetchStub({
      [PREVIEW_ROUTE]: (body) => {
        windows.push(body);
        return previewOf({});
      },
    });
    render({ state: "none" });

    await waitFor(() => expect(windows).toEqual([{ window: "6m" }]));
    expect(
      await screen.findByText("About 1,234 messages in this period."),
    ).toBeInTheDocument();

    await pickOption(
      user,
      screen.getByRole("combobox", { name: en["backfill.windowLabel"] }),
      "1 year",
    );
    await waitFor(() =>
      expect(windows).toEqual([{ window: "6m" }, { window: "12m" }]),
    );
  });

  // Changing the window must not leave the old window's estimate on screen —
  // and while the new one is being counted the scope says so, rather than
  // standing empty behind a start nobody can press.
  it("clears the previous window's estimate and says it is counting the new one", async () => {
    // A box, not a bare `let`: TS's control-flow narrowing otherwise loses
    // the function type across the callback boundary that assigns it.
    const deferred: { resolve: ((r: Response) => void) | null } = {
      resolve: null,
    };
    installFetchStub({
      [PREVIEW_ROUTE]: (body) => {
        if ((body as { window: string }).window === "12m") {
          return new Promise((resolve) => {
            deferred.resolve = resolve;
          });
        }
        return previewOf({ estimated_messages: 100 });
      },
    });
    render({ state: "none" });

    await screen.findByText("About 100 messages in this period.");

    await pickOption(
      user,
      screen.getByRole("combobox", { name: en["backfill.windowLabel"] }),
      "1 year",
    );

    // The steady pending state for the new window: no estimate for ANY
    // window is on screen — not the old one, and not a "new" one, since none
    // has arrived yet — while the request for it is still in flight.
    expect(
      screen.queryByText(/messages in this period\./),
    ).not.toBeInTheDocument();
    expect(screen.getByText(en["ob.backread.estimating"])).toBeInTheDocument();

    deferred.resolve?.(previewOf({ estimated_messages: 900 }));
    expect(
      await screen.findByText("About 900 messages in this period."),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(/Counting messages in this period/),
    ).not.toBeInTheDocument();
  });

  // The count is a description of the window, not the consent to it: the
  // reader picked the window, and holding the verb shut until a number lands
  // reads as a broken button on exactly the mailbox slow enough to need one.
  it("starts on the picked window while its count is still running", async () => {
    const starts: unknown[] = [];
    installFetchStub({
      // Never settles: the whole case is what the reader can do meanwhile.
      [PREVIEW_ROUTE]: () => new Promise<Response>(() => {}),
      [START_ROUTE]: (body) => {
        starts.push(body);
        return jsonResponse({ state: "queued" }, 202);
      },
      [STATUS_ROUTE]: () => jsonResponse({ state: "queued" }),
    });
    render({ state: "none" });

    expect(
      await screen.findByText(en["ob.backread.estimating"]),
    ).toBeInTheDocument();

    await pickOption(
      user,
      screen.getByRole("combobox", { name: en["backfill.windowLabel"] }),
      "3 months",
    );
    const start = screen.getByRole("button", START);
    expect(start).toBeEnabled();
    await user.click(start);

    await waitFor(() => expect(starts).toEqual([{ window: "3m" }]));
  });

  it("qualifies an estimate the server only guessed at", async () => {
    installFetchStub({
      [PREVIEW_ROUTE]: () => previewOf({ estimate_quality: "heuristic" }),
    });
    render({ state: "none" });

    expect(
      await screen.findByText(en["ob.backread.estimateHeuristic"]),
    ).toBeInTheDocument();
  });

  it("leaves a counted estimate unqualified", async () => {
    installFetchStub({
      [PREVIEW_ROUTE]: () => previewOf({ estimate_quality: "observed" }),
    });
    render({ state: "none" });

    await screen.findByText("About 1,234 messages in this period.");
    expect(screen.queryByText(/not counted yet/)).not.toBeInTheDocument();
  });

  it("reads the cost as USD minor units, never as euros", async () => {
    installFetchStub({
      [PREVIEW_ROUTE]: () =>
        previewOf({ estimated_cost_minor: 250, currency: "USD" }),
    });
    render({ state: "none" });

    // 250 minor units is 2.50 of the major unit; the symbol is the locale's
    // business, so only the amount is pinned here.
    expect(
      await screen.findByText(/About\s+\S*2\.50 in model calls\./),
    ).toBeInTheDocument();
    // 250 minor over 1,234 messages is about 2.03 per 1,000 emails.
    expect(
      screen.getByText(/AI cost per 1,000 emails: about\s+\S*2\.03\./),
    ).toBeInTheDocument();
    expect(screen.queryByText(/EUR|€/)).not.toBeInTheDocument();
  });

  it("states a rate under one cent, and none for a total rounded to zero", async () => {
    installFetchStub({
      [PREVIEW_ROUTE]: () =>
        previewOf({
          estimated_messages: 400000,
          estimated_cost_minor: 1,
          currency: "USD",
        }),
    });
    const first = render({ state: "none" });
    expect(
      await screen.findByText(/AI cost per 1,000 emails: under\s+\S*0\.01\./),
    ).toBeInTheDocument();
    first.unmount();

    installFetchStub({
      [PREVIEW_ROUTE]: () =>
        previewOf({ estimated_cost_minor: 0, currency: "USD" }),
    });
    render({ state: "none" });
    await screen.findByText(/About\s+\S*0\.00 in model calls\./);
    expect(screen.queryByText(/per 1,000 emails/)).not.toBeInTheDocument();
  });

  it("omits the cost line when the server priced nothing", async () => {
    installFetchStub({ [PREVIEW_ROUTE]: () => previewOf({}) });
    render({ state: "none" });

    await screen.findByText("About 1,234 messages in this period.");
    expect(screen.queryByText(/in model calls/)).not.toBeInTheDocument();
    expect(screen.queryByText(/per 1,000 emails/)).not.toBeInTheDocument();
  });

  it("states a failed estimate and still lets the read start", async () => {
    const starts: unknown[] = [];
    installFetchStub({
      [PREVIEW_ROUTE]: () =>
        Response.json(
          { code: "provider_unreachable", detail: "The mailbox went quiet." },
          {
            status: 502,
            headers: { "Content-Type": "application/problem+json" },
          },
        ),
      [START_ROUTE]: (body) => {
        starts.push(body);
        return jsonResponse({ state: "queued" }, 202);
      },
      [STATUS_ROUTE]: () => jsonResponse({ state: "queued" }),
    });
    render({ state: "none" });

    expect(
      await screen.findByText(/The period could not be estimated/),
    ).toBeInTheDocument();
    expect(screen.getByText(/The mailbox went quiet\./)).toBeInTheDocument();

    const start = screen.getByRole("button", START);
    expect(start).toBeEnabled();
    await user.click(start);
    await waitFor(() => expect(starts).toEqual([{ window: "6m" }]));
  });

  // A transport failure never reaches `throwProblem` (there is no server
  // body to wrap), so its raw `Error` message is not reader-safe — only a
  // `ProblemError`'s message is server-composed and safe to show verbatim.
  it("hides a raw transport failure behind a safe sentence", async () => {
    installFetchStub({
      [PREVIEW_ROUTE]: () => {
        throw new Error("ECONNRESET: socket hang up");
      },
    });
    render({ state: "none" });

    expect(
      await screen.findByText(
        "The period could not be estimated: An unexpected error occurred. Start anyway, or select another period.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/ECONNRESET/)).not.toBeInTheDocument();
  });
});

describe("starting the read", () => {
  it("posts the window the user chose", async () => {
    const starts: unknown[] = [];
    installFetchStub({
      [PREVIEW_ROUTE]: () => previewOf({}),
      [START_ROUTE]: (body) => {
        starts.push(body);
        return jsonResponse({ state: "queued" }, 202);
      },
      [STATUS_ROUTE]: () =>
        jsonResponse({ state: "running", counts: { messages_scanned: 3 } }),
    });
    render({ state: "none" });

    await screen.findByText("About 1,234 messages in this period.");
    await pickOption(
      user,
      screen.getByRole("combobox", { name: en["backfill.windowLabel"] }),
      "3 months",
    );
    await user.click(screen.getByRole("button", START));

    await waitFor(() => expect(starts).toEqual([{ window: "3m" }]));
    expect(
      await screen.findByRole("heading", { name: en["ob.backread.running"] }),
    ).toBeInTheDocument();
  });

  // A read that stopped is history, not a mailbox that can never be read: the
  // step used to end on the stopped run with only the exit, so a reader who
  // pressed stop had no way back to the pick.
  it("offers a stopped read again, on the window it already ran", async () => {
    const starts: unknown[] = [];
    installFetchStub({
      [PREVIEW_ROUTE]: () =>
        previewOf({ window: "12m", estimated_messages: 90 }),
      [START_ROUTE]: (body) => {
        starts.push(body);
        return jsonResponse({ state: "queued" }, 202);
      },
    });
    render({ state: "cancelled", window: "12m", counts: { captured: 4 } });

    await user.click(
      await screen.findByRole("button", { name: en["backfill.restart"] }),
    );
    expect(
      screen.getByRole("combobox", { name: en["backfill.windowLabel"] })
        .textContent,
    ).toContain("1 year");

    await screen.findByText("About 90 messages in this period.");
    await user.click(screen.getByRole("button", START));
    await waitFor(() => expect(starts).toEqual([{ window: "12m" }]));
  });

  it("says a start failed and never claims a running read", async () => {
    installFetchStub({
      [PREVIEW_ROUTE]: () => previewOf({}),
      [START_ROUTE]: () =>
        jsonResponse(
          { code: "backfill_running", detail: "A read is already running." },
          409,
        ),
    });
    render({ state: "none" });

    await screen.findByText("About 1,234 messages in this period.");
    await user.click(screen.getByRole("button", START));

    expect(
      await screen.findByText(/The mailbox history import did not start/),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("heading", { name: en["ob.backread.running"] }),
    ).not.toBeInTheDocument();
    // Still the setup view: the window pick is where the user was left.
    expect(
      screen.getByRole("combobox", { name: en["backfill.windowLabel"] }),
    ).toHaveTextContent("6 months");
  });

  it("shows a read that is already running without starting a second one", async () => {
    const starts: unknown[] = [];
    installFetchStub({
      [START_ROUTE]: (body) => {
        starts.push(body);
        return jsonResponse({ state: "queued" }, 202);
      },
    });
    // The row the GET /connectors roster already embedded.
    render({
      state: "running",
      window: "6m",
      estimated_messages: 400,
      counts: { messages_scanned: 120 },
    });

    expect(
      await screen.findByRole("heading", { name: en["ob.backread.running"] }),
    ).toBeInTheDocument();
    expect(starts).toEqual([]);
    expect(screen.queryByRole("button", START)).not.toBeInTheDocument();
  });
});

describe("progress", () => {
  it("states the fraction when the server gave a denominator", async () => {
    installFetchStub({});
    render({
      state: "running",
      estimated_messages: 400,
      counts: { messages_scanned: 120 },
    });

    expect(
      await screen.findByText("120 of about 400 messages"),
    ).toBeInTheDocument();
  });

  it("counts openly, with no percentage, when there is no denominator", async () => {
    installFetchStub({});
    render({
      state: "running",
      counts: { messages_scanned: 120 },
    });

    expect(await screen.findByText("120 messages so far")).toBeInTheDocument();
    expect(screen.queryByText(/of about/)).not.toBeInTheDocument();
    expect(screen.queryByText(/%/)).not.toBeInTheDocument();
    // No bar either: a bar with no end is a bar that lies about one.
    expect(screen.queryByRole("meter")).toBeNull();
  });
});

describe("the tallies", () => {
  it("omits a count the wire never sent instead of printing a zero", async () => {
    installFetchStub({});
    render({
      state: "running",
      counts: { messages_scanned: 10, captured: 4 },
    });

    expect(
      await screen.findByText(en["ob.backread.tallyMessages"]),
    ).toBeInTheDocument();
    expect(screen.getByText("kept")).toBeInTheDocument();
    expect(screen.queryByText("ignored")).not.toBeInTheDocument();
    expect(
      screen.queryByText(en["ob.backread.tallyContacts"]),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByText(en["ob.backread.tallyCompanies"]),
    ).not.toBeInTheDocument();
    // The absent counts are absent, not zero.
    expect(screen.queryByText("0")).not.toBeInTheDocument();
  });

  it("never reports a deals tally, which the wire does not carry", async () => {
    installFetchStub({});
    render({
      state: "done",
      counts: {
        messages_scanned: 600,
        captured: 512,
        skipped: 88,
        contacts_created: 90,
        companies_created: 20,
      },
    });

    await screen.findByRole("heading", { name: en["ob.backread.doneHeading"] });
    expect(screen.queryByText(/deal/i)).not.toBeInTheDocument();
  });
});

describe("polling", () => {
  // A poll that outlives its run is invisible until it shows up as someone's
  // flat battery, so each terminal state is pinned separately.
  const terminals: BackfillStatus["state"][] = ["done", "error", "cancelled"];
  for (const state of terminals) {
    it(`stops polling once the run reaches "${state}"`, async () => {
      vi.useFakeTimers();
      let reads = 0;
      installFetchStub({
        [STATUS_ROUTE]: () => {
          reads += 1;
          return jsonResponse({ state, counts: { messages_scanned: 42 } });
        },
      });
      render({ state: "running", counts: { messages_scanned: 1 } });

      // One poll carries the run to its terminal state...
      await act(async () => {
        await vi.advanceTimersByTimeAsync(3000);
      });
      expect(reads).toBe(1);

      // ...and no further poll is scheduled after it.
      await act(async () => {
        await vi.advanceTimersByTimeAsync(30_000);
      });
      expect(reads).toBe(1);
    });
  }
});

describe("outcomes", () => {
  it("names the provider-side failure class in words, not as an identifier", async () => {
    installFetchStub({});
    render({ state: "error", last_error_class: "auth" });

    expect(
      await screen.findByText(
        /The mailbox history import stopped: The provider rejected the stored credentials\./,
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/\bauth\b/)).not.toBeInTheDocument();
  });

  it("degrades an unclassified failure to an honest generic", async () => {
    installFetchStub({});
    render({ state: "error" });

    expect(await screen.findByText(/unclassified reason/)).toBeInTheDocument();
  });

  it("states that a cancelled read wrote nothing", async () => {
    installFetchStub({});
    render({ state: "cancelled", counts: { messages_scanned: 40 } });

    expect(
      await screen.findByText(en["ob.backread.cancelled"]),
    ).toBeInTheDocument();
  });

  it("surfaces a refused stop instead of dropping it", async () => {
    installFetchStub({
      [CANCEL_ROUTE]: () =>
        jsonResponse(
          { code: "not_running", detail: "There is no read to stop." },
          409,
        ),
      [STATUS_ROUTE]: () =>
        jsonResponse({ state: "running", counts: { messages_scanned: 1 } }),
    });
    render({ state: "running", counts: { messages_scanned: 1 } });

    await user.click(screen.getByRole("button", { name: "Stop import" }));
    expect(
      await screen.findByText(
        "The import could not be stopped: There is no read to stop. It keeps running meanwhile. Retry.",
      ),
    ).toBeInTheDocument();
  });

  it("distinguishes a partial cancel from an untouched one", async () => {
    installFetchStub({});
    render({
      state: "cancelled",
      counts: { messages_scanned: 40, captured: 12 },
    });

    expect(
      await screen.findByText(en["ob.backread.cancelledPartial"]),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(en["ob.backread.cancelled"]),
    ).not.toBeInTheDocument();
  });

  it("says the status could not be read, and still offers the exit", async () => {
    installFetchStub({
      [STATUS_ROUTE]: () => jsonResponse({ code: "internal" }, 500),
    });
    const { onDone } = render(undefined);

    expect(
      await screen.findByText(/The import status is not available/),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Continue" }));
    expect(onDone).toHaveBeenCalledTimes(1);
  });
});

describe("leaving", () => {
  it("closes with the read still running", async () => {
    const cancels: unknown[] = [];
    installFetchStub({
      [CANCEL_ROUTE]: (body) => {
        cancels.push(body);
        return jsonResponse({ state: "cancelled" });
      },
      [STATUS_ROUTE]: () =>
        jsonResponse({ state: "running", counts: { messages_scanned: 5 } }),
    });
    const { onDone } = render({
      state: "running",
      counts: { messages_scanned: 5 },
    });

    await user.click(screen.getByRole("button", { name: "Continue" }));
    // Leaving the backread is not leaving the step: the read keeps running
    // and nothing is cancelled.
    expect(onDone).toHaveBeenCalledTimes(1);
    expect(cancels).toEqual([]);
  });

  it("keeps every exit shut while a decision about the mailbox is still being written", async () => {
    installFetchStub({
      [STATUS_ROUTE]: () =>
        jsonResponse({ state: "running", counts: { messages_scanned: 5 } }),
    });
    const { onDone } = render(
      { state: "running", counts: { messages_scanned: 5 } },
      true,
    );

    // The posture write needs this surface mounted to show a refusal; an
    // exit that pressed mid-write would leave it nowhere to land.
    const exit = await screen.findByRole("button", {
      name: "Continue",
    });
    expect(exit).toBeDisabled();
    await user.click(exit);
    expect(onDone).not.toHaveBeenCalled();
  });

  it("declines the history read without starting one", async () => {
    const starts: unknown[] = [];
    installFetchStub({
      [PREVIEW_ROUTE]: () => previewOf({}),
      [START_ROUTE]: (body) => {
        starts.push(body);
        return jsonResponse({ state: "queued" }, 202);
      },
    });
    const { onDone } = render({ state: "none" });

    await screen.findByText("About 1,234 messages in this period.");
    await user.click(
      screen.getByRole("button", {
        name: en["ob.conv.connect.continueNoImport"],
      }),
    );

    expect(onDone).toHaveBeenCalledTimes(1);
    expect(starts).toEqual([]);
  });

  it("shows the read-only promise before the button that acts on it", async () => {
    installFetchStub({ [PREVIEW_ROUTE]: () => previewOf({}) });
    const { container } = render({ state: "none" });

    await screen.findByText("About 1,234 messages in this period.");
    const note = screen.getByText(en["ob.backread.note"]);
    const start = screen.getByRole("button", START);
    expect(
      note.compareDocumentPosition(start) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(container).toContainElement(note);
  });
});
