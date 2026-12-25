/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { focusManager } from "@tanstack/react-query";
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
  keepingMoves,
  LATER,
  LOST_ANSWERS,
  type MoveAnswer,
  mountMoving,
  mountQueue,
  refused,
  type Send,
  waiting,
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
  focusManager.setFocused(undefined);
});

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
  const { answers } = mountMoving([waiting(1), waiting(2)]);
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
  const { answers } = mountMoving([waiting(1), waiting(2)]);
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
}, 40_000);

it("goes to the row in the tab order when the moved message left the tab", async () => {
  const user = userEvent.setup();
  const { answers } = mountMoving([
    waiting(1, { status: "held" }),
    waiting(2, { status: "held" }),
  ]);
  await user.click(await screen.findByRole("button", { name: /^Needs you/ }));
  await saveByKey(user, "Reschedule: Quote 1");
  act(() => answers[0]?.());
  await waitFor(() => expect(screen.queryByText("Quote 1")).toBeNull());
  await waitFor(() => expect(rowOf("Quote 2")).toHaveFocus());
});

it("goes to the selected tab when the moved message was its last", async () => {
  const user = userEvent.setup();
  const { answers } = mountMoving([waiting(1, { status: "held" })]);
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
  const { answers } = mountMoving([waiting(1), waiting(2)]);
  await saveByKey(user, "Reschedule: Quote 1");
  act(() => rowOf("Quote 2")?.focus());
  act(() => answers[0]?.());
  await screen.findByText(/^Message moved to /);
  await settled();
  expect(rowOf("Quote 2")).toHaveFocus();
});

it("takes no focus once the reader pressed elsewhere on the page", async () => {
  const user = userEvent.setup();
  const { answers } = mountMoving([waiting(1), waiting(2)]);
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
  const { answers } = mountMoving([waiting(1), waiting(2)]);
  await saveByKey(user, "Reschedule: Quote 1");
  act(() => answers[0]?.());
  await screen.findByText(/^Message moved to /);
  await settled();
  act(() => triggerOf("Quote 1").blur());
  fireEvent.click(screen.getByRole("checkbox", { name: /Quote 2/ }));
  await screen.findByText("1 selected");
  expect(document.body).toHaveFocus();
});

const undo = () => screen.getByRole("button", { name: "Undo" });

/** Quote 1 has moved and its Undo is up, then Quote 2 is saved by key. */
async function saveSecondOverAnUndo(user: UserEvent) {
  const page = mountMoving([waiting(1), waiting(2), waiting(3)]);
  await saveByKey(user, "Reschedule: Quote 1");
  act(() => page.answers[0]?.());
  await screen.findByRole("button", { name: "Undo" });
  await settled();
  await saveByKey(user, "Reschedule: Quote 2");
  return page.answers;
}

async function pressByKey(user: UserEvent, control: HTMLElement) {
  act(() => control.focus());
  await user.keyboard("{Enter}");
}

it.each([
  ["key", pressByKey],
  ["pointer", (user: UserEvent, control: HTMLElement) => user.click(control)],
] as const)(
  "follows each of two overlapping moves when an Undo is pressed by %s",
  async (_, press) => {
    const user = userEvent.setup();
    const answers = await saveSecondOverAnUndo(user);
    await press(user, undo());
    await waitFor(() => expect(answers).toHaveLength(3));
    await waitFor(() => expect(triggerOf("Quote 2")).toHaveFocus());

    const before = triggerOf("Quote 2");
    act(() => answers[1]?.());
    await waitFor(() => expect(before.isConnected).toBe(false));
    await waitFor(() => expect(triggerOf("Quote 2")).toHaveFocus());
    expect(triggerOf("Quote 1")).toHaveAttribute("aria-busy", "true");

    act(() => answers[2]?.());
    await settled();
    expect(triggerOf("Quote 2")).toHaveFocus();
  },
  40_000,
);

it("follows neither of two overlapping moves once the reader pressed the empty page", async () => {
  const user = userEvent.setup();
  const answers = await saveSecondOverAnUndo(user);
  await pressByKey(user, undo());
  await waitFor(() =>
    expect(triggerOf("Quote 1")).toHaveAttribute("aria-busy", "true"),
  );
  await waitFor(() => expect(triggerOf("Quote 2")).toHaveFocus());
  act(() => triggerOf("Quote 2").blur());
  fireEvent.pointerDown(document.body);

  act(() => answers[2]?.());
  await waitFor(() =>
    expect(triggerOf("Quote 1")).not.toHaveAttribute("aria-busy"),
  );
  act(() => answers[1]?.());
  await settled();
  expect(document.body).toHaveFocus();
}, 40_000);

it("follows a message whose move ends while a bulk Undo still runs", async () => {
  const user = userEvent.setup();
  const { answers } = mountMoving([waiting(1), waiting(2)]);
  await user.click(await screen.findByRole("checkbox", { name: /Quote 1/ }));
  await saveByKey(user, "Reschedule 1 message");
  act(() => answers[0]?.());
  await screen.findByRole("button", { name: "Undo" });
  await settled();
  await saveByKey(user, "Reschedule: Quote 2");
  await pressByKey(user, undo());
  await waitFor(() => expect(answers).toHaveLength(3));
  await waitFor(() => expect(triggerOf("Quote 2")).toHaveFocus());

  act(() => answers[1]?.());
  await waitFor(() =>
    expect(triggerOf("Quote 2")).not.toHaveAttribute("aria-busy"),
  );
  expect(triggerOf("Quote 1")).toHaveAttribute("aria-disabled", "true");
  expect(triggerOf("Quote 2")).toHaveFocus();
  act(() => answers[2]?.());
  await settled();
  expect(triggerOf("Quote 2")).toHaveFocus();
}, 40_000);

/** Bulk Undos of Quote 1 and of Quote 2 both run, and the reader is on Quote 1. */
async function overlapBulkUndos(user: UserEvent) {
  const { answers } = mountMoving([waiting(1), waiting(2), waiting(3)]);
  await user.click(await screen.findByRole("checkbox", { name: /Quote 1/ }));
  await saveByKey(user, "Reschedule 1 message");
  act(() => answers[0]?.());
  await screen.findByRole("button", { name: "Undo" });
  await settled();
  await user.click(screen.getByRole("checkbox", { name: /Quote 2/ }));
  await saveByKey(user, "Reschedule 1 message");
  await user.click(undo());
  await waitFor(() => expect(answers).toHaveLength(3));
  act(() => answers[1]?.());
  await user.click(await screen.findByRole("button", { name: "Undo" }));
  await waitFor(() => expect(answers).toHaveLength(4));
  act(() => rowOf("Quote 1")?.focus());
  return answers;
}

const firstUndoEnds = () =>
  waitFor(() => expect(triggerOf("Quote 1")).not.toHaveAttribute("aria-busy"));

it("puts focus back as the first of two bulk Undos ends, while the other runs", async () => {
  const user = userEvent.setup();
  const answers = await overlapBulkUndos(user);
  const before = rowOf("Quote 1");
  act(() => answers[2]?.());
  await firstUndoEnds();
  expect(before?.isConnected).toBe(false);
  expect(rowOf("Quote 1")).toHaveFocus();
  expect(triggerOf("Quote 2")).toHaveAttribute("aria-busy", "true");

  act(() => answers[3]?.());
  await settled();
  expect(rowOf("Quote 1")).toHaveFocus();
}, 40_000);

it("takes no focus for either of two bulk Undos once the reader pressed the empty page", async () => {
  const user = userEvent.setup();
  const answers = await overlapBulkUndos(user);
  act(() => rowOf("Quote 1")?.blur());
  fireEvent.pointerDown(document.body);

  act(() => answers[2]?.());
  await firstUndoEnds();
  expect(document.body).toHaveFocus();
  act(() => answers[3]?.());
  await settled();
  expect(document.body).toHaveFocus();
}, 40_000);

it("goes to the selected tab when a bulk move took its last message", async () => {
  const user = userEvent.setup();
  const { answers } = mountMoving([waiting(1, { status: "held" })]);
  await user.click(await screen.findByRole("button", { name: /^Needs you/ }));
  await user.click(await screen.findByRole("checkbox", { name: /Quote 1/ }));
  await saveByKey(user, "Reschedule 1 message");
  act(() => answers[0]?.());
  await screen.findByText(en["sched.empty.attention"]);
  await waitFor(() =>
    expect(screen.getByRole("button", { name: /^Needs you/ })).toHaveFocus(),
  );
});

it("goes to the selected tab when a later read takes the tab's last ticked message", async () => {
  const user = userEvent.setup();
  const held = waiting(1, { status: "held" });
  let reads = 0;
  mountQueue([held], undefined, [], {
    "GET /scheduled-sends": () => {
      reads += 1;
      return Response.json([reads === 1 ? held : { ...held, status: "sent" }]);
    },
  });
  await user.click(await screen.findByRole("button", { name: /^Needs you/ }));
  await user.click(await screen.findByRole("checkbox", { name: /Quote 1/ }));
  act(() =>
    screen.getByRole("button", { name: "Reschedule 1 message" }).focus(),
  );

  vi.setSystemTime(new Date("2026-08-31T10:05:00Z"));
  act(() => {
    focusManager.setFocused(false);
    focusManager.setFocused(true);
  });
  await screen.findByText(en["sched.empty.attention"]);
  await waitFor(() =>
    expect(screen.getByRole("button", { name: /^Needs you/ })).toHaveFocus(),
  );
});

it("takes no focus for a move that was running when the page was opened again", async () => {
  const user = userEvent.setup();
  const { answers, setOpen } = mountMoving([waiting(1), waiting(2)]);
  await saveByKey(user, "Reschedule: Quote 1");
  setOpen(false);
  setOpen(true);
  const reopened = await screen.findByRole("button", {
    name: "Reschedule: Quote 1",
  });
  expect(reopened).toHaveAttribute("aria-busy", "true");
  act(() => answers[0]?.());
  await waitFor(() => expect(reopened.isConnected).toBe(false));
  await settled();
  expect(document.body).toHaveFocus();
});

/** Quote 1, due on another day than its new time, saved by key and then answered. */
async function saveAndAnswer(answered: (rows: Send[]) => MoveAnswer) {
  const user = userEvent.setup();
  const rows = [waiting(1, { scheduled_at: LATER }), waiting(2)];
  let answer: () => void = () => {};
  const held: MoveAnswer = (commit) =>
    new Promise<void>((resolve) => {
      answer = resolve;
    }).then(() => answered(rows)(commit));
  mountQueue(
    rows,
    undefined,
    [],
    keepingMoves(rows, { [waiting(1).id]: [held] }),
  );
  await saveByKey(user, "Reschedule: Quote 1");
  const before = triggerOf("Quote 1");
  act(answer);
  return before;
}

const drop = LOST_ANSWERS["a dropped connection"];

it("follows a message that moved though the answer was lost", async () => {
  const before = await saveAndAnswer(() => (commit) => {
    commit();
    return drop();
  });
  await screen.findByRole("button", { name: en["sched.undo"] });
  await settled();
  expect(before.isConnected).toBe(false);
  expect(triggerOf("Quote 1")).toHaveFocus();
});

it("follows a message another screen moved, when nobody can confirm the move", async () => {
  const before = await saveAndAnswer((rows) => () => {
    rows[0] = waiting(1, { scheduled_at: "2026-09-03T07:00:00Z", version: 13 });
    return drop();
  });
  await screen.findByText(en["sched.moveNotConfirmed"]);
  await settled();
  expect(before.isConnected).toBe(false);
  expect(triggerOf("Quote 1")).toHaveFocus();
});

it.each<[string, MoveAnswer]>([
  ["was lost before the message moved", () => drop()],
  ["is a refusal", refused],
])("stays on Reschedule when the answer %s", async (_, answered) => {
  const before = await saveAndAnswer(() => answered);
  const line = await screen.findByRole("alert");
  await settled();
  expect(rowOf("Quote 1")).toContainElement(line);
  expect(triggerOf("Quote 1")).toBe(before);
  expect(before).toHaveFocus();
});
