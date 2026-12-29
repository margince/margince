/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { historyAnswer } from "../../testing/scheduledsends.answers";
import {
  type Call,
  mountQueue,
  type Send,
  WAITING,
  waiting,
} from "../../testing/scheduledsends.testkit";

// Wednesday noon on the reader's own calendar, so a week reads the same in any zone.
const NOW = new Date(2026, 8, 2, 12);
const HISTORY = "GET /scheduled-sends/history";
const DAY = 86_400_000;

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"], now: NOW });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

/** A sent message, `days` before now. */
const sent = (index: number, days: number): Send =>
  waiting(index, {
    status: "sent",
    subject: `Sent ${index}`,
    sent_at: new Date(NOW.getTime() - days * DAY - index).toISOString(),
  });

const reads = (calls: readonly Call[]) =>
  calls.filter((call) => call.path.endsWith("/history"));
const drawn = () => document.querySelectorAll("li[data-send]").length;
const headings = () =>
  screen.getAllByRole("heading", { level: 2 }).map((each) => each.textContent);
const openHistory = async (user: ReturnType<typeof userEvent.setup>) =>
  user.click(await screen.findByRole("button", { name: /^History/ }));
const loadMore = () =>
  screen.findByRole("button", { name: en["list.loadMore"] });

it("reads History only once its tab opens, and never with the list", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([WAITING, sent(1, 0)]);
  await screen.findByText(WAITING.subject);
  expect(reads(calls)).toHaveLength(0);
  await openHistory(user);
  expect(await screen.findByText("Sent 1")).toBeTruthy();
  expect(reads(calls)).toHaveLength(1);
});

it("lists a message its author sent by hand under History alone", async () => {
  const user = userEvent.setup();
  const byHand = waiting(1, {
    status: "released",
    delivery_status: "sent_by_hand",
  });
  mountQueue([WAITING, byHand]);
  await screen.findByText(WAITING.subject);
  expect(screen.queryByText(byHand.subject)).toBeNull();
  await openHistory(user);
  expect(await screen.findByText(byHand.subject)).toBeTruthy();
  expect(screen.getByText(en["email.sentByHand"])).toBeTruthy();
});

it("adds the next page under Load more, with one heading for a week that spans both", async () => {
  const user = userEvent.setup();
  // 45 this week, then 25 last week: the page of 50 ends inside last week.
  const rows = Array.from({ length: 70 }, (_, n) => sent(n, n < 45 ? 0 : 5));
  const { calls } = mountQueue([WAITING, ...rows]);
  await openHistory(user);
  const more = await loadMore();
  expect(drawn()).toBe(50);
  const weeks = [en["sched.week.this"], en["sched.week.last"]];
  expect(headings()).toEqual(weeks);

  await user.click(more);
  await waitFor(() => expect(drawn()).toBe(70));
  expect(headings()).toEqual(weeks);
  expect(
    screen.queryByRole("button", { name: en["list.loadMore"] }),
  ).toBeNull();
  expect(reads(calls).map(({ query }) => query.get("limit"))).toEqual([
    "50",
    "50",
  ]);
});

it("puts focus on the first new row once Load more brings the last page by key", async () => {
  const user = userEvent.setup();
  // The page of 50 ends with this week, so the new rows come in a week of their own.
  const rows = Array.from({ length: 60 }, (_, n) => sent(n, n < 50 ? 0 : 5));
  mountQueue([WAITING, ...rows]);
  await openHistory(user);
  (await loadMore()).focus();

  await user.keyboard("{Enter}");

  await waitFor(() => expect(drawn()).toBe(60));
  expect(screen.getByText("Sent 50").closest("li")).toHaveFocus();
});

it("keeps the rows when the next page fails, and loads it on a second press", async () => {
  const user = userEvent.setup();
  const rows = Array.from({ length: 60 }, (_, n) => sent(n, 0));
  let fails = true;
  mountQueue([WAITING, ...rows], undefined, [], {
    [HISTORY]: ({ query }) =>
      query.has("cursor") && fails
        ? Response.json({ title: "Down", status: 503 }, { status: 503 })
        : Response.json(historyAnswer(rows, query)),
  });
  await openHistory(user);
  await user.click(await loadMore());
  expect(await screen.findByText(en["scrollSentinel.failed"])).toBeTruthy();
  expect(drawn()).toBe(50);

  fails = false;
  await user.click(await loadMore());
  await waitFor(() => expect(drawn()).toBe(60));
  expect(screen.queryByText(en["scrollSentinel.failed"])).toBeNull();
});

it.each([503, 403])(
  "keeps the rows and claims no failed refresh while History opens again after a next page answered %s",
  async (status) => {
    const user = userEvent.setup();
    const rows = Array.from({ length: 60 }, (_, n) => sent(n, 0));
    let failed = false;
    let answer: () => void = () => {};
    mountQueue([WAITING, ...rows], undefined, [], {
      [HISTORY]: ({ query }) => {
        if (query.has("cursor") && !failed) {
          failed = true;
          return Response.json({ title: "Refused", status }, { status });
        }
        const page = () => Response.json(historyAnswer(rows, query));
        if (!failed) return page();
        return new Promise<Response>((resolve) => {
          answer = () => resolve(page());
        });
      },
    });
    await openHistory(user);
    await user.click(await loadMore());
    await screen.findByText(en["scrollSentinel.failed"]);

    await user.click(screen.getByRole("button", { name: /^Upcoming/ }));
    await openHistory(user);
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: en["list.loadMore"] }),
      ).toHaveAttribute("aria-busy", "true"),
    );
    expect(drawn()).toBe(50);
    expect(screen.queryByRole("alert")).toBeNull();
    act(answer);
    expect(await loadMore()).toBeTruthy();
    expect(drawn()).toBe(50);
  },
);

it("says History did not load, beside the other tabs, and Retry reads it again", async () => {
  const user = userEvent.setup();
  let fails = true;
  mountQueue([WAITING], undefined, [], {
    [HISTORY]: ({ query }) =>
      fails
        ? Response.json({ title: "Down", status: 503 }, { status: 503 })
        : Response.json(historyAnswer([sent(1, 0)], query)),
  });
  await openHistory(user);
  const retry = await screen.findByRole("button", { name: en["common.retry"] });
  expect(screen.queryByText(en["sched.empty.history"])).toBeNull();
  fails = false;
  await user.click(retry);
  expect(await screen.findByText("Sent 1")).toBeTruthy();
});

it.each([
  ["the server is down", 503, true],
  ["access is refused", 403, false],
])(
  "when a refresh fails because %s, says so and keeps the rows only if they may stay",
  async (_, status, kept) => {
    const user = userEvent.setup();
    let fails = false;
    mountQueue([WAITING], undefined, [], {
      [HISTORY]: ({ query }) =>
        fails
          ? Response.json({ title: "Refused", status }, { status })
          : Response.json(historyAnswer([sent(1, 0)], query)),
    });
    await openHistory(user);
    expect(await screen.findByText("Sent 1")).toBeTruthy();
    fails = true;
    await user.click(screen.getByRole("button", { name: /^Upcoming/ }));
    await openHistory(user);
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(screen.queryByText("Sent 1") !== null).toBe(kept);
    expect(screen.queryByText(en["scrollSentinel.failed"])).toBeNull();
  },
);

it("shows a message deleted from Upcoming when History opens again", async () => {
  const user = userEvent.setup();
  const rows: Send[] = [waiting(1), waiting(2)];
  mountQueue(rows, undefined, [], {
    [`POST /scheduled-sends/${waiting(1).id}/cancel`]: () => {
      rows[0] = waiting(1, {
        status: "cancelled",
        updated_at: NOW.toISOString(),
      });
      return new Response(null, { status: 204 });
    },
  });
  await openHistory(user);
  expect(await screen.findByText(en["sched.empty.history"])).toBeTruthy();
  await user.click(screen.getByRole("button", { name: /^Upcoming/ }));
  await user.click(screen.getByRole("button", { name: "Actions for Quote 1" }));
  await user.click(await screen.findByRole("button", { name: /^Delete: / }));
  await user.click(
    screen.getByRole("button", { name: en["sched.deleteConfirm"] }),
  );
  await waitFor(() => expect(screen.queryByText("Quote 1")).toBeNull());
  await openHistory(user);
  expect(await screen.findByText("Quote 1")).toBeTruthy();
});

it("shows the tabs, not the first-run page, with finished messages only", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([sent(1, 0)]);
  expect(await screen.findByText(en["sched.empty.upcoming"])).toBeTruthy();
  expect(screen.queryByText(en["sched.empty"])).toBeNull();
  await openHistory(user);
  expect(await screen.findByText("Sent 1")).toBeTruthy();
  expect(reads(calls)).toHaveLength(1);
});

it("claims neither face until History says which it is", async () => {
  let answer: () => void = () => {};
  const { calls } = mountQueue([], undefined, [], {
    [HISTORY]: ({ query }) =>
      new Promise<Response>((resolve) => {
        answer = () => resolve(Response.json(historyAnswer([], query)));
      }),
  });
  await waitFor(() => expect(reads(calls)).toHaveLength(1));
  expect(screen.getByText(en["sched.loading"])).toBeTruthy();
  expect(screen.queryByText(en["sched.empty"])).toBeNull();
  expect(screen.queryByText(en["sched.empty.upcoming"])).toBeNull();
  act(answer);
  expect(await screen.findByText(en["sched.empty"])).toBeTruthy();
});

it("does not call the page empty when History could not be read", async () => {
  mountQueue([], undefined, [], {
    [HISTORY]: () =>
      Response.json({ title: "Down", status: 503 }, { status: 503 }),
  });
  expect(await screen.findByText(en["sched.empty.upcoming"])).toBeTruthy();
  expect(screen.queryByText(en["sched.empty"])).toBeNull();
});

it("keeps the tabs on screen while the last open message is deleted", async () => {
  const user = userEvent.setup();
  const rows: Send[] = [WAITING];
  let answer: () => void = () => {};
  const { calls } = mountQueue(rows, undefined, [], {
    [`POST /scheduled-sends/${WAITING.id}/cancel`]: () => {
      rows[0] = { ...WAITING, status: "cancelled" };
      return new Response(null, { status: 204 });
    },
    [HISTORY]: ({ query }) =>
      new Promise<Response>((resolve) => {
        answer = () => resolve(Response.json(historyAnswer(rows, query)));
      }),
  });
  await user.click(
    await screen.findByRole("button", {
      name: `Actions for ${WAITING.subject}`,
    }),
  );
  await user.click(await screen.findByRole("button", { name: /^Delete: / }));
  await user.click(
    within(screen.getByRole("dialog")).getByRole("button", {
      name: en["sched.deleteConfirm"],
    }),
  );
  await waitFor(() => expect(reads(calls)).toHaveLength(1));
  expect(screen.getByText(en["sched.empty.upcoming"])).toBeTruthy();
  act(answer);
  await act(() => new Promise((done) => setImmediate(done)));
  expect(screen.getByRole("button", { name: /^Upcoming/ })).toBeTruthy();
  expect(screen.queryByText(en["sched.empty"])).toBeNull();
});
