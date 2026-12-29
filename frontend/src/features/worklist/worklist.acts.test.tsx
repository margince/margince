// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

// One verb on the line, then the row's menu, which holds every other.

import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import {
  day,
  findRowMenu,
  renderWorklist,
  row,
  rowMenuName,
  stub,
  type WorklistItem,
} from "../../testing/worklist.testkit";
import { openRowMenu, rowMenuLines } from "./worklist.row.testing";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function oneRow(item: WorklistItem) {
  stub(
    day({
      queue: [item],
      summary: { urgent: 1, due: 0, lower_priority: 0, total: 1 },
    }),
  );
  renderWorklist();
}

// A buyer waiting on an answer: the lane with the most verbs on it.
const WAITING = "Re: pricing for the retrofit";
function waitingRow(): WorklistItem {
  return row({
    id: "01a05500-0000-7000-8000-0000000000a1",
    source: "customer_waiting",
    category: "customer_waiting",
    level: 1,
    consequence: "buyer_waits",
    title: WAITING,
    actions: ["open", "reply"],
    dispositions: ["handled", "snooze", "not_mine"],
    subject: {
      type: "deal",
      id: "01a05500-0000-7000-8000-00000000bbbb",
      label: "Acme Expansion",
    },
  });
}

// The verbs of one row, in the order they are drawn. Read off the row's own
// line rather than off the page: every assertion below is about WHERE in it a
// control stands, and a page-wide query would answer with whatever the screen
// drew above the queue.
function verbsInOrder(): HTMLElement[] {
  const acts = document.querySelector(".work-row-actions");
  expect(acts, "the row drew no verbs").not.toBeNull();
  return [...(acts?.querySelectorAll("button, a") ?? [])].filter(
    (node): node is HTMLElement => node instanceof HTMLElement,
  );
}

/** The filled controls on the row's line. A row in a list has none. */
function filled(verbs: readonly HTMLElement[]): HTMLElement[] {
  return verbs.filter((verb) => verb.classList.contains("btn-primary"));
}

describe("a row's verbs are one answer and the row's menu", () => {
  it("draws the answer, then the menu, and nothing else", async () => {
    oneRow(waitingRow());

    const reply = await screen.findByRole("button", {
      name: en["compose.reply"],
    });
    expect(verbsInOrder()).toEqual([reply, await findRowMenu()]);
  });

  // What puts the work down comes first, the judgement that takes the row off the
  // list last. The title links the record, so the menu offers no second way there.
  it("starts the menu with Done and the snooze, and ends it with the hand-backs", async () => {
    oneRow(waitingRow());
    await screen.findByRole("button", { name: en["compose.reply"] });

    const lines = await rowMenuLines();

    expect(lines.slice(0, 2)).toEqual([
      en["worklist.disposition.verb.handled"],
      en["worklist.disposition.verb.snooze"],
    ]);
    expect(lines.at(-1)).toBe(en["worklist.disposition.verb.not_mine"]);
    expect(lines.at(-2)).toBe(en["worklist.verb.pin"]);
    expect(lines).not.toContain(en["worklist.verb.open"]);
  });

  // The hand-off, on the one lane that carries one: a task's verb, since a
  // waiting message has no assignee to move. It follows the pin, the other
  // mark a reader puts on the row, and precedes the hand-backs.
  it("puts the hand-off between the pin and the hand-backs", async () => {
    oneRow(
      row({
        id: "task-1",
        source: "task",
        title: "Send the quote",
        actions: ["complete"],
        dispositions: ["not_mine"],
      }),
    );
    await screen.findByText("Send the quote");

    expect(await rowMenuLines()).toEqual([
      en["worklist.verb.pin"],
      en["worklist.manager.reassign"],
      en["worklist.disposition.verb.not_mine"],
    ]);
  });

  // A row in a list has no fill. One per row reads as a column of loud
  // buttons in changing colours. The answer still stands last before the menu.
  it("fills nothing on a row in a list, the answer included", async () => {
    oneRow(
      row({
        id: "task-2",
        source: "task",
        title: "Send the quote",
        actions: ["complete"],
      }),
    );

    const done = await screen.findByRole("button", {
      name: en["tasks.complete"],
    });
    const drawn = verbsInOrder();
    expect(drawn.at(-2)).toBe(done);
    expect(filled(drawn)).toEqual([]);
  });

  // ONE CONTROL PER DESTINATION, whatever the WORDS on the controls.
  //
  // An introduction ask carries `decide` and `open`, and both of them reach the
  // colleague's Network tab — the ask is answered there and nowhere else. Two
  // links to one page ask the reader to choose between the same thing twice, and
  // because the two verbs are different words, a rule that told controls apart
  // by their label would offer both.
  //
  // Asserted over the addresses on the line and in its menu, so it holds when a
  // verb joins the ask or its wording changes. The ask has no answer of its
  // own, so the one link left stands on the line.
  it("offers one control per destination, whatever the words", async () => {
    oneRow(
      row({
        id: "01a05500-0000-7000-8000-0000000000i1",
        source: "introduction_request",
        category: "decisions",
        level: 5,
        consequence: "work_blocked",
        title: "Katrin asked for an introduction",
        actions: ["decide", "open"],
        subject: {
          type: "contact",
          id: "01a05500-0000-7000-8000-0000000000dd",
          label: "Dana Buyer",
        },
      }),
    );

    const decide = await screen.findByRole("link", {
      name: en["worklist.verb.decide"],
    });
    const addresses = verbsInOrder()
      .filter(
        (verb): verb is HTMLAnchorElement => verb instanceof HTMLAnchorElement,
      )
      .map((link) => link.getAttribute("href"));
    expect(addresses).toEqual([decide.getAttribute("href")]);
    expect(await rowMenuLines()).not.toContain(en["worklist.verb.open"]);
  });

  // The reader cannot write it now, so it does not lead; its reason is a line.
  it("leads with Done where the server refuses the draft, and keeps the draft in the menu", async () => {
    const REFUSED = "Your mailbox is not connected.";
    oneRow({
      ...waitingRow(),
      move: {
        action: "draft_reply",
        activity_id: "01a05500-0000-7000-8000-0000000000a1",
        blocked_reason: REFUSED,
      },
    });

    const done = await screen.findByRole("button", {
      name: en["worklist.disposition.verb.handled"],
    });
    expect(verbsInOrder()).toEqual([done, await findRowMenu()]);
    await openRowMenu();
    expect(
      screen
        .getByRole("button", {
          name: en["worklist.verb.draft_reply_now"],
          description: REFUSED,
        })
        .getAttribute("aria-disabled"),
    ).toBe("true");
  });

  // Four outcomes of equal weight: the row asks its question and names none of
  // them as the expected one.
  it("asks one question where a lane's answers are equal", async () => {
    oneRow(
      row({
        id: "01a05500-0000-7000-8000-0000000000m1",
        source: "meeting_outcome",
        category: "meetings",
        title: "Quarterly review with Turbinenbau",
        occurred_at: "2026-08-31T08:00:00Z",
        actions: ["decide", "cancel"],
      }),
    );

    const asks = await screen.findByRole("button", {
      name: `${en["worklist.verb.meetingHowDidItGo"]} Quarterly review with Turbinenbau`,
    });
    expect(verbsInOrder()[0]).toBe(asks);
    expect(filled(verbsInOrder())).toEqual([]);
  });

  it("draws one control per destination, not one per verb", async () => {
    stub(
      day({
        queue: [
          row({
            title: "Send the proposal",
            subject: {
              type: "contact",
              id: "01a05500-0000-7000-8000-000000000009",
              label: "Anna Weber",
            },
            // Both verbs open the same record.
            actions: ["complete", "snooze"],
          }),
        ],
        summary: { urgent: 0, due: 1, lower_priority: 0, total: 1 },
      }),
    );
    renderWorklist();

    // The title opens the task; one separate control reaches its contact.
    await screen.findByText(/Send the proposal/);
    await userEvent.setup().click(await findRowMenu());
    const verbsToRecord = [
      ...document.querySelectorAll(
        ".work-row-actions a, .overflow-menu-items a",
      ),
    ].filter((link) =>
      link
        .getAttribute("href")
        ?.includes("01a05500-0000-7000-8000-000000000009"),
    );
    expect(verbsToRecord).toHaveLength(1);
    expect(screen.getByRole("button", { name: "Anna Weber" })).toBeTruthy();
  });

  it("offers a verb that goes somewhere, and none that does not", async () => {
    stub(
      day({
        queue: [
          row({
            id: "with-record",
            title: "Anna Weber",
            source: "customer_waiting",
            category: "customer_waiting",
            consequence: "buyer_waits",
            subject: {
              type: "contact",
              id: "01a05500-0000-7000-8000-000000000001",
            },
            actions: ["open"],
          }),
          row({
            id: "no-destination",
            title: "Read the scanned card",
            source: "approval",
            category: "decisions",
            consequence: "data_drifts",
            // `decide` is answered on this page, so it has nowhere to link.
            actions: ["decide"],
          }),
        ],
        summary: { urgent: 1, due: 0, lower_priority: 1, total: 2 },
      }),
    );
    renderWorklist();

    // The row that names a record links it from its menu. The row whose verb
    // has nowhere to go links nothing.
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", { name: rowMenuName("Anna Weber") }),
    );
    expect(
      screen
        .getByRole("link", { name: en["notifications.action.openContact"] })
        .getAttribute("href"),
    ).toContain("01a05500-0000-7000-8000-000000000001");
    await user.keyboard("{Escape}");
    await user.click(
      screen.getByRole("button", {
        name: rowMenuName("Read the scanned card"),
      }),
    );
    expect(screen.queryByRole("link", { name: /^Open/ })).toBeNull();
  });
});
