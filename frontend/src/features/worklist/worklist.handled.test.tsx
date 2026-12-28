// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { CHANGE_HISTORY_ID, HandledForYouPanel } from "./worklist.handled";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  window.location.hash = "";
});

// What a reader is told about work already done, and the one thing this panel
// must never do.

describe("what was handled for the reader", () => {
  it("AC-WORKLIST-TRUST-01: offers nothing to do about work somebody agreed to", async () => {
    stubHandled({
      as_of: "2026-09-05T09:00:00Z",
      truncated: false,
      receipts: [
        {
          id: "01a05500-0000-7000-8000-00000000e001",
          kind: "email_sent",
          summary: "Sent the confirmation to Kirsten",
          occurred_at: "2026-09-05T08:00:00Z",
          subject: { type: "contact", id: "p1", label: "Kirsten Vogel" },
        },
      ],
    });

    render(panel());
    await screen.findByText("Sent the confirmation to Kirsten");

    // The record it was about is an address, not a verb.
    expect(
      screen.getByRole("link", { name: "Kirsten Vogel" }).getAttribute("href"),
    ).toBe("/#/contacts/p1");
    // NO VERBS on a receipt for a DECISION. The work was agreed to and is
    // done, so a control here would ask the reader to redo it on the one
    // surface that exists to tell them they need not. A correction nobody was
    // asked about is the deliberate exception, covered below.
    //
    // Asserted over the TABLE rather than the panel: Disclosure draws a native
    // <summary> to fold itself, which is not a button role and would let a
    // whole-panel assertion pass while a row carried a verb.
    const history = screen
      .getByText(en["worklist.handled.showHistory"])
      .closest("details");
    expect(history?.open).toBe(false);
    const table = screen.getByRole("table");
    expect(
      table.querySelectorAll("button, input, [role='button']").length,
    ).toBe(0);
    // The record link is the only anchor, so a verb drawn as a link still fails.
    const links = Array.from(table.querySelectorAll("a"), (a) =>
      a.getAttribute("href"),
    );
    expect(links).toEqual(["/#/contacts/p1"]);
  });

  // The one row on this panel that carries a verb, and why it must.
  //
  // A close date the nightly sweep corrected was never staged as a card and
  // never agreed to by anyone. This receipt is its ONLY telling, so if the
  // reader disagrees, the way back has to be here — there is no approvals row
  // to go and reject.
  it("offers the way back on a correction nobody was asked about", async () => {
    stubHandled({
      as_of: "2026-09-05T09:00:00Z",
      truncated: false,
      receipts: [
        {
          id: "01a05500-0000-7000-8000-00000000e004",
          kind: "close_date_correction",
          summary: 'Corrected the close date on "Ablösung Checkout"',
          occurred_at: "2026-09-05T08:00:00Z",
          subject: { type: "deal", id: "d1", label: "Ablösung Checkout" },
          undo: {
            audit_log_id: "01a05500-0000-7000-8000-0000000000a1",
            version: 4,
            reversed: false,
          },
          review: {
            kind: "close_date",
            accepted: false,
            reversed: false,
            version: 4,
            can_undo: true,
            can_accept: true,
            writable: true,
          },
        },
      ],
    });

    render(panel());
    await screen.findByText('Corrected the close date on "Ablösung Checkout"');

    expect(
      await screen.findByRole("button", { name: en["common.undo"] }),
    ).toBeTruthy();
  });

  it("offers no way back on a deal the row scope makes read-only, whatever the grant says", async () => {
    stubHandled({
      as_of: "2026-09-05T09:00:00Z",
      truncated: false,
      receipts: [
        {
          id: "01a05500-0000-7000-8000-00000000e004",
          kind: "close_date_correction",
          summary: 'Corrected the close date on "Ablösung Checkout"',
          occurred_at: "2026-09-05T08:00:00Z",
          subject: { type: "deal", id: "d1", label: "Ablösung Checkout" },
          undo: {
            audit_log_id: "01a05500-0000-7000-8000-0000000000a1",
            version: 4,
            reversed: false,
          },
          review: {
            kind: "close_date",
            accepted: false,
            reversed: false,
            version: 4,
            can_undo: true,
            can_accept: true,
            writable: false,
          },
        },
      ],
    });

    render(panel());
    await screen.findByText('Corrected the close date on "Ablösung Checkout"');

    expect(
      screen.queryByRole("button", { name: en["common.undo"] }),
    ).toBeNull();
  });

  // A correction already put back keeps its row and says so. Dropping the row
  // on success would leave the reader unsure whether their press landed or the
  // list simply moved under them.
  it("says a correction was already put back instead of offering it twice", async () => {
    stubHandled({
      as_of: "2026-09-05T09:00:00Z",
      truncated: false,
      receipts: [
        {
          id: "01a05500-0000-7000-8000-00000000e005",
          kind: "close_date_correction",
          summary: 'Corrected the close date on "Ablösung Checkout"',
          occurred_at: "2026-09-05T08:00:00Z",
          subject: { type: "deal", id: "d1", label: "Ablösung Checkout" },
          undo: {
            audit_log_id: "01a05500-0000-7000-8000-0000000000a2",
            version: 4,
            reversed: true,
          },
        },
      ],
    });

    render(panel());
    await screen.findByText(en["worklist.handled.putBackDone"]);

    expect(
      screen.queryByRole("button", { name: en["common.undo"] }),
    ).toBeNull();
  });

  it("says no record where the act named none", async () => {
    stubHandled({
      as_of: "2026-09-05T09:00:00Z",
      truncated: false,
      receipts: [
        {
          id: "01a05500-0000-7000-8000-00000000e002",
          kind: "rule_ran",
          summary: "Reordered the follow-up queue",
          occurred_at: "2026-09-05T08:00:00Z",
          // Not every act is about a record. An absent subject is a real
          // state, not a missing field.
        },
      ],
    });

    render(panel());
    await screen.findByText("Reordered the follow-up queue");

    expect(screen.getByText(en["worklist.handled.noRecord"])).toBeTruthy();
  });

  // The deal a correction changed, linked, so the reader can judge Undo
  // against Accept with the record one click away.
  it("names and links the deal a correction changed", async () => {
    stubHandled({
      as_of: "2026-09-05T09:00:00Z",
      truncated: false,
      receipts: [
        {
          id: "01a05500-0000-7000-8000-00000000e006",
          kind: "close_date_correction",
          summary: 'Updated close-date confidence on "Ablösung Checkout"',
          occurred_at: "2026-09-05T08:00:00Z",
          subject: { type: "deal", id: "d1", label: "Ablösung Checkout" },
        },
      ],
    });

    render(panel());

    const link = await screen.findByRole("link", { name: "Ablösung Checkout" });
    expect(link.getAttribute("href")).toBe("/#/deals/d1");
    expect(screen.queryByText(en["worklist.handled.noRecord"])).toBeNull();
  });

  // The server leaves the label off a record this reader may not read. The row
  // must not print the id or link into a page that would refuse them.
  it("neither names nor links a record the reader cannot read", async () => {
    stubHandled({
      as_of: "2026-09-05T09:00:00Z",
      truncated: false,
      receipts: [
        {
          id: "01a05500-0000-7000-8000-00000000e007",
          kind: "close_date_correction",
          summary: "Updated close-date confidence",
          occurred_at: "2026-09-05T08:00:00Z",
          subject: { type: "deal", id: "d-hidden" },
        },
      ],
    });

    render(panel());

    expect(
      await screen.findByText(en["worklist.handled.hiddenRecord"]),
    ).toBeTruthy();
    expect(screen.queryByRole("link")).toBeNull();
    expect(screen.queryByText("d-hidden")).toBeNull();
    expect(screen.queryByText(en["worklist.handled.noRecord"])).toBeNull();
  });

  it("admits a bounded read is not everything that was done", async () => {
    stubHandled({
      as_of: "2026-09-05T09:00:00Z",
      truncated: true,
      receipts: [
        {
          id: "01a05500-0000-7000-8000-00000000e003",
          kind: "email_sent",
          summary: "Sent the confirmation",
          occurred_at: "2026-09-05T08:00:00Z",
        },
      ],
    });

    render(panel());
    await screen.findByText("Sent the confirmation");

    // A reader who took this list for everything would close the page
    // believing they had seen it all.
    expect(screen.getByText(en["worklist.handled.truncated"])).toBeTruthy();
  });

  // The COMMON day: an empty list is what most days answer with. The panel
  // draws nothing then, so the queue's own sentence is the only one.
  it("draws no panel on a day with nothing done", async () => {
    stubHandled({
      as_of: "2026-09-05T09:00:00Z",
      truncated: false,
      receipts: [],
    });

    const { container } = render(panel());

    await waitFor(() => expect(container.childElementCount).toBe(0));
    expect(screen.queryByText(en["worklist.handled.title"])).toBeNull();
  });

  // An answer carrying no list AT ALL is not a quiet day. `receipts` is
  // required on the wire, so its absence is version skew — and reading it as
  // empty would report a clear receipt over a response nobody could parse, on
  // the one surface a reader checks the product's own acts against.
  it("says it could not be read rather than reporting a clear day", async () => {
    stubHandled({ as_of: "2026-09-05T09:00:00Z", truncated: false });

    render(panel());

    expect(await screen.findByText(en["state.unavailable"])).toBeTruthy();
    expect(screen.queryByText(en["worklist.handled.empty"])).toBeNull();
    expect(screen.queryByRole("table")).toBeNull();
  });

  // A CACHED list outlives the read that failed. The rows stay in the cache
  // while the refetch errors, so a count taken off the payload alone stood in
  // the footer band reporting a total beside a body saying the receipts could
  // not be read — and of those two the number is the one a reader believes.
  it("withholds the count when a refetch over the cached list fails", async () => {
    stubHandled({
      as_of: "2026-09-05T09:00:00Z",
      truncated: false,
      receipts: [
        {
          id: "01a05500-0000-7000-8000-00000000e004",
          kind: "email_sent",
          summary: "Sent the confirmation",
          occurred_at: "2026-09-05T08:00:00Z",
        },
      ],
    });
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    render(panel(client));
    await screen.findByText("Recent changes: 1");

    // Through the panel's OWN query rather than a second render over a failing
    // stub: what has to be reached is the state where the rows are still in the
    // cache and the last read failed, which only a refetch produces.
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({ title: "The receipts could not be read" }),
            {
              status: 502,
              headers: { "content-type": "application/problem+json" },
            },
          ),
      ),
    );
    await act(async () => {
      await client.refetchQueries();
    });

    expect(await screen.findByText(en["state.failed"])).toBeTruthy();
    expect(screen.queryByText(/^Recent changes: \d+$/)).toBeNull();
  });
});

function stubHandled(body: unknown) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async (input: RequestInfo | URL) =>
        new Response(
          JSON.stringify(
            String(input instanceof Request ? input.url : input).endsWith("/me")
              ? meFixture({ allow: { deal: ["read", "update"] } })
              : body,
          ),
          {
            status: 200,
            headers: { "content-type": "application/json" },
          },
        ),
    ),
  );
}

// The client is a parameter for the one test that has to reach the panel's own
// query after it has answered once; every other frame is a first read and does
// not care which client holds it.
function panel(
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } }),
) {
  return (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <HandledForYouPanel />
      </LocaleProvider>
    </QueryClientProvider>
  );
}

describe("a link to the Change history", () => {
  it("lands on the panel once it has read its list, then lets the address go", async () => {
    stubHandled({
      as_of: "2026-09-05T09:00:00Z",
      truncated: false,
      receipts: [
        {
          id: "01a05500-0000-7000-8000-00000000e009",
          kind: "email_sent",
          summary: "Sent the confirmation to Kirsten",
          occurred_at: "2026-09-05T08:00:00Z",
        },
      ],
    });
    const scrolled = vi.fn();
    vi.spyOn(Element.prototype, "scrollIntoView").mockImplementation(function (
      this: Element,
    ) {
      scrolled(this.id);
    });
    window.location.hash = "#/?queue=1&queue_at=history";

    render(panel());
    expect(
      (await screen.findByText("Sent the confirmation to Kirsten")).closest(
        "details",
      )?.open,
    ).toBe(true);

    await waitFor(() =>
      expect(scrolled).toHaveBeenCalledWith(CHANGE_HISTORY_ID),
    );
    expect(document.activeElement?.id).toBe(CHANGE_HISTORY_ID);
    expect(window.location.hash).toBe("#/?queue=1");
  });

  it("lands on the panel's empty sentence when nothing was done", async () => {
    stubHandled({
      as_of: "2026-09-05T09:00:00Z",
      truncated: false,
      receipts: [],
    });
    const scrolled = vi.fn();
    vi.spyOn(Element.prototype, "scrollIntoView").mockImplementation(function (
      this: Element,
    ) {
      scrolled(this.id);
    });
    window.location.hash = "#/?queue=1&queue_at=history";

    render(panel());
    expect(await screen.findByText(en["worklist.handled.empty"])).toBeTruthy();
    await waitFor(() =>
      expect(scrolled).toHaveBeenCalledWith(CHANGE_HISTORY_ID),
    );
    expect(window.location.hash).toBe("#/?queue=1");
    // Still there once the address let go of the panel.
    expect(screen.getByText(en["worklist.handled.empty"])).toBeTruthy();
  });

  it("stays where the reader is when the address names no panel", async () => {
    stubHandled({
      as_of: "2026-09-05T09:00:00Z",
      truncated: false,
      receipts: [
        {
          id: "01a05500-0000-7000-8000-00000000e010",
          kind: "email_sent",
          summary: "Sent the reminder to Kirsten",
          occurred_at: "2026-09-05T08:00:00Z",
        },
      ],
    });
    const scrolled = vi.fn();
    vi.spyOn(Element.prototype, "scrollIntoView").mockImplementation(scrolled);
    window.location.hash = "#/?queue=1";

    render(panel());
    await screen.findByText("Sent the reminder to Kirsten");
    expect(scrolled).not.toHaveBeenCalled();
  });
});

it("keeps an incomplete empty history distinct from nothing done", async () => {
  stubHandled({
    as_of: "2026-11-15T09:00:00Z",
    truncated: false,
    receipts: [],
    sources_unavailable: [{ source: "approval", reason: "withheld" }],
  });
  window.location.hash = "#/?queue=1&queue_at=history";
  render(panel());
  await waitFor(() =>
    expect(screen.queryByText(en["worklist.handled.loading"])).toBeNull(),
  );
  expect(screen.queryByText(en["worklist.handled.empty"])).toBeNull();
  expect(screen.getByText(en["worklist.handled.title"])).toBeTruthy();
});

it("shows a direct automatic change from the common Home result", async () => {
  stubHandled({
    as_of: "2026-11-15T09:00:00Z",
    truncated: false,
    receipts: [
      {
        id: "11111111-1111-7111-8111-111111111111",
        kind: "magic.action.create_contact",
        summary: "",
        occurred_at: "2026-11-15T08:00:00Z",
        completed_change: {
          id: "11111111-1111-7111-8111-111111111111",
          lane: "done",
          occurred_at: "2026-11-15T08:00:00Z",
          summary: { key: "magic.action.create_contact" },
          actor: { type: "system", id: "capture" },
          count: 3,
        },
      },
    ],
  });
  render(panel());
  const user = userEvent.setup();
  await user.click(await screen.findByText(en["worklist.handled.showHistory"]));
  expect(screen.queryByText(en["worklist.handled.empty"])).toBeNull();
  expect(screen.getByText(/Created contact/)).toBeTruthy();
});
