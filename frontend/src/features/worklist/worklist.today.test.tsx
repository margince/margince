// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import {
  day,
  jsonResponse,
  renderWorklist,
  row,
  stub,
} from "../../testing/worklist.testkit";

// One morning, drawn ONCE.
//
// No row is drawn twice, and a task is finished in one press from where the
// reader is standing.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function aTask(over = {}) {
  return row({
    id: "01a05500-0000-7000-8000-000000000099",
    source: "task",
    category: "tasks",
    title: "Call Alice back",
    band: "now",
    actions: ["complete", "snooze"],
    primary_action: "complete",
    subject: {
      type: "contact",
      id: "01a05500-0000-7000-8000-000000000011",
      label: "Alice Müller",
    },
    ...over,
  });
}

describe("the day is one list", () => {
  it("draws no second copy of the top row", async () => {
    stub(
      day({
        queue: [aTask({ title: "Call Alice back" })],
        summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
      }),
    );
    renderWorklist();

    // The title appears ONCE. While the focus card stood above the queue this
    // row was drawn twice on one screen, and the assertion that catches a
    // regression is the count rather than the presence.
    await waitFor(() => {
      expect(screen.getAllByText(/Call Alice back/)).toHaveLength(1);
    });
  });

  it("draws one list, and no title over it that repeats the view's", async () => {
    stub(day({ queue: [aTask()] }));
    renderWorklist();

    await screen.findByText(/Call Alice back/);
    expect(document.querySelectorAll(".work-group-rows")).toHaveLength(1);
    expect(screen.queryByText("Today", { selector: "h2, h3" })).toBeNull();
  });

  it("draws no list of its own on a day with no rows", async () => {
    stub(
      day({
        queue: [],
        summary: { urgent: 0, due: 0, lower_priority: 0, total: 0 },
      }),
    );
    const { container } = renderWorklist();

    // Waited on the sentence a clear day DOES draw, so this is not a case that
    // passes because the page had not finished rendering.
    await screen.findByText(englishCopy["worklist.clear"]);
    expect(container.querySelectorAll(".work-group-rows")).toHaveLength(0);
  });
});

// WHOSE day is clear.
//
// The unqualified sentence says "on YOU", and on a colleague's queue that named
// the reader over somebody else's empty day — a lead reading Rep One's morning
// was told nothing was waiting on themselves. The name comes from the roster
// the owner picker already reads, so these serve it.
describe("a clear day says whose it is", () => {
  const REP = "01a05500-0000-7000-8000-0000000000f1";

  function stubClearDayFor(roster: readonly { id: string; name: string }[]) {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input instanceof Request ? input.url : input);
        if (url.includes("/worklist")) {
          return jsonResponse(
            day({
              queue: [],
              scope_options: ["mine", "team"],
              summary: { urgent: 0, due: 0, lower_priority: 0, total: 0 },
            }),
          );
        }
        if (url.includes("/users")) {
          return jsonResponse({
            data: roster.map((entry) => ({
              id: entry.id,
              display_name: entry.name,
            })),
            page: { next_cursor: null, has_more: false },
          });
        }
        return jsonResponse({ data: [] });
      }),
    );
  }

  it("names the colleague rather than the reader", async () => {
    stubClearDayFor([{ id: REP, name: "Rep One" }]);
    renderWorklist("en", REP);

    expect(
      await screen.findByText("Nothing is waiting on Rep One."),
    ).toBeTruthy();
    // The reader is not the subject of somebody else's empty day.
    expect(screen.queryByText(englishCopy["worklist.clear"])).toBeNull();
  });

  // A colleague the roster cannot name falls back to the sentence that names
  // nobody. An id in the sentence would be worse than one word too general,
  // and the reader is still not the subject.
  it("falls back to the general sentence when the name has not landed", async () => {
    stubClearDayFor([]);
    renderWorklist("en", REP);

    expect(await screen.findByText(englishCopy["worklist.clear"])).toBeTruthy();
    expect(screen.queryByText(new RegExp(REP))).toBeNull();
  });
});

describe("a task is finished where the reader is standing", () => {
  it("submits once however fast the reader presses", async () => {
    let release: ((value: Response) => void) | undefined;
    const response = new Promise<Response>((resolve) => {
      release = resolve;
    });
    let patches = 0;
    let completed = false;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const request = input instanceof Request ? input : undefined;
        const url = String(request?.url ?? input);
        if (request?.method === "PATCH") {
          patches += 1;
          return response;
        }
        if (url.includes("/worklist")) {
          return jsonResponse(
            day({
              queue: completed ? [] : [aTask()],
              summary: {
                urgent: 0,
                due: 0,
                lower_priority: completed ? 0 : 1,
                total: completed ? 0 : 1,
              },
            }),
          );
        }
        return jsonResponse({ data: [] });
      }),
    );
    renderWorklist();

    const done = await screen.findByRole("button", { name: "Done" });
    try {
      // Both presses in ONE task, with no render between them. Awaiting each
      // press apart lets the first write's `pending` reach the button, which
      // is the easy half of the guard and the half that was never at risk:
      // what a blocked main thread produces is two presses arriving before
      // anything the first one started has been drawn.
      done.click();
      done.click();
      await waitFor(() => expect(patches).toBeGreaterThan(0));
      expect(patches).toBe(1);
    } finally {
      completed = true;
      release?.(new Response(null, { status: 204 }));
    }
    await waitFor(() =>
      expect(screen.queryByRole("button", { name: "Done" })).toBeNull(),
    );
  });

  it("completes it rather than navigating to it", async () => {
    const fetched = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      if (url.includes("/worklist")) {
        return new Response(
          JSON.stringify(
            day({
              queue: [aTask()],
              summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
            }),
          ),
          { status: 200, headers: { "content-type": "application/json" } },
        );
      }
      if (url.includes("/activities/")) {
        return new Response(null, { status: 204 });
      }
      return new Response(JSON.stringify({ data: [] }), {
        status: 200,
        headers: { "content-type": "application/json" },
      });
    });
    vi.stubGlobal("fetch", fetched);
    renderWorklist();

    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Done" })).toBeTruthy();
    });
    await userEvent.click(screen.getByRole("button", { name: "Done" }));

    // The ADDRESS, the METHOD and the BODY — all three, because each one alone
    // passes over a different broken button. `VERB_DESTINATION` routes
    // `complete` to the task's own record, so a control that merely navigated
    // would render identically and leave the task open; and a PATCH carrying
    // `is_done: false` reaches the same address by the same method and REOPENS
    // the task the reader just finished. Asserting the first two alone let that
    // second one through, which is why the body is read here.
    await waitFor(() => {
      const completions = fetched.mock.calls
        .map(([input]) => (input instanceof Request ? input : undefined))
        .filter((request) => request?.method === "PATCH")
        .filter((request) =>
          request?.url.includes(
            "/activities/01a05500-0000-7000-8000-000000000099",
          ),
        );
      expect(completions.length).toBeGreaterThan(0);
      return completions;
    });
    const patched = fetched.mock.calls
      .map(([input]) => (input instanceof Request ? input : undefined))
      .find(
        (request) =>
          request?.method === "PATCH" &&
          request.url.includes(
            "/activities/01a05500-0000-7000-8000-000000000099",
          ),
      );
    expect(await patched?.clone().json()).toEqual({ is_done: true });
  });
});
