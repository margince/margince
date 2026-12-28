// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

import "@testing-library/jest-dom/vitest";
import { useQuery } from "@tanstack/react-query";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { activityTimeline } from "../../design-system/activitytimeline";
import { GroupedTimelineList } from "../../design-system/timeline";
import { groupChronology } from "../../design-system/timelinegroups";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { browserZone } from "../../format/timezone";
import { en } from "../../i18n/en";
import { timelineBaseKey } from "../../lib/activitykeys";
import { unwrap } from "../../lib/problem";
import {
  type Call,
  jsonResponse,
  render,
  stubApi,
  writes,
} from "../../testing/brief.testkit";
import {
  hiddenNewsletters,
  hiddenThread,
  mail,
  restored,
} from "../../testing/hiddenmail.testkit";
import { meFixture } from "../../testing/mefixture";
import { TimelineActions } from "./timelineactions";

type Activity = components["schemas"]["Activity"];

afterEach(cleanup);

// A contact's timeline over the read a restore refreshes.
function Timeline() {
  const read = useQuery({
    queryKey: timelineBaseKey("contact", "p1"),
    queryFn: async () =>
      unwrap(
        await api.GET("/activities", {
          params: { query: { include_hidden: true } },
        }),
      ),
  });
  const entries = activityTimeline(read.data?.data, undefined, (activity) => (
    <TimelineActions activity={activity} entityType="contact" entityId="p1" />
  ));
  return (
    <GroupedTimelineList
      zone={browserZone()}
      groups={groupChronology(entries)}
    />
  );
}

// Serves the rows until their thread is restored, and refuses the first
// `refusals` tries.
function serve(
  rows: readonly Activity[],
  {
    refusals = 0,
    grant = ["read", "update"],
    reread = () => Promise.resolve(),
    joins = {},
  }: {
    refusals?: number;
    grant?: ("read" | "update")[];
    /** What a read after a restore waits for. */
    reread?: () => Promise<void>;
    /** The visible copy the server folds a row into once it is restored. */
    joins?: Readonly<Record<string, string>>;
  } = {},
): Call[] {
  const back = new Set<string>();
  const isBack = (row: Activity) => back.has(row.thread_key ?? "");
  const joined = (row: Activity) => isBack(row) && row.id in joins;
  const asServed = (row: Activity): Activity => {
    const copies = rows.filter(
      (one) => joined(one) && joins[one.id] === row.id,
    );
    const shown = isBack(row) ? restored(row) : row;
    return copies.length > 0
      ? {
          ...shown,
          copies: copies.length + 1,
          copy_ids: copies.map((one) => one.id),
        }
      : shown;
  };
  let refusalsLeft = refusals;
  const restores = Object.fromEntries(
    rows.map((row) => [
      `POST /activities/threads/${row.thread_key}/restore`,
      () => {
        if (refusalsLeft > 0) {
          refusalsLeft -= 1;
          return jsonResponse(
            { title: "Conflict", status: 409, detail: "The thread is busy." },
            409,
          );
        }
        back.add(row.thread_key ?? "");
        return jsonResponse({ changed: [], skipped: [] });
      },
    ]),
  );
  return stubApi({
    "GET /me": () => jsonResponse(meFixture({ allow: { activity: grant } })),
    "GET /activities": async () => {
      if (back.size > 0) await reread();
      return jsonResponse({
        data: rows.filter((row) => !joined(row)).map(asServed),
        page: { next_cursor: null, has_more: false },
      });
    },
    ...restores,
  });
}

const page = (shown: boolean) => (
  <ToastProvider>
    {shown && <Timeline />}
    <ToastRegion />
  </ToastProvider>
);

const draw = () => render(page(true));

const restoreNamed = (subject: string) =>
  en["hiddenMail.restoreNamed"].replace("{subject}", subject);

it("offers Restore alone on a hidden thread", async () => {
  serve(hiddenThread);
  draw();
  await screen.findByRole("button", {
    name: restoreNamed("Re: Renewal terms"),
  });
  const names = screen
    .getAllByRole("button")
    .map((button) => button.getAttribute("aria-label") ?? button.textContent);
  expect(names).toEqual([
    "Show 1 earlier message",
    restoreNamed("Re: Renewal terms"),
  ]);
});

it("offers nothing to a reader who may not change mail", async () => {
  serve(hiddenThread, { grant: ["read"] });
  const { client } = draw();
  await screen.findByText(en["hiddenMail.badge"]);
  await waitFor(() => expect(client.isFetching()).toBe(0));
  expect(
    screen.getAllByRole("button").map((button) => button.textContent),
  ).toEqual(["Show 1 earlier message"]);
});

it("turns the row into an ordinary one in place, with the focus on it", async () => {
  const calls = serve(hiddenThread);
  draw();
  const user = userEvent.setup();
  const button = await screen.findByRole("button", {
    name: restoreNamed("Re: Renewal terms"),
  });
  const row = button.closest("li");
  button.focus();
  await user.keyboard("{Enter}");

  await waitFor(() =>
    expect(screen.queryByText(en["hiddenMail.badge"])).toBeNull(),
  );
  expect(await screen.findByText(en["hiddenMail.restored"])).toBeVisible();
  expect(screen.getByText(en["email.move.needsReply"])).toBeVisible();
  expect(row?.isConnected).toBe(true);
  expect(document.activeElement).toBe(row);
  expect(writes(calls).map((call) => call.path)).toEqual([
    "/activities/threads/t-renewal/restore",
  ]);
});

it("focuses the new row of a mail restored out of the middle of a run", async () => {
  serve(hiddenNewsletters);
  draw();
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: en["timeline.group.expand"] }),
  );
  screen
    .getByRole("button", { name: restoreNamed("Webinar next week") })
    .focus();
  await user.keyboard("{Enter}");

  await waitFor(() =>
    expect(document.activeElement).toHaveAttribute("data-holds", "n2"),
  );
});

it("says why a restore failed, and Retry restores the same thread", async () => {
  const calls = serve(hiddenThread, { refusals: 1 });
  draw();
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", {
      name: restoreNamed("Re: Renewal terms"),
    }),
  );
  expect(await screen.findByText("The thread is busy.")).toBeVisible();
  expect(screen.getByText(en["hiddenMail.badge"])).toBeVisible();

  await user.click(screen.getByRole("button", { name: en["common.retry"] }));
  await waitFor(() =>
    expect(screen.queryByText(en["hiddenMail.badge"])).toBeNull(),
  );
  expect(writes(calls)).toHaveLength(2);
});

it("takes the refusal down when Restore is pressed again on the row", async () => {
  serve(hiddenThread, { refusals: 1 });
  draw();
  const user = userEvent.setup();
  const button = await screen.findByRole("button", {
    name: restoreNamed("Re: Renewal terms"),
  });
  await user.click(button);
  await screen.findByText("The thread is busy.");

  await user.click(button);
  expect(await screen.findByText(en["hiddenMail.restored"])).toBeVisible();
  expect(screen.queryByText("The thread is busy.")).toBeNull();
  expect(screen.queryByRole("button", { name: en["common.retry"] })).toBeNull();
});

it("sends no second restore while the row is being read again", async () => {
  let answer = () => {};
  const reread = new Promise<void>((resolve) => {
    answer = resolve;
  });
  const calls = serve(hiddenThread, { reread: () => reread });
  draw();
  const user = userEvent.setup();
  const button = await screen.findByRole("button", {
    name: restoreNamed("Re: Renewal terms"),
  });
  await user.click(button);
  await screen.findByText(en["hiddenMail.restored"]);

  await user.click(button);
  expect(button).toHaveAttribute("aria-busy", "true");
  expect(writes(calls)).toHaveLength(1);

  answer();
  await waitFor(() => expect(button).not.toBeInTheDocument());
  expect(writes(calls)).toHaveLength(1);
});

it("keeps an opened run open while its mails are restored from the top", async () => {
  serve(hiddenNewsletters);
  draw();
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: en["timeline.group.expand"] }),
  );
  for (const subject of ["October issue", "Webinar next week"]) {
    const button = screen.getByRole("button", { name: restoreNamed(subject) });
    await user.click(button);
    await waitFor(() => expect(button).not.toBeInTheDocument());
  }
  const rest = document.querySelector<HTMLElement>('[data-holds~="n1"]');
  expect(
    rest &&
      within(rest).getByRole("button", { name: en["timeline.group.collapse"] }),
  ).toBeInTheDocument();
});

it.each<[string, Readonly<Record<string, string>>]>([
  ["folds behind its newest message", {}],
  ["becomes one copy of a mail already there", { m1: "m2" }],
])("focuses the visible row when the restored mail %s", async (_, joins) => {
  const [newest, earlier] = hiddenThread;
  serve([restored(newest), earlier], { joins });
  draw();
  const user = userEvent.setup();
  const button = await screen.findByRole("button", {
    name: restoreNamed("Renewal terms"),
  });
  button.focus();
  await user.keyboard("{Enter}");

  await waitFor(() => expect(button).not.toBeInTheDocument());
  const row = document.querySelector('[data-holds~="m2"]');
  expect(row).toBeInTheDocument();
  expect(document.activeElement).toBe(row);
});

it("focuses the newsletter a restored copy folds into, not a reply to it", async () => {
  const issue = {
    subject: "October issue",
    thread_key: "t-news",
    bulk_mail_attested: true,
  };
  const at = "2026-08-12T08:00:00Z";
  serve(
    [
      restored(
        mail("reply", "2026-08-13T08:00:00Z", {
          subject: "Re: October issue",
          thread_key: "t-news",
        }),
      ),
      restored(mail("seen", at, issue)),
      mail("copy", at, issue),
    ],
    { joins: { copy: "seen" } },
  );
  draw();
  const user = userEvent.setup();
  const button = await screen.findByRole("button", {
    name: restoreNamed("October issue"),
  });
  button.focus();
  await user.keyboard("{Enter}");

  await waitFor(() => expect(button).not.toBeInTheDocument());
  const row = document.querySelector('[data-holds~="seen"]');
  expect(row).toBeInTheDocument();
  expect(document.activeElement).toBe(row);
});

it("takes the refusal down with its row, and confirms a restore after it", async () => {
  serve(hiddenThread, { refusals: 1 });
  const { rerender } = draw();
  const user = userEvent.setup();
  const restoreButton = () =>
    screen.findByRole("button", { name: restoreNamed("Re: Renewal terms") });
  await user.click(await restoreButton());
  await screen.findByText("The thread is busy.");

  rerender(page(false));
  await waitFor(() =>
    expect(screen.queryByText("The thread is busy.")).toBeNull(),
  );
  rerender(page(true));
  const button = await restoreButton();
  await user.click(button);

  await waitFor(() => expect(button).not.toBeInTheDocument());
  expect(await screen.findByText(en["hiddenMail.restored"])).toBeVisible();
  expect(screen.queryByText("The thread is busy.")).toBeNull();
});
