// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

// Through the screen, because the opener is threaded from the page that owns the
// drawer down to the row.

import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import {
  day,
  findPressableVerb,
  jsonResponse,
  renderWorklist,
  row,
  stub,
  type Worklist,
  type WorklistItem,
} from "../../testing/worklist.testkit";
import {
  openDetails,
  pressInRowMenu,
  rowDetail,
  rowMenuLines,
  rowTime,
} from "./worklist.row.testing";

afterEach(() => {
  vi.unstubAllGlobals();
});

const MESSAGE_ID = "01a05500-0000-7000-8000-0000000000e1";

const waitingEmail: WorklistItem = row({
  id: MESSAGE_ID,
  source: "customer_waiting",
  category: "customer_waiting",
  level: 1,
  consequence: "buyer_waits",
  title: "Re: the renewal quote",
  email_summary: {
    activity_id: MESSAGE_ID,
    occurred_at: "2026-08-29T09:15:00Z",
    occurred_precision: "instant",
    version: 4,
    subject: "Re: the renewal quote",
    preview: "Can you hold the price until Friday?",
    counterparty: "Dana Buyer",
    direction: "inbound",
    display_status: "team",
    move: "needs_reply",
    attachment_count: 0,
  },
});

// A chat waiting in the same lane. The server sends it no email row.
const waitingChat: WorklistItem = row({
  id: "01a05500-0000-7000-8000-0000000000e2",
  source: "customer_waiting",
  category: "customer_waiting",
  level: 1,
  consequence: "buyer_waits",
  title: "ping about the quote",
});

// The queue's own stub answers `{data: []}` to everything but the worklist,
// which the email drawer reads as a presentation with no access block and
// throws on. This serves the detail read too, so opening a message from the
// queue is testable without the drawer's own contract moving into this file.
const presentation = {
  id: MESSAGE_ID,
  lifecycle: "delivered",
  occurred_at: "2026-08-29T09:15:00Z",
  summary: waitingEmail.email_summary,
  body: "Can you hold the price until Friday?",
  thread_key: "t1",
  from: [{ address: "dana@acme.example", display_name: "Dana Buyer" }],
  to: [],
  cc: [],
  bcc: [],
  bcc_withheld: false,
  attachments: [],
  links: [],
  thread: { members: [], next_cursor: null },
  access: {
    content_state: "available",
    audience: "workspace",
    selected_members: [],
    display_status: "team",
    can_change: false,
    change_mode: "message",
    held_by_others: false,
  },
  can_reply: true,
  can_forward: true,
  can_relink: false,
  version: 4,
};

function stubWithDrawer(queue: Worklist) {
  stub(queue);
  // Typed as fetch itself, not as a Mock: the queue's stub installs one, and a
  // Mock's own type is not callable without a cast the linter refuses.
  const worklistFetch = globalThis.fetch;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = input instanceof Request ? input.url : String(input);
      if (url.includes("email-presentation")) {
        return jsonResponse(presentation);
      }
      return worklistFetch(input, init);
    }),
  );
}

describe("a waiting row on the queue", () => {
  it("names who waits and what they wrote about, and opens the message", async () => {
    stubWithDrawer(day({ queue: [waitingEmail] }));
    renderWorklist();

    const opener = await screen.findByRole("button", { name: "Dana Buyer" });
    expect(rowDetail()).toBe("Re: the renewal quote");
    expect(rowTime()).toMatch(/^They wrote/);
    await userEvent.click(opener);
    // The page's own drawer, over the queue.
    await waitFor(() => expect(screen.getByRole("dialog")).toBeTruthy());
  });

  it("still says what a row is when its email carries no subject", async () => {
    stub(
      day({
        queue: [
          row({
            ...waitingEmail,
            title: undefined,
            email_summary: { ...waitingEmail.email_summary, subject: null },
          } as Partial<WorklistItem>),
        ],
      }),
    );
    renderWorklist();

    await screen.findByRole("button", { name: "Dana Buyer" });
    expect(rowDetail()).toBe(en["worklist.untitled.customer_waiting"]);
  });

  it("keeps why it is listed behind Details, as its name opens the mail", async () => {
    stub(day({ queue: [waitingEmail] }));
    renderWorklist();
    await pressInRowMenu(en["worklist.row.details"]);
    const drawer = await screen.findByRole("dialog", { name: "Dana Buyer" });
    expect(
      within(drawer).getByRole("region", { name: "Dana Buyer wrote" }),
    ).toBeTruthy();
    expect(
      drawer.querySelector('[data-testid="why-now"]')?.textContent,
    ).toMatch(/^Waiting /);
  });

  it("leaves a waiting chat on the plain title it had", async () => {
    stub(day({ queue: [waitingChat] }));
    renderWorklist();

    await waitFor(() =>
      expect(screen.getByText("ping about the quote")).toBeTruthy(),
    );
    // There is no email drawer for a chat, so the row opens its details.
    const drawer = await openDetails("ping about the quote");
    expect(
      within(drawer).getByRole("heading", { name: "ping about the quote" }),
    ).toBeTruthy();
  });
});

// The unanswered message and the promise read out of it are one row: the promise
// says what to do, and its menu opens the message.
describe("a promise read out of a message nobody answered", () => {
  const promise: WorklistItem = row({
    id: "01a05500-0000-7000-8000-0000000000f2",
    source: "task",
    category: "tasks",
    title: "Follow up with Mira and Ben about the team and revised pricing",
    actions: ["complete", "snooze", "reply"],
    subject: { type: "contact", id: "01a05500-0000-7000-8000-0000000000c2" },
    move: { action: "draft_reply", activity_id: MESSAGE_ID },
    because: [
      { kind: "you_wrote_last" },
      { kind: "no_reply_days", value: { kind: "days", days: 4 } },
    ],
    email_summary: {
      ...waitingEmail.email_summary,
      subject: "Delivery team and revised pricing",
      direction: "outbound",
      move: "waiting_for_them",
    },
  } as Partial<WorklistItem>);

  async function promiseRow() {
    const { container } = renderWorklist();
    await screen.findAllByText(/Follow up with Mira and Ben/);
    const rows = [...container.querySelectorAll(".work-row")];
    const found = rows.find((el) => el.textContent?.includes("Mira and Ben"));
    if (!found) {
      throw new Error("the promise drew no row in the list");
    }
    return within(found as HTMLElement);
  }

  it("says the promise, drafts on the line and keeps the message in the menu", async () => {
    stubWithDrawer(day({ queue: [promise] }));
    const promised = await promiseRow();
    expect(
      await promised.findAllByRole("button", {
        name: en["worklist.verb.draft_follow_up_now"],
      }),
    ).toHaveLength(1);
    expect(await rowMenuLines()).toEqual(
      expect.arrayContaining([
        en["tasks.complete"],
        en["worklist.pane.openEmail"],
      ]),
    );
  });

  it("offers no follow-up when the task names no message to answer", async () => {
    const { move: _drafted, ...unanchored } = promise;
    stubWithDrawer(day({ queue: [waitingChat, unanchored as WorklistItem] }));
    const promised = await promiseRow();
    // The Reply control loads lazily, so give it time to appear if it would.
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 100));
    });

    for (const name of [
      /draft follow-up/i,
      en["compose.reply"],
      en["compose.writeEmail"],
    ]) {
      expect(promised.queryByRole("button", { name })).toBeNull();
    }
    expect(
      promised.getByRole("button", { name: en["tasks.complete"] }),
    ).toBeTruthy();
  });

  it("drafts the follow-up on the message, not on the task", async () => {
    stubWithDrawer(day({ queue: [waitingChat, promise] }));
    const served = globalThis.fetch;
    const asked: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        asked.push(input instanceof Request ? input.url : String(input));
        return served(input, init);
      }),
    );
    const promised = await promiseRow();

    await userEvent.click(
      await findPressableVerb(
        en["worklist.verb.draft_follow_up_now"],
        promised,
      ),
    );
    await waitFor(() => expect(screen.getByRole("dialog")).toBeTruthy());
    await waitFor(() =>
      expect(asked.some((url) => url.includes(MESSAGE_ID))).toBe(true),
    );
    // The task's own explanation may load beside it; no draft is asked of the task.
    expect(
      asked.some(
        (url) => url.includes(promise.id) && !url.endsWith("/task-explanation"),
      ),
    ).toBe(false);
  });
});
