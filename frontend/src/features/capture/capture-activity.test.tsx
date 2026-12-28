// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { heldThreadList } from "../../testing/heldthreads.fixtures";
import "@testing-library/jest-dom/vitest";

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
import { afterEach, describe, expect, it, vi } from "vitest";
import { formatDateTime } from "../../format/format";
import { browserZone } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { ShellWindows } from "../../testing/shellwindows";
import { CaptureActivityTab } from "./capture-activity";
import "../../testing/shellwindows.preload";

// What this surface must never do is state a fact it does not have. Every test
// here is about that: an absent subject is not the same as a subject the
// installation chose not to keep, and a funnel of zeros is not an absent one.

const ROW = {
  id: "01930000-0000-7000-8000-00000000c001",
  connector: "gmail",
  outcome: "internal",
  // The bucket the server counts this row under, and what the screen filters
  // on. Equal to `outcome` for every message whose sender raised no question;
  // the two differ only where a verdict has since settled one, which is what
  // the cases about the fold say for themselves.
  outcome_now: "internal",
  reason: "internal_only",
  activity_id: null,
  resolution: null,
  counterparty: null,
  subject: null,
  occurred_at: "2026-08-15T09:12:00Z",
};

function windowBody(over: Record<string, unknown> = {}) {
  return {
    funnel: { captured: 12, internal: 3, suppressed: 0, deferred: 5, fault: 0 },
    data: [ROW],
    page: { next_cursor: null },
    payload_capture_enabled: false,
    window_hours: 24,
    ...over,
  };
}

// The message a trace's citation opens, in the shape the presentation read
// answers with.
function presentationBody() {
  return {
    id: "01930000-0000-7000-8000-00000000d001",
    lifecycle: "delivered",
    occurred_at: "2026-08-15T09:12:00Z",
    summary: {
      activity_id: "01930000-0000-7000-8000-00000000d001",
      occurred_at: "2026-08-15T09:12:00Z",
      version: 1,
      subject: "Re: the pilot",
      preview: "they wrote",
      display_status: "team",
      move: "none",
      attachment_count: 0,
    },
    body: "they wrote",
    thread_key: null,
    from: [],
    to: [],
    cc: [],
    bcc: [],
    bcc_withheld: false,
    attachments: [],
    links: [],
    thread: { members: [], next_cursor: null },
    access: {
      content_state: "available",
      display_status: "team",
      audience: "workspace",
      can_change: false,
      change_mode: "none",
    },
    can_reply: false,
    can_forward: true,
    can_relink: false,
    version: 1,
  };
}

// The ladder the drawer reads. Two rungs the client knows and ONE it does not,
// because the surface's whole evolution claim is that a stage added by a newer
// server still renders rather than vanishing.
function ladderBody(over: Record<string, unknown> = {}) {
  return {
    activity_id: null,
    connector: "gmail",
    payload_capture_enabled: false,
    retention_hours: 24,
    stages: [
      {
        stage: "internal_drop",
        order: 40,
        subject_kind: "message",
        status: "skipped",
        reason: "internal_only",
      },
      {
        stage: "attention_label",
        order: 100,
        subject_kind: "message",
        status: "skipped",
        reason: "transport_not_read",
      },
      {
        stage: "a_stage_from_the_future",
        order: 130,
        subject_kind: "message",
        status: "done",
        label: "Sentiment scoring",
        reason: "invented_reason",
        reason_text: "the sentiment pass read it",
      },
    ],
    ...over,
  };
}

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

// A per-file harness, per house convention (jobhealth.test.tsx's shape): the
// routes this surface can call, and nothing else.
// `allow` rather than a role name: the fixture does not infer grants from
// roles, deliberately — a screen must gate on the grant the server actually
// sent, not on a role a test asserted.
function renderTab(
  body: Record<string, unknown>,
  allow: GrantSpec = {},
  exclusions: readonly Record<string, unknown>[] = [],
) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const url = new URL(
        request ? request.url : String(input),
        "https://test.local",
      );
      const method = request?.method ?? init?.method ?? "GET";
      const key = `${method} ${url.pathname.replace(/^\/v1/, "")}`;
      if (key === "GET /me") return jsonResponse(meFixture({ allow }));
      if (key === "GET /capture/activity") return jsonResponse(body);
      // The block list is composed on this page now, so the harness owes it a
      // route: without one it renders against `{}` and takes the whole card
      // down with it, which is what every test in this file saw first.
      if (key === "GET /capture/exclusions") {
        return jsonResponse({ data: exclusions });
      }
      // The held threads and senders cards share the page, quiet when empty.
      if (key === "GET /capture/held-threads") {
        return jsonResponse(heldThreadList());
      }
      if (
        key === "GET /capture/senders" ||
        key === "GET /capture/contacts-awaiting-decision"
      ) {
        return jsonResponse({ data: [] });
      }
      if (key === "GET /capture/unrouted-mail") {
        return jsonResponse({ messages: 0, data: [] });
      }
      if (key === "GET /capture/activity/workspace") {
        return jsonResponse(windowBody({ data: [], funnel: {} }));
      }
      if (key === "GET /channel-providers") {
        return jsonResponse({
          data: [
            {
              provider: "gmail",
              label: "Gmail",
              credential_model: "per_member",
              supplies_transport: true,
            },
          ],
        });
      }
      if (key.startsWith("GET /capture/traces/")) {
        return jsonResponse(ladderBody());
      }
      // The message a trace's citation opens. Answered here rather than left
      // to the catch-all below, because `{}` is not an EmailPresentation and
      // the drawer would throw on a shape the server never sends.
      if (key.includes("/email-presentation")) {
        return jsonResponse(presentationBody());
      }
      return jsonResponse({});
    }),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const ui: ReactNode = (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ShellWindows>
          <CaptureActivityTab />
        </ShellWindows>
      </LocaleProvider>
    </QueryClientProvider>
  );
  return rtlRender(ui);
}

// The per-message log, found by the name a screen reader hears. `find`: the
// table is drawn by the window query every caller has just started.
async function messagesTable(): Promise<HTMLElement> {
  return screen.findByRole("table", { name: "Messages" });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("capture activity", () => {
  it("counts every outcome, including the ones that are zero", async () => {
    renderTab(windowBody());
    // Zero is a reading: "nothing was dropped as internal today" is exactly
    // what somebody opens this page to confirm, so the slot must be drawn.
    expect(await screen.findByText("12")).toBeInTheDocument();
    expect(screen.getAllByText("0").length).toBeGreaterThan(0);
  });

  it("draws the funnel as a compact strip", async () => {
    renderTab(windowBody());
    const funnel = await screen.findByTestId("capture-activity-funnel");
    expect(funnel.closest("[data-density]")).toHaveAttribute(
      "data-density",
      "compact",
    );
  });

  it("says once that the installation stores no sender, not once per row", async () => {
    // The old spelling put "content not stored" on every row, which reads as a
    // fact about THAT message — as though this one arrived without a sender.
    // It is the deployment having stored an address for none of them, so it is
    // said once, above the rows, about the installation.
    renderTab(windowBody({ data: [ROW, { ...ROW, id: "row-2" }] }));
    await messagesTable();
    const note = await screen.findAllByText(/does not record message senders/i);
    expect(note).toHaveLength(1);
  });

  it("distinguishes an absent payload from a posture that stores none", async () => {
    // Payload capture is ON and this row still carries nothing — an erased
    // subject. That absence IS about this message, so the row says so, and the
    // installation-wide note must not appear to blame the operator's posture
    // for a deletion somebody requested.
    renderTab(windowBody({ payload_capture_enabled: true }));
    await messagesTable();
    expect(await screen.findByText(/no sender recorded/i)).toBeInTheDocument();
    expect(
      screen.queryByText(/does not record message senders/i),
    ).not.toBeInTheDocument();
  });

  it("explains a reason that changes what the outcome means", async () => {
    renderTab(
      windowBody({
        data: [
          {
            ...ROW,
            outcome: "deferred",
            outcome_now: "deferred",
            reason: "deferral_capped",
          },
        ],
      }),
    );
    // "Awaiting classification" alone would tell the reader to wait for an answer
    // that is never coming.
    expect(await screen.findByText(/no result is coming/i)).toBeInTheDocument();
  });

  it("says where the numbers start, so the funnel is not read as everything", async () => {
    renderTab(windowBody());
    expect(
      await screen.findByText(/a connector filtered itself/i),
    ).toBeInTheDocument();
  });

  it("hides the shared-channel toggle from a seat without the grant", async () => {
    renderTab(windowBody());
    await screen.findByText("Outcomes");
    expect(screen.queryByText(/shared channels/i)).not.toBeInTheDocument();
  });

  it("offers the shared-channel toggle to a seat that holds capture_trace", async () => {
    renderTab(windowBody(), { capture_trace: ["read"] });
    expect(await screen.findByText(/shared channels/i)).toBeInTheDocument();
  });

  it("renders a suppression reason as a sentence, never as a raw key", async () => {
    // The catalog falls back to the KEY when one is missing, so a missing entry
    // is invisible until somebody sees a row. This one shipped that way.
    renderTab(
      windowBody({
        data: [
          {
            ...ROW,
            outcome: "suppressed",
            outcome_now: "suppressed",
            reason: "transactional_infra",
          },
        ],
      }),
    );
    expect(await screen.findByText(/mail infrastructure/i)).toBeInTheDocument();
    expect(screen.queryByText(/captureActivity\./)).not.toBeInTheDocument();
  });

  it("renders nothing for a reason it does not know", async () => {
    // A row written by a newer binary. Rendering the key would show a member an
    // identifier; the honest answer is that this screen does not know.
    renderTab(
      windowBody({
        data: [
          {
            ...ROW,
            outcome: "captured",
            outcome_now: "captured",
            reason: "teleported",
          },
        ],
      }),
    );
    await messagesTable();
    expect(screen.queryByText(/teleported/)).not.toBeInTheDocument();
  });

  it("does not say a capped deferral is waiting for a verdict", async () => {
    // The outcome and its own explanation must not argue: nothing is queued and
    // no verdict is coming, so "Awaiting classification" above "no verdict is
    // coming" is the screen contradicting itself.
    renderTab(
      windowBody({
        data: [
          {
            ...ROW,
            outcome: "deferred",
            outcome_now: "deferred",
            reason: "deferral_capped",
          },
        ],
      }),
    );
    const row = within(await messagesTable());
    expect(row.getByText(/not queued/i)).toBeInTheDocument();
    expect(row.queryByText(/awaiting sender check/i)).not.toBeInTheDocument();
  });

  it("keeps the deferred bucket's tense, because the count is only the waiting", async () => {
    // The bucket used to be one number over both the settled and the
    // still-waiting, so a tense in its label was a claim it could not support
    // and it read "Sent for check" instead. The server now counts a judged
    // sender's message under the answer, so `deferred` IS the waiting — and the
    // label a human opens this page for is the one it could not say before.
    renderTab(
      windowBody({
        funnel: {
          captured: 1,
          internal: 0,
          suppressed: 0,
          deferred: 1,
          fault: 0,
        },
        data: [
          {
            ...ROW,
            outcome: "deferred",
            // Judged real: the pipeline deferred it, the verdict settled it,
            // and the server counts it under `captured` rather than leaving it
            // in a bucket labelled as waiting.
            outcome_now: "captured",
            reason: null,
            resolution: {
              status: "real",
              kind: "contact",
              resolved_at: "2026-08-15T09:13:00Z",
            },
          },
        ],
      }),
    );
    const funnel = within(await screen.findByTestId("capture-activity-funnel"));
    // The tile carries the bucket's short NAME; the full sentence still feeds
    // the filter line and the row chip, where it is read one at a time.
    expect(
      funnel.getByText(en["captureActivity.funnel.deferred"]),
    ).toBeInTheDocument();
    expect(
      funnel.queryByText(/sent for a sender check/i),
    ).not.toBeInTheDocument();
  });

  it("says when the sender pass runs while messages are waiting on it", async () => {
    // The complaint this answers: a freshly connected mailbox shows every
    // message waiting, and nothing on the screen says when that changes — so
    // the only readings available are "broken" and "slow", and the pipeline is
    // neither. The cadence comes off the wire, from the job's own declaration,
    // rather than being written down beside the screen where it would drift
    // from the clock the worker actually keeps.
    renderTab(
      windowBody({
        funnel: {
          captured: 0,
          internal: 0,
          suppressed: 0,
          deferred: 3,
          fault: 0,
        },
        sender_verdict: {
          every_seconds: 3600,
          running: false,
          queued: false,
          next_pass_at: "2026-08-15T22:21:00Z",
        },
      }),
    );
    const note = await screen.findByTestId("verdict-pass-senders");
    expect(note).toHaveTextContent(/every 60 minutes/i);
    // The TIME itself, not only the label around it: a note that dropped the
    // timestamp, or printed a raw ISO string, would satisfy "next pass" and
    // tell the reader nothing.
    //
    // Computed through the same formatter rather than written out, because a
    // literal would be a claim about the runner's zone — the reader's own is
    // what the component renders in, and a test that pinned one would pass in
    // CI and fail on a laptop east of UTC.
    expect(note).toHaveTextContent(
      formatDateTime("2026-08-15T22:21:00Z", "en", browserZone()),
    );
  });

  it("says a pass is running rather than naming a time it is already past", async () => {
    renderTab(
      windowBody({
        funnel: {
          captured: 0,
          internal: 0,
          suppressed: 0,
          deferred: 3,
          fault: 0,
        },
        sender_verdict: {
          every_seconds: 3600,
          running: true,
          queued: false,
          next_pass_at: "2026-08-15T22:21:00Z",
        },
      }),
    );
    const note = await screen.findByTestId("verdict-pass-senders");
    expect(note).toHaveTextContent(/a check is running now/i);
    expect(note).not.toHaveTextContent(/next check/i);
  });

  it("says a pass is due rather than naming a moment that has gone", async () => {
    // A run River has made runnable carries a scheduled_at in the PAST, so the
    // honest answer is that it is due — not a time, and not "running", which
    // would claim a worker has it. It is also what tells a slow installation
    // from a stopped one: work sitting queued is a worker that is not running.
    renderTab(
      windowBody({
        funnel: {
          captured: 0,
          internal: 0,
          suppressed: 0,
          deferred: 3,
          fault: 0,
        },
        sender_verdict: {
          every_seconds: 3600,
          running: false,
          queued: true,
          next_pass_at: null,
        },
      }),
    );
    const note = await screen.findByTestId("verdict-pass-senders");
    expect(note).toHaveTextContent(/due and waiting/i);
    expect(note).not.toHaveTextContent(/next check/i);
  });

  it("prints the cadence alone when the next moment is not knowable", async () => {
    // A deployment that has never run this pass has no row to schedule from and
    // no last run to project off, so there is no next moment to name — but how
    // often it runs is still known, and it is the half the reader is asking for.
    // Dropping the whole note here would make a fresh install the one place that
    // says nothing about the wait it is longest in.
    renderTab(
      windowBody({
        funnel: {
          captured: 0,
          internal: 0,
          suppressed: 0,
          deferred: 3,
          fault: 0,
        },
        sender_verdict: {
          every_seconds: 3600,
          running: false,
          queued: false,
          next_pass_at: null,
        },
      }),
    );
    const note = await screen.findByTestId("verdict-pass-senders");
    expect(note).toHaveTextContent(/every 60 minutes/i);
    expect(note).not.toHaveTextContent(/next check/i);
    expect(note).not.toHaveTextContent(/running now/i);
    expect(note).not.toHaveTextContent(/due and waiting/i);
  });

  it("says nothing about a pass when nothing is waiting on it", async () => {
    // The note is the exception, not the furniture. A cadence over a window
    // with nothing outstanding is a line a reader learns to skip, and the day
    // it matters they skip it then too.
    renderTab(
      windowBody({
        funnel: {
          captured: 4,
          internal: 0,
          suppressed: 0,
          deferred: 0,
          fault: 0,
        },
        sender_verdict: {
          every_seconds: 3600,
          running: false,
          queued: false,
          next_pass_at: "2026-08-15T22:21:00Z",
        },
      }),
    );
    await screen.findByTestId("capture-activity-funnel");
    expect(
      screen.queryByTestId("verdict-pass-senders"),
    ).not.toBeInTheDocument();
  });

  it("says nothing about a pass this deployment cannot time", async () => {
    // A server too old to send the clock, or one that composed no queue to ask.
    // Silence is the honest answer; an invented time is worse than none.
    renderTab(
      windowBody({
        funnel: {
          captured: 0,
          internal: 0,
          suppressed: 0,
          deferred: 3,
          fault: 0,
        },
      }),
    );
    await screen.findByTestId("capture-activity-funnel");
    expect(
      screen.queryByTestId("verdict-pass-senders"),
    ).not.toBeInTheDocument();
  });

  it("filters on the bucket the counters use, not on what was recorded", async () => {
    // The filter label reads "Showing N of M <outcome>", with N from the rows
    // and M from the tiles. Counting the two different ways is what put
    // "Showing 49 of 49 Waiting on a verdict" over forty-nine rows each
    // reading "judged noise".
    const user = userEvent.setup();
    renderTab(
      windowBody({
        funnel: {
          captured: 0,
          internal: 0,
          suppressed: 1,
          deferred: 0,
          fault: 0,
        },
        data: [
          {
            ...ROW,
            outcome: "deferred",
            outcome_now: "suppressed",
            reason: null,
            resolution: {
              status: "noise",
              kind: "newsletter",
              resolved_at: "2026-08-15T09:13:00Z",
            },
          },
        ],
      }),
    );
    await messagesTable();
    await user.click(screen.getByRole("button", { name: /^no contact/i }));
    expect(
      await screen.findByText(/showing 1 of 1 no contact created/i),
    ).toBeInTheDocument();
    // The tile and the rows name the bucket in the same words. The pressed tile
    // and the badge it filters to read as one thing.
    const funnel = within(screen.getByTestId("capture-activity-funnel"));
    expect(
      funnel.getByText(en["captureActivity.outcome.suppressed"]),
    ).toBeInTheDocument();
  });

  it("does not say a settled deferral is still waiting for its verdict", async () => {
    // The same contradiction as the capped case, from the other direction: the
    // ledger has answered, the answer is on the row, and the outcome beside it
    // must not still be asking the question.
    renderTab(
      windowBody({
        data: [
          {
            ...ROW,
            outcome: "deferred",
            outcome_now: "deferred",
            reason: null,
            resolution: {
              status: "real",
              kind: "contact",
              resolved_at: "2026-08-15T09:13:00Z",
            },
          },
        ],
      }),
    );
    const row = within(await messagesTable());
    expect(row.getByText(/sent for a sender check/i)).toBeInTheDocument();
    expect(row.getByText(/judged a real person/i)).toBeInTheDocument();
    expect(row.queryByText(/awaiting sender check/i)).not.toBeInTheDocument();
  });

  it("still says a deferral with no answer yet is waiting", async () => {
    // The control for the test above: the label is settled-vs-waiting, not
    // "deferrals never say waiting".
    renderTab(
      windowBody({
        data: [
          {
            ...ROW,
            outcome: "deferred",
            outcome_now: "deferred",
            reason: null,
            resolution: { status: "pending", kind: null, resolved_at: null },
          },
        ],
      }),
    );
    const row = within(await messagesTable());
    // And it names WHICH verdict. Two run on this pipeline, ten minutes and an
    // hour apart, and "waiting on a verdict" named neither.
    expect(row.getByText(/awaiting sender check/i)).toBeInTheDocument();
  });

  // What a rep meets on this page, in order: the block list they came for, the
  // counters, then the per-message log the counters filter.
  it("puts the block list and the counters ahead of the per-message log", async () => {
    renderTab(windowBody());
    const counters = (await screen.findByText("Outcomes")).closest(
      ".settingrow",
    );
    expect(counters).not.toBeNull();
    if (counters instanceof HTMLElement) {
      expect(
        within(counters).getByTestId("capture-activity-funnel"),
      ).toBeInTheDocument();
      expect(
        within(counters).getByText(/a connector filtered itself/i),
      ).toBeInTheDocument();
    }
    // The block list a rep reaches for sits on this page.
    expect(
      await screen.findByText(en["captureExclusions.title"]),
    ).toBeInTheDocument();
    const log = await messagesTable();
    const position = counters?.compareDocumentPosition(log) ?? 0;
    expect(position & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  // The settings page already carries "Capture activity" as its title.
  it("names its panel for the window rather than repeating the page title", async () => {
    renderTab(windowBody());
    expect(
      await screen.findByRole("heading", {
        name: en["captureActivity.windowTitle"],
      }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("heading", { name: en["captureActivity.title"] }),
    ).toBeNull();
  });

  it("reports an empty window as empty rather than as a failure", async () => {
    renderTab(windowBody({ data: [], funnel: {} }));
    expect(
      await screen.findByText(/no capture activity in the last 24 hours/i),
    ).toBeInTheDocument();
  });
});

describe("the pipeline drill-down", () => {
  it("resolves a transport id to its name", async () => {
    // The contract forbids storing a label — two deploys would disagree about
    // the same transport — so the screen resolves it. Before this it printed
    // `ext:dispact-connector:dispact` at a member.
    renderTab(windowBody());
    expect(await screen.findByText("Gmail")).toBeInTheDocument();
    expect(screen.queryByText("gmail")).not.toBeInTheDocument();
  });

  it("says both numbers when a counter is used as a filter", async () => {
    // The counters count the WINDOW; the filter narrows what is LOADED. A bare
    // count under a counter reading 3 would look like the counter was wrong.
    const user = userEvent.setup();
    renderTab(windowBody());
    await messagesTable();
    await user.click(screen.getByRole("button", { name: /^internal/i }));
    expect(await screen.findByText(/showing 1 of 3/i)).toBeInTheDocument();
  });

  it("filters the rows to the outcome that was clicked", async () => {
    const user = userEvent.setup();
    renderTab(
      windowBody({
        data: [
          ROW,
          {
            ...ROW,
            id: "01930000-0000-7000-8000-00000000c002",
            outcome: "captured",
            outcome_now: "captured",
            reason: null,
          },
        ],
      }),
    );
    await messagesTable();
    await user.click(screen.getByRole("button", { name: /^captured/i }));
    const list = within(await messagesTable());
    expect(list.getByText("Captured")).toBeInTheDocument();
    expect(
      list.queryByText(en["captureActivity.outcome.internal"]),
    ).not.toBeInTheDocument();
  });

  // Every row's chevron would read alike, so each names its sender and time.
  it("names each row's trace verb by the message it opens", async () => {
    renderTab(
      windowBody({
        payload_capture_enabled: true,
        data: [{ ...ROW, counterparty: "anna@kunde.example" }],
      }),
    );
    await messagesTable();
    expect(
      screen.getByRole("button", {
        name: /every processing step for the message from anna@kunde\.example at \S/i,
      }),
    ).toBeInTheDocument();
  });

  it("opens one message's whole path from its row", async () => {
    const user = userEvent.setup();
    renderTab(windowBody());
    await messagesTable();
    await user.click(
      screen.getByRole("button", {
        name: /every processing step for the message at/i,
      }),
    );
    expect(
      await screen.findByText(/how this message was handled/i),
    ).toBeInTheDocument();
    // The rung that motivated the whole surface: a step that DECLINED, saying
    // why, where before there was nothing at all.
    expect(
      await screen.findByText(/does not read messages that arrived this way/i),
    ).toBeInTheDocument();
  });

  it("renders a stage this build has never heard of", async () => {
    // The evolution seam. A newer server adds a step; this client has no
    // catalog entry for it and must still show it, from the server's own words
    // — because a stage that vanished would be exactly the silence this
    // surface exists to end.
    const user = userEvent.setup();
    renderTab(windowBody());
    await messagesTable();
    await user.click(
      screen.getByRole("button", {
        name: /every processing step for the message at/i,
      }),
    );
    expect(await screen.findByText("Sentiment scoring")).toBeInTheDocument();
    expect(screen.getByText(/the sentiment pass read it/i)).toBeInTheDocument();
    // And never the raw key, which is how a missing entry shipped here once.
    expect(screen.queryByText(/pipeline\./)).not.toBeInTheDocument();
  });

  it("says once that no step stored content, rather than per step", async () => {
    const user = userEvent.setup();
    renderTab(windowBody());
    await messagesTable();
    await user.click(
      screen.getByRole("button", {
        name: /every processing step for the message at/i,
      }),
    );
    expect(
      await screen.findByText(/payload capture is turned off/i),
    ).toBeInTheDocument();
  });

  // A trace is read to reconcile what the pipeline did against a message the
  // reader remembers sending. Naming that message, and opening it, is what
  // turns the ladder from a diagnostic into an answer.
  it("names the traced message and opens it", async () => {
    const user = userEvent.setup();
    renderTab(
      windowBody({
        payload_capture_enabled: true,
        data: [
          {
            ...ROW,
            outcome: "captured",
            outcome_now: "captured",
            reason: null,
            activity_id: "01930000-0000-7000-8000-00000000d001",
            counterparty: "dana@acme.test",
            subject: "Re: the pilot",
          },
        ],
      }),
    );
    await messagesTable();
    await user.click(
      screen.getByRole("button", {
        name: /every processing step for the message from dana@acme\.test at \S/i,
      }),
    );

    await user.click(
      await screen.findByRole("button", { name: /Re: the pilot/ }),
    );

    // The trace drawer gives way rather than stacking: two right-anchored
    // sheets at once are two focus traps and two Escape handlers over one
    // another, so the reader moves from the trace to the message.
    await waitFor(() =>
      expect(screen.queryByText("Sentiment scoring")).not.toBeInTheDocument(),
    );
    expect(
      await screen.findByRole("dialog", { name: "Re: the pilot" }),
    ).toBeTruthy();
  });

  // `activity_id` is the server's gate — set only where a timeline row exists
  // AND this caller may read it. An entry whose message is out of their scope
  // names itself and offers nothing to press, rather than handing back a
  // control that would prove the row exists.
  it("names a traced message it cannot open, without offering to", async () => {
    const user = userEvent.setup();
    renderTab(
      windowBody({
        payload_capture_enabled: true,
        data: [
          {
            ...ROW,
            outcome: "captured",
            outcome_now: "captured",
            reason: null,
            activity_id: null,
            counterparty: "dana@acme.test",
            subject: "Re: the pilot",
          },
        ],
      }),
    );
    await messagesTable();
    await user.click(
      screen.getByRole("button", {
        name: /every processing step for the message from dana@acme\.test at \S/i,
      }),
    );

    // The ladder is open, so the absence below is the gate rather than a
    // drawer that never rendered.
    await screen.findByText("Sentiment scoring");
    expect(
      screen.queryByRole("button", { name: /Re: the pilot/ }),
    ).not.toBeInTheDocument();
  });
});
