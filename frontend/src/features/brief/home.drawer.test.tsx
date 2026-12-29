/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  act,
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import type { HomeDealRow } from "../../lib/homedeals";
import { hideHomeRows } from "../../lib/homerows";
import { readingsDay } from "../../testing/brief.fixtures";
import {
  emptyPage,
  jsonResponse,
  type Routes,
  render,
  stubApi,
} from "../../testing/brief.testkit";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import {
  CAPTURED_MEETING,
  MEETING_ID,
  stubWithMeetingRead,
} from "../../testing/meetingoutcome.testkit";
import { meFixture, WRITES_RECORDS } from "../../testing/mefixture";
import { ShellWindows } from "../../testing/shellwindows";
import "../../testing/shellwindows.preload";
import { BriefScreen } from "./brief";
import { loadHomeDrawer } from "./brief.queue";
import "../../testing/homepieces";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.localStorage.clear();
  window.sessionStorage.clear();
  window.location.hash = "";
});

const inMinutes = (minutes: number) =>
  new Date(Date.now() + minutes * 60_000).toISOString();

const due = (minutes: number): Partial<HomeDealRow> => ({
  due: { at: inMinutes(minutes), has_time: true, owner: "buyer" },
});

const task = (id: string, title: string) => ({
  ...taskRow(id, title),
  actions: ["complete", "open"] as ("complete" | "open")[],
});

function answer(body: ReturnType<typeof homeDeals>, routes: Routes = {}) {
  return stubApi({ "GET /home/deals": () => jsonResponse(body), ...routes });
}

/** Opens the drawer on its Today list, from the front page's own Worklist link. */
async function openDrawer() {
  const user = userEvent.setup();
  const [button] = await screen.findAllByRole("button", {
    name: en["home.workThrough"],
  });
  if (!button) throw new Error("Home offers no way into the Worklist");
  await user.click(button);
  const today = await within(await screen.findByRole("dialog")).findByRole(
    "button",
    { name: new RegExp(`^${en["worklist.view.today"]}`) },
  );
  if (today.getAttribute("aria-pressed") !== "true") await user.click(today);
  const queue = await screen.findByRole("list", {
    name: en["brief.queue.title"],
  });
  return { user, button, queue };
}

/** A line of a row as it is read, without the breaks the serif adds. */
const read = (line: Element | null) =>
  line?.textContent?.replace(/\s+/g, " ").trim();

/** Each row's first line: the step Margince names, or the record it is about. */
const titles = (queue: HTMLElement) =>
  [...queue.querySelectorAll(".work-row-title")].map(read);

it("lists the earliest deadline first, then the rest in Home's order, and none of the waiting", async () => {
  answer(
    homeDeals(
      [
        dealRow("late", "act_now", { rank: 1, ...due(240) }),
        dealRow("nodue", "suggested", { rank: 2 }),
        dealRow("soon", "review", { rank: 3, ...due(30) }),
        dealRow("wait", "waiting", { rank: 4, ...due(60) }),
        dealRow("sched", "scheduled", { rank: 5, ...due(90) }),
      ],
      [task("t1", "Send the contract")],
    ),
  );
  render(<BriefScreen />);
  const { queue } = await openDrawer();
  expect(titles(queue)).toEqual([
    "Deal soon",
    "Deal late",
    "Deal nodue",
    "Send the contract",
  ]);
  expect(within(queue).queryByText("€12,000")).toBeNull();
});

it("leads a row with the step Margince names in print, else with its record, and draws no mark", async () => {
  answer(
    homeDeals(
      [
        dealRow("a", "act_now", {
          ...due(30),
          source: { kind: "task", task_title: "Send the revised offer" },
        }),
      ],
      [
        {
          ...task("t1", "Book the room"),
          subject: { type: "company", id: "co-9", label: "Northlake Energy" },
        },
        task("t2", "Update the forecast"),
      ],
    ),
  );
  render(<BriefScreen />);
  const { queue } = await openDrawer();
  const lines = [...queue.querySelectorAll(".work-row")].map((row) => [
    read(row.querySelector(".work-row-title")),
    read(row.querySelector(".work-row-detail")),
    row.querySelector(".work-row-time") !== null,
  ]);
  expect(lines).toEqual([
    ["Deal a", "Send the revised offer", true],
    ["Book the room", "Northlake Energy", false],
    ["Update the forecast", undefined, false],
  ]);
  const said = [...queue.querySelectorAll("[data-voice]")];
  expect(said.map(read)).toEqual(["Book the room", "Update the forecast"]);
  expect(said.every((words) => words.hasAttribute("data-paper"))).toBe(true);
  expect(
    queue.querySelector(".badge, .sparks-mark, .work-row-mark"),
  ).toBeNull();
});

it("holds as many rows as the button counts and sends no read when it opens", async () => {
  const calls = answer(
    homeDeals(
      [dealRow("a", "act_now", due(30)), dealRow("s", "suggested")],
      [task("t1", "One"), task("t2", "Two")],
    ),
  );
  render(<BriefScreen />);
  await screen.findAllByRole("button", { name: en["home.workThrough"] });
  const queueReads = () =>
    calls.filter(
      (call) => call.path === "/home/deals" || call.path === "/worklist",
    ).length;
  expect(queueReads()).toBe(1);
  const { queue } = await openDrawer();
  expect(within(queue).getAllByRole("button")).toHaveLength(4);
  expect(queueReads()).toBe(1);
});

it("leaves out a deal whose contact may be neither called nor mailed", async () => {
  const body = homeDeals([
    dealRow("a", "act_now"),
    dealRow("held", "act_now", { counts_for_today: false }),
  ]);
  body.counts.deals_need_you = 1;
  body.counts.work_through = 1;
  answer(body);
  render(<BriefScreen />);
  const { queue } = await openDrawer();
  expect(titles(queue)).toEqual(["Deal a"]);
});

it("moves in the queue with the arrow keys, but not inside a text field", async () => {
  answer(
    homeDeals([
      dealRow("a", "act_now", { rank: 1, ...due(10) }),
      dealRow("b", "act_now", { rank: 2, ...due(20) }),
    ]),
  );
  render(<BriefScreen />);
  const { user, queue } = await openDrawer();
  const heading = () =>
    within(screen.getByRole("dialog"))
      .getAllByRole("heading", { level: 2 })
      .map((h) => h.textContent);
  await waitFor(() => expect(heading()).toContain("Deal a"));
  await user.keyboard("{ArrowDown}");
  await waitFor(() => expect(heading()).toContain("Deal b"));
  const field = document.createElement("input");
  queue.closest(".home-drawer")?.appendChild(field);
  field.focus();
  fireEvent.keyDown(field, { key: "ArrowUp" });
  expect(heading()).toContain("Deal b");
  field.remove();
  await user.keyboard("{ArrowUp}");
  await waitFor(() => expect(heading()).toContain("Deal a"));
});

it("leaves the arrow keys alone in a text area inside the drawer and on the page once the drawer is closed", async () => {
  answer(
    homeDeals([
      dealRow("a", "act_now", { rank: 1, ...due(10) }),
      dealRow("b", "act_now", { rank: 2, ...due(20) }),
    ]),
  );
  render(<BriefScreen />);
  const { user, queue } = await openDrawer();
  const heading = () =>
    within(screen.getByRole("dialog"))
      .getAllByRole("heading", { level: 2 })
      .map((h) => h.textContent);
  await waitFor(() => expect(heading()).toContain("Deal a"));
  const area = document.createElement("textarea");
  queue.closest(".home-drawer")?.appendChild(area);
  area.focus();
  fireEvent.keyDown(area, { key: "ArrowDown" });
  expect(heading()).toContain("Deal a");
  area.remove();
  await user.keyboard("{Escape}");
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  const before = window.location.hash;
  const event = new KeyboardEvent("keydown", {
    key: "ArrowDown",
    bubbles: true,
    cancelable: true,
  });
  document.body.dispatchEvent(event);
  expect(event.defaultPrevented).toBe(false);
  expect(window.location.hash).toBe(before);
});

it("puts focus on the open tab, not on the first one, when the drawer opens", async () => {
  await loadHomeDrawer();
  answer(homeDeals([dealRow("a", "act_now")]));
  render(<BriefScreen />);
  await screen.findAllByRole("button", { name: en["home.workThrough"] });
  window.location.hash = "#/home?queue=1&queue_view=deals";
  await screen.findByRole("dialog");
  await waitFor(() =>
    expect(document.activeElement?.textContent).toContain(
      en["daily.drawer.deals"],
    ),
  );
  expect(document.activeElement?.getAttribute("aria-pressed")).toBe("true");
});

it("returns focus to the opener after the drawer is closed with its own button", async () => {
  answer(homeDeals([dealRow("a", "act_now")]));
  render(<BriefScreen />);
  const { user, button } = await openDrawer();
  await user.click(
    within(screen.getByRole("dialog")).getByRole("button", { name: /^Close/ }),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  await waitFor(() => expect(document.activeElement).toBe(button));
});

it("keeps the same buyer in the panel when Home is read again and the order changes", async () => {
  let flipped = false;
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals(
          flipped
            ? [
                dealRow("b", "act_now", { rank: 1, ...due(5) }),
                dealRow("a", "act_now", { rank: 2, ...due(20) }),
              ]
            : [
                dealRow("a", "act_now", { rank: 1, ...due(10) }),
                dealRow("b", "act_now", { rank: 2, ...due(20) }),
              ],
        ),
      ),
  });
  const { client } = render(<BriefScreen />);
  const { user } = await openDrawer();
  const heading = () =>
    within(screen.getByRole("dialog"))
      .getAllByRole("heading", { level: 2 })
      .map((h) => h.textContent);
  await user.keyboard("{ArrowDown}");
  await waitFor(() => expect(heading()).toContain("Deal b"));
  flipped = true;
  await act(() => client.invalidateQueries());
  await waitFor(() =>
    expect(
      titles(screen.getByRole("list", { name: en["brief.queue.title"] })),
    ).toEqual(["Deal b", "Deal a"]),
  );
  expect(heading()).toContain("Deal b");
});

it("sends nothing and finishes nothing when Enter is pressed in a task's view", async () => {
  const calls = stubApi({
    "GET /home/deals": () =>
      jsonResponse(homeDeals([], [task("t1", "Send the contract")])),
    "GET /activities/t1": () =>
      jsonResponse({
        id: "t1",
        kind: "task",
        subject: "Send the contract",
        occurred_at: "2026-09-13T08:00:00Z",
        is_done: false,
        version: 1,
        links: [],
      }),
  });
  render(<BriefScreen />);
  const { user } = await openDrawer();
  const open = await waitFor(() => {
    const main = screen
      .getByRole("dialog")
      .querySelector<HTMLElement>(".home-focus h2");
    if (!main) throw new Error("the panel has no task view");
    return main;
  });
  open.focus();
  await user.keyboard("{Enter}");
  expect(calls.filter((call) => call.method !== "GET")).toEqual([]);
});

it("closes with Escape and hands focus back to the button that opened it", async () => {
  answer(homeDeals([dealRow("a", "act_now")]));
  render(<BriefScreen />);
  const { user, button } = await openDrawer();
  await user.keyboard("{Escape}");
  await waitFor(() => expect(window.location.hash).not.toContain("queue=1"));
  await waitFor(() => expect(document.activeElement).toBe(button));
});

it("says nothing is due now, and what comes next, rather than all clear", async () => {
  answer(homeDeals([dealRow("w", "waiting", due(600))]));
  render(<BriefScreen />);
  window.location.hash = "#/home?queue=1";
  expect(await screen.findByText(en["home.drawer.nothingNow"])).toBeTruthy();
  const drawer = screen.getByRole("dialog");
  expect(await within(drawer).findByText(/Next: Deal w, /)).toBeTruthy();
});

it("says all clear only when every source answered", async () => {
  answer(homeDeals());
  render(<BriefScreen />);
  window.location.hash = "#/home?queue=1";
  expect(await screen.findByText(en["home.drawer.allClear"])).toBeTruthy();
});

it("never says all clear when a source could not be read", async () => {
  answer(
    homeDeals([], [], {
      sections: {
        deals: { state: "failed", failed_sources: ["mail"] },
        leads: { state: "loaded" },
        other_work: { state: "loaded" },
        meetings: { state: "loaded" },
      },
    }),
  );
  render(<BriefScreen />);
  window.location.hash = "#/home?queue=1";
  expect(await screen.findByText(en["home.drawer.nothingNow"])).toBeTruthy();
  expect(screen.queryByText(en["home.drawer.allClear"])).toBeNull();
});

it("shows the System tab only when there are system issues, and Decisions as a cut", async () => {
  answer(
    homeDeals(
      [],
      [
        task("t1", "A task"),
        {
          ...taskRow("a1", "A decision"),
          source: "approval",
          category: "decisions",
          actions: ["decide", "open"],
        },
      ],
      {
        counts: {
          ...homeDeals().counts,
          other_things: 2,
          work_through: 2,
          system_issues: 1,
        },
        system: {
          visible: true,
          state: { state: "loaded" },
          issues: [
            {
              id: "i1",
              kind: "capture",
              occurrences: 1,
              fix: { screen: "system_health" },
            },
          ],
        },
      },
    ),
    // The pane beside the list opens the decision.
    {
      "GET /approvals/a1": () =>
        jsonResponse(
          { title: "Not found", status: 404, code: "not_found" },
          404,
        ),
    },
  );
  render(
    <ShellWindows>
      <BriefScreen />
    </ShellWindows>,
  );
  const { user, queue } = await openDrawer();
  expect(screen.getByRole("button", { name: /^System\s*,\s*1$/ })).toBeTruthy();
  await user.click(screen.getByRole("button", { name: /^Decisions\s*,\s*1$/ }));
  await waitFor(() => expect(titles(queue)).toEqual(["A decision"]));
  expect(await screen.findByText(en["worklist.decision.gone"])).toBeTruthy();
});

it("drops a piece of other work from the queue and the count when it is put down", async () => {
  answer(
    homeDeals(
      [dealRow("a", "act_now", due(60))],
      [task("t1", "Send the quote"), task("t2", "Book the room")],
    ),
  );
  const { client } = render(<BriefScreen />);
  window.location.hash = "#/home?queue=1";
  const queue = await screen.findByRole("list", {
    name: en["brief.queue.title"],
  });
  await waitFor(() => expect(titles(queue)).toHaveLength(3));
  await act(async () => {
    await hideHomeRows(client, [{ source: "task", id: "t1" }]);
  });
  await waitFor(() => expect(titles(queue)).toHaveLength(2));
  expect(within(queue).queryByText("Send the quote")).toBeNull();
  expect(
    screen.getAllByRole("button", { name: en["home.workThrough"] }).length,
  ).toBeGreaterThan(0);
});

const decision = (id: string, source: string, title: string) =>
  ({
    ...taskRow(id, title),
    source,
    category: "decisions",
    actions: ["open"],
  }) as ReturnType<typeof taskRow>;

it("files every decision source under Decisions and opens each one's own detail", async () => {
  answer(
    homeDeals(
      [],
      [
        task("t1", "A task"),
        decision("m1", "dedupe_candidate", "Two entries look alike"),
        decision("q1", "domain_question", "Which domain is yours"),
      ],
    ),
  );
  render(<BriefScreen />);
  const { user, queue } = await openDrawer();
  expect(
    screen.getByRole("button", { name: /^Decisions\s*,\s*2$/ }),
  ).toBeTruthy();
  await user.click(screen.getByRole("button", { name: /^Decisions\s*,\s*2$/ }));
  await waitFor(() =>
    expect(titles(queue)).toEqual([
      "Two entries look alike",
      "Which domain is yours",
    ]),
  );
  for (const title of ["Two entries look alike", "Which domain is yours"]) {
    await user.click(within(queue).getByText(title));
    const panel = document.querySelector(".home-focus") as HTMLElement;
    await waitFor(() =>
      expect(panel.querySelector(".worklist-why")).toBeTruthy(),
    );
    expect(within(panel).queryByRole("button", { name: /^Open:/ })).toBeNull();
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
  }
});

it("offers the row's own verbs in the panel and puts a row down through the shared write", async () => {
  let snoozed = false;
  const calls = stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals(
          [],
          [
            ...(snoozed
              ? []
              : [
                  {
                    ...task("t1", "Send the quote"),
                    dispositions: ["handled", "snooze", "not_mine"] as (
                      | "handled"
                      | "snooze"
                      | "not_mine"
                    )[],
                  },
                ]),
            task("t2", "Book the room"),
          ],
        ),
      ),
    "PUT /activities/t1/disposition": () => {
      snoozed = true;
      return jsonResponse({});
    },
  });
  render(<BriefScreen />);
  const { user, queue } = await openDrawer();
  const panel = () => document.querySelector(".home-focus") as HTMLElement;
  expect(
    await within(panel()).findByRole("button", {
      name: /Dismiss: Send the quote/,
    }),
  ).toBeTruthy();
  await user.click(
    within(panel()).getByRole("button", { name: /Dismiss: Send the quote/ }),
  );
  await waitFor(() =>
    expect(
      calls.some((c) => c.method === "PUT" && c.path.includes("/disposition")),
    ).toBe(true),
  );
  await waitFor(() => expect(titles(queue)).toEqual(["Book the room"]));
});

it.each(["customer_waiting", "meeting", "meeting_outcome"] as const)(
  "reads %s in place without a second Open",
  async (source) => {
    const meeting = source !== "customer_waiting";
    const title = meeting
      ? (CAPTURED_MEETING.subject ?? "Discovery")
      : "Reply to Anna";
    const row = {
      ...taskRow(meeting ? MEETING_ID : "r1", title),
      source,
      actions:
        source === "meeting_outcome"
          ? (["decide", "cancel"] as ("decide" | "cancel")[])
          : ["open" as const],
      version: CAPTURED_MEETING.version,
    };
    stubApi({
      "GET /home/deals": () => jsonResponse(homeDeals([], [row])),
      "GET /custom-fields": () => jsonResponse(emptyPage),
      "GET /attachments": () => jsonResponse(emptyPage),
      "GET /activities": () => jsonResponse(emptyPage),
    });
    const sent: unknown[] = [];
    if (meeting) stubWithMeetingRead(sent);
    render(<BriefScreen />);
    await openDrawer();
    const panel = document.querySelector(".home-focus") as HTMLElement;
    await waitFor(() =>
      expect(
        panel.querySelector(meeting ? ".emaildetail__body" : ".worklist-why"),
      ).toBeTruthy(),
    );
    if (source === "meeting_outcome") {
      expect(
        within(panel).getByRole("button", { name: /^It happened/ }),
      ).toBeTruthy();
      expect(
        within(panel).getByRole("button", { name: "No-show" }),
      ).toBeTruthy();
    }
    expect(within(panel).queryByRole("button", { name: /^Open:/ })).toBeNull();
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
    expect(sent).toEqual([]);
  },
);

it("opens the full Worklist screen for a filter the drawer has no tab for", async () => {
  stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals()),
    "GET /worklist": () => jsonResponse(readingsDay({}, [])),
  });
  render(<BriefScreen />);
  window.location.hash = "#/home?queue=1&filter=customer_waiting";
  await screen.findByRole("dialog", { name: en["brief.queue.title"] });
  expect(document.querySelector(".home-drawer")).toBeNull();
  await waitFor(() =>
    expect(document.querySelector(".brief-queue-body")).not.toBeNull(),
  );
});

it("reaches the full Worklist, and its optional reconnections, from the drawer's foot", async () => {
  stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals([dealRow("a", "act_now")])),
    "GET /worklist": () => jsonResponse(readingsDay({}, [])),
  });
  render(<BriefScreen />);
  const { user } = await openDrawer();
  await user.click(
    screen.getByRole("button", { name: en["home.drawer.fullWorklist"] }),
  );
  expect(window.location.hash).toContain("queue_scope=mine");
  await waitFor(() =>
    expect(document.querySelector(".home-drawer")).toBeNull(),
  );
});

it("leaves the arrow keys to a dialog opened above the drawer", async () => {
  answer(
    homeDeals([
      dealRow("a", "act_now", { rank: 1, ...due(10) }),
      dealRow("b", "act_now", { rank: 2, ...due(20) }),
    ]),
  );
  render(<BriefScreen />);
  const { user } = await openDrawer();
  const heading = () =>
    within(document.querySelector(".home-focus") as HTMLElement)
      .getAllByRole("heading", { level: 2 })
      .map((h) => h.textContent);
  expect(heading()).toContain("Deal a");
  const nested = document.createElement("div");
  nested.setAttribute("role", "dialog");
  const button = document.createElement("button");
  nested.appendChild(button);
  document.body.appendChild(nested);
  button.focus();
  await user.keyboard("{ArrowDown}");
  expect(heading()).toContain("Deal a");
  nested.remove();
  await user.keyboard("{ArrowDown}");
  await waitFor(() => expect(heading()).toContain("Deal b"));
});

it("shows the empty state in the queue step on a phone", async () => {
  answer(homeDeals());
  render(<BriefScreen />);
  window.location.hash = "#/home?queue=1";
  await screen.findByText(en["home.drawer.allClear"]);
  expect(
    document.querySelector(".home-drawer")?.getAttribute("data-step"),
  ).toBe("detail");
});

it("draws the reader's own System tab from Home's read, and the Worklist's System view once queue_scope asks for it", async () => {
  const calls = answer(
    homeDeals([], [], {
      system: {
        visible: true,
        state: { state: "loaded" },
        issues: [
          {
            id: "i1",
            kind: "booking",
            title: "Discovery calls",
            occurrences: 2,
            fix: { screen: "booking_settings" },
          },
        ],
      },
    }),
  );
  render(<BriefScreen />);
  window.location.hash = "#/home?queue=1&queue_view=system";
  expect(await screen.findByText("Discovery calls")).toBeTruthy();
  expect(calls.some((call) => call.path === "/worklist")).toBe(false);
  window.location.hash = "#/home?queue=1&queue_scope=mine&queue_view=system";
  await waitFor(() =>
    expect(calls.some((call) => call.path === "/worklist")).toBe(true),
  );
});

it("selects the row of the deal a link names, also when the queue is read after the link opens", async () => {
  window.location.hash = "#/home?queue=1&queue_item=deal:b";
  answer(
    homeDeals([
      dealRow("a", "act_now", { rank: 1, ...due(10) }),
      dealRow("b", "act_now", { rank: 2, ...due(20) }),
    ]),
  );
  render(<BriefScreen />);
  const queue = await screen.findByRole("list", {
    name: en["brief.queue.title"],
  });
  await waitFor(() => {
    const current = queue.querySelector('[aria-current="true"]');
    expect(current?.getAttribute("data-key")).toBe("deal:b");
  });
  expect(queue.querySelectorAll('[aria-current="true"]')).toHaveLength(1);
});

it("opens a waiting deal on the Waiting list, as Home's view of it, with no mail to start", async () => {
  window.location.hash = "#/home?queue=1&queue_item=deal:w";
  answer(
    homeDeals([
      dealRow("a", "act_now", { rank: 1, ...due(10) }),
      dealRow("w", "waiting", { rank: 2 }),
    ]),
  );
  render(<BriefScreen />);
  const queue = await screen.findByRole("list", {
    name: en["brief.queue.title"],
  });
  const link = await screen.findByRole("link", { name: "Open deal" });
  expect(link.getAttribute("href")).toContain("w");
  await waitFor(() => expect(titles(queue)).toEqual(["Deal w"]));
  expect(
    screen
      .getByRole("button", {
        name: new RegExp(`^${en["daily.drawer.waiting"]}`),
      })
      .getAttribute("aria-pressed"),
  ).toBe("true");
  expect(
    queue.querySelector('[aria-current="true"]')?.getAttribute("data-key"),
  ).toBe("deal:w");
  expect(
    screen.queryByRole("button", { name: en["daily.draft.start"] }),
  ).toBeNull();
});

it("opens the detail for my review without a suggested action", async () => {
  answer(homeDeals([dealRow("own", "review", { counts_for_today: false })]));
  render(<BriefScreen />);
  const title = await screen.findByText("Deal own");
  fireEvent.click(title);
  const panel = within(await screen.findByRole("dialog"));
  expect(
    await panel.findByRole("link", { name: en["compose.why.openDeal"] }),
  ).toBeTruthy();
});

it("keeps a colleague's earlier deadline outside my work", async () => {
  const body = homeDeals([
    dealRow("c", "act_now", {
      rank: 1,
      reader_role: "account_owner",
      counts_for_today: true,
      ...due(5),
    }),
    dealRow("a", "act_now", { rank: 2, ...due(30) }),
  ]);
  body.counts.deals_need_you = 2;
  body.counts.work_through = 2;
  answer(body);
  render(<BriefScreen />);
  const { queue } = await openDrawer();
  expect(titles(queue)).toEqual(["Deal a"]);
});

it("opens Focus in review order including a private check and returns to the paper", async () => {
  const user = userEvent.setup();
  const check = "00000000-0000-4000-8000-000000000001";
  const send = "00000000-0000-4000-8000-000000000002";
  answer(
    homeDeals(
      [
        dealRow(send, "act_now", { name: "Offer", rank: 1 }),
        dealRow(check, "waiting", {
          name: "Renewal",
          rank: 2,
          action: undefined,
        }),
      ],
      [],
      {
        review: {
          coverage: "complete",
          first: `deal:${check}`,
          decisions: [
            {
              obligation: `deal:${send}`,
              action: "act",
              why: "Send updated terms.",
            },
            {
              obligation: `deal:${check}`,
              action: "check",
              why: "Ask the owner first.",
            },
          ],
        },
      },
    ),
  );
  render(<BriefScreen />);
  const [open] = await screen.findAllByRole("button", {
    name: en["home.workThrough"],
  });
  if (!open) throw new Error("Missing Worklist link");
  await user.click(open);
  const dialog = await screen.findByRole("dialog");
  const queue = await within(dialog).findByRole("list", {
    name: en["brief.queue.title"],
  });
  expect(titles(queue)).toEqual(["Renewal", "Offer"]);
  await user.keyboard("{Escape}");
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(screen.getAllByText(/Ask the owner first/).length).toBeGreaterThan(0);
});

const CONTACT_ID = "00000000-0000-4000-8000-0000000000c1";

/** A reach-out task on Home, as a private check, a promise, or plain work. */
function stubReachOut(mode: "check" | "promise" | "plain" | "restored") {
  const row = {
    ...task("t1", "Call back Alice"),
    ...((mode === "promise" || mode === "restored") && {
      promise_recipients: [
        {
          claim_id: "claim",
          contact_id: CONTACT_ID,
          display_name: "Alice",
          status: "open" as const,
        },
      ],
    }),
  };
  stubApi({
    // A writer, so the drawer offers its verbs at all.
    "GET /me": () =>
      jsonResponse(meFixture({ rowScope: "all", allow: WRITES_RECORDS })),
    "GET /installation/settings": () => jsonResponse(emptyPage),
    "GET /records/references": () => jsonResponse({ data: [] }),
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([], [row], {
          plan:
            mode === "restored"
              ? {
                  mode: "dated",
                  as_of: "2026-09-12T08:00:00Z",
                  items: [
                    {
                      obligation: "activity:t1",
                      action: "check",
                      priority_only: true,
                      why: "Confirm the delivery date internally.",
                    },
                  ],
                }
              : undefined,
          review: {
            coverage: "complete",
            first: "activity:t1",
            decisions: [
              {
                obligation: "activity:t1",
                action: mode === "check" ? "check" : "act",
                why: "Alice asked for a call back.",
              },
            ],
          },
        }),
      ),
    "GET /activities/t1": () =>
      jsonResponse({
        id: "t1",
        kind: "task",
        writable: true,
        subject: "Call back Alice",
        task_type: "reach_out",
        occurred_at: "2026-09-13T08:00:00Z",
        is_done: false,
        version: 1,
        links: [{ entity_type: "contact", entity_id: CONTACT_ID }],
      }),
    [`GET /contacts/${CONTACT_ID}`]: () =>
      jsonResponse({
        id: CONTACT_ID,
        full_name: "Alice Brandt",
        primary_email: "alice@example.com",
        phones: [{ id: "ph-1", phone: "+49 30 1234567", is_primary: true }],
        archived_at: null,
      }),
  });
}

/** Every way to reach the task's contact the drawer shows right now. */
const contactWays = () =>
  screen.queryAllByRole("link", {
    name: new RegExp(
      `^(${en["record.verb.call"]}|${en["record.verb.email"]}|${en["task.next.openContact"]})$`,
    ),
  });

it.each([
  ["plain work", "plain", true, true],
  ["a private check", "check", false, false],
  ["a restored private check", "restored", false, false],
  ["a promise", "promise", false, true],
] as const)(
  "offers %s's contact ways in the Home drawer as its contact mode says",
  async (_, mode, inRow, inMore) => {
    stubReachOut(mode);
    render(<BriefScreen />);
    const { user } = await openDrawer();
    const panel = await waitFor(() => {
      const home = document.querySelector<HTMLElement>(".home-focus");
      if (!home?.querySelector(".work-detail-verbs"))
        throw new Error("the panel has no task verbs yet");
      return home;
    });
    await waitFor(() =>
      expect(
        panel.querySelector(".work-detail-verbs .task-next-pending"),
      ).toBeNull(),
    );
    const row = within(panel).queryAllByRole("link", {
      name: en["record.verb.call"],
    });
    expect(row.length > 0).toBe(inRow);
    // Each mode still lets the reader finish the task.
    within(panel).getByRole("button", { name: en["tasks.complete"] });
    await user.click(
      within(panel).getByRole("button", { name: en["tasks.more"] }),
    );
    if (inMore)
      await waitFor(() => expect(contactWays().length).toBeGreaterThan(0));
    else expect(contactWays()).toHaveLength(0);
  },
);
