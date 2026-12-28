/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeAll, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import type { HomeDealRow } from "../../lib/homedeals";
import { mailSendKey } from "../../lib/mailsending";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import {
  dealRow,
  homeDeals,
  leadRow,
  taskRow,
  withLeads,
} from "../../testing/home.fixtures";
import { BriefScreen } from "./brief";
import type { QueueEntry } from "./home.queue";
import { HomeQueueList } from "./home.queuelist";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

beforeAll(async () => {
  await import("./home.drawer");
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.localStorage.clear();
  window.sessionStorage.clear();
  window.location.hash = "";
});

const LEAD = "7c1e2d3f-5a6b-4c7d-8e9f-000000000009";

/** One task and nine leads to contact, more than a group draws at once. */
const longDay = (over: Parameters<typeof homeDeals>[2] = {}) =>
  withLeads(
    homeDeals([], [taskRow("t1", "Send the contract")], over),
    Array.from({ length: 9 }, (_, at) =>
      leadRow(at === 8 ? LEAD : `l${at + 1}`, {
        name: `Lead ${at + 1}`,
        rank: at,
        state: "attempt_due",
        reply: undefined,
      }),
    ),
  );

async function openToday(day = longDay()) {
  stubApi({ "GET /home/deals": () => jsonResponse(day) });
  window.location.hash = "#/home?queue=1";
  render(<BriefScreen />);
  const queue = await screen.findByRole("list", {
    name: en["brief.queue.title"],
  });
  await waitFor(() => expect(names(queue).length).toBeGreaterThan(0));
  return { queue, user: userEvent.setup() };
}

// The serif ties a short last word to the one before it.
const read = (line: Element | null) => line?.textContent?.replace(/\s+/g, " ");

const names = (queue: HTMLElement) =>
  [...queue.querySelectorAll(".work-row-title")].map(read);

const current = (queue: HTMLElement) =>
  read(queue.querySelector('[aria-current="true"] .work-row-title'));

const headings = (queue: HTMLElement) =>
  within(queue)
    .getAllByRole("heading")
    .map((heading) => heading.textContent);

it("walks the groups in the order drawn and opens a folded one when the arrow key enters it", async () => {
  const { queue, user } = await openToday();
  expect(headings(queue)).toEqual([en["workKind.tasks"], en["workKind.leads"]]);
  expect(names(queue)).toHaveLength(6);
  expect(current(queue)).toBe("Send the contract");
  await user.keyboard("{ArrowDown>5/}");
  await waitFor(() => expect(current(queue)).toBe("Lead 5"));
  expect(names(queue)).toHaveLength(6);
  await user.keyboard("{ArrowDown}");
  await waitFor(() => expect(current(queue)).toBe("Lead 6"));
  expect(names(queue)).toHaveLength(10);
  await waitFor(() =>
    expect(document.activeElement?.getAttribute("data-key")).toBe("lead:l6"),
  );
});

it("skips into the folded part of a group too", async () => {
  const { queue, user } = await openToday();
  await user.click(within(queue).getByRole("button", { name: /Lead 5/ }));
  await user.click(
    screen.getByRole("button", { name: en["daily.drawer.skip"] }),
  );
  await waitFor(() => expect(current(queue)).toBe("Lead 6"));
  expect(names(queue)).toHaveLength(10);
});

it("starts Today with the review's first pick, taken out of its own group", async () => {
  const { queue, user } = await openToday(
    longDay({
      review: {
        coverage: "complete",
        as_of: "2026-08-31T05:00:00Z",
        first: `lead:${LEAD}`,
        decisions: [
          {
            obligation: `lead:${LEAD}`,
            action: "act",
            why: "Asked for a call.",
          },
        ],
      },
    }),
  );
  expect(headings(queue)[0]).toBe(en["daily.drawer.start"]);
  expect(names(queue).slice(0, 3)).toEqual([
    "Lead 9",
    "Send the contract",
    "Lead 1",
  ]);
  expect(
    screen.getByRole("button", { name: /^Today\s*,\s*10$/ }),
  ).not.toBeNull();
  await user.keyboard("{ArrowDown}");
  await waitFor(() => expect(current(queue)).toBe("Send the contract"));
});

it("starts Today with the item Home's card names when there is no review yet", async () => {
  const { queue } = await openToday(
    withLeads(
      homeDeals(
        [
          dealRow("late", "act_now", {
            due: {
              at: "2026-08-20T09:00:00Z",
              has_time: false,
              owner: "seller",
            },
          }),
        ],
        [],
        { review: { coverage: "pending", decisions: [] } },
      ),
      [leadRow("asks")],
    ),
  );
  const card = document.getElementById("brief-today")?.textContent;
  expect(card).toBe("Deal late");
  expect(headings(queue)).toEqual([
    en["daily.drawer.start"],
    en["workKind.reply"],
  ]);
  expect(names(queue)).toEqual([card, "Lead asks"]);
  expect(current(queue)).toBe(card);
});

const asEntry = (
  deal: HomeDealRow,
  reviewAction?: "act" | "check",
): QueueEntry => ({ key: `deal:${deal.id}`, kind: "deal", deal, reviewAction });

const detailOf = (key: string) =>
  document.querySelector(`[data-key="${key}"] .work-row-detail`);

it("says a mail being checked, a check with a colleague and a failed send in place of the step", async () => {
  stubApi({});
  const task = {
    kind: "task",
    task_title: "Confirm the scope",
    task_assignee_id: "u1",
    task_assignee: "Pat Reed",
  } as const;
  const { client } = render(
    <HomeQueueList
      groups={[
        {
          key: "focus",
          rows: [
            asEntry(dealRow("mail", "act_now", { source: task })),
            asEntry(dealRow("check", "review", { source: task }), "check"),
            asEntry(
              dealRow("failed", "review", {
                source: { ...task, delivery_issue: "bounced" },
              }),
            ),
          ],
        },
      ]}
      selectedKey={undefined}
      onPick={() => {}}
      lane="test"
    />,
  );
  expect(detailOf("deal:mail")?.textContent).toBe("Confirm the scope");
  expect(detailOf("deal:check")?.textContent).toContain("Pat Reed");
  const failed = detailOf("deal:failed");
  expect(failed?.textContent).toBe(en["home.state.failedDelivery"]);
  expect(failed?.getAttribute("data-tone")).toBe("warning");
  const mail = client.getMutationCache().build(client, {
    mutationKey: mailSendKey("mail"),
    mutationFn: () => Promise.reject(new Error("no answer")),
    retry: true,
    retryDelay: 1e6,
  });
  void mail.execute(undefined);
  await waitFor(() =>
    expect(detailOf("deal:mail")?.textContent).toBe(en["compose.checkingSent"]),
  );
});
