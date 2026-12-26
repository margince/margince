/** @vitest-environment happy-dom */

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { wholeEnd } from "../../design-system/voiceend";
import { en } from "../../i18n/en";
import type { Receipt } from "../../lib/handled";
import { homeDoneKey } from "../../lib/homedone";
import {
  jsonResponse,
  render,
  stubApi,
  writes,
} from "../../testing/brief.testkit";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { renderHome } from "../../testing/home.testkit";
import { meFixture } from "../../testing/mefixture";
import { automaticStageReceipt } from "../../testing/worklist.receiptreview.fixtures";
import {
  DONE_PREVIEW_DEALS,
  DONE_REVIEW_PARAM,
  DoneForYou,
} from "./brief.doneforyou";

type Bundle = components["schemas"]["MarginceChangeBundle"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  // The list of all deals' dial and the last bulk Undo outlive a render, as they
  // outlive a reload.
  globalThis.localStorage.clear();
  window.location.hash = "";
});

const dealId = (n: number) => `00000000-0000-4000-8000-0000000000${10 + n}`;
const auditId = (n: number, c = 0) =>
  `00000000-0000-7000-8000-00000000${100 + n}${c}`;

// A change on deal n as a current server sends it. The change, its reason and
// the customer's words each travel in a field of their own.
function change(n: number, c = 0, patch: Partial<Receipt> = {}): Receipt {
  const id = auditId(n, c);
  return {
    ...automaticStageReceipt,
    id,
    summary: `Closed "Deal ${n}" as lost — reason ${n}.${c}`,
    headline: `Closed "Deal ${n}" as lost`,
    reason: `reason ${n}.${c}`,
    subject: { type: "deal", id: dealId(n), label: `Deal ${n}` },
    undo: { audit_log_id: id, version: 7, reversed: false },
    ...patch,
  };
}

function bundle(n: number, audits: string[]): Bundle {
  return {
    deal_id: dealId(n),
    deal_name: `Deal ${n}`,
    version: 7,
    audit_log_ids: audits,
    kinds: ["close_lost"],
    latest_at: "2026-09-13T02:00:00Z",
  };
}

type Done = components["schemas"]["HomeDone"];

// The read as the server sends it. Each deal carries the receipts of its
// listed changes. Listed changes that no receipt holds count as unloaded.
function homeDone(
  receipts: Receipt[],
  bundles: Bundle[],
  over: Partial<Done> = {},
): Done {
  const audit = (r: Receipt) => r.undo?.audit_log_id;
  return {
    as_of: "2026-09-13T08:00:00Z",
    since: "2026-09-12T08:00:00Z",
    base_currency: "EUR",
    deals_total: bundles.length,
    truncated: false,
    deals: bundles.map((b) => {
      const mine = receipts.filter(
        (r) =>
          r.subject?.id === b.deal_id &&
          b.audit_log_ids.includes(audit(r) ?? ""),
      );
      return {
        ...b,
        receipts: mine,
        unloaded: b.audit_log_ids.length - mine.length,
      };
    }),
    maintenance: { count: 0, is_floor: false },
    sources_unavailable: [],
    ...over,
  };
}

function routes(
  receipts: Receipt[],
  bundles: Bundle[],
  undo?: (body: unknown) => Response,
  over: Partial<Done> = {},
) {
  return stubApi({
    "GET /me": () =>
      jsonResponse(meFixture({ allow: { deal: ["read", "update"] } })),
    "GET /home/done": () => jsonResponse(homeDone(receipts, bundles, over)),
    "GET /home/deals": () =>
      jsonResponse(homeDeals([dealRow("active", "review")])),
    ...(undo ? { "POST /deal-corrections/undo": undo } : {}),
  });
}

/**
 * The toggle of a deal's card. The deal's link sits beside it, so the toggle
 * holds no control of its own.
 */
function dealToggle(name: string): HTMLElement {
  const card = screen.getByRole("link", { name }).closest("li");
  const toggle = card?.querySelector("summary");
  if (!(toggle instanceof HTMLElement))
    throw new Error(`no toggle for ${name}`);
  expect(toggle.querySelector("a, button, input")).toBeNull();
  return toggle;
}

const six = Array.from({ length: 6 }, (_, i) => i + 1);

it("shows five deals with their reasons, and every one in the review drawer", async () => {
  routes(
    six.map((n) => change(n)),
    six.map((n) => bundle(n, [auditId(n)])),
  );
  const user = userEvent.setup();
  render(<DoneForYou />);
  const preview = await screen.findByRole("list", {
    name: en["brief.done.dealsLabel"],
  });
  // Past the preview a deal moves to the drawer whole: never a summary that
  // drops its reason or its verbs.
  for (const n of six.slice(0, DONE_PREVIEW_DEALS)) {
    expect(within(preview).getByText(`reason ${n}.0`)).toBeTruthy();
  }
  expect(within(preview).queryByText("reason 6.0")).toBeNull();
  expect(
    await within(preview).findAllByRole("button", { name: "Undo" }),
  ).toHaveLength(DONE_PREVIEW_DEALS);
  // The count is said once, by See all.
  expect(screen.queryByText("6 deals Margince changed")).toBeNull();
  expect(screen.queryByText(/review/i)).toBeNull();

  await user.click(screen.getByRole("button", { name: "See all 6 deals" }));
  const drawer = await screen.findByRole("dialog", {
    name: "6 deals Margince changed",
  });
  for (const n of six) {
    expect(within(drawer).getByText(`reason ${n}.0`)).toBeTruthy();
  }
  expect(within(drawer).getAllByRole("button", { name: "Undo" })).toHaveLength(
    6,
  );
  expect(
    within(drawer).getByRole("button", { name: "Undo changes on 6 deals" }),
  ).toBeTruthy();
});

it("reads what changed, why and the customer's words apart", async () => {
  routes(
    [
      change(1, 0, { customer_quote: "We cancelled the project." }),
      change(2, 0, { kind: "deal_close_lost", reason: undefined }),
      change(3, 0, { reason: undefined }),
    ],
    [bundle(1, [auditId(1)]), bundle(2, [auditId(2)]), bundle(3, [auditId(3)])],
  );
  const user = userEvent.setup();
  render(<DoneForYou />);
  const first = (await screen.findByRole("link", { name: "Deal 1" })).closest(
    "li",
  );
  if (!first) throw new Error("no row for deal 1");
  // The headline carries the change alone, so the reason reads once.
  expect(within(first).getAllByText("reason 1.0")).toHaveLength(1);
  expect(within(first).getByText(en["brief.done.customerWrote"])).toBeTruthy();
  expect(within(first).getByText("We cancelled the project.")).toBeTruthy();
  // A closure says what happened under the deal's linked name, and that its
  // reason is unavailable.
  // Opening the card shows its steps.
  const head = dealToggle("Deal 2");
  await user.click(head);
  const second = head.closest("li");
  if (!second) throw new Error("no row for deal 2");
  expect(within(second).getByText(en["brief.done.markedLost"])).toBeTruthy();
  expect(within(second).queryByText(/Closed "Deal 2"/)).toBeNull();
  expect(within(second).getByText(en["brief.done.noReason"])).toBeTruthy();
  // Any other change with no reason leaves the line out.
  const third = screen.getByRole("link", { name: "Deal 3" }).closest("li");
  if (!third) throw new Error("no row for deal 3");
  expect(within(third).queryByText(en["brief.done.noReason"])).toBeNull();
});

it("says a reason once where the drawn summary already ends in it", async () => {
  routes([change(1, 0, { headline: undefined })], [bundle(1, [auditId(1)])]);
  render(<DoneForYou />);
  await screen.findByRole("link", { name: "Deal 1" });
  await userEvent.setup().click(dealToggle("Deal 1"));
  const card = dealToggle("Deal 1").closest("li");
  expect(card?.querySelectorAll("[data-voice]")).toHaveLength(1);
  expect(card?.textContent?.split(wholeEnd("reason 1.0")).length).toBe(2);
});

it("puts a change and its reason in one bubble", async () => {
  routes([change(1)], [bundle(1, [auditId(1)])]);
  render(<DoneForYou />);
  await screen.findByRole("link", { name: "Deal 1" });
  await userEvent.setup().click(dealToggle("Deal 1"));
  const bubble = screen.getByText("reason 1.0").closest("[data-voice]");
  expect(bubble?.textContent).toContain(
    wholeEnd(en["changes.kind.close_lost"]),
  );
});

it("keeps an older server's summary whole and claims no missing reason", async () => {
  routes(
    [change(1, 0, { headline: undefined, reason: undefined })],
    [bundle(1, [auditId(1)])],
  );
  render(<DoneForYou />);
  await screen.findByRole("link", { name: "Deal 1" });
  const head = dealToggle("Deal 1");
  expect(head.closest("li")?.textContent).toContain(
    wholeEnd("Closed as lost — reason 1.0"),
  );
  expect(screen.queryByText(en["brief.done.noReason"])).toBeNull();
});

it("undoes exactly the changes a deal lists, never one that arrived since", async () => {
  const arrived = auditId(1, 9);
  const calls = routes(
    [change(1, 0), change(1, 1)],
    [bundle(1, [auditId(1, 0), auditId(1, 1), arrived])],
    () =>
      jsonResponse({
        results: [
          {
            deal_id: dealId(1),
            outcome: "undone",
            undone: ["close_lost"],
            kept: [],
          },
        ],
      }),
  );
  const user = userEvent.setup();
  render(<DoneForYou />);
  await user.click(
    await screen.findByRole("button", { name: "Undo 2 changes" }),
  );
  await screen.findByRole("status");
  const posted = writes(calls).find((c) => c.path === "/deal-corrections/undo");
  expect(posted?.body).toEqual({
    items: [
      {
        deal_id: dealId(1),
        version: 7,
        audit_log_ids: [auditId(1, 0), auditId(1, 1)],
      },
    ],
  });
});

it("lists a deal the server counts even when no loaded page holds its changes", async () => {
  routes([], [bundle(1, [auditId(1, 0), auditId(1, 1)])]);
  render(<DoneForYou />);
  expect(
    await screen.findByRole("button", { name: "See 1 deal" }),
  ).toBeTruthy();
  const open = screen.getByRole("link", { name: "View 2 changes" });
  expect(open.getAttribute("href")).toContain(dealId(1));
});

it("reviews all by sending only the shown changes the server still allows", async () => {
  const unseen = auditId(1, 9);
  const editedSince = auditId(1, 1);
  const calls = routes(
    [change(1, 0), change(1, 1), change(2, 0)],
    [
      {
        ...bundle(1, [auditId(1, 0), editedSince, unseen]),
        undoable_audit_log_ids: [auditId(1, 0), unseen],
      },
      bundle(2, [auditId(2, 0)]),
    ],
    () =>
      jsonResponse({
        results: [1, 2].map((n) => ({
          deal_id: dealId(n),
          outcome: "undone",
          undone: ["close_lost"],
          kept: [],
        })),
      }),
  );
  const user = userEvent.setup();
  render(<DoneForYou />);
  await user.click(
    await screen.findByRole("button", { name: "See all 2 deals" }),
  );
  const drawer = await screen.findByRole("dialog");
  await user.click(
    within(drawer).getByRole("button", { name: "Undo changes on 2 deals" }),
  );
  await screen.findAllByRole("status");
  const posted = writes(calls).find((c) => c.path === "/deal-corrections/undo");
  expect(posted?.body).toEqual({
    items: [
      { deal_id: dealId(1), version: 7, audit_log_ids: [auditId(1, 0)] },
      { deal_id: dealId(2), version: 7, audit_log_ids: [auditId(2, 0)] },
    ],
  });
});

it("says the changes did not load and retries the read when it fails", async () => {
  let reads = 0;
  stubApi({
    "GET /me": () =>
      jsonResponse(meFixture({ allow: { deal: ["read", "update"] } })),
    "GET /home/done": () => {
      reads += 1;
      return jsonResponse({ title: "unavailable" }, 503);
    },
  });
  const user = userEvent.setup();
  render(<DoneForYou />);
  const retry = await screen.findByRole("button", { name: en["state.retry"] });
  const before = reads;
  await user.click(retry);
  await waitFor(() => expect(reads).toBeGreaterThan(before));
});

it("keeps routine changes in history even when their count is a floor", async () => {
  const calls = routes([], [], undefined, {
    maintenance: { count: 200, is_floor: true },
  });
  render(<DoneForYou />);
  await waitFor(() =>
    expect(calls.some((call) => call.path === "/home/done")).toBe(true),
  );
  expect(screen.queryByText(en["brief.done.title"])).toBeNull();
});

it("names lost deals with reasons and reveals the others without leaving Home", async () => {
  const user = userEvent.setup();
  routes([], [], undefined, {
    other_deal_changes: [1, 2, 3].map((n) =>
      change(n, 0, { kind: "deal_close_lost" }),
    ),
    maintenance: { count: 4, is_floor: false },
  });
  render(<DoneForYou />);
  expect(await screen.findByRole("link", { name: "Deal 1" })).toBeTruthy();
  expect(screen.getByText("reason 1.0").closest("[data-voice]")).not.toBeNull();
  expect(
    screen.getAllByText(en["brief.done.markedLost"]).length,
  ).toBeGreaterThanOrEqual(2);
  await user.click(screen.getByText("Show 1 more deal marked lost"));
  expect(screen.getByRole("link", { name: "Deal 3" })).toBeTruthy();
});

it("names an unavailable source and does not draw the section as complete", async () => {
  routes([], [], undefined, {
    sources_unavailable: [{ source: "mail", reason: "failed" }],
  });
  render(<DoneForYou />);
  expect(await screen.findByText(/Mail/)).toBeTruthy();
  expect(
    screen.getByRole("heading", { name: en["brief.done.title"] }),
  ).toBeTruthy();
});

it("names each deal a review-all left partly undone, linked to it", async () => {
  routes(
    [change(1), change(2)],
    [bundle(1, [auditId(1)]), bundle(2, [auditId(2)])],
    () =>
      jsonResponse({
        results: [
          {
            deal_id: dealId(1),
            outcome: "refused",
            undone: [],
            kept: [
              {
                audit_log_id: auditId(1),
                kind: "close_lost",
                reason: "changed_since",
              },
            ],
          },
          {
            deal_id: dealId(2),
            outcome: "undone",
            undone: ["close_lost"],
            kept: [],
          },
        ],
      }),
  );
  const user = userEvent.setup();
  render(<DoneForYou />);
  await user.click(
    await screen.findByRole("button", { name: "See all 2 deals" }),
  );
  const drawer = await screen.findByRole("dialog");
  await user.click(
    within(drawer).getByRole("button", { name: "Undo changes on 2 deals" }),
  );
  const list = await screen.findByRole("list", {
    name: en["changes.bulk.unfinished"],
  });
  const links = within(list).getAllByRole("link");
  expect(links.map((link) => link.textContent)).toEqual(["Deal 1"]);
});

it("keeps the drawer's list and its Undo together until the reader asks for new changes", async () => {
  const receipts = [change(1), change(2)];
  const bundles = [bundle(1, [auditId(1)]), bundle(2, [auditId(2)])];
  routes(receipts, bundles);
  const user = userEvent.setup();
  const { client } = render(<DoneForYou />);
  await user.click(
    await screen.findByRole("button", { name: "See all 2 deals" }),
  );
  const drawer = await screen.findByRole("dialog");
  // A third change lands while the drawer is open.
  receipts.push(change(3));
  bundles.push(bundle(3, [auditId(3)]));
  await client.invalidateQueries();
  const showNew = await within(drawer).findByRole("button", {
    name: en["brief.done.showNew"],
  });
  expect(within(drawer).queryByText("reason 3.0")).toBeNull();
  await user.click(showNew);
  expect(await within(drawer).findByText("reason 3.0")).toBeTruthy();
});

it("starts with closed deal cards and opens only the selected deal", async () => {
  routes(
    [change(1), change(2)],
    [bundle(1, [auditId(1)]), bundle(2, [auditId(2)])],
  );
  const user = userEvent.setup();
  render(<DoneForYou />);
  await screen.findByRole("link", { name: "Deal 1" });
  const first = dealToggle("Deal 1");
  const second = dealToggle("Deal 2");
  expect(first.getAttribute("aria-expanded")).toBe("false");
  expect(second.getAttribute("aria-expanded")).toBe("false");
  expect(within(second).queryByText(en["changes.kind.close_lost"])).toBeNull();
  await user.click(second);
  expect(second.getAttribute("aria-expanded")).toBe("true");
  expect(first.getAttribute("aria-expanded")).toBe("false");
  expect(within(second).queryByText(en["changes.kind.close_lost"])).toBeNull();
});

it("shows the stage move in the preview before opening details", async () => {
  const move = change(1, 0, {
    kind: "deal_stage_move",
    headline: 'Moved "Deal 1" from Discovery to Proposal',
  });
  routes([move], [bundle(1, [auditId(1)])]);
  render(<DoneForYou />);
  const text = await screen.findByText("Moved from Discovery to Proposal");
  expect(text.closest("details")).toBeNull();
  expect(text.closest("[data-voice]")).not.toBeNull();
});

it("gives every reason the voice, read from the customer's words or counted by a rule", async () => {
  routes([], [], undefined, {
    other_deal_changes: [
      change(1, 0, { kind: "deal_close_lost", reason_kind: "inference" }),
      change(2, 0, { kind: "deal_close_lost", reason_kind: "rule" }),
    ],
  });
  render(<DoneForYou />);
  const read = await screen.findByText("reason 1.0");
  const counted = screen.getByText("reason 2.0");
  expect(read.closest("[data-voice]")).not.toBeNull();
  expect(counted.closest("[data-voice]")).not.toBeNull();
});

it("says what a change moved without naming the deal it sits under", async () => {
  routes([change(1)], [bundle(1, [auditId(1)])]);
  render(<DoneForYou />);
  const card = (await screen.findByRole("link", { name: "Deal 1" })).closest(
    "li",
  );
  if (!card) throw new Error("no card for deal 1");
  const head = card.querySelector("summary");
  if (!head) throw new Error("no deal preview");
  expect(within(head).queryByText(en["changes.kind.close_lost"])).toBeNull();
  expect(within(card).getByText(en["changes.kind.close_lost"])).toBeTruthy();
  expect(within(card).queryByText(/"Deal 1"/)).toBeNull();
});

it("offers one Undo for every change on a deal and asks for no review", async () => {
  const review = {
    kind: "stage" as const,
    accepted: false,
    reversed: false,
    version: 7,
    can_undo: true,
    can_accept: true,
    writable: true,
  };
  const calls = routes(
    [change(1, 0, { review }), change(1, 1, { review })],
    [bundle(1, [auditId(1, 0), auditId(1, 1)])],
  );
  render(<DoneForYou />);
  expect(
    await screen.findByRole("button", { name: "Undo 2 changes" }),
  ).toBeTruthy();
  expect(screen.queryByText(/review/i)).toBeNull();
  expect(writes(calls)).toEqual([]);
});

const undoneEach = (body: unknown) =>
  jsonResponse({
    results: (body as { items: { deal_id: string }[] }).items.map((item) => ({
      deal_id: item.deal_id,
      outcome: "undone",
      undone: ["close_lost"],
      kept: [],
    })),
  });

it("undoes only the deals left ticked, and starts with every deal ticked", async () => {
  const three = [1, 2, 3];
  const calls = routes(
    three.map((n) => change(n)),
    three.map((n) => bundle(n, [auditId(n)])),
    undoneEach,
  );
  const user = userEvent.setup();
  render(<DoneForYou />);
  await user.click(
    await screen.findByRole("button", { name: "See all 3 deals" }),
  );
  const drawer = await screen.findByRole("dialog");
  const ticks = three.map((n) =>
    within(drawer).getByRole("checkbox", { name: `Undo changes on Deal ${n}` }),
  );
  expect(ticks.map((tick) => (tick as HTMLInputElement).checked)).toEqual([
    true,
    true,
    true,
  ]);
  const all = within(drawer).getByRole("checkbox", {
    name: en["bulk.selectAll"],
  }) as HTMLInputElement;
  await user.click(all);
  expect(
    within(drawer).queryByRole("button", { name: /Undo changes on \d/ }),
  ).toBeNull();
  await user.click(all);
  await user.click(ticks[1] as HTMLElement);
  expect(all.indeterminate).toBe(true);
  await user.click(
    within(drawer).getByRole("button", { name: "Undo changes on 2 deals" }),
  );
  await within(drawer).findByText("Undone on 2 deals.");
  const posted = writes(calls).find((c) => c.path === "/deal-corrections/undo");
  expect(posted?.body).toEqual({
    items: [1, 3].map((n) => ({
      deal_id: dealId(n),
      version: 7,
      audit_log_ids: [auditId(n)],
    })),
  });
});

it("still says what the last Undo of many did after a reload, until the reader clears it", async () => {
  routes(
    [change(1), change(2)],
    [bundle(1, [auditId(1)]), bundle(2, [auditId(2)])],
    () =>
      jsonResponse({
        results: [
          {
            deal_id: dealId(1),
            outcome: "refused",
            undone: [],
            kept: [
              {
                audit_log_id: auditId(1),
                kind: "close_lost",
                reason: "changed_since",
              },
            ],
          },
          {
            deal_id: dealId(2),
            outcome: "undone",
            undone: ["close_lost"],
            kept: [],
          },
        ],
      }),
  );
  const user = userEvent.setup();
  render(<DoneForYou />);
  await user.click(
    await screen.findByRole("button", { name: "See all 2 deals" }),
  );
  await user.click(
    within(await screen.findByRole("dialog")).getByRole("button", {
      name: "Undo changes on 2 deals",
    }),
  );
  await screen.findByText(/Undone on 1 deal\./);
  cleanup();
  window.location.hash = "";

  // The reload: deal 1 still waits, deal 2 is gone from the list.
  routes([change(1)], [bundle(1, [auditId(1)])]);
  render(<DoneForYou />);
  await user.click(await screen.findByRole("button", { name: "See 1 deal" }));
  const drawer = await screen.findByRole("dialog");
  expect(within(drawer).getByText(/Undone on 1 deal\./)).toBeTruthy();
  const unfinished = within(drawer).getByRole("list", {
    name: en["changes.bulk.unfinished"],
  });
  expect(
    within(unfinished)
      .getAllByRole("link")
      .map((link) => link.textContent),
  ).toEqual(["Deal 1"]);
  await user.click(
    within(drawer).getByRole("button", { name: en["changes.bulk.clear"] }),
  );
  expect(
    await within(drawer).findByRole("button", {
      name: "Undo changes on 1 deal",
    }),
  ).toBeTruthy();
  expect(within(drawer).queryByText(/Undone on/)).toBeNull();
});

it("opens the list of all deals from the address, so Back from a deal reopens it", async () => {
  routes(
    [change(1), change(2)],
    [bundle(1, [auditId(1)]), bundle(2, [auditId(2)])],
  );
  window.location.hash = `#/?${DONE_REVIEW_PARAM}=1`;
  const user = userEvent.setup();
  render(<DoneForYou />);
  const drawer = await screen.findByRole("dialog", {
    name: "2 deals Margince changed",
  });
  expect(within(drawer).getByText("reason 2.0")).toBeTruthy();
  await user.keyboard("{Escape}");
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(window.location.hash).not.toContain(DONE_REVIEW_PARAM);
  const trigger = screen.getByRole("button", { name: "See all 2 deals" });
  await waitFor(() => expect(document.activeElement).toBe(trigger));
  await user.click(trigger);
  expect(window.location.hash).toContain(`${DONE_REVIEW_PARAM}=1`);
});

it("links Change history to the Worklist's Change history panel", async () => {
  routes([change(1)], [bundle(1, [auditId(1)])]);
  render(<DoneForYou />);
  const link = await screen.findByRole("link", {
    name: en["brief.done.history"],
  });
  const dials = new URLSearchParams(
    (link.getAttribute("href") ?? "").split("?")[1],
  );
  expect(dials.get("queue")).toBe("1");
  expect(dials.get("queue_at")).toBe("history");
});

it("shows nothing when nothing changed and every source answered", async () => {
  const calls = routes([], []);
  render(<DoneForYou />);
  await waitFor(() =>
    expect(calls.some((call) => call.path === "/home/done")).toBe(true),
  );
  expect(screen.queryByText(en["brief.done.title"])).toBeNull();
});

it("keeps the cached rows and says so when a refresh fails, even for an empty answer", async () => {
  let fail = false;
  stubApi({
    "GET /me": () =>
      jsonResponse(meFixture({ allow: { deal: ["read", "update"] } })),
    "GET /home/done": () =>
      fail
        ? jsonResponse({ title: "unavailable" }, 503)
        : jsonResponse(
            homeDone([change(1)], [bundle(1, [auditId(1)])], {
              maintenance: { count: 2, is_floor: false },
            }),
          ),
  });
  const { client } = render(<DoneForYou />);
  expect(await screen.findByText("reason 1.0")).toBeTruthy();
  fail = true;
  await client.refetchQueries({ queryKey: homeDoneKey });
  expect(await screen.findByText(/Last known values, as of/)).toBeTruthy();
  expect(screen.getByText("reason 1.0")).toBeTruthy();
  expect(screen.queryByRole("button", { name: en["state.retry"] })).toBeNull();
});

it("keeps an empty section up when its refresh failed", async () => {
  let fail = false;
  stubApi({
    "GET /me": () =>
      jsonResponse(meFixture({ allow: { deal: ["read", "update"] } })),
    "GET /home/done": () =>
      fail
        ? jsonResponse({ title: "unavailable" }, 503)
        : jsonResponse(homeDone([], [])),
  });
  const { client } = render(<DoneForYou />);
  await waitFor(() =>
    expect(
      client
        .getQueryCache()
        .findAll({ queryKey: homeDoneKey })
        .some((query) => query.state.status === "success"),
    ).toBe(true),
  );
  fail = true;
  await client.refetchQueries({ queryKey: homeDoneKey });
  expect(await screen.findByText(/Last known values, as of/)).toBeTruthy();
  expect(screen.getByText(en["brief.done.title"])).toBeTruthy();
});

it("freezes the drawer's count, flag and rows together until new changes are accepted", async () => {
  const receipts = [change(1), change(2)];
  const bundles = [bundle(1, [auditId(1)]), bundle(2, [auditId(2)])];
  routes(receipts, bundles);
  const user = userEvent.setup();
  const { client } = render(<DoneForYou />);
  await user.click(
    await screen.findByRole("button", { name: "See all 2 deals" }),
  );
  const drawer = await screen.findByRole("dialog", {
    name: "2 deals Margince changed",
  });
  receipts.push(change(3));
  bundles.push(bundle(3, [auditId(3)]));
  await client.invalidateQueries();
  await within(drawer).findByRole("button", { name: en["brief.done.showNew"] });
  // The title still counts what the frozen rows hold.
  expect(
    screen.getByRole("dialog", { name: "2 deals Margince changed" }),
  ).toBeTruthy();
  await user.click(
    within(drawer).getByRole("button", { name: en["brief.done.showNew"] }),
  );
  expect(
    await screen.findByRole("dialog", { name: "3 deals Margince changed" }),
  ).toBeTruthy();
});

it.each([true, false])(
  "does not promise all deals while the read is cut short (compact %s)",
  async (compact) => {
    routes(
      [change(1), change(2)],
      [bundle(1, [auditId(1)]), bundle(2, [auditId(2)])],
      undefined,
      { truncated: true, deals_total: 7 },
    );
    const user = userEvent.setup();
    render(<DoneForYou compact={compact} />);
    expect(screen.queryByText(/See all/)).toBeNull();
    await user.click(
      await screen.findByRole("button", { name: "See 2 of 7 deals" }),
    );
    expect(
      await screen.findByRole("dialog", {
        name: "2 of 7 deals Margince changed",
      }),
    ).toBeTruthy();
  },
);

it("mounts no legacy read and settles an Undo from /home/done alone", async () => {
  const calls = routes(
    [change(1, 0), change(1, 1)],
    [bundle(1, [auditId(1, 0), auditId(1, 1)])],
    () =>
      jsonResponse({
        results: [
          {
            deal_id: dealId(1),
            outcome: "undone",
            undone: ["close_lost"],
            kept: [],
          },
        ],
      }),
  );
  const user = userEvent.setup();
  render(<DoneForYou />);
  await user.click(
    await screen.findByRole("button", { name: "Undo 2 changes" }),
  );
  await screen.findByRole("status");
  const paths = calls.map((call) => call.path);
  expect(paths).not.toContain("/worklist/handled");
  expect(paths).not.toContain("/deal-corrections/pending");
});

it("reads /home/done again on Home's cadence", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  try {
    const calls = routes([change(1)], [bundle(1, [auditId(1)])]);
    render(<DoneForYou />);
    await screen.findByText("reason 1.0");
    const reads = () =>
      calls.filter((call) => call.path === "/home/done").length;
    const first = reads();
    await vi.advanceTimersByTimeAsync(5 * 60_000 + 1_000);
    await waitFor(() => expect(reads()).toBeGreaterThan(first));
  } finally {
    vi.useRealTimers();
  }
});

it("lists a line per deal with its Undo, and opens the reason and the change card under it", async () => {
  const calls = routes(
    [
      change(1, 0, {
        kind: "deal_close_lost",
        occurred_at: "2026-09-12T12:00:00Z",
      }),
    ],
    [bundle(1, [auditId(1)])],
    undefined,
    {
      other_deal_changes: [
        change(1, 1, {
          headline: 'Moved "Deal 1" from Discovery to Proposal',
          occurred_at: "2026-09-13T00:00:00Z",
        }),
        change(2, 0, { kind: "deal_close_lost" }),
      ],
    },
  );
  render(<DoneForYou compact />);
  const list = await screen.findByRole("list", {
    name: en["brief.done.dealsLabel"],
  });
  const lines = within(list).getAllByRole("listitem");
  expect(lines).toHaveLength(2);
  expect(lines[0]?.textContent).toContain("Moved from Discovery to Proposal");
  expect(lines[0]?.textContent).toContain("1 more");
  expect(lines[1]?.textContent).toContain(en["brief.done.markedLost"]);
  expect(within(list).getAllByRole("button", { name: "Undo" })).toHaveLength(2);
  expect(screen.queryByText("reason 2.0")).toBeNull();
  const user = userEvent.setup();
  const name = within(list).getByRole("button", { name: "Deal 2" });
  await user.click(name);
  expect(name.getAttribute("aria-expanded")).toBe("true");
  expect(within(list).getByText("reason 2.0")).toBeTruthy();
  await user.click(within(list).getByRole("link", { name: "View 1 change" }));
  expect(window.location.hash).toBe(
    `#/home?daily=deals&done_deal=${dealId(2)}`,
  );
  expect(writes(calls)).toEqual([]);
});

it.each([true, false])(
  "opens the linked change beyond the preview with Undo on Daily Deals (open %s)",
  async (open) => {
    const rows = Array.from({ length: 7 }, (_, i) => change(i + 1));
    routes(
      rows,
      open ? rows.map((_, i) => bundle(i + 1, [auditId(i + 1)])) : [],
      undefined,
      open ? {} : { other_deal_changes: rows },
    );
    window.location.hash = "#/home";
    renderHome();
    const user = userEvent.setup();
    const front = within(
      await screen.findByRole("list", { name: en["brief.done.dealsLabel"] }),
    );
    await user.click(screen.getByRole("button", { name: "Show 4 more" }));
    await user.click(front.getByRole("button", { name: "Deal 7" }));
    await user.click(front.getByRole("link", { name: "View 1 change" }));
    const aside = await screen.findByRole("complementary", {
      name: en["brief.done.title"],
    });
    const reason = await within(aside).findByText("reason 7.0");
    const card = reason.closest("article");
    if (!card) throw new Error("Missing change card");
    expect(card.closest("section")).toBeTruthy();
    expect(card.querySelector('[aria-current="true"]')?.textContent).toContain(
      "Deal 7",
    );
    expect(within(card).getByRole("button", { name: "Undo" })).toBeTruthy();
    await waitFor(() =>
      expect(window.location.hash).toBe("#/home?daily=deals"),
    );
    expect(document.activeElement?.contains(reason)).toBe(true);
    if (open) {
      await userEvent.setup().click(dealToggle("Deal 1"));
      expect(aside.querySelectorAll('[aria-current="true"]')).toHaveLength(1);
    }
  },
);

it("counts assignment receipts per visible deal and ignores unrelated records", async () => {
  const row = change(1);
  const ids = [auditId(1), auditId(1, 1), auditId(2)];
  row.completed_change = {
    id: row.id,
    receipt_ids: ids,
    count: 3,
    lane: "done",
    summary: { key: "magic.action.create_assignment" },
    actor: { id: "system", type: "system", label: { key: "magic.by.system" } },
    occurred_at: row.occurred_at,
  };
  stubApi({
    "GET /me": () => jsonResponse(meFixture({ allow: { deal: ["read"] } })),
    "GET /home/done": () =>
      jsonResponse(homeDone([], [], { other_deal_changes: [row] })),
    [`GET /magic/lines/${row.id}/records`]: () =>
      jsonResponse({
        data: [...ids, auditId(3)].map((receipt_id, i) => ({
          receipt_id,
          entity: change([1, 1, 2, 3][i] ?? 3).subject,
        })),
      }),
  });
  render(<DoneForYou compact />);
  await userEvent
    .setup()
    .click(await screen.findByRole("button", { name: "Deal 1" }));
  expect(screen.getByText(/3 assignments made/)).toBeTruthy();
  const times = await screen.findByText("×2");
  expect(times.closest("li")?.textContent).toBe("Deal 1 ×2");
  expect(screen.getByText("Deal 2").closest("li")?.textContent).toBe(
    "Deal 2 ×1",
  );
  expect(screen.queryByText("Deal 3")).toBeNull();
});

it("keeps the known names for failed, large, later and undone groups", async () => {
  const rows = [2, 11, 3, 4].map((count, i) => {
    const row = change(i + 1);
    row.completed_change = {
      id: row.id,
      receipt_ids: Array.from({ length: count }, (_, n) => auditId(i + 1, n)),
      count,
      lane: "done",
      summary: { key: "magic.action.create_assignment" },
      actor: {
        id: "system",
        type: "system",
        label: { key: "magic.by.system" },
      },
      occurred_at: row.occurred_at,
    };
    if (i === 3 && row.undo) row.undo.reversed = true;
    return row;
  });
  const refused = () => new Response(null, { status: 403 });
  const calls = stubApi({
    "GET /me": () => jsonResponse(meFixture({ allow: { deal: ["read"] } })),
    "GET /home/done": () =>
      jsonResponse(homeDone([], [], { other_deal_changes: rows })),
    [`GET /magic/lines/${auditId(1)}/records`]: refused,
    [`GET /magic/lines/${auditId(3)}/records`]: refused,
  });
  render(<DoneForYou compact />);
  const user = userEvent.setup();
  await user.click(await screen.findByRole("button", { name: "Show 1 more" }));
  for (const i of [1, 2, 3, 4])
    await user.click(screen.getByRole("button", { name: `Deal ${i}` }));
  await waitFor(() =>
    expect(calls.filter((c) => c.path.endsWith("/records"))).toHaveLength(2),
  );
  for (const i of [1, 2, 3, 4])
    expect(screen.getByText(`Deal ${i}`)).toBeTruthy();
  expect(screen.getByText(/Undone/i)).toBeTruthy();
});

it("leaves an older bundle in history and publishes the recent change", async () => {
  routes(
    [change(1, 0), change(2, 0)],
    [
      { ...bundle(1, [auditId(1)]), latest_at: "2026-09-01T01:00:00Z" },
      bundle(2, [auditId(2)]),
    ],
  );
  render(<DoneForYou compact />);
  const list = await screen.findByRole("list", {
    name: en["brief.done.dealsLabel"],
  });
  expect(list.textContent).toContain("Deal 2");
  expect(list.textContent).not.toContain("Deal 1");
  expect(
    screen.getByRole("link", { name: en["brief.done.history"] }),
  ).toBeTruthy();
});
