/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import {
  act,
  cleanup,
  fireEvent,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import {
  mountQueue,
  type Send,
  WAITING,
} from "../../testing/scheduledsends.testkit";

// Only the clock's date is faked: the fixtures sit on 1 September, and
// "tomorrow" and Undo are read against now.
beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"], now: new Date("2026-08-31T10:00:00Z") });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const quote = (index: number, overrides: Partial<Send> = {}): Send => ({
  ...WAITING,
  id: `019f7e65-fbf7-7114-b114-40af4af64${String(index).padStart(3, "0")}`,
  subject: `Quote ${index}`,
  scheduled_at: `2026-09-01T0${index}:00:00Z`,
  ...overrides,
});

const LATER = "2026-09-04T07:00:00Z";

/** A queue whose next read holds what each answered write left behind. */
function mountMoving(start: readonly Send[]) {
  let rows = [...start];
  const answers: Array<() => void> = [];
  const routes = Object.fromEntries(
    start.map((send) => [
      `PATCH /scheduled-sends/${send.id}`,
      () =>
        new Promise<Response>((resolve) => {
          const at = answers.length % 2 === 0 ? LATER : send.scheduled_at;
          answers.push(() => {
            const moved: Send = {
              ...send,
              status: "scheduled",
              scheduled_at: at,
              version: send.version + answers.length,
            };
            rows = rows.map((row) => (row.id === send.id ? moved : row));
            resolve(Response.json(moved));
          });
        }),
    ]),
  );
  mountQueue([...start], undefined, [], {
    ...routes,
    "GET /scheduled-sends": () => Response.json(rows),
  });
  return answers;
}

const triggerOf = (subject: string) =>
  screen.getByRole("button", { name: `Reschedule: ${subject}` });

const rowOf = (subject: string) =>
  triggerOf(subject).closest<HTMLElement>("li[data-send]");

async function saveByKey(user: UserEvent, name: string) {
  const trigger = await screen.findByRole("button", { name });
  act(() => trigger.focus());
  await user.keyboard("{Enter}");
  await screen.findByRole("dialog", { name });
  await user.keyboard("{Enter}");
  await waitFor(() => expect(trigger).toHaveAttribute("aria-busy", "true"));
}

const settled = () =>
  waitFor(() =>
    expect(
      document.querySelector(".popover-trigger[aria-disabled]"),
    ).toBeNull(),
  );

it("follows a message to the day it moved to, and back with its Undo", async () => {
  const user = userEvent.setup();
  const answers = mountMoving([quote(1), quote(2)]);
  await saveByKey(user, "Reschedule: Quote 1");
  const before = triggerOf("Quote 1");
  expect(before).toHaveFocus();

  act(() => answers[0]?.());
  await screen.findByText(/^Message moved to /);
  await settled();
  expect(before.isConnected).toBe(false);
  expect(triggerOf("Quote 1")).toHaveFocus();

  await user.click(screen.getByRole("button", { name: "Undo" }));
  await waitFor(() => expect(answers).toHaveLength(2));
  const moved = triggerOf("Quote 1");
  act(() => answers[1]?.());
  await waitFor(() => expect(moved.isConnected).toBe(false));
  await settled();
  expect(triggerOf("Quote 1")).toHaveFocus();
});

it("keeps the reader on the same row when a bulk Undo draws it under its old day", async () => {
  const user = userEvent.setup();
  const answers = mountMoving([quote(1), quote(2)]);
  await user.click(await screen.findByRole("checkbox", { name: /Quote 1/ }));
  await saveByKey(user, "Reschedule 1 message");
  act(() => answers[0]?.());
  await screen.findByText(/^1 message moved to /);
  await settled();
  const moved = rowOf("Quote 1");
  expect(moved).toHaveFocus();

  await user.click(screen.getByRole("button", { name: "Undo" }));
  await waitFor(() => expect(answers).toHaveLength(2));
  act(() => answers[1]?.());
  await screen.findByText("1 message moved back");
  await settled();
  expect(moved?.isConnected).toBe(false);
  expect(rowOf("Quote 1")).toHaveFocus();
});

it("goes to the row in the tab order when the moved message left the tab", async () => {
  const user = userEvent.setup();
  const answers = mountMoving([
    quote(1, { status: "held" }),
    quote(2, { status: "held" }),
  ]);
  await user.click(await screen.findByRole("button", { name: /^Needs you/ }));
  await saveByKey(user, "Reschedule: Quote 1");
  act(() => answers[0]?.());
  await waitFor(() => expect(screen.queryByText("Quote 1")).toBeNull());
  await waitFor(() => expect(rowOf("Quote 2")).toHaveFocus());
});

it("goes to the selected tab when the moved message was its last", async () => {
  const user = userEvent.setup();
  const answers = mountMoving([quote(1, { status: "held" })]);
  await user.click(await screen.findByRole("button", { name: /^Needs you/ }));
  await saveByKey(user, "Reschedule: Quote 1");
  act(() => answers[0]?.());
  await screen.findByText(en["sched.empty.attention"]);
  await waitFor(() =>
    expect(screen.getByRole("button", { name: /^Needs you/ })).toHaveFocus(),
  );
});

it("leaves focus where the reader took it while the message moved", async () => {
  const user = userEvent.setup();
  const answers = mountMoving([quote(1), quote(2)]);
  await saveByKey(user, "Reschedule: Quote 1");
  act(() => rowOf("Quote 2")?.focus());
  act(() => answers[0]?.());
  await screen.findByText(/^Message moved to /);
  await settled();
  expect(rowOf("Quote 2")).toHaveFocus();
});

it("takes no focus once the reader pressed elsewhere on the page", async () => {
  const user = userEvent.setup();
  const answers = mountMoving([quote(1), quote(2)]);
  await saveByKey(user, "Reschedule: Quote 1");
  act(() => triggerOf("Quote 1").blur());
  fireEvent.pointerDown(document.body);
  act(() => answers[0]?.());
  await screen.findByText(/^Message moved to /);
  await settled();
  expect(document.body).toHaveFocus();
});

it("does not take focus again once a followed move has ended", async () => {
  const user = userEvent.setup();
  const answers = mountMoving([quote(1), quote(2)]);
  await saveByKey(user, "Reschedule: Quote 1");
  act(() => answers[0]?.());
  await screen.findByText(/^Message moved to /);
  await settled();
  act(() => triggerOf("Quote 1").blur());
  fireEvent.click(screen.getByRole("checkbox", { name: /Quote 2/ }));
  await screen.findByText("1 selected");
  expect(document.body).toHaveFocus();
});
