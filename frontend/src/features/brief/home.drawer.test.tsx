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
import { ChannelReplyProvider } from "../../lib/channelreply";
import type { HomeDealRow } from "../../lib/homedeals";
import { hideHomeRows } from "../../lib/homerows";
import { readingsDay } from "../../testing/brief.fixtures";
import {
  emptyPage,
  jsonResponse,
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
import { BriefScreen } from "./brief";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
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

function answer(body: ReturnType<typeof homeDeals>) {
  return stubApi({ "GET /home/deals": () => jsonResponse(body) });
}

async function openDrawer() {
  const user = userEvent.setup();
  const button = await screen.findByRole("button", {
    name: en["home.workThrough"],
  });
  await user.click(button);
  const queue = await screen.findByRole("list", {
    name: en["brief.queue.title"],
  });
  return { user, button, queue };
}

const titles = (queue: HTMLElement) =>
  within(queue)
    .getAllByRole("button")
    .map((row) => row.querySelector("b")?.textContent);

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

it("holds as many rows as the button counts and sends no read when it opens", async () => {
  const calls = answer(
    homeDeals(
      [dealRow("a", "act_now", due(30)), dealRow("s", "suggested")],
      [task("t1", "One"), task("t2", "Two")],
    ),
  );
  render(<BriefScreen />);
  await screen.findByRole("button", { name: en["home.workThrough"] });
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
  expect(heading()).toContain("Deal a");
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
      .querySelector<HTMLElement>(".home-task h2");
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
  // The drawer and the top sentence both name the next commitment.
  expect((await screen.findAllByText(/Next: Deal w, /)).length).toBe(2);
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
  );
  render(<BriefScreen />);
  const { user, queue } = await openDrawer();
  expect(screen.getByRole("button", { name: /^System\s*,\s*1$/ })).toBeTruthy();
  await user.click(screen.getByRole("button", { name: /^Decisions\s*,\s*1$/ }));
  await waitFor(() => expect(titles(queue)).toEqual(["A decision"]));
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
    screen.getByRole("button", { name: en["home.workThrough"] }),
  ).toBeTruthy();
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
      expect(panel.querySelector(".worklist-why")).toBeTruthy(),
    );
    if (meeting) expect(panel.querySelector(".emaildetail__body")).toBeTruthy();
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

it("draws the reader's own System view from Home's read, with or without queue_scope=mine", async () => {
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
  window.location.hash = "#/home?queue=1&queue_scope=mine&queue_view=system";
  expect(
    await screen.findByText("Discovery calls failed 2 times"),
  ).toBeTruthy();
  expect(calls.some((call) => call.path === "/worklist")).toBe(false);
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

it("opens a waiting deal outside the queue and keeps the next action available", async () => {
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
  expect(titles(queue)).toEqual(["Deal a"]);
  expect(queue.textContent).toContain("The sentence for a.");
  expect(queue.querySelector('[aria-current="true"]')).toBeNull();
  fireEvent.keyDown(link, { key: "ArrowDown" });
  await waitFor(() =>
    expect(
      queue.querySelector('[aria-current="true"]')?.getAttribute("data-key"),
    ).toBe("deal:a"),
  );
  expect(
    screen.getByRole("button", { name: en["home.workThrough"] }),
  ).toBeTruthy();
});

it("opens the detail for my review without a suggested action", async () => {
  answer(homeDeals([dealRow("own", "review", { counts_for_today: false })]));
  render(<BriefScreen />);
  const title = await screen.findByText("Deal own");
  fireEvent.click(title);
  const panel = within(await screen.findByRole("dialog"));
  expect(
    panel.getByRole("link", { name: en["compose.why.openDeal"] }),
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

it("starts no draft for the first deal while the deal a link names is still arriving", async () => {
  window.location.hash = "#/home?queue=1&queue_item=deal:b";
  const mailed = (id: string, minutes: number) =>
    dealRow(id, "act_now", {
      rank: id === "a" ? 1 : 2,
      ...due(minutes),
      action: { kind: "email", label: { verb: "Reply" } },
    } as Partial<HomeDealRow>);
  answer(homeDeals([mailed("a", 10), mailed("b", 20)]));
  const composed: string[] = [];
  const composer = {
    reply: () => null,
    relink: () => null,
    compose: (props: { entityId: string }) => {
      composed.push(props.entityId);
      return <span>hosted composer</span>;
    },
  };
  render(
    <ChannelReplyProvider composer={composer}>
      <BriefScreen />
    </ChannelReplyProvider>,
  );
  const queue = await screen.findByRole("list", {
    name: en["brief.queue.title"],
  });
  await waitFor(() => {
    const current = queue.querySelector('[aria-current="true"]');
    expect(current?.getAttribute("data-key")).toBe("deal:b");
  });
  await waitFor(() => expect(composed).toContain("b"));
  expect(composed).not.toContain("a");
});

it.each([true, false])(
  "checks the deal for a follow-up before offering a new task (existing %s)",
  async (existing) => {
    window.location.hash = "#/home?queue=1&queue_item=deal:w";
    const taskId = "00000000-0000-7000-8000-00000000a001";
    const calls = stubApi({
      "GET /home/deals": () =>
        jsonResponse(homeDeals([dealRow("w", "waiting")])),
      "GET /me": () =>
        jsonResponse(meFixture({ rowScope: "all", allow: WRITES_RECORDS })),
      "GET /activities": (_, params) => {
        expect(params.get("entity_id")).toBe("w");
        return jsonResponse({
          data: existing
            ? [
                {
                  id: taskId,
                  kind: "task",
                  subject: "Send contract",
                  is_done: false,
                },
              ]
            : [],
          page: { has_more: false },
        });
      },
    });
    render(<BriefScreen />);
    const drawer = within(await screen.findByRole("dialog"));
    if (existing) {
      const open = await drawer.findByRole("button", { name: /Send contract/ });
      expect(
        drawer.queryByRole("button", { name: en["log.addTask"] }),
      ).toBeNull();
      fireEvent.click(open);
      await waitFor(() =>
        expect(
          calls.some((call) => call.path === `/activities/${taskId}`),
        ).toBe(true),
      );
    } else {
      expect(
        await drawer.findByRole("button", { name: en["log.addTask"] }),
      ).toBeTruthy();
    }
    expect(
      calls.some((call) => call.path === "/tasks" && call.method === "POST"),
    ).toBe(false);
  },
);

it("keeps an open Add task form and its draft while the open tasks are read again", async () => {
  window.location.hash = "#/home?queue=1&queue_item=deal:w";
  let release = () => {};
  let reads = 0;
  // The form's own reads; what they answer is not what this case is about.
  const formReads = [
    "GET /records/deal/w/assignments",
    "GET /installation/settings",
    "GET /custom-fields",
    "GET /channel-providers",
  ].map((route) => [route, () => jsonResponse(emptyPage)]);
  stubApi({
    ...Object.fromEntries(formReads),
    "GET /home/deals": () => jsonResponse(homeDeals([dealRow("w", "waiting")])),
    "GET /me": () =>
      jsonResponse(meFixture({ rowScope: "all", allow: WRITES_RECORDS })),
    "GET /activities": () => {
      reads += 1;
      const page = jsonResponse({ data: [], page: { has_more: false } });
      if (reads === 1) return page;
      return new Promise<Response>((resolve) => {
        release = () => resolve(page);
      });
    },
  });
  const { client } = render(<BriefScreen />);
  const drawer = within(await screen.findByRole("dialog"));
  fireEvent.click(
    await drawer.findByRole("button", { name: en["log.addTask"] }),
  );
  const form = within(
    await screen.findByRole("dialog", { name: en["log.addTask"] }),
  );
  const subject = (await form.findAllByRole("textbox"))[0];
  fireEvent.change(subject, { target: { value: "Send the contract" } });

  const refetch = client.refetchQueries({
    queryKey: ["activities", "deal", "w", "open-tasks"],
  });
  await waitFor(() => expect(reads).toBe(2));
  expect(screen.getByRole("dialog", { name: en["log.addTask"] })).toBeTruthy();
  expect((subject as HTMLInputElement).value).toBe("Send the contract");
  release();
  await act(() => refetch);
  expect(subject.isConnected).toBe(true);
});

it("waits for its own read of the open tasks before it offers Add task over a cached empty list", async () => {
  window.location.hash = "#/home?queue=1&queue_item=deal:w";
  let release = () => {};
  stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals([dealRow("w", "waiting")])),
    "GET /me": () =>
      jsonResponse(meFixture({ rowScope: "all", allow: WRITES_RECORDS })),
    "GET /activities": () =>
      new Promise<Response>((resolve) => {
        release = () =>
          resolve(
            jsonResponse({
              data: [{ id: "t", kind: "task", subject: "Send contract" }],
              page: { has_more: false },
            }),
          );
      }),
  });
  const { client } = render(<BriefScreen />);
  client.setQueryData(["activities", "deal", "w", "open-tasks"], []);
  const drawer = within(await screen.findByRole("dialog"));
  await drawer.findByRole("link", { name: en["compose.why.openDeal"] });
  expect(drawer.queryByRole("button", { name: en["log.addTask"] })).toBeNull();
  release();
  expect(
    await drawer.findByRole("button", { name: /Send contract/ }),
  ).toBeTruthy();
  expect(drawer.queryByRole("button", { name: en["log.addTask"] })).toBeNull();
});

it("keeps the next deals in reach after the last action", async () => {
  window.location.hash = "#/home?queue=1";
  answer(
    homeDeals([dealRow("w", "waiting")], [], {
      work_next: [{ id: "w", name: "Deal w", reason: "Quiet for weeks." }],
    }),
  );
  render(<BriefScreen />);
  const drawer = await screen.findByRole("dialog");
  expect(await within(drawer).findByText("Quiet for weeks.")).toBeTruthy();
});

it("separates my deals from other owners at my companies and respects withheld names", async () => {
  const deals = [
    dealRow("owned", "waiting", { reader_role: "both" }),
    dealRow("other", "waiting", {
      reader_role: "account_owner",
      colleague: { answering: { id: "colleague", name: "Mira Weber" } },
    }),
    dealRow("private", "scheduled", {
      reader_role: "account_owner",
      colleague: { answering: { id: "withheld", name: "" } },
    }),
    dealRow("vacant", "waiting", { reader_role: "account_owner" }),
  ];
  answer(homeDeals(deals));
  render(<BriefScreen />);
  const mine = within(
    await screen.findByRole("region", { name: en["home.deals.mine"] }),
  );
  const accounts = within(
    screen.getByRole("region", { name: en["home.deals.accounts"] }),
  );
  expect(mine.getByText("Deal owned")).toBeTruthy();
  expect(accounts.queryByText("Deal owned")).toBeNull();
  expect(accounts.getByText("Mira Weber’s deal")).toBeTruthy();
  expect(accounts.getByText(en["home.colleague.ownerUnnamed"])).toBeTruthy();
  expect(accounts.getByText(en["home.colleague.unowned"])).toBeTruthy();
  expect(document.body.textContent).not.toContain("withheld");
  fireEvent.click(accounts.getByText("Deal other"));
  const drawer = within(await screen.findByRole("dialog"));
  expect(drawer.getByText("Mira Weber’s deal")).toBeTruthy();
  expect(drawer.queryByRole("button", { name: en["log.addTask"] })).toBeNull();
});

it("shows a shared account's deadline and task without assigning the reader work", async () => {
  answer(
    homeDeals([
      dealRow("team", "act_now", {
        reader_role: "account_owner",
        counts_for_today: false,
        mail_coverage_partial: true,
        colleague: { answering: { id: "teamowner", name: "Robin Adler" } },
        source: {
          kind: "task",
          activity_kind: "task",
          task_title: "Check delivery dates",
          task_assignee: "Sam May",
          at: "2026-09-15T15:40:00Z",
        },
        due: { owner: "seller", at: "2026-12-03T12:30:00Z", has_time: false },
      }),
    ]),
  );
  render(<BriefScreen />);
  const shared = within(
    await screen.findByRole("region", { name: en["home.deals.accounts"] }),
  );
  expect(screen.getByText(en["home.deals.noOwned"])).toBeTruthy();
  expect(shared.getByText("Check delivery dates")).toBeTruthy();
  expect(shared.getByText(/Assigned to Sam May · Task created/)).toBeTruthy();
  expect(shared.getByText(/^Due /)).toBeTruthy();
  expect(shared.getByText("Robin Adler’s deal")).toBeTruthy();
  expect(
    shared.queryByText(/Act now|Your follow-up|is answering|Mail is captured/),
  ).toBeNull();
  expect(screen.getByRole("button", { name: /^Act now\s*0/ })).toBeTruthy();
});

it("dates the review from its email even if it predates the brief", async () => {
  answer(
    homeDeals([
      dealRow("review", "review", {
        source: {
          kind: "review",
          activity_kind: "email",
          at: "2026-03-18T09:30:00Z",
          party: { id: "contact", name: "Mira Hoff" },
        },
      }),
    ]),
  );
  render(<BriefScreen />);
  expect(await screen.findByText(/Mail from Mira Hoff · /)).toBeTruthy();
  expect(screen.queryByText(/New since the morning brief/)).toBeNull();
  expect(screen.queryByText("The sentence for review.")).toBeNull();
});

it("keeps the summary when the reader has one for the cited mail", async () => {
  const row = dealRow("summarized", "review", {
    source: {
      kind: "review",
      activity_kind: "email",
      at: "2026-03-18T09:30:00Z",
    },
  });
  const sentence = {
    ...row.sentence,
    made_by: "model" as const,
    text: "Mira asked for the updated delivery schedule.",
  };
  answer(homeDeals([{ ...row, sentence }]));
  render(<BriefScreen />);
  expect(await screen.findByText(sentence.text)).toBeTruthy();
});

it("keeps the unassessed deal visible without declaring the day clear", async () => {
  answer(
    homeDeals([dealRow("pending", "waiting", { assessment_pending: true })]),
  );
  render(<BriefScreen />);
  await screen.findByText("Deal pending");
  expect(document.getElementById("brief-today")?.textContent).toContain(
    en["home.state.pending"],
  );
  expect(screen.queryByText(en["home.sentence.allClear"])).toBeNull();
});

it("shows the buyer's timing beside a real pause without inventing a deadline", async () => {
  const email = "We will reply after the procurement meeting next week.";
  const row = dealRow("hold", "waiting", {
    pause_ends_at: "2026-09-11T09:00:00Z",
    source: {
      kind: "exchange",
      activity_kind: "email",
      email_excerpt: email,
      at: "2026-08-30T10:00:00Z",
      party: { id: "buyer", name: "Ari Chan" },
    },
  });
  answer(homeDeals([row]));
  render(<BriefScreen />);
  const text = await screen.findByText(new RegExp(email));
  expect(text.textContent).toContain(row.sentence.text);
  expect(screen.getByText(/Mail from Ari Chan/)).toBeTruthy();
  fireEvent.click(screen.getByText(row.name));
  expect((await screen.findByRole("dialog")).textContent).toContain(email);
});

it.each(["unsent", "bounced"] as const)(
  "files %s email for review without calling it an inbound exchange",
  async (issue) => {
    const row = dealRow("mail", "waiting", {
      source: {
        kind: "exchange",
        activity_kind: "email",
        delivery_issue: issue,
        at: "2026-08-30T10:00:00Z",
        party: { id: "sender", name: "Sam May" },
      },
    });
    answer(homeDeals([row]));
    render(<BriefScreen />);
    expect(
      await screen.findByText(en["home.state.failedDelivery"]),
    ).toBeTruthy();
    expect(screen.queryByText(/Mail from Sam May/)).toBeNull();
    expect(screen.queryByText(en["home.sentence.allClear"])).toBeNull();
    window.location.hash = "#/home?queue=1";
    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByText(en["home.drawer.nothingNow"]),
    ).toBeTruthy();
    window.location.hash = "#/home";
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(screen.getByRole("button", { name: /^Review\s*1/ })).toBeTruthy();
    expect(screen.getByRole("button", { name: /^Act now\s*0/ })).toBeTruthy();
  },
);
