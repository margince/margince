// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import {
  heldThreadList,
  heldThreadPresentation,
} from "../../testing/heldthreads.fixtures";
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { linkedInReachFixture } from "../../testing/reachfixture";
import { ShellWindows } from "../../testing/shellwindows";
import { ConnectionOutcomesCard } from "./connection-outcomes";
import "../../testing/shellwindows.preload";

// What this card must never do is state a fact it does not have. A thread whose
// opening message was erased has no subject; a thread nobody has judged has no
// kind; and a release that opened nothing must say so rather than looking as
// though it worked.

type HeldThread = components["schemas"]["HeldThread"];

const PENDING: HeldThread = {
  thread_key: "t-pending",
  activity_id: "01a05500-0000-7000-8000-0000000000b2",
  status: "pending",
  pending: true,
  attempts: 3,
  has_message: true,
  subject: "Angebot Q4",
  occurred_at: "2026-08-30T09:12:00Z",
};

// A message this reader may read. The subject and the id come through the SAME
// content clause on the server, so a row carrying one carries the other — a
// fixture with a subject and no id would describe a record the server cannot
// send, and every component judged against it would be judged against a shape
// that does not exist.
const JUDGED: HeldThread = {
  thread_key: "t-legal",
  status: "held",
  pending: false,
  attempts: 1,
  has_message: true,
  kind: "legal",
  subject: "Entwurf Aufhebungsvertrag",
  activity_id: "01a05500-0000-7000-8000-0000000000b1",
  occurred_at: "2026-08-29T15:40:00Z",
  participants: [],
  participant_count: 0,
};

// And the refusal, as the server actually answers it: the message EXISTS —
// `has_message` is read without the content gate — and neither its subject nor
// its id crossed the clause.
const WITHHELD: HeldThread = {
  ...JUDGED,
  thread_key: "t-withheld",
  subject: undefined,
  activity_id: undefined,
  participants: undefined,
  participant_count: undefined,
};

type Clock = components["schemas"]["CaptureVerdictClock"];

// The list opens from the outcomes card's held-threads row, in a drawer.
async function renderCard(
  rows: HeldThread[],
  share?: Record<string, unknown>,
  threadVerdict?: Clock,
  browse = true,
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
      if (key === "GET /me") {
        return new Response(JSON.stringify(meFixture({})), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (key === "GET /capture/held-threads") {
        return new Response(
          JSON.stringify(
            heldThreadList(rows, { thread_verdict: threadVerdict }),
          ),
          {
            status: 200,
            headers: { "Content-Type": "application/json" },
          },
        );
      }
      // The drawer's own read. Served here so opening a thread does not throw
      // on a body with no access block; what the drawer draws from it is
      // emaildetail's contract, tested there.
      if (key.endsWith("/email-presentation")) {
        return new Response(JSON.stringify(heldThreadPresentation(JUDGED)), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (
        key === "GET /capture/senders" ||
        key === "GET /capture/contacts-awaiting-decision"
      ) {
        return new Response(JSON.stringify({ data: [] }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (key === "GET /me/linkedin-reach") {
        return new Response(JSON.stringify(linkedInReachFixture()), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      if (key === "POST /activities/threads/audience") {
        const asked: (typeof batches)[number] = JSON.parse(
          String(init?.body ?? (await request?.text())),
        );
        batches.push(asked);
        if (batches.length === 1) {
          await firstBatchHeld;
        }
        if (batchFails) {
          return new Response(JSON.stringify({ title: "Unavailable" }), {
            status: 503,
            headers: { "Content-Type": "application/problem+json" },
          });
        }
        // A keep that stops part way decides its first thread only.
        const stops = keepStops && !asked.share;
        const reached = stops ? asked.threads.slice(0, 1) : asked.threads;
        return new Response(
          JSON.stringify({
            decided: reached.map((thread) => ({
              thread_key: thread.thread_key,
              outcome: {
                messages: 1,
                shared: true,
                held_by_others: 0,
                activity_ids: [],
              },
            })),
            skipped: [],
            unfinished: stops
              ? asked.threads.slice(1).map((thread) => thread.thread_key)
              : [],
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (key.startsWith("POST /activities/threads/")) {
        return new Response(JSON.stringify(share ?? { shared: true }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      return new Response("{}", {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const ui: ReactNode = (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          <ShellWindows>
            <ConnectionOutcomesCard />
          </ShellWindows>
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>
  );
  const user = userEvent.setup();
  render(ui);
  if (rows.length > 0) {
    await user.click(
      await screen.findByRole("button", {
        name: "View Mail not shared with the team",
      }),
    );
    await screen.findByRole("dialog", {
      name: en["heldThreads.title"],
    });
    if (browse)
      await user.click(
        screen.getByRole("button", { name: en["heldThreads.browse"] }),
      );
  }
  return user;
}

// Every batch decision the drawer sent, in order.
let batches: Array<{ share: boolean; threads: Array<{ thread_key: string }> }> =
  [];

// When set, the batch write answers with a server failure.
let batchFails = false;

// When set, a batch keep stops after its first thread.
let keepStops = false;

// The first batch answers only once this settles.
let firstBatchHeld: Promise<void> = Promise.resolve();

afterEach(() => {
  batches = [];
  batchFails = false;
  keepStops = false;
  firstBatchHeld = Promise.resolve();
  cleanup();
  vi.unstubAllGlobals();
});

describe("mail sharing corrections", () => {
  it("opens with search and no review backlog", async () => {
    await renderCard([JUDGED], undefined, undefined, false);
    expect(
      screen.getByRole("searchbox", { name: en["heldThreads.search"] }),
    ).toBeInTheDocument();
    expect(screen.queryByText(JUDGED.subject ?? "")).toBeNull();
    expect(
      screen.queryByRole("button", { name: en["heldThreads.share"] }),
    ).toBeNull();
    expect(screen.getAllByText(en["heldThreads.sub"]).length).toBeGreaterThan(
      0,
    );
  });
  it("offers both answers on every row", async () => {
    await renderCard([PENDING, JUDGED]);
    expect(await screen.findByText("Legal")).toBeInTheDocument();
    expect(
      screen.getAllByRole("button", { name: en["heldThreads.share"] }),
    ).toHaveLength(2);
    expect(
      screen.getAllByRole("button", { name: en["heldThreads.keep"] }),
    ).toHaveLength(2);
  });
  it("omits retained holds without a readable message", async () => {
    await renderCard([
      WITHHELD,
      { ...JUDGED, has_message: false, activity_id: undefined },
    ]);
    expect(screen.queryByText("Legal")).toBeNull();
    expect(
      screen.queryByRole("button", { name: en["heldThreads.share"] }),
    ).toBeNull();
  });
  it("opens the selected message for preview and its existing access editor", async () => {
    const user = await renderCard([JUDGED]);
    await user.click(
      screen.getByRole("button", { name: /Entwurf Aufhebungsvertrag/ }),
    );
    await waitFor(() =>
      expect(
        (globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls.some(
          ([input]) =>
            String(input instanceof Request ? input.url : input).includes(
              "/email-presentation",
            ),
        ),
      ).toBe(true),
    );
  });
  it("shows other owners still holding the conversation after sharing from its preview", async () => {
    const user = await renderCard([JUDGED], {
      messages: 1,
      shared: false,
      held_by_others: 2,
      activity_ids: [],
    });
    await user.click(
      screen.getByRole("button", { name: /Entwurf Aufhebungsvertrag/ }),
    );
    await user.click(
      await screen.findByRole("button", { name: en["compose.threadShare"] }),
    );
    expect(
      await screen.findByText("2 other seats have not shared this thread"),
    ).toBeInTheDocument();
  });
  it("keeps ordinary classification cadence out of the correction drawer", async () => {
    await renderCard([PENDING], undefined, {
      every_seconds: 600,
      running: false,
      queued: false,
      next_pass_at: "2026-08-30T09:20:00Z",
    });
    expect(screen.queryByTestId("verdict-pass-threads")).toBeNull();
  });
});

const heldDrawer = () =>
  screen.queryByRole("dialog", { name: en["heldThreads.title"] });

describe("sorting many held threads", () => {
  it("shares every ticked row in one request", async () => {
    const user = await renderCard([PENDING, JUDGED]);
    await user.click(
      await screen.findByRole("checkbox", { name: "Select Angebot Q4" }),
    );
    await user.click(
      screen.getByRole("checkbox", {
        name: "Select Entwurf Aufhebungsvertrag",
      }),
    );
    expect(screen.getByText("2 selected")).toBeInTheDocument();
    const bar = screen.getByText("2 selected").parentElement as HTMLElement;
    await user.click(
      within(bar).getByRole("button", { name: en["heldThreads.share"] }),
    );
    await waitFor(() => expect(batches).toHaveLength(1));
    expect(batches[0]).toEqual({
      share: true,
      threads: [{ thread_key: "t-pending" }, { thread_key: "t-legal" }],
    });
  });
  it("clears the ticks on Escape, then closes the drawer on the next one", async () => {
    const user = await renderCard([JUDGED]);
    const box = await screen.findByRole("checkbox", {
      name: `Select ${JUDGED.subject}`,
    });
    await user.click(box);
    const bar = screen.getByText("1 selected").parentElement as HTMLElement;
    const keep = within(bar).getByRole("button", {
      name: en["heldThreads.keep"],
    });
    act(() => keep.focus());

    await user.keyboard("{Escape}");
    expect(box).not.toBeChecked();
    expect(heldDrawer()).toBeInTheDocument();
    expect(
      screen.getByRole("checkbox", { name: en["bulk.selectPage"] }),
    ).toHaveFocus();

    await user.keyboard("{Escape}");
    expect(heldDrawer()).not.toBeInTheDocument();
  });

  it("rests focus on the bar through Select all, a second Enter and Escape", async () => {
    const user = await renderCard([PENDING, JUDGED]);
    await user.click(
      await screen.findByRole("checkbox", {
        name: `Select ${JUDGED.subject}`,
      }),
    );
    act(() =>
      screen.getByRole("button", { name: en["bulk.selectAll"] }).focus(),
    );
    await user.keyboard("{Enter}");
    expect(await screen.findByText("2 selected")).toBeInTheDocument();
    await user.keyboard("{Enter}");
    expect(screen.getByText("2 selected")).toBeInTheDocument();
    const pageBox = screen.getByRole("checkbox", {
      name: en["bulk.selectPage"],
    });
    const bar = pageBox.closest(".lt-bulkbar");
    expect(bar).toHaveFocus();

    await user.keyboard("{Escape}");
    expect(pageBox).not.toBeChecked();
    expect(bar).toHaveFocus();
    expect(heldDrawer()).toBeInTheDocument();
  });

  it("leaves focus alone when a row's own answer takes the last tick with it", async () => {
    const user = await renderCard([PENDING, JUDGED]);
    const box = await screen.findByRole("checkbox", {
      name: `Select ${JUDGED.subject}`,
    });
    await user.click(box);
    const row = box.closest("tr") as HTMLElement;
    await user.click(
      within(row).getByRole("button", { name: en["heldThreads.share"] }),
    );
    await waitFor(() => expect(box).not.toBeInTheDocument());
    expect(screen.queryByText("1 selected")).not.toBeInTheDocument();
    expect(
      screen.getByRole("checkbox", { name: en["bulk.selectPage"] }),
    ).not.toHaveFocus();
  });

  it("keeps the ticks while Escape closes an open filter or calendar", async () => {
    const user = await renderCard([JUDGED]);
    const box = await screen.findByRole("checkbox", {
      name: `Select ${JUDGED.subject}`,
    });
    await user.click(box);
    const filter = screen.getByRole("combobox", {
      name: en["heldThreads.statusFilter"],
    });
    await user.click(filter);
    expect(filter).toHaveAttribute("aria-expanded", "true");

    await user.keyboard("{Escape}");
    expect(filter).toHaveAttribute("aria-expanded", "false");
    expect(box).toBeChecked();
    expect(heldDrawer()).toBeInTheDocument();

    const calendar = { name: "Choose date: From date" };
    await user.click(screen.getByRole("button", calendar));
    expect(screen.getByRole("dialog", calendar)).toBeInTheDocument();
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog", calendar)).not.toBeInTheDocument();
    expect(box).toBeChecked();
    expect(heldDrawer()).toBeInTheDocument();
  });

  it("keeps a single row private through the same request", async () => {
    const user = await renderCard([JUDGED]);
    await user.click(
      await screen.findByRole("button", { name: en["heldThreads.keep"] }),
    );
    await waitFor(() => expect(batches).toHaveLength(1));
    expect(batches[0]).toEqual({
      share: false,
      threads: [{ thread_key: "t-legal" }],
    });
    // The list still answers with the kept thread; the drawer drops it anyway.
    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: en["heldThreads.keep"] }),
      ).not.toBeInTheDocument(),
    );
  });
  it("reviews one thread at a time and answers from the keyboard", async () => {
    const user = await renderCard([PENDING, JUDGED]);
    await user.click(
      await screen.findByRole("button", { name: en["heldThreads.review"] }),
    );
    expect(
      await screen.findByRole("heading", { name: "Angebot Q4" }),
    ).toBeInTheDocument();
    await user.keyboard("s");
    await waitFor(() => expect(batches).toHaveLength(1));
    expect(batches[0]).toEqual({
      share: true,
      threads: [{ thread_key: "t-pending" }],
    });
    expect(
      await screen.findByRole("heading", { name: "Entwurf Aufhebungsvertrag" }),
    ).toBeInTheDocument();
    await user.keyboard("{ArrowRight}");
    expect(
      await screen.findByText(en["heldThreads.reviewDone"]),
    ).toBeInTheDocument();
    expect(batches).toHaveLength(1);
  });
  it("puts a thread the server did not decide back in front of the review", async () => {
    batchFails = true;
    const user = await renderCard([PENDING, JUDGED]);
    await user.click(
      await screen.findByRole("button", { name: en["heldThreads.review"] }),
    );
    await screen.findByRole("heading", { name: "Angebot Q4" });
    await user.keyboard("s");
    await waitFor(() => expect(batches).toHaveLength(1));
    expect(
      await screen.findByRole("heading", { name: "Angebot Q4" }),
    ).toBeInTheDocument();
    expect(screen.getByText("0 sorted")).toBeInTheDocument();
    expect(
      await screen.findByText(en["heldThreads.notSaved"]),
    ).toBeInTheDocument();
  });
  it("finishes the review only once every answer has landed", async () => {
    let release = () => {};
    firstBatchHeld = new Promise((resolve) => {
      release = resolve;
    });
    const user = await renderCard([PENDING, JUDGED]);
    await user.click(
      await screen.findByRole("button", { name: en["heldThreads.review"] }),
    );
    await screen.findByRole("heading", { name: "Angebot Q4" });
    await user.keyboard("s");
    await screen.findByRole("heading", { name: "Entwurf Aufhebungsvertrag" });
    await user.keyboard("k");
    expect(await screen.findByText("1 sorted")).toBeInTheDocument();
    expect(screen.queryByText(en["heldThreads.reviewDone"])).toBeNull();
    release();
    expect(
      await screen.findByText(en["heldThreads.reviewDone"]),
    ).toBeInTheDocument();
  });
  it("keeps the table locked while an earlier review answer is on its way", async () => {
    let release = () => {};
    firstBatchHeld = new Promise((resolve) => {
      release = resolve;
    });
    const LATER = {
      ...JUDGED,
      thread_key: "t-later",
      subject: "Rahmenvertrag",
    };
    const user = await renderCard([PENDING, JUDGED, LATER]);
    await user.click(
      await screen.findByRole("button", { name: en["heldThreads.review"] }),
    );
    await screen.findByRole("heading", { name: "Angebot Q4" });
    await user.keyboard("s");
    await screen.findByRole("heading", { name: "Entwurf Aufhebungsvertrag" });
    await user.keyboard("k");
    expect(await screen.findByText("1 sorted")).toBeInTheDocument();
    await user.click(
      screen.getAllByRole("button", { name: en["heldThreads.reviewBack"] })[0],
    );
    await user.click(
      await screen.findByRole("checkbox", { name: "Select Rahmenvertrag" }),
    );
    const bar = screen.getByText("1 selected").parentElement as HTMLElement;
    const bulkKeep = within(bar).getByRole("button", {
      name: en["heldThreads.keep"],
    });
    const rowAnswers = () =>
      [en["heldThreads.share"], en["heldThreads.keep"]].flatMap((name) =>
        screen.getAllByRole("button", { name }).filter((b) => !bar.contains(b)),
      );
    expect(bulkKeep).toBeDisabled();
    expect(rowAnswers().length).toBeGreaterThan(0);
    for (const answer of rowAnswers()) {
      expect(answer).toBeDisabled();
    }
    release();
    await waitFor(() => expect(bulkKeep).toBeEnabled());
    for (const answer of rowAnswers()) {
      expect(answer).toBeEnabled();
    }
  });
  it("ignores a held key so each thread needs a press of its own", async () => {
    const user = await renderCard([PENDING, JUDGED]);
    await user.click(
      await screen.findByRole("button", { name: en["heldThreads.review"] }),
    );
    await screen.findByRole("heading", { name: "Angebot Q4" });
    fireEvent.keyDown(document, { key: "s", repeat: true });
    expect(batches).toHaveLength(0);
    expect(screen.getByRole("heading", { name: "Angebot Q4" })).toBeVisible();
  });
  it("leaves a key typed into another modal to that modal", async () => {
    const user = await renderCard([PENDING, JUDGED]);
    await user.click(
      await screen.findByRole("button", { name: en["heldThreads.review"] }),
    );
    await screen.findByRole("heading", { name: "Angebot Q4" });
    const preview = document.createElement("div");
    preview.setAttribute("aria-modal", "true");
    const close = document.createElement("button");
    preview.append(close);
    document.body.append(preview);
    fireEvent.keyDown(close, { key: "s" });
    preview.remove();
    expect(batches).toHaveLength(0);
  });
  it("reports an undo that stopped part way and retries the rest", async () => {
    keepStops = true;
    const user = await renderCard([PENDING, JUDGED]);
    await user.click(
      await screen.findByRole("checkbox", { name: "Select Angebot Q4" }),
    );
    await user.click(
      screen.getByRole("checkbox", {
        name: "Select Entwurf Aufhebungsvertrag",
      }),
    );
    const bar = screen.getByText("2 selected").parentElement as HTMLElement;
    await user.click(
      within(bar).getByRole("button", { name: en["heldThreads.share"] }),
    );
    await user.click(
      await screen.findByRole("button", { name: en["common.undo"] }),
    );
    await waitFor(() => expect(batches).toHaveLength(2));
    await user.click(
      await screen.findByRole("button", { name: en["common.retry"] }),
    );
    await waitFor(() => expect(batches).toHaveLength(3));
    expect(batches[2]).toEqual({
      share: false,
      threads: [{ thread_key: "t-legal" }],
    });
  });
  it("names a reason for every held thread, judged or not", async () => {
    await renderCard([
      { ...JUDGED, thread_key: "t-unsure", status: "unsure", kind: undefined },
      { ...JUDGED, thread_key: "t-new-kind", kind: "a_kind_from_tomorrow" },
      { ...JUDGED, thread_key: "t-undated", occurred_at: undefined },
    ]);
    expect(
      await screen.findByText(en["heldThreads.kind.unsure"]),
    ).toBeInTheDocument();
    expect(screen.getByText(en["heldThreads.kind.other"])).toBeInTheDocument();
    expect(screen.getByText("—")).toBeInTheDocument();
  });
});
