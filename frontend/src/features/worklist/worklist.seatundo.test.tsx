// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import {
  answerSession,
  NEXT_READER,
  nextReaderSeen,
  READER,
  signIn,
} from "../../testing/seat.testkit";
import {
  day,
  row,
  stub,
  type WorklistItem,
} from "../../testing/worklist.testkit";
import { WorklistScreen } from "./worklist";
import { openDetails, pressInRowMenu } from "./worklist.row.testing";

// What a reader puts down for themselves comes back only for that reader, from
// each place of the Worklist that offers it. Selection mode, the row's own Done
// and "I'm ready" have the same test beside their other ones.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const NAME = "Send the offer to Northstar";
const task = row({
  id: "01a05500-0000-7000-8000-0000000000e1",
  title: NAME,
  actions: ["complete"],
  dispositions: ["handled", "snooze", "not_mine"],
});
const briefItem = row({
  id: "01a05500-0000-7000-8000-0000000000e2",
  source: "brief_item",
  category: "deals_at_risk",
  title: NAME,
  actions: ["act", "set_aside", "dismiss"],
  primary_action: "act",
  subject: {
    type: "deal",
    id: "01a05500-0000-7000-8000-0000000000e3",
    label: "Northstar",
  },
});

const inDrawer = async (verb: string) => {
  const drawer = await openDetails(/^(Send the offer to )?Northstar/);
  await userEvent
    .setup()
    .click(await within(drawer).findByRole("button", { name: verb }));
};

/** Puts the row down, then presses Undo as `reader`. Answers with the writes. */
async function undoAs(
  reader: typeof READER,
  item: WorklistItem,
  putDown: () => Promise<void>,
) {
  stub(
    day({
      queue: [item],
      summary: { urgent: 0, due: 1, lower_priority: 0, total: 1 },
    }),
  );
  const requests = vi.mocked(globalThis.fetch).mock.calls;
  let signedIn = READER;
  answerSession(() => signedIn);
  const client = signIn(
    new QueryClient({ defaultOptions: { queries: { retry: false } } }),
  );
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          <WorklistScreen />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  const writes = () =>
    requests.filter(
      ([input]) => input instanceof Request && input.method !== "GET",
    );
  await putDown();
  const undo = await screen.findByRole("button", {
    name: en["worklist.disposition.undo"],
  });
  expect(writes()).toHaveLength(1);
  signedIn = reader;
  await userEvent.setup().click(undo);
  return { client, writes };
}

describe.each([
  [
    "Snooze in the row's menu",
    task,
    () => pressInRowMenu(en["worklist.disposition.verb.snooze"]),
  ],
  [
    "Not mine in the row's menu",
    task,
    () => pressInRowMenu(en["worklist.disposition.verb.not_mine"]),
  ],
  [
    "Snooze of a brief item in the row's menu",
    briefItem,
    () => pressInRowMenu(en["brief.snooze"]),
  ],
  [
    "Snooze of a brief item in the details",
    briefItem,
    () => inDrawer(en["brief.snooze"]),
  ],
  [
    "Done in the details",
    { ...task, source: "deal_at_risk", category: "deals_at_risk" } as const,
    () => inDrawer(en["worklist.disposition.verb.handled"]),
  ],
] as const)("the Undo of %s", (_, item, putDown) => {
  it("takes it back for the reader who pressed it", async () => {
    const { writes } = await undoAs(READER, item, putDown);
    await waitFor(() => expect(writes()).toHaveLength(2));
  });

  it("takes nothing back once another member is signed in", async () => {
    const { client, writes } = await undoAs(NEXT_READER, item, putDown);
    await nextReaderSeen(client);
    expect(writes()).toHaveLength(1);
  });
});
