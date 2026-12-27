/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { stubClipboard } from "../../design-system/clipboard-testing";
import { messageText } from "../../design-system/richtext-testing";
import { en } from "../../i18n/en";
import type { HomeDealRow } from "../../lib/homedeals";
import {
  type Call,
  emptyPage,
  jsonResponse,
  type Routes,
  render,
  stubApi,
} from "../../testing/brief.testkit";
import {
  activity202,
  ChannelReplyHost,
  installComposeClock,
  NO_VOICE_PROFILE,
} from "../../testing/compose.testkit";
import {
  dealRow,
  homeDeals,
  leadRow,
  taskRow,
  withLeads,
} from "../../testing/home.fixtures";
import { CONNECTED_ROSTER } from "../../testing/mailroster.testkit";
import { BriefScreen } from "./brief";
import { DailyMoved } from "./daily.moved";
import { beginRound, focusRound } from "./daily.round";
// The drawer loads on first open; a module transform outlasts the fake clock's wait.
import "./home.drawer";

beforeEach(() => {
  installComposeClock();
  window.location.hash = "#/?edition=daily";
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.localStorage.clear();
  window.sessionStorage.clear();
  window.location.hash = "";
});

// A review names its obligations by record kind and UUID, so the rows carry UUIDs.
const uuid = (n: number) =>
  `7c1e2d3f-5a6b-4c7d-8e9f-${String(n).padStart(12, "0")}`;
const A = uuid(1);
const B = uuid(2);

const mailRow = (id: string, rank = 1): HomeDealRow =>
  dealRow(id, "act_now", {
    rank,
    name: "Deal a",
    action: { kind: "email", label: { verb: "Write", object: "Ana" } },
    source: { kind: "request", ref: { type: "activity", id: "mail-a" } },
    contact: {
      id: `contact-${id}`,
      name: "Ana Kessler",
      has_phone: false,
      has_email: true,
      call: { permitted: false, verdict: "unknown", consent_recorded: false },
      email: { permitted: true, verdict: "allowed", consent_recorded: true },
      missing: [],
    },
  } as Partial<HomeDealRow>);

/** Margince's review of the morning, putting one obligation first. */
const reviewFirst = (obligation: string, action: "act" | "check" = "act") => ({
  coverage: "complete" as const,
  as_of: "2026-08-31T05:00:00Z",
  first: obligation,
  decisions: [{ obligation, action, why: "Ana asked for the revised quote." }],
});

const morning = () =>
  homeDeals(
    [mailRow(A), dealRow(B, "act_now", { rank: 2, name: "Deal b" })],
    [],
    { review: reviewFirst(`deal:${A}`) },
  );

function stubMorning(day = morning(), routes: Routes = {}) {
  return stubApi({
    "GET /home/deals": () => jsonResponse(day),
    "GET /connectors": () => jsonResponse(CONNECTED_ROSTER),
    "GET /voice-profiles": () => jsonResponse(NO_VOICE_PROFILE),
    "GET /shared-mailboxes/replyable": () => jsonResponse({ data: [] }),
    "GET /activities": () => jsonResponse(emptyPage),
    [`GET /deals/${A}`]: () => jsonResponse({ id: A, name: "Deal a" }),
    [`GET /deals/${B}`]: () => jsonResponse({ id: B, name: "Deal b" }),
    [`GET /deals/${B}/coverage`]: () => jsonResponse({ stakeholders: [] }),
    ...routes,
    "POST /emails:sign-off": () => jsonResponse({}),
    "PUT /mail-drafts": (body) =>
      jsonResponse({
        ...(body as object),
        id: "draft-a",
        version: 1,
        agent_drafted: false,
        created_at: "2026-08-31T05:00:00Z",
        updated_at: "2026-08-31T05:00:00Z",
      }),
    "GET /mail-drafts": () => new Response(null, { status: 204 }),
    "GET /activities/mail-a": () =>
      jsonResponse({ ...activity202, id: "mail-a", direction: "inbound" }),
    "GET /activities/mail-a/reply-recipient": () =>
      jsonResponse({ address: "ana@kessler.test", mailbox_user_ids: [] }),
    "POST /activities/mail-a/draft-email": () =>
      jsonResponse({
        subject: "Re: Q3",
        body: "Guten Tag Frau Kessler,",
        to: ["ana@kessler.test"],
        ai_generated: true,
        ai_disclosure: "Drafted with AI assistance. Review before sending.",
        draft_ref: "vd-a",
      }),
  });
}

const draftAsks = (calls: ReturnType<typeof stubMorning>) =>
  calls.filter((call) => call.path.endsWith("/draft-email"));

/** The edition's priority opens the Worklist on its own entry, in the Focus tab. */
async function openPriority() {
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  render(
    <ChannelReplyHost>
      <BriefScreen />
    </ChannelReplyHost>,
  );
  await user.click(
    await screen.findByRole("button", { name: en["daily.priority.followUp"] }),
  );
  // The Daily's own row behind the drawer carries the same name.
  const drawer = await screen.findByRole("dialog");
  expect(
    within(drawer).queryByRole("button", { name: en["daily.check.copy"] }),
  ).toBeNull();
  expect(
    await within(drawer).findByRole("heading", { name: "Deal a" }),
  ).not.toBeNull();
  return user;
}

it("opens the priority's own entry and asks for no draft on the way", async () => {
  const calls = stubMorning();
  await openPriority();
  const drawer = screen.getByRole("dialog");
  expect(
    within(drawer)
      .getByRole("button", { name: new RegExp(en["daily.drawer.focus"]) })
      .getAttribute("aria-pressed"),
  ).toBe("true");
  await vi.advanceTimersByTimeAsync(1_000);
  expect(draftAsks(calls)).toEqual([]);
  expect(
    screen.queryByRole("region", { name: en["home.draft.title"] }),
  ).toBeNull();
});

it("replaces a saved round when a new review arrives on the same day", async () => {
  beginRound("2026-08-31", [`deal:${B}`]);
  stubMorning();
  await openPriority();
  expect(
    within(screen.getByRole("dialog"))
      .getByRole("button", { name: new RegExp(en["daily.drawer.focus"]) })
      .getAttribute("aria-pressed"),
  ).toBe("true");
});

it("drafts once, and only when the reader asks for it", async () => {
  const calls = stubMorning();
  const user = await openPriority();
  await user.click(
    screen.getByRole("button", { name: en["daily.draft.start"] }),
  );
  await waitFor(() => expect(messageText("Body")).toContain("Guten Tag"));
  expect(draftAsks(calls)).toHaveLength(1);
});

it("opens an empty draft with no model request when the reader writes it", async () => {
  const calls = stubMorning();
  const user = await openPriority();
  await user.click(
    screen.getByRole("button", { name: en["daily.draft.self"] }),
  );
  expect(
    await screen.findByRole("region", { name: en["home.draft.title"] }),
  ).not.toBeNull();
  await vi.advanceTimersByTimeAsync(1_000);
  expect(draftAsks(calls)).toEqual([]);
});

it("skips to the next entry without marking the first one done", async () => {
  const calls = stubMorning();
  const user = await openPriority();
  await user.click(
    screen.getByRole("button", { name: en["daily.drawer.skip"] }),
  );
  const drawer = screen.getByRole("dialog");
  expect(
    await within(drawer).findByRole("heading", { name: "Deal b" }),
  ).not.toBeNull();
  const queue = screen.getByRole("list", { name: en["brief.queue.title"] });
  expect(within(queue).getByRole("button", { name: /Deal a/ })).not.toBeNull();
  expect(calls.filter((call) => call.method !== "GET")).toEqual([]);
});

const S = uuid(31);

/** A mail the reader sent that nobody answered, due today. */
const sentFollowUp = () => ({
  ...taskRow(S, "The revised quote"),
  source: "awaiting_reply" as const,
  category: "tasks" as const,
  consequence: "none" as const,
  actions: ["open", "reply"] as ("open" | "reply")[],
  subject: { type: "deal" as const, id: A, label: "Deal a" },
  move: { action: "draft_reply" as const, activity_id: S },
  because: [{ kind: "you_wrote_last" as const }],
});

/** Requests that ask the model to write: a mail draft or a follow-up draft. */
const modelAsks = (calls: readonly Call[]) =>
  calls.filter((call) => /draft-email$|follow-up-drafts$/.test(call.path));

it("asks the model for nothing when a sent follow-up opens", async () => {
  const calls = stubMorning(
    homeDeals([], [sentFollowUp()], { review: reviewFirst(`sent:${S}`) }),
  );
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  render(
    <ChannelReplyHost>
      <BriefScreen />
    </ChannelReplyHost>,
  );
  await user.click(
    await screen.findByRole("button", { name: en["daily.priority.followUp"] }),
  );
  const drawer = await screen.findByRole("dialog");
  await waitFor(() =>
    expect(drawer.querySelector(".worklist-why")).not.toBeNull(),
  );
  for (const tab of [en["daily.drawer.waiting"], en["worklist.view.today"]]) {
    await user.click(
      within(drawer).getByRole("button", { name: new RegExp(`^${tab}`) }),
    );
  }
  await user.hover(
    within(drawer).getByRole("button", { name: /The revised quote/ }),
  );
  await vi.advanceTimersByTimeAsync(1_000);
  expect(modelAsks(calls)).toEqual([]);
  expect(
    within(drawer).queryByRole("button", { name: en["daily.draft.start"] }),
  ).toBeNull();
});

const L = uuid(41);

it("asks the model for nothing when a lead opens, on a tab switch, or when the reader writes it", async () => {
  const calls = stubMorning(
    withLeads(homeDeals([], [], { review: reviewFirst(`lead:${L}`) }), [
      leadRow(L, { name: "Ruth Calloway", company: "Marlow Systems" }),
    ]),
  );
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  render(
    <ChannelReplyHost>
      <BriefScreen />
    </ChannelReplyHost>,
  );
  await user.click(
    await screen.findByRole("button", { name: en["daily.priority.inquiry"] }),
  );
  const drawer = await screen.findByRole("dialog");
  for (const tab of [en["daily.drawer.leads"], en["daily.drawer.focus"]]) {
    await user.click(
      within(drawer).getByRole("button", { name: new RegExp(`^${tab}`) }),
    );
  }
  await vi.advanceTimersByTimeAsync(1_000);
  expect(modelAsks(calls)).toEqual([]);
  expect(
    within(drawer).queryByRole("button", { name: en["daily.draft.start"] }),
  ).toBeNull();
  await user.click(
    within(drawer).getByRole("button", {
      name: `${en["home.lead.verb.reply"]}: Ruth Calloway`,
    }),
  );
  await vi.advanceTimersByTimeAsync(1_000);
  expect(modelAsks(calls)).toEqual([]);
});

it("offers no customer draft for a recommendation to check a deal", async () => {
  const check = dealRow(A, "review", {
    ...mailRow(A),
    name: "Deal a",
    sentence: {
      text: "Check the discount with finance before Ana hears back.",
      made_by: "model",
      made_at: "2026-08-31T05:00:00Z",
    },
  });
  const calls = stubMorning(
    homeDeals([check], [], { review: reviewFirst(`deal:${A}`, "check") }),
  );
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  render(
    <ChannelReplyHost>
      <BriefScreen />
    </ChannelReplyHost>,
  );
  await user.click(
    await screen.findByRole("button", { name: en["task.next.reviewDeal"] }),
  );
  const drawer = await screen.findByRole("dialog");
  expect(
    within(drawer).queryByRole("button", { name: en["daily.check.copy"] }),
  ).toBeNull();
  expect(
    await within(drawer).findByRole("heading", { name: "Deal a" }),
  ).not.toBeNull();
  await vi.advanceTimersByTimeAsync(1_000);
  expect(
    within(drawer).queryByRole("button", { name: en["daily.draft.start"] }),
  ).toBeNull();
  expect(
    within(drawer).queryByRole("button", { name: en["daily.draft.self"] }),
  ).toBeNull();
  await user.click(
    within(drawer).getByRole("button", { name: en["daily.check.history"] }),
  );
  expect(window.location.hash).toContain(`/deals/${A}?tab=history`);
  expect(modelAsks(calls)).toEqual([]);
});

const queueList = () =>
  screen.getByRole("list", { name: en["brief.queue.title"] });

const currentKey = () =>
  queueList().querySelector('[aria-current="true"]')?.getAttribute("data-key");

it("counts the round down as its work is done, never moves on alone, and starts the next round only on a press", async () => {
  let day = morning();
  stubMorning(undefined, { "GET /home/deals": () => jsonResponse(day) });
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  const { client } = render(
    <ChannelReplyHost>
      <BriefScreen />
    </ChannelReplyHost>,
  );
  await user.click(
    await screen.findByRole("button", { name: en["daily.priority.followUp"] }),
  );
  const drawer = await screen.findByRole("dialog");
  expect(await within(drawer).findByText("2 left")).not.toBeNull();
  day = homeDeals([dealRow(B, "act_now", { name: "Deal b" })]);
  await client.invalidateQueries();
  expect(await within(drawer).findByText("1 left")).not.toBeNull();
  expect(
    within(drawer).getByRole("heading", {
      name: en["daily.drawer.left.title"],
    }),
  ).not.toBeNull();
  expect(currentKey()).toBeUndefined();
  day = homeDeals([dealRow(uuid(3), "act_now", { name: "Deal c" })]);
  await client.invalidateQueries();
  await user.click(
    await within(drawer).findByRole("button", {
      name: en["daily.drawer.left.back"],
    }),
  );
  expect(
    await within(drawer).findByRole("heading", {
      name: en["daily.round.done"],
    }),
  ).not.toBeNull();
  expect(within(queueList()).queryByText("Deal c")).toBeNull();
  await user.click(
    within(drawer).getByRole("button", {
      name: en["daily.round.next_one"].replace("{count}", "1"),
    }),
  );
  expect(await within(queueList()).findByText("Deal c")).not.toBeNull();
});

it("opens an entry asked for on the list that holds it", async () => {
  stubMorning(
    withLeads(homeDeals([dealRow(B, "act_now", { name: "Deal b" })]), [
      leadRow(L, { name: "Ruth Calloway" }),
    ]),
  );
  window.location.hash = `#/home?queue=1&queue_view=deals&queue_item=lead:${L}`;
  render(<BriefScreen />);
  const drawer = await screen.findByRole("dialog");
  await waitFor(() => expect(currentKey()).toBe(`lead:${L}`));
  expect(
    within(drawer)
      .getByRole("button", { name: new RegExp(`^${en["daily.drawer.leads"]}`) })
      .getAttribute("aria-pressed"),
  ).toBe("true");
});

it("says an asked entry is no longer on the list and selects no other", async () => {
  stubMorning();
  window.location.hash = `#/home?queue=1&queue_item=deal:${uuid(9)}`;
  render(<BriefScreen />);
  const drawer = await screen.findByRole("dialog");
  expect(
    await within(drawer).findByRole("heading", {
      name: en["daily.drawer.left.title"],
    }),
  ).not.toBeNull();
  expect(currentKey()).toBeUndefined();
});

it("returns to the row it showed when the drawer opens again", async () => {
  stubMorning();
  const user = await openPriority();
  await user.click(
    screen.getByRole("button", { name: en["daily.drawer.skip"] }),
  );
  await waitFor(() => expect(currentKey()).toBe(`deal:${B}`));
  await user.keyboard("{Escape}");
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  window.location.hash = "#/home?queue=1&queue_view=focus";
  await screen.findByRole("dialog");
  await waitFor(() => expect(currentKey()).toBe(`deal:${B}`));
});

it("lists the work that waits on someone else under Waiting, and says when there is none", async () => {
  const W = uuid(61);
  stubMorning(
    homeDeals(
      [
        dealRow(B, "act_now", { name: "Deal b" }),
        dealRow(W, "waiting", { name: "Deal w" }),
      ],
      [sentFollowUp()],
    ),
  );
  window.location.hash = "#/home?queue=1&queue_view=waiting";
  render(<BriefScreen />);
  await screen.findByRole("dialog");
  await waitFor(() =>
    expect(
      [...queueList().querySelectorAll(".work-row-title")].map(
        (row) => row.textContent,
      ),
    ).toEqual(["Deal a", "Deal w"]),
  );
  expect(within(queueList()).queryByText("Deal b")).toBeNull();
});

it("says what Waiting lists when nothing waits on anyone", async () => {
  stubMorning();
  window.location.hash = "#/home?queue=1&queue_view=waiting";
  render(<BriefScreen />);
  const drawer = await screen.findByRole("dialog");
  expect(
    await within(drawer).findByRole("heading", {
      name: en["daily.drawer.empty.waiting"],
    }),
  ).not.toBeNull();
});

it("withholds round progress while missing rows may be a read failure", () => {
  const start = { day: "2026-12-01", keys: ["deal:one"] };
  expect(focusRound(start, [], [], false).cleared).toBeNull();
  expect(focusRound(start, [], [], true).cleared).toBe(1);
});

it("offers a combined private note only for checks naming the same colleague", async () => {
  const rows = [A, B].map((id, rank) =>
    dealRow(id, "review", {
      counts_for_today: false,
      action: rank
        ? { kind: "create_task", label: { verb: "create_task", object: "Ana" } }
        : undefined,
      name: rank ? "Second opportunity" : "First opportunity",
      rank,
      sentence: {
        text: rank
          ? "Ask Pat Reed for scope.\n“Did Alex confirm the scope or should we pause?”"
          : 'Ask Pat Reed for timing.\n"Did Alex agree to a March start?" Our last call was in January.',
        made_by: "model",
        made_at: "2026-08-31T05:00:00Z",
      },
      private_check: true,
      source: rank
        ? { kind: "meeting" }
        : {
            kind: "task",
            task_assignee_id: uuid(8),
            task_assignee: "Pat Reed",
            task_title: "Confirm timing",
          },
      colleague: {
        answering: {
          id: rank ? uuid(8) : uuid(9),
          name: rank ? "Pat Reed" : "Alex Lee",
        },
      },
    }),
  );
  stubMorning(
    homeDeals(rows, [], {
      review: {
        ...reviewFirst(`deal:${A}`, "check"),
        decisions: rows.map((row) => ({
          obligation: `deal:${row.id}`,
          action: "check",
          why: row.sentence.text,
        })),
      },
    }),
  );
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  render(<BriefScreen />);
  await user.click(
    await screen.findByRole("button", { name: "Check with Pat Reed" }),
  );
  const drawer = within(await screen.findByRole("dialog"));
  const clipboard = stubClipboard("accepts");
  const first = drawer.getByRole("textbox", { name: en["daily.check.copy"] });
  expect(first).toHaveProperty(
    "value",
    "First opportunity — Did Alex agree to a March start?",
  );
  await user.clear(first);
  await user.type(first, "Any news yet?");
  const both = await drawer.findByRole("button", {
    name: en["daily.check.both"],
  });
  await user.click(both);
  expect(clipboard.written).toEqual([
    "Any news yet?\n\nSecond opportunity — Did Alex confirm the scope or should we pause?",
  ]);
});

const sent = {
  ...sentFollowUp(),
  email_summary: {
    activity_id: S,
    subject: "Service quote",
    preview: "See attached",
    occurred_at: "2026-08-23T06:30:00Z",
    occurred_precision: "instant",
    direction: "outbound",
    counterparty: "Ana",
    attachment_count: 1,
    move: "waiting_for_them",
    display_status: "team",
    version: 1,
  },
} as const;

it("keeps a verified deal attachment separate from milestones and active follow-ups", () => {
  const day = homeDeals([], [sent, sent]);
  const { rerender } = render(<DailyMoved data={day} />);
  expect(screen.getAllByText("Service quote")).toHaveLength(1);
  expect(screen.getByText(en["daily.moved.awaiting"])).toBeTruthy();
  expect(screen.queryByText(en["daily.moved.title"])).toBeNull();
  expect(
    screen
      .getByRole("link", { name: en["daily.moved.mail"] })
      .getAttribute("href"),
  ).toContain(S);
  rerender(<DailyMoved data={{ ...day, review: reviewFirst(`sent:${S}`) }} />);
  expect(screen.queryByText("Service quote")).toBeNull();
  for (const mail of [
    { attachment_count: 0 },
    { display_status: "withheld" as const },
    { direction: "inbound" as const },
    { occurred_at: "2026-06-01T00:00:00Z" },
    { occurred_at: "2026-09-01T00:00:00Z" },
  ]) {
    rerender(
      <DailyMoved
        data={homeDeals(
          [],
          [{ ...sent, email_summary: { ...sent.email_summary, ...mail } }],
        )}
      />,
    );
    expect(screen.queryByText("Service quote")).toBeNull();
  }
});

it("keeps what waits for an answer beside a milestone, and opens the rows past three", async () => {
  const day = homeDeals([], [sent], {
    progress: [1, 2, 3, 4].map((n) => ({
      record_type: "deal" as const,
      record_id: "won-1",
      record_name: "Fleet renewal",
      kind: "won" as const,
      event_id: `m-${n}`,
      occurred_at: `2026-08-2${n}T09:00:00Z`,
    })),
  });
  render(<DailyMoved data={day} />);
  const moved = screen.getByRole("region", { name: en["daily.moved.title"] });
  expect(within(moved).getAllByRole("listitem")).toHaveLength(3);
  await userEvent.click(within(moved).getByRole("button"));
  expect(within(moved).getAllByRole("listitem")).toHaveLength(4);
  const awaiting = screen.getByRole("region", {
    name: en["daily.moved.awaiting"],
  });
  expect(within(awaiting).getByText("Service quote")).toBeTruthy();
});
