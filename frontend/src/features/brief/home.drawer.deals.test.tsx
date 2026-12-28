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
import { afterEach, expect, it, vi } from "vitest";
import { wholeEnd } from "../../design-system/voiceend";
import { formatTimeOfDay } from "../../format/format";
import { formatDateTime } from "../../format/format.dates";
import { browserZone } from "../../format/timezone";
import { en } from "../../i18n/en";
import { ChannelReplyProvider } from "../../lib/channelreply";
import { type HomeDealRow, homeDealsKey } from "../../lib/homedeals";
import {
  emptyPage,
  jsonResponse,
  render,
  stubApi,
} from "../../testing/brief.testkit";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { meFixture, WRITES_RECORDS } from "../../testing/mefixture";
import { BriefScreen } from "./brief";
import { HomeDealDetail } from "./home.detail";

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

function answer(body: ReturnType<typeof homeDeals>) {
  return stubApi({ "GET /home/deals": () => jsonResponse(body) });
}

/** A group of the front page's Deals section, found by its heading. */
async function dealGroup(title: string) {
  const heading = await screen.findByRole("heading", {
    level: 3,
    name: new RegExp(`^${title}`),
  });
  const group = heading.closest<HTMLElement>(".daily-deal-group");
  if (!group) throw new Error(`no group under ${title}`);
  return within(group);
}

/** A deal's row in the Deals section, with the facts behind it opened. */
async function dealWithDetails(name: string) {
  const row = (await screen.findByText(name)).closest<HTMLElement>(
    ".daily-deal",
  );
  if (!row) throw new Error(`no row for ${name}`);
  const details = within(row).queryByRole("button", {
    name: en["daily.deals.detailsOf"].replace("{name}", name),
  });
  if (!details) throw new Error(`nothing behind Details for ${name}`);
  fireEvent.click(details);
  return within(row);
}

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
  expect(composed).toEqual([]);
  // The drawer drafts only when the reader asks for it, and then for b alone.
  fireEvent.click(
    await within(await screen.findByRole("dialog")).findByRole("button", {
      name: en["daily.draft.start"],
    }),
  );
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
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([
          dealRow("w", "waiting", {
            sentence: {
              made_at: "2026-08-31T05:00:00Z",
              made_by: "model",
              text: "Check the scope with Pat\nConfirm the revised start date.",
            },
          }),
        ]),
      ),
    "GET /me": () =>
      jsonResponse(meFixture({ rowScope: "all", allow: WRITES_RECORDS })),
    "GET /activities": (_, params) => {
      if (params.get("my_meetings"))
        return jsonResponse({
          data: [],
          page: { has_more: false },
          calendar: "connected",
        });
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
  expect(form.getByDisplayValue("Check the scope with Pat")).toBeTruthy();
  expect(form.getByText("Confirm the revised start date.")).toBeTruthy();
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
  const mine = await dealGroup(en["daily.deals.mine"]);
  const accounts = await dealGroup(en["daily.deals.others"]);
  expect(await mine.findByText("Deal owned")).toBeTruthy();
  expect(accounts.queryByText("Deal owned")).toBeNull();
  expect(await accounts.findByText("Mira Weber’s deal")).toBeTruthy();
  expect(accounts.getByText(en["home.colleague.ownerUnnamed"])).toBeTruthy();
  expect(accounts.getByText(en["home.colleague.unowned"])).toBeTruthy();
  expect(document.body.textContent).not.toContain("withheld");
  // A colleague's deal opens its record; it puts no work in the reader's Worklist.
  expect(
    accounts.getByRole("link", { name: "Deal other" }).getAttribute("href"),
  ).toContain("/deals/other");
  expect(screen.queryByRole("dialog")).toBeNull();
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
          task_assignee_id: "sam",
          at: "2026-09-15T15:40:00Z",
        },
        due: { owner: "seller", at: "2099-12-03T12:30:00Z", has_time: false },
      }),
    ]),
  );
  render(<BriefScreen />);
  const shared = await dealGroup(en["daily.deals.others"]);
  expect(
    screen.queryByRole("heading", {
      level: 3,
      name: new RegExp(`^${en["daily.deals.mine"]}`),
    }),
  ).toBeNull();
  const row = await dealWithDetails("Deal team");
  expect(row.getAllByText(/Check delivery dates/).length).toBeGreaterThan(0);
  expect(
    row.getByText("Assigned to Sam May").closest(".fact-line")?.textContent,
  ).toMatch(/^Assigned to Sam May · Task created /);
  expect(row.getByText(/^Due /)).toBeTruthy();
  expect(shared.getByText("Robin Adler’s deal")).toBeTruthy();
  expect(
    shared.queryByText(/Act now|Your follow-up|is answering|Mail is captured/),
  ).toBeNull();
  // No entry of the reader's Worklist stands for it: only its details open here.
  expect(
    shared
      .getAllByRole("button", { name: /Deal team/ })
      .map((button) => button.getAttribute("aria-label")),
  ).toEqual([en["daily.deals.detailsOf"].replace("{name}", "Deal team")]);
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
  const source = await screen.findByText("Mail from Mira Hoff");
  expect(source.closest(".fact-line")?.textContent).toMatch(
    /^Mail from Mira Hoff · \S/,
  );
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
  const row = (await screen.findByText("Deal pending")).closest<HTMLElement>(
    ".daily-deal",
  );
  expect(row?.textContent).toContain(en["home.state.pending"]);
  expect(document.getElementById("brief-today")?.textContent).not.toBe(
    en["daily.priority.quiet"],
  );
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
  const quote = await screen.findByText(new RegExp(email));
  expect(quote.closest("[data-voice]")).toBeNull();
  expect(
    screen.getByText(row.sentence.text).closest("[data-voice]"),
  ).not.toBeNull();
  const card = await dealWithDetails(row.name);
  expect(card.getByText(/Mail from Ari Chan/)).toBeTruthy();
  fireEvent.click(card.getByRole("button", { name: row.name }));
  const dialog = await screen.findByRole("dialog");
  await waitFor(() => expect(dialog.textContent).toContain(email));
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
    expect(screen.queryByText(en["daily.priority.quiet"])).toBeNull();
    window.location.hash = "#/home?queue=1";
    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByText(en["home.drawer.nothingNow"]),
    ).toBeTruthy();
    window.location.hash = "#/home";
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  },
);

it("dates a delivery failure the drawer still shows after a refresh failed", async () => {
  let fail = false;
  const row = dealRow("mail", "waiting", {
    source: {
      kind: "exchange",
      activity_kind: "email",
      delivery_issue: "bounced",
    },
  });
  stubApi({
    "GET /home/deals": () =>
      fail
        ? jsonResponse({ title: "unavailable" }, 503)
        : jsonResponse(homeDeals([row])),
  });
  window.location.hash = "#/home?queue=1";
  const { client } = render(<BriefScreen />);
  const dialog = within(await screen.findByRole("dialog"));
  const warning = await dialog.findByText(
    new RegExp(en["home.state.failedDelivery"]),
  );
  expect(warning.textContent).not.toMatch(/Last known values/);
  fail = true;
  await act(() => client.refetchQueries({ queryKey: homeDealsKey }));
  await waitFor(() =>
    expect(warning.textContent).toMatch(/Last known values, as of/),
  );
});

it("does not attribute the task title to the model after the reason is cleared", () => {
  const row = dealRow("quiet", "waiting", {
    sentence: { text: "", made_by: "model", made_at: "2026-08-31T06:42:00Z" },
    source: { kind: "task", task_title: "Check the timeline" },
  });
  const { rerender } = render(<HomeDealDetail row={row} />);
  expect(screen.queryByText(/^AI summary/)).toBeNull();
  rerender(
    <HomeDealDetail
      row={{
        ...row,
        sentence: { ...row.sentence, text: "The buyer presents tomorrow." },
      }}
    />,
  );
  expect(screen.getByText(/^AI summary/)).toBeTruthy();
});

it.each([0, 2])(
  "anchors the timestamp with %i updates to the right source",
  async (fresh) => {
    const brief = "2026-08-31T06:00:00Z";
    const reviewed = "2026-08-31T14:00:00Z";
    const day = homeDeals([dealRow("a", "waiting")], [], {
      brief_generated_at: brief,
      review: { coverage: "complete", as_of: reviewed, decisions: [] },
    });
    answer({ ...day, counts: { ...day.counts, new_since_brief: fresh } });
    render(<BriefScreen />);
    const time = formatTimeOfDay(reviewed, "en", browserZone());
    const caption = await screen.findByText(/Prepared at/);
    expect(caption.textContent).toContain(time);
    expect(caption.textContent).not.toContain("updates since then");
    expect(document.querySelector(".daily-front-note a")).toBeNull();
  },
);

it("shows the scheduled time once even if a saved rule names yesterday's relative date", async () => {
  const meeting = dealRow("next", "scheduled", {
    ...due(90),
    source: { kind: "meeting", at: inMinutes(90) },
    sentence: {
      made_by: "rule",
      made_at: inMinutes(-1440),
      text: "Next date: tomorrow.",
    },
  });
  answer(homeDeals([meeting]));
  render(<BriefScreen />);
  const title = await screen.findByText("Deal next");
  const row = title.closest(".daily-deal");
  expect(row?.textContent).not.toContain("Next date: tomorrow.");
  expect(row?.querySelector(".daily-deal-meta span")?.textContent).toMatch(
    /\d/,
  );
});

it("opens a routine deal in the drawer even when planning a task is optional", async () => {
  const row = dealRow("routine", "review", {
    counts_for_today: false,
    action: {
      kind: "create_task",
      label: { verb: "create_task", object: "Sam" },
    },
  });
  answer(homeDeals([row]));
  render(<BriefScreen />);
  fireEvent.click(await screen.findByText("Deal routine"));
  expect(await screen.findByRole("dialog")).toBeTruthy();
});

it("keeps a waiting deal visible with the last review and a way to open it", async () => {
  const id = "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d00";
  const why = "Check whether the pilot finished.";
  const asOf = "2026-08-31T05:00:00Z";
  answer(
    homeDeals(
      [
        dealRow(id, "waiting", {
          name: "Pilot",
          sentence: { text: why, made_by: "model", made_at: asOf },
        }),
      ],
      [],
      {
        review: {
          coverage: "pending",
          as_of: asOf,
          first: `deal:${id}`,
          decisions: [{ obligation: `deal:${id}`, action: "check", why }],
        },
      },
    ),
  );
  render(<BriefScreen />);
  const mine = await dealGroup(en["daily.deals.mine"]);
  expect(mine.getByText(why)).toBeTruthy();
  expect(mine.getByText(`Company ${id}`)).toBeTruthy();
  expect(screen.getAllByText(why)).toHaveLength(2);
  expect(
    screen.getByText(
      en["homeReview.prepared"].replace(
        "{when}",
        formatDateTime(asOf, "en", browserZone()),
      ),
    ),
  ).toBeTruthy();
  fireEvent.click(
    screen.getByRole("button", { name: en["task.next.reviewDeal"] }),
  );
  const drawer = within(await screen.findByRole("dialog"));
  expect(
    (await drawer.findByRole("link", { name: "Pilot" })).getAttribute("href"),
  ).toContain(id);
});

it("keeps another holder’s task read-only even when the reader may update activities", async () => {
  const id = "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d00";
  window.location.hash = `#/home?queue=1&queue_item=task:${id}`;
  stubApi({
    "GET /me": () =>
      jsonResponse(meFixture({ rowScope: "all", allow: WRITES_RECORDS })),
    "GET /home/deals": () => jsonResponse(homeDeals([dealRow("w", "waiting")])),
    [`GET /activities/${id}`]: () =>
      jsonResponse({
        id,
        assignee_id: "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d01",
        kind: "task",
        subject: "Confirm revised scope",
        task_type: "reach_out",
        occurred_at: "2026-09-13T08:00:00Z",
        version: 1,
        is_done: false,
        links: [],
      }),
  });
  render(<BriefScreen />);
  const drawer = within(await screen.findByRole("dialog"));
  expect(
    await drawer.findByRole("heading", {
      name: wholeEnd("Confirm revised scope"),
    }),
  ).toBeTruthy();
  expect(
    drawer.queryByRole("button", { name: en["tasks.complete"] }),
  ).toBeNull();
  expect(drawer.queryByRole("button", { name: /draft email/i })).toBeNull();
});

it("opens a seller task from Deals even when its deal has a separate check", async () => {
  const task = "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d00";
  const row = dealRow("0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d01", "act_now", {
    counts_for_today: true,
    action: { kind: "open_task", task_id: task, label: { verb: "Open" } },
    source: {
      kind: "task",
      task_title: "Freight",
      task_instructions: "Compare both shipping options.",
    },
  });
  window.location.hash = `#/home?queue=1&queue_view=deals&queue_item=activity:${task}`;
  answer(
    homeDeals([row], [], {
      plan: {
        mode: "personal",
        items: [
          {
            obligation: `deal:${row.id}`,
            action: "check",
            why: "Ask the engineer about dimensions.",
          },
        ],
      },
    }),
  );
  render(<BriefScreen />);
  const drawer = within(await screen.findByRole("dialog"));
  await waitFor(() =>
    expect(window.location.hash).not.toContain("queue_view=deals"),
  );
  expect(
    (await drawer.findAllByText(/Compare both shipping options/)).length,
  ).toBeGreaterThan(0);
});
