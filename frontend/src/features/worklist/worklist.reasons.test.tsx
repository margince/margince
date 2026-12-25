// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { echoView } from "../../testing/worklist.testkit";
import { WorklistScreen } from "./worklist";
import { rowDetail, rowTime } from "./worklist.row.testing";

// A row says why it matters, not only how long it has been true. An open deal
// rests on a lapsed contact, or nobody owns a task.
//
// These assert the drawn phrase rather than the wire field: a reason that
// reaches the client and has no sentence for it is silently omitted, so a test
// on the payload would pass over a row that says nothing.

type Worklist = components["schemas"]["Worklist"];
type WorklistItem = components["schemas"]["WorklistItem"];

function jsonResponse(body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "content-type": "application/json" },
  });
}

function day(queue: WorklistItem[]): Worklist {
  return {
    as_of: "2026-08-31T09:00:00Z",
    scope: "mine",
    scope_options: ["mine"],
    queue,
    summary: {
      urgent: 0,
      due: queue.length,
      lower_priority: 0,
      total: queue.length,
    },
    sources_unavailable: [],
    readings: {
      changed_since_brief: 0,
      revenue_at_risk_minor: null,
      buyer_replies: 0,
      prospecting: 0,
      review: 0,
      more_available: false,
    },
    reach: [],
    counts: [],
  };
}

function draw(queue: WorklistItem[]) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) =>
      jsonResponse(
        echoView(
          String(input instanceof Request ? input.url : input),
          day(queue),
        ),
      ),
    ),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          <WorklistScreen />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function decayRow(because: WorklistItem["because"]): WorklistItem {
  return {
    occurred_precision: "instant",
    id: "d1",
    source: "relationship_decay",
    category: "system",
    level: 3,
    consequence: "data_drifts",
    title: "Dana Weiss",
    because,
    actions: [],
  };
}

describe("a lapsed relationship says what it was worth", () => {
  it("says an open deal rests on the contact", async () => {
    draw([decayRow([{ kind: "expected_revenue" }])]);

    expect(await screen.findByText(/open deal depends on this/)).toBeTruthy();
  });

  // The row says one reason; the rest are its details'.
  it("says only the first reason on the row", async () => {
    draw([
      decayRow([
        { kind: "quiet_days", value: { kind: "days", days: 63 } },
        { kind: "expected_revenue" },
      ]),
    ]);

    await screen.findByText(/no activity for 63 days/);
    expect(rowDetail()).not.toContain(en["worklist.because.expected_revenue"]);
  });

  // The row that carries nothing says only how long. This is what makes the
  // line above mean something: if every decay row claimed a deal, the claim
  // would be decoration rather than a fact.
  it("claims no deal when none rests on the contact", async () => {
    draw([
      decayRow([{ kind: "quiet_days", value: { kind: "days", days: 63 } }]),
    ]);

    expect(await screen.findByText(/no activity for 63 days/)).toBeTruthy();
    expect(screen.queryByText(/open deal depends on this/)).toBeNull();
  });
});

describe("a task says who holds it", () => {
  it("says nobody owns the one nobody has taken", async () => {
    draw([
      {
        occurred_precision: "instant",
        id: "t1",
        source: "task",
        category: "tasks",
        level: 3,
        consequence: "task_slips",
        title: "Send the retrofit quote",
        because: [{ kind: "due_today" }, { kind: "unassigned" }],
        actions: [],
      },
    ]);

    expect(await screen.findByText(/\bno owner\b/)).toBeTruthy();
  });

  it("says nothing about ownership on a task somebody holds", async () => {
    draw([
      {
        occurred_precision: "instant",
        id: "t2",
        source: "task",
        category: "tasks",
        level: 3,
        consequence: "task_slips",
        title: "Send the retrofit quote",
        because: [{ kind: "due_today" }],
        actions: [],
      },
    ]);

    expect(await screen.findByText("Send the retrofit quote")).toBeTruthy();
    expect(screen.queryByText(/\bno owner\b/)).toBeNull();
  });
});

// The time beside the row names the moment, so the coarser "due today" would say
// one clock twice.
describe("a row says its deadline once", () => {
  function dueRow(overrides: Partial<WorklistItem> = {}): WorklistItem {
    return {
      occurred_precision: "instant",
      id: "t1",
      source: "task",
      category: "tasks",
      level: 2,
      consequence: "task_slips",
      title: "Send the retrofit quote",
      due_at: "2026-08-31T15:00:00Z",
      because: [{ kind: "due_today" }, { kind: "unassigned" }],
      actions: [],
      ...overrides,
    };
  }

  it("drops the due-today phrase where the moment is drawn", async () => {
    draw([dueRow()]);

    await screen.findByText(/no owner/);
    expect(rowTime()).toMatch(/due/i);

    expect(rowDetail()).not.toMatch(/due today/i);
  });

  // The other reasons on the row are untouched: this drops ONE duplicated
  // fact, not the line it sat in.
  it("keeps every other reason beside the moment", async () => {
    draw([dueRow()]);

    await screen.findByText(/no owner/);
    expect(rowDetail()).toMatch(/\bno owner\b/i);
  });

  it("drops the overdue phrase where the moment is drawn", async () => {
    draw([dueRow({ because: [{ kind: "overdue" }, { kind: "unassigned" }] })]);

    await screen.findByText(/no owner/);
    const because = rowDetail();
    expect(because).not.toMatch(/overdue/i);
    expect(because).toMatch(/\bno owner\b/i);
  });

  // MEETING_SOON has no non-duplicating case at all: it fires only where the
  // meeting carries a `due_at`, which is exactly when its own when line draws
  // "starts 14:12".
  it("drops the starting-shortly phrase where the moment is drawn", async () => {
    draw([
      dueRow({
        id: "m1",
        source: "meeting",
        category: "meetings",
        consequence: "meeting_unprepared",
        title: "Quarterly review",
        because: [{ kind: "meeting_soon" }],
      }),
    ]);

    await screen.findByText("Quarterly review");
    expect(rowDetail()).toBe("");
  });

  it("keeps a deadline phrase whose source draws no moment", async () => {
    draw([
      dueRow({
        id: "d1",
        source: "deal_at_risk",
        category: "deals_at_risk",
        consequence: "deal_drifts",
        title: "Turbinenbau retrofit",
        because: [{ kind: "closing_soon" }],
      }),
    ]);

    await screen.findByText(/Turbinenbau retrofit/);

    // No moment is drawn for this source, so the phrase is the only place the
    // fact is said.
    expect(rowTime()).toBe("");
    expect(rowDetail()).toMatch(
      new RegExp(en["worklist.because.closing_soon"]),
    );
  });

  // An approval's `due_at` is when the proposal lapses, so the row shows no time
  // for it and the phrase is the only place the fact is said.
  it("keeps the due-today phrase on a row whose moment is not drawn", async () => {
    draw([
      dueRow({
        id: "a1",
        source: "approval",
        category: "decisions",
        title: "A proposal waiting on you",
        because: [{ kind: "due_today" }],
      }),
    ]);

    await screen.findByText(/A proposal waiting on you/);
    expect(rowDetail()).toMatch(/due today/i);
  });
});

describe("a follow-up row says why it is there", () => {
  it("dates the message without a recorded reply", async () => {
    draw([
      {
        occurred_precision: "instant",
        id: "f1",
        source: "awaiting_reply",
        category: "tasks",
        level: 3,
        consequence: "none",
        title: "Pricing for the pilot",
        because: [
          { kind: "you_wrote_last" },
          { kind: "no_reply_days", value: { kind: "days", days: 6 } },
        ],
        actions: [],
      },
    ]);

    await screen.findByText(/Pricing for the pilot/);
    expect(rowDetail()).toContain(en["worklist.because.you_wrote_last"]);
  });

  // The row a meeting with nobody on file leaves behind offers no "Draft
  // follow-up", and this line is what tells the reader why.
  it("says a meeting has no attendee on file", async () => {
    draw([
      {
        occurred_precision: "instant",
        id: "m1",
        source: "meeting_follow_up",
        category: "meetings",
        level: 3,
        consequence: "none",
        title: "Call with Acme and Dana",
        because: [
          { kind: "met_days_ago", value: { kind: "days", days: 1 } },
          { kind: "nothing_sent_since" },
          { kind: "no_attendee_on_file" },
        ],
        actions: [],
      },
    ]);

    await screen.findByText(/Call with Acme and Dana/);
    expect(rowDetail()).toContain(en["worklist.because.no_attendee_on_file"]);
  });
});

// The order alone does not say that a row is pinned.
describe("a pinned row shows that it is pinned", () => {
  function taskRow(because: WorklistItem["because"]): WorklistItem {
    return {
      occurred_precision: "instant",
      id: "t1",
      source: "task",
      category: "tasks",
      level: 1,
      consequence: "task_slips",
      title: "Send the retrofit quote",
      because,
      actions: [],
    };
  }

  it("says so once, and keeps the other reasons", async () => {
    draw([taskRow([{ kind: "unassigned" }, { kind: "pinned" }])]);

    expect(await screen.findByText(/\bno owner\b/)).toBeTruthy();
    expect(rowDetail().split(en["worklist.pinnedMark"])).toHaveLength(2);
  });

  it("shows no pin on a row that is not pinned", async () => {
    draw([taskRow([{ kind: "unassigned" }])]);

    expect(await screen.findByText(/\bno owner\b/)).toBeTruthy();
    expect(rowDetail()).not.toContain(en["worklist.pinnedMark"]);
  });
});
