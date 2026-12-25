// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { wholeEnd } from "../../design-system/voiceend";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
} from "../../testing/story-utils";
import {
  day,
  renderWorklist,
  row,
  stub,
  type WorklistItem,
} from "../../testing/worklist.testkit";

// The ranked queue, and the ways it can mislead the reader reading it.
//
// Every case here is one promise the page makes: that the order is readable,
// that a figure describes the rows beneath it, that nothing is drawn to report
// a zero, and that the database's own words never reach the screen.
//
// What the pane opens (and refuses to open) lives in worklist.pane.test.tsx.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("what the ranked queue tells a reader", () => {
  it("renders the reader's task title on a Vietnamese row", async () => {
    const title = "Xem xét điều kiện của Lena";
    stub(
      day({
        queue: [
          row({
            id: "t1",
            title: "Review qualification for Lena",
            system_display: { locale: "vi", subject: title },
          }),
        ],
      }),
    );
    renderWorklist("vi");
    expect((await screen.findAllByText(title)).length).toBeGreaterThan(0);
    expect(screen.queryByText("Review qualification for Lena")).toBeNull();
  });
  it("draws no panel to report a zero", async () => {
    stub(day());
    renderWorklist();

    await screen.findByText(en["worklist.clear"]);
    // Asked of the QUEUE: the sections below it are panels in their own right
    // and stand whatever the day holds. worklist.today holds the other half,
    // that a clear day draws no list either.
    expect(screen.queryByRole("heading", { name: "Today" })).toBeNull();
  });

  // The queue is TODAY's: the server takes open tasks due before the
  // installation's midnight, so a task due tomorrow is deliberately absent.
  // "Nothing is waiting on you" read as "you have no work" to a rep looking at
  // three tasks on the company beside it, and nothing on the page reconciled
  // the two — a rehearsal stopped to work out whether an accepted task had been
  // lost.
  it("says which horizon an empty Tasks queue is empty of", async () => {
    const user = userEvent.setup();
    stub(day());
    renderWorklist();

    await screen.findByText(en["worklist.clear"]);
    await user.click(screen.getByRole("button", { name: /^Tasks/ }));

    expect(
      await screen.findByText(en["worklist.clearOfTasksToday"]),
    ).toBeTruthy();
    // The unqualified sentence is the one that misled: it must not be what a
    // reader under this pill is left with.
    expect(screen.queryByText(en["worklist.clear"])).toBeNull();
  });

  it("names the record when the title alone cannot be told apart", async () => {
    stub(
      day({
        queue: [
          row({
            id: "t1",
            title: "Follow up with the new lead",
            subject: {
              type: "lead",
              id: "01a05500-0000-7000-8000-000000000001",
              label: "Katrin Seibert",
            },
          }),
          row({
            id: "t2",
            title: "Follow up with the new lead",
            subject: {
              type: "lead",
              id: "01a05500-0000-7000-8000-000000000002",
              label: "Philipp Hartwig",
            },
          }),
        ],
        summary: { urgent: 0, due: 2, lower_priority: 0, total: 2 },
      }),
    );
    renderWorklist();

    // Eight rows reading the same sentence cannot be ordered or chosen between.
    // Each row's chip line names its lead, so the two read apart.
    expect(await screen.findByText("Katrin Seibert")).toBeTruthy();
    expect(
      screen.getByText("Philipp Hartwig").closest(".task-meta"),
    ).not.toBeNull();
  });

  // A brief item's chip line withholds its record, so the title keeps it.
  it("keeps a brief item's record in its title", async () => {
    stub(
      day({
        queue: [
          row({
            id: "b1",
            source: "brief_item",
            title: "Follow up with the new lead",
            subject: {
              type: "lead",
              id: "01a05500-0000-7000-8000-000000000003",
              label: "Katrin Seibert",
            },
          }),
        ],
        summary: { urgent: 0, due: 1, lower_priority: 0, total: 1 },
      }),
    );
    renderWorklist();

    expect(await screen.findByText(/Katrin Seibert/)).toBeTruthy();
  });

  // The server sends the deal's name in `detail` — the title has nowhere to
  // put it, since a notice's subject is never set.
  it("renders the server's one supporting line, even when the title has no subject to name", async () => {
    stub(
      day({
        queue: [
          row({
            id: "n1",
            source: "notice",
            title: "A deal you own changed stage",
            detail: "Acme Renewal moved to a new pipeline stage.",
          }),
        ],
        summary: { urgent: 0, due: 1, lower_priority: 0, total: 1 },
      }),
    );
    renderWorklist();

    expect(
      await screen.findByText("A deal you own changed stage"),
    ).toBeTruthy();
    expect(
      screen.getByText("Acme Renewal moved to a new pipeline stage."),
    ).toBeTruthy();
  });

  it("does not repeat a name the title already carries", async () => {
    stub(
      day({
        queue: [
          row({
            title: "Call Anna Weber about the renewal",
            subject: {
              type: "contact",
              id: "01a05500-0000-7000-8000-000000000003",
              label: "Anna Weber",
            },
          }),
        ],
        summary: { urgent: 0, due: 1, lower_priority: 0, total: 1 },
      }),
    );
    renderWorklist();

    const title = await screen.findByText(/Call Anna Weber/);
    expect(title.textContent).not.toContain("· Anna Weber");
  });

  it("draws a pile of routine decisions as one row that says how many", async () => {
    stub(
      day({
        queue: [
          row({
            id: "likely_automated",
            source: "batch",
            category: "decisions",
            level: 6,
            consequence: "data_drifts",
            batch: {
              key: "likely_automated",
              count: 43,
              sample: [
                "Is noreply@x.com a contact?",
                "Is bot@y.com a contact?",
              ],
            },
          }),
        ],
        summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
      }),
    );
    renderWorklist();

    // The row IS the sentence: a reader decides whether to open it from this
    // alone, so the count is part of the name rather than a badge beside it.
    expect(await screen.findByText("43 likely automated senders")).toBeTruthy();
    // And it names some of what it holds, because a group nobody can see into
    // is a group nobody trusts.
    expect(screen.getByText(/Is noreply@x.com a contact\?/)).toBeTruthy();
  });

  it("says a bounded count is a floor, not a total", async () => {
    stub(
      day({
        queue: [
          row({
            id: "held_draft",
            source: "batch",
            category: "decisions",
            level: 6,
            consequence: "data_drifts",
            batch: { key: "held_draft", count: 200, at_least: true },
          }),
        ],
        summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
      }),
    );
    renderWorklist();

    // The read stopped at its own bound with members left over. "200" would be
    // a wrong number; "200+" is a bounded one.
    expect(await screen.findByText("200+ drafts waiting to send")).toBeTruthy();
  });

  it("opens a group into the work it stands for", async () => {
    const user = userEvent.setup();
    stub(
      day({
        queue: [
          row({
            id: "likely_automated",
            source: "batch",
            category: "decisions",
            level: 6,
            consequence: "data_drifts",
            batch: { key: "likely_automated", count: 43 },
          }),
        ],
        summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
      }),
    );
    renderWorklist();

    await screen.findByText("43 likely automated senders");
    await user.click(screen.getByRole("button", { name: "Review" }));

    // A row whose verb led nowhere would be worse than the pile it replaced,
    // so this asserts the queue actually narrows rather than that a control
    // exists.
    await waitFor(() => {
      const calls = (globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls;
      const urls = calls.map((call) => {
        const target = call[0];
        return target instanceof Request ? target.url : String(target);
      });
      expect(urls.some((url) => url.includes("view=decisions"))).toBe(true);
    });
  });

  it("states the money and offers the reply the product already worked out", async () => {
    stub(
      day({
        queue: [
          row({
            title: "Re: pricing for the retrofit",
            source: "customer_waiting",
            category: "customer_waiting",
            level: 1,
            consequence: "buyer_waits",
            deal: { amount_minor: 16010000, currency: "EUR" },
            subject: {
              type: "deal",
              id: "01a05500-0000-7000-8000-00000000bbbb",
              label: "Acme Expansion",
            },
            move: {
              action: "draft_reply",
              activity_id: "01a05500-0000-7000-8000-00000000aaaa",
            },
          }),
        ],
        summary: { urgent: 1, due: 0, lower_priority: 0, total: 1 },
      }),
    );
    renderWorklist();

    // The concept's sharpest example: a €160,100 deal reduced to "no contact
    // for 83 days". The money was on the wire the whole time.
    expect(await screen.findByText(/160,100/)).toBeTruthy();
    expect(
      screen.getByRole("button", { name: en["worklist.verb.draft_reply"] }),
    ).toBeTruthy();
  });

  it("sends a privacy request to the case it names", async () => {
    stub(
      day({
        queue: [
          row({
            id: "01a05500-0000-7000-8000-00000000dddd",
            source: "dsr",
            category: "system",
            consequence: "legal_deadline_missed",
          }),
        ],
        summary: { urgent: 1, due: 0, lower_priority: 0, total: 1 },
      }),
    );
    renderWorklist();

    // The row names no record, so without an address it is a legal clock a
    // reader cannot follow. It names the CASE and not the queue: the queue
    // pages twenty at a time, so the page alone left an officer with no sign
    // of which row they were sent to read.
    const request = await screen.findByRole("link", {
      name: wholeEnd(en["worklist.untitled.dsr"]),
    });
    const dsr = "01a05500-0000-7000-8000-00000000dddd";
    expect(request.getAttribute("href")).toBe(
      `/#/settings/privacy/requests?case=${dsr}`,
    );
  });

  it("omits generic consequence narration", async () => {
    stub(
      day({
        queue: [row({ title: "Send the proposal" })],
        summary: { urgent: 0, due: 1, lower_priority: 0, total: 1 },
      }),
    );
    renderWorklist();

    await screen.findByText("Send the proposal");
    expect(screen.queryByText("If ignored, the task slips.")).toBeNull();
  });

  it("preserves server ordering without comparison narration", async () => {
    stub(
      day({
        queue: [
          row({
            id: "a",
            title: "Closing tomorrow",
            above_next: {
              comparator: "deadline",
              mine: { kind: "date", date: "2026-09-01T09:00:00Z" },
              theirs: { kind: "date", date: "2027-05-01T09:00:00Z" },
            },
          }),
          row({ id: "b", title: "Closing later" }),
        ],
        summary: { urgent: 0, due: 0, lower_priority: 0, total: 2 },
      }),
    );
    const { container } = renderWorklist();

    await screen.findByText("Closing tomorrow");
    expect(screen.queryByText(/Ranked above the next item:/)).toBeNull();
    // The server's order is the page's order. Rendering the rows sorted or
    // reversed would still show a reason line, so the DOM order is what this
    // asserts.
    const titles = Array.from(
      container.querySelectorAll(".worklist-row-title"),
    ).map((node) => node.textContent ?? "");
    expect(titles[0]).toContain(wholeEnd("Closing tomorrow"));
    expect(titles[1]).toContain(wholeEnd("Closing later"));
  });

  it("never prints the database's own words at a reader", async () => {
    stub(
      day({
        queue: [
          row({
            id: "raw",
            source: "approval",
            category: "decisions",
            level: 6,
            consequence: "data_drifts",
            kind: "capture_counterparty_verdict",
            because: [{ kind: "routine" }],
          }),
        ],
        summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
      }),
    );
    const { container } = renderWorklist();

    await screen.findByText(en["worklist.untitled.approval"]);
    // Named values, not a blanket ban on underscores: a real title may carry
    // one ("ACME_Q3"), and the raw words that actually leak — a kind, a source,
    // a reason, an i18n key — mostly carry none.
    const text = container.textContent ?? "";
    for (const raw of [
      "capture_counterparty_verdict",
      "data_drifts",
      "worklist.",
      "approval",
      "decisions",
    ]) {
      expect(text).not.toContain(raw);
    }
  });

  it("says nothing rather than printing a word it does not know", async () => {
    stub(
      day({
        queue: [
          row({
            title: "A task",
            // A reason from a newer server than this build.
            because: [{ kind: "customer_escalated" as never }],
          }),
        ],
        summary: { urgent: 0, due: 0, lower_priority: 0, total: 1 },
      }),
    );
    const { container } = renderWorklist();

    await screen.findAllByText(en["worklist.category.tasks"]);
    expect(container.textContent).not.toContain("customer_escalated");
    expect(container.textContent).not.toContain("worklist.because");
  });

  it("shows the first concrete reason directly without ranking narration", async () => {
    stub(
      day({
        queue: [
          row({
            title: "A buyer is waiting on a funded deal",
            source: "customer_waiting",
            because: [
              { kind: "buyer_wrote_last" },
              { kind: "stale" },
              { kind: "no_reply_history" },
              { kind: "asks_nothing" },
              // Absorbed from the deal this wait suppressed, appended last.
              { kind: "expected_revenue" },
            ],
          }),
        ],
        summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
      }),
    );
    const { container } = renderWorklist();

    await screen.findByText("A buyer is waiting on a funded deal");
    expect(
      container.querySelector("details.worklist-row-because-fold"),
    ).toBeNull();
    const annotation = container.querySelector(".worklist-row-because");
    expect(annotation?.textContent).toBe(
      en["worklist.because.buyer_wrote_last"],
    );
  });

  // Three reasons still fit on one line at 390px, so folding them would cost a
  // tap and save nothing. Measured 2026-09-05: two and three are both 19px; the
  // fourth wraps to 37px.
  it("draws no fold when every reason fits", async () => {
    stub(
      day({
        queue: [
          row({
            title: "A task",
            because: [
              { kind: "overdue" },
              { kind: "due_today" },
              { kind: "unassigned" },
            ],
          }),
        ],
        summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
      }),
    );
    const { container } = renderWorklist();

    await screen.findAllByText(en["worklist.category.tasks"]);
    expect(container.textContent).toContain(en["worklist.because.unassigned"]);
    expect(
      container.querySelector("details.worklist-row-because-fold"),
    ).toBeNull();
  });

  it("lets a staged decision be answered on the page", async () => {
    stub(
      day({
        queue: [
          row({
            id: "ap-1",
            title: "Send the follow-up to Anna Weber",
            source: "approval",
            category: "decisions",
            level: 5,
            consequence: "work_blocked",
            actions: ["decide"],
          }),
        ],
        summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
      }),
      {
        id: "ap-1",
        workspace_id: "w",
        kind: "send_email",
        status: "pending",
        proposed_by: "agent:runner",
        summary: "Send the follow-up to Anna Weber",
        proposed_change: { subject: "Follow-up", body: "Hi Anna" },
        confidence: 0.62,
        created_at: "2026-08-31T08:00:00Z",
      },
    );
    renderWorklist();

    await screen.findByText(/Send the follow-up/);
    // A queue that can rank a decision and not answer it sends the reader to a
    // second screen to do what the row already described. The card is the same
    // one the record page draws, posting to the same endpoint.
    //
    // ANSWERED IN A DRAWER, not in the row. The card is 440px of evidence,
    // draft and three answers; inline it made the row 657px against a 208px
    // ceiling and pushed the page's first action off a phone screen. So the row
    // offers the verb and the drawer holds the card, and this asserts both
    // halves — a row that opened nothing would pass on the button alone.
    await screen.findByRole("button", { name: "Decide" });
    // Not answerable until the reader asks: the queue draws no Accept.
    expect(
      screen.queryByRole("button", { name: en["brief.approval.email"] }),
    ).toBeNull();
    await userEvent.click(
      await screen.findByRole("button", { name: "Decide" }),
    );
    expect(
      await screen.findByRole("button", { name: en["brief.approval.email"] }),
    ).toBeTruthy();
  });

  it("names the source it could not read rather than counting it", async () => {
    stub(
      day({
        sources_unavailable: [{ source: "capture_health", reason: "failed" }],
      }),
    );
    renderWorklist();

    expect(await screen.findByText(/Mailbox connections/i)).toBeTruthy();
  });

  it("writes the day's figures in the reader's own notation", async () => {
    stub(
      day({
        queue: [row()],
        summary: { urgent: 0, due: 0, lower_priority: 0, total: 1234 },
        counts: [
          {
            category: "tasks",
            considered: 1234,
            shown: 1,
            more_available: false,
          },
        ],
      }),
    );
    renderWorklist("de");

    expect(await screen.findByText("1.234 offene Punkte")).toBeTruthy();
  });

  it("offers no scope control when the reader has one scope", async () => {
    stub(day({ queue: [row()] }));
    renderWorklist();

    await screen.findAllByText(en["worklist.untitled.task"]);
    // SegmentedControl draws a fieldset of pressed buttons, so the absence is
    // asserted on what it actually renders — a role it never uses would make
    // this pass over a control drawn unconditionally.
    expect(screen.queryByRole("group", { name: "Whose work" })).toBeNull();
    expect(
      screen.queryByRole("button", { name: en["worklist.scope.team"] }),
    ).toBeNull();
  });

  it("offers the scope control when the reader may ask for more", async () => {
    stub(day({ queue: [row()], scope_options: ["mine", "team", "all"] }));
    renderWorklist();

    await screen.findAllByText(en["worklist.untitled.task"]);
    expect(
      screen.getAllByText(en["worklist.scope.team"]).length,
    ).toBeGreaterThan(0);
  });

  it("AC-WORKLIST-SDR-05: warns rather than claiming a clear day it could not read", async () => {
    stub(
      day({
        sources_unavailable: [{ source: "capture_health", reason: "failed" }],
      }),
    );
    renderWorklist();

    expect(
      await screen.findByText(en["worklist.clearOfWhatWasRead"]),
    ).toBeTruthy();
    expect(screen.queryByText(en["worklist.clear"])).toBeNull();
  });

  it("narrows the queue when the reader picks a kind of work", async () => {
    const user = userEvent.setup();
    stub(day({ queue: [row({ title: "A waiting customer" })] }));
    renderWorklist();

    await screen.findByText("A waiting customer");
    await user.click(screen.getByRole("button", { name: /Deals at risk/ }));

    await waitFor(() => {
      const calls = (globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls;
      // The client passes a Request, so the URL is read off it rather than
      // stringified — String(request) yields "[object Request]".
      const urls = calls.map((call) => {
        const target = call[0];
        return target instanceof Request ? target.url : String(target);
      });
      expect(urls.some((url) => url.includes("filter=deals_at_risk"))).toBe(
        true,
      );
    });
  });
});

// The lead lane, on the screen.
//
// The lane, its dedupe and its bounds are proved in Go. What none of that can
// see is the half of the same invariant that lives here. A source, a category
// and three reason kinds each have to be registered in lib/worklistcopy.ts
// before a word of them reaches a reader. An unregistered one does not error.
// It renders a fallback, or drops the figure it was carrying, so the backend
// can be correct while the row says nothing.
describe("a lead still owed its first reply", () => {
  function leadRow(over: Partial<WorklistItem> = {}): WorklistItem {
    return row({
      id: "lead-row",
      source: "lead_response",
      category: "leads",
      level: 1,
      title: "Weber GmbH",
      subject: { type: "lead", id: "11111111-2222-4333-8444-555555555555" },
      consequence: "buyer_waits",
      ...over,
    });
  }

  it("says why it is here, in the reader's own words", async () => {
    stub(
      day({
        queue: [
          leadRow({
            because: [
              { kind: "response_overdue" },
              { kind: "waiting_days", value: { kind: "days", days: 2 } },
            ],
          }),
        ],
      }),
    );
    renderWorklist();

    await screen.findByText("Get back to new lead Weber GmbH");
    // The category badge, and the reason — both from the catalog, so an
    // unregistered kind renders its raw key here and fails visibly.
    expect(screen.getByText(en["worklist.category.leads"])).toBeTruthy();
    expect(
      screen.getByText(new RegExp(en["worklist.because.response_overdue"])),
    ).toBeTruthy();
  });

  it("gives the voice to the review's reason", async () => {
    stub(day({ queue: [leadRow({ detail: "The buyer asked for a quote." })] }));
    renderWorklist();

    const reason = await screen.findByText("The buyer asked for a quote.");
    expect(reason.closest("[data-voice]")).not.toBeNull();
  });

  // A lead with no name of its own still gets a sentence rather than a blank.
  it("names the kind of thing it is when the lead has no name", async () => {
    stub(day({ queue: [leadRow({ title: undefined })] }));
    renderWorklist();

    expect(
      await screen.findByRole("link", {
        name: wholeEnd(en["worklist.untitled.lead_response"]),
      }),
    ).toBeTruthy();
  });

  // The row's way out is the LEAD's own record, through the shared entity
  // registry — never a path spelled a second time in this file.
  it("opens the lead record it is about", async () => {
    stub(day({ queue: [leadRow()] }));
    renderWorklist();

    const link = await screen.findByRole("link", {
      name: wholeEnd("Get back to new lead Weber GmbH"),
    });
    expect(link.getAttribute("href")).toBe(
      "/#/leads/11111111-2222-4333-8444-555555555555",
    );
  });

  // Whoever gets the website's leads answers them here as in the mail.
  it("offers the lead to be opened first and handed on second", async () => {
    const page = day({ queue: [leadRow()] });
    installFetchStub({
      "GET /me": meRoute({ lead: ["read", "update"] }),
      "GET /worklist": () => jsonResponse({ ...page, view: "mine" }),
    });
    renderWorklist();

    const assign = await screen.findByRole("button", {
      name: "Assign to a colleague: Get back to new lead Weber GmbH",
    });
    const open = screen.getByRole("link", {
      name: en["notifications.action.openLead"],
    });
    expect(open.getAttribute("href")).toBe(
      "/#/leads/11111111-2222-4333-8444-555555555555",
    );
    expect(
      open.compareDocumentPosition(assign) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  // And the queue can be narrowed to them, which is the strip card's
  // destination as well as a pill of its own.
  it("can be narrowed to on its own", async () => {
    const user = userEvent.setup();
    stub(day({ queue: [leadRow()] }));
    renderWorklist();

    await screen.findByText("Get back to new lead Weber GmbH");
    await user.click(
      screen.getByRole("button", { name: en["worklist.filter.leads"] }),
    );

    await waitFor(() => {
      const calls = (globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls;
      const urls = calls.map((call) => {
        const target = call[0];
        return target instanceof Request ? target.url : String(target);
      });
      expect(urls.some((url) => url.includes("filter=leads"))).toBe(true);
    });
  });
});

// An introduction ask is the one row whose `decide` leads somewhere.
//
// It has no inline card — the four answers are the colleague's own, given on
// the contact's Network tab — so without a routed verb the row names somebody
// waiting on them and offers nothing to press. An approval's `decide` still
// routes nowhere, because that decision IS this page.
describe("an introduction ask on the queue", () => {
  it("sends the colleague to the tab where the ask is answered", async () => {
    stub(
      day({
        queue: [
          row({
            id: "ask-1",
            source: "introduction_request",
            category: "decisions",
            level: 5,
            consequence: "work_blocked",
            detail: "Dana reopened the retrofit conversation.",
            actions: ["decide"],
            subject: {
              type: "contact",
              id: "018f3a1b-0000-7000-8000-000000000010",
              label: "Dana Buyer",
            },
          }),
        ],
        summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
      }),
    );
    renderWorklist();

    const verb = await screen.findByRole("link", { name: "Decide" });
    // The NETWORK tab, not the contact's default page: the ask is not
    // mentioned anywhere else, and landing a colleague on the overview leaves
    // them to go and find it.
    expect(verb.getAttribute("href")).toBe(
      "/r/contacts/018f3a1b-0000-7000-8000-000000000010#/contacts/018f3a1b-0000-7000-8000-000000000010/network",
    );
  });

  it("leaves an approval's decide unrouted, because that decision is this page", async () => {
    stub(
      day({
        queue: [
          row({
            id: "appr-1",
            source: "approval",
            category: "decisions",
            level: 5,
            consequence: "work_blocked",
            title: "Send the retrofit quote",
            actions: ["decide"],
            subject: {
              type: "contact",
              id: "018f3a1b-0000-7000-8000-000000000011",
              label: "Someone Else",
            },
          }),
        ],
        summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
      }),
      { id: "appr-1", kind: "send_email", status: "pending" },
    );
    renderWorklist();

    // Wait for the queue itself to render before asserting an absence: a
    // findBy on a link that must NOT exist would pass against a page that had
    // not drawn anything yet.
    await screen.findByText(/Send the retrofit quote/);
    // A "Decide" LINK beside an inline decision card would ask the reader to
    // choose between answering here and going somewhere to answer.
    expect(screen.queryByRole("link", { name: "Decide" })).toBeNull();
  });
});

describe("the address opens a queue", () => {
  function requestedUrls(): string[] {
    const mock = globalThis.fetch as unknown as {
      mock: { calls: readonly (readonly unknown[])[] };
    };
    return mock.mock.calls
      .map(([input]) =>
        String(input instanceof Request ? input.url : (input as string)),
      )
      .filter((url) => url.includes("/worklist"));
  }

  it("asks for a named colleague's day when the segment is a user id", async () => {
    stub(day({ scope_options: ["mine", "team"] }));
    renderWorklist("en", "11111111-1111-4111-8111-111111111111");

    await waitFor(() => expect(requestedUrls().length).toBeGreaterThan(0));
    expect(
      requestedUrls().some((url) =>
        url.includes("owner=11111111-1111-4111-8111-111111111111"),
      ),
    ).toBe(true);
  });

  // The scope word is not an owner. Passing it as one would ask the server for
  // a contact whose id is the string "unassigned", which is a 403 or a 404 where
  // the reader asked a perfectly ordinary question.
  it("asks for the unowned pile when the segment is the scope word", async () => {
    stub(day({ scope: "unassigned", scope_options: ["mine", "team"] }));
    renderWorklist("en", "unassigned");

    await waitFor(() => expect(requestedUrls().length).toBeGreaterThan(0));
    expect(
      requestedUrls().some((url) => url.includes("scope=unassigned")),
    ).toBe(true);
    expect(requestedUrls().some((url) => url.includes("owner="))).toBe(false);
  });

  // No segment is the reader's own day, which is what every seat sees.
  it("asks for the reader's own day when the address names nothing", async () => {
    stub(day());
    renderWorklist();

    await waitFor(() => expect(requestedUrls().length).toBeGreaterThan(0));
    expect(requestedUrls().some((url) => url.includes("owner="))).toBe(false);
    expect(requestedUrls().some((url) => url.includes("scope=mine"))).toBe(
      true,
    );
  });
});

// The label moves with the route.
//
// The row's own comment refused to say "Draft reply" while the click only
// navigated: "a link labelled 'Draft reply' would promise something the
// click does not do… the label moves back when it lands". This is the assertion
// that the two halves stay together — mutate either and one of these fails.
describe("the draft_reply verb says what the click does", () => {
  function replyRow(
    subjectType: NonNullable<WorklistItem["subject"]>["type"],
    id: string,
  ): WorklistItem {
    return row({
      id: `m-${id}`,
      source: "customer_waiting",
      category: "customer_waiting",
      title: "Aster Handel",
      subject: { type: subjectType, id },
      move: { action: "draft_reply", activity_id: "a-1" },
    });
  }

  it("names the ACT where the address opens the composer", async () => {
    stub(day({ queue: [replyRow("contact", "p-1")] }));
    renderWorklist();

    const link = await screen.findByRole("link", {
      name: en["worklist.verb.draft_reply_now"],
    });
    expect(link.getAttribute("href")).toContain("compose=reply");
  });

  it("names where it GOES where there is no composer to open", async () => {
    stub(day({ queue: [replyRow("deal", "d-1")] }));
    renderWorklist();

    expect(
      await screen.findByRole("button", {
        name: en["worklist.verb.draft_reply"],
      }),
    ).toBeTruthy();
    expect(
      screen.queryByRole("link", {
        name: en["worklist.verb.draft_reply_now"],
      }),
    ).toBeNull();
  });
});
