/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { focusManager } from "@tanstack/react-query";
import {
  act,
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { formatNumber } from "../../format/format";
import { translatePlural } from "../../i18n";
import { en } from "../../i18n/en";
import { useShortcutDispatcher } from "../../lib/shortcuts";
import {
  type Call,
  keepingMoves,
  LOST_ANSWERS,
  type MoveAnswer,
  mountMoving,
  mountQueue,
  readerZone,
  refused,
  type Send,
  waiting,
} from "../../testing/scheduledsends.testkit";

// Only the clock's date is faked: the fixtures sit on 1 September, and the
// presets and "already past" are read against now.
beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"], now: new Date("2026-08-31T10:00:00Z") });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  focusManager.setFocused(undefined);
});

const TEN = Array.from({ length: 10 }, (_, index) => waiting(index));

function refusal(status: 409 | 422) {
  return () =>
    Response.json(
      {
        type: "about:blank",
        title: status === 409 ? "Conflict" : "Unprocessable",
        status,
        code: status === 409 ? "version_skew" : "mailbox_not_connected",
      },
      { status, headers: { "Content-Type": "application/problem+json" } },
    );
}

const patches = (calls: readonly Call[]) =>
  calls.filter((call) => call.method === "PATCH");

const box = (subject: string) =>
  screen.getByRole("checkbox", {
    name: en["bulk.selectRow"].replace("{name}", subject),
  });

async function tickAll(user: UserEvent, first: string) {
  await user.click(
    await screen.findByRole("checkbox", {
      name: en["bulk.selectRow"].replace("{name}", first),
    }),
  );
  await user.click(screen.getByRole("button", { name: en["bulk.selectAll"] }));
}

async function moveTomorrow(user: UserEvent, count: number) {
  const name = translatePlural("en", "sched.bulkMoveFor", count, {
    count: formatNumber(count, "en"),
  });
  await user.click(screen.getByRole("button", { name }));
  const panel = within(screen.getByRole("dialog", { name }));
  await user.click(
    panel.getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }),
  );
}

it("moves ten messages with one choice, and one Undo puts all ten back", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue(TEN);
  await tickAll(user, "Quote 0");
  expect(screen.getByText("10 selected")).toBeTruthy();
  await moveTomorrow(user, 10);
  await screen.findByText(/^10 messages moved to /);
  const moves = patches(calls);
  expect(moves).toHaveLength(10);
  const [firstBody] = moves.map((call) => JSON.stringify(call.body));
  expect(moves.every((call) => JSON.stringify(call.body) === firstBody)).toBe(
    true,
  );
  expect(moves[0]?.body).toMatchObject({ scheduled_tz: readerZone });
  expect(
    new Map(moves.map((call) => [call.path.split("/").at(-1), call.ifMatch])),
  ).toEqual(new Map(TEN.map((send) => [send.id, String(send.version)])));
  // Moved rows untick, so the bar leaves with them.
  expect(screen.queryByText(/selected$/)).toBeNull();

  await user.click(screen.getByRole("button", { name: "Undo" }));
  await screen.findByText("10 messages moved back");
  const back = patches(calls).slice(10);
  expect(back).toHaveLength(10);
  expect(
    new Map(
      back.map((call) => [
        call.path.split("/").at(-1),
        { ifMatch: call.ifMatch, body: call.body },
      ]),
    ),
  ).toEqual(
    new Map(
      TEN.map((send) => [
        send.id,
        {
          ifMatch: String(send.version + 1),
          body: { scheduled_at: send.scheduled_at, scheduled_tz: readerZone },
        },
      ]),
    ),
  );
});

it("reads one choice in the zone every ticked message shares", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([
    waiting(1, { scheduled_tz: "Asia/Tokyo" }),
    waiting(2, { scheduled_tz: "Asia/Tokyo" }),
  ]);
  await tickAll(user, "Quote 1");
  await moveTomorrow(user, 2);
  await screen.findByText(/^2 messages moved to /);
  expect(patches(calls).map((call) => call.body)).toEqual([
    expect.objectContaining({ scheduled_tz: "Asia/Tokyo" }),
    expect.objectContaining({ scheduled_tz: "Asia/Tokyo" }),
  ]);
});

it("reads one choice in the reader's zone when the messages differ", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([
    waiting(1, { scheduled_tz: "Asia/Tokyo" }),
    waiting(2, { scheduled_tz: "America/New_York" }),
  ]);
  await tickAll(user, "Quote 1");
  await user.click(
    screen.getByRole("button", { name: "Reschedule 2 messages" }),
  );
  expect(screen.getByText(en["sched.bulkZoneMixed"])).toBeTruthy();
  await user.click(
    screen.getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }),
  );
  await screen.findByText(/^2 messages moved to /);
  for (const call of patches(calls)) {
    expect(call.body).toMatchObject({ scheduled_tz: readerZone });
  }
});

it("keeps the refused messages ticked and counts them in the toast", async () => {
  const user = userEvent.setup();
  const [skewed, rechecked] = [TEN[3], TEN[7]];
  mountQueue(TEN, undefined, [], {
    [`PATCH /scheduled-sends/${skewed?.id}`]: refusal(409),
    [`PATCH /scheduled-sends/${rechecked?.id}`]: refusal(422),
  });
  await tickAll(user, "Quote 0");
  await moveTomorrow(user, 10);
  expect(
    await screen.findByText(/^8 messages moved to .* · 2 messages not moved$/),
  ).toBeTruthy();
  expect(screen.getByText("2 selected")).toBeTruthy();
  expect(box("Quote 3")).toBeChecked();
  expect(box("Quote 7")).toBeChecked();
  expect(box("Quote 0")).not.toBeChecked();
});

it("leaves a message whose old moment has passed where the move put it", async () => {
  const user = userEvent.setup();
  const overdue = waiting(1, { scheduled_at: "2026-08-31T09:00:00Z" });
  const { calls } = mountQueue([overdue, waiting(2)]);
  await tickAll(user, "Quote 1");
  await moveTomorrow(user, 2);
  await user.click(await screen.findByRole("button", { name: "Undo" }));
  expect(
    await screen.findByText("1 message moved back · 1 message not moved back"),
  ).toBeTruthy();
  const back = patches(calls).slice(2);
  expect(back.map((call) => call.path.split("/").at(-1))).toEqual([
    waiting(2).id,
  ]);
});

it("offers no Undo when every moved message was held, since the move released them", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([
    waiting(1, { status: "held" }),
    waiting(2, { status: "held" }),
  ]);
  await user.click(await screen.findByRole("button", { name: /^Needs you/ }));
  await tickAll(user, "Quote 1");
  await moveTomorrow(user, 2);
  expect(await screen.findByText(/^2 messages moved to /)).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
  expect(patches(calls)).toHaveLength(2);
});

it("reports a move still running when an Undo of an earlier move lands", async () => {
  const user = userEvent.setup();
  const held: Array<() => void> = [];
  const heldWrite = (send: Send) => () =>
    new Promise<Response>((resolve) => {
      held.push(() => resolve(Response.json({ ...send, version: 99 })));
    });
  const [first, second, third, fourth] = [1, 2, 3, 4].map((index) =>
    waiting(index),
  );
  mountQueue(
    [first, second, third, fourth].filter((send) => !!send),
    undefined,
    [],
    {
      [`PATCH /scheduled-sends/${third?.id}`]: heldWrite(waiting(3)),
      [`PATCH /scheduled-sends/${fourth?.id}`]: heldWrite(waiting(4)),
    },
  );
  await user.click(await screen.findByRole("checkbox", { name: /Quote 1/ }));
  await user.click(box("Quote 2"));
  await moveTomorrow(user, 2);
  const undo = await screen.findByRole("button", { name: "Undo" });
  await user.click(box("Quote 3"));
  await user.click(box("Quote 4"));
  await moveTomorrow(user, 2);
  await waitFor(() => expect(held).toHaveLength(2));

  await user.click(undo);
  await screen.findByText("2 messages moved back");
  const bulk = screen.getByRole("button", { name: "Reschedule 2 messages" });
  expect(bulk).toHaveAttribute("aria-busy", "true");
  expect(bulk).not.toHaveAttribute("disabled");
  for (const row of screen.getAllByRole("button", { name: /^Reschedule: / })) {
    expect(row).toHaveAttribute("aria-disabled", "true");
    expect(row).not.toHaveAttribute("aria-busy");
  }
  act(() => {
    for (const release of held) release();
  });

  expect(await screen.findByText(/^2 messages moved to /)).toBeTruthy();
  expect(screen.queryByText(/selected$/)).toBeNull();
});

type Face = "live" | "saving" | "waiting";

function faceOf(trigger: HTMLElement): Face {
  expect(trigger).not.toHaveAttribute("disabled");
  if (trigger.getAttribute("aria-disabled") !== "true") return "live";
  return trigger.getAttribute("aria-busy") === "true" ? "saving" : "waiting";
}

/** How each row's Reschedule stands, by subject. */
const rowFaces = () =>
  Object.fromEntries(
    screen
      .getAllByRole("button", { name: /^Reschedule: / })
      .map((trigger) => [
        trigger.textContent?.replace(/^.*: /, ""),
        faceOf(trigger),
      ]),
  );

const bulkTrigger = () =>
  screen.getByRole("button", { name: /^Reschedule \d+ messages?$/ });

/** The messages named have moved together, and the toast offers their Undo. */
async function movedTogether(
  user: UserEvent,
  sends: readonly Send[],
  subjects: readonly string[],
) {
  const page = mountMoving(sends);
  await screen.findByText(subjects[0] ?? "");
  for (const subject of subjects) await user.click(box(subject));
  await moveTomorrow(user, subjects.length);
  await waitFor(() => expect(page.answers).toHaveLength(subjects.length));
  act(() => {
    for (const answer of page.answers) answer();
  });
  const undo = await screen.findByRole("button", { name: "Undo" });
  await waitFor(() =>
    expect(Object.values(rowFaces())).not.toContain("waiting"),
  );
  return { ...page, undo };
}

it("marks the messages a bulk Undo moves back, and holds every other Reschedule", async () => {
  const user = userEvent.setup();
  const overdue = waiting(2, { scheduled_at: "2026-08-31T09:00:00Z" });
  const { answers, undo } = await movedTogether(
    user,
    [waiting(1), overdue, waiting(3), waiting(4)],
    ["Quote 1", "Quote 2", "Quote 3"],
  );
  await user.click(undo);
  await waitFor(() => expect(answers).toHaveLength(5));
  const undoing = {
    "Quote 1": "saving",
    "Quote 2": "waiting",
    "Quote 3": "saving",
    "Quote 4": "waiting",
  };
  expect(rowFaces()).toEqual(undoing);
  expect(screen.queryByText(/selected$/)).toBeNull();

  await user.click(box("Quote 4"));
  expect(faceOf(bulkTrigger())).toBe("waiting");
  expect(rowFaces()).toEqual(undoing);

  act(() => {
    for (const answer of answers.slice(3)) answer();
  });
  await screen.findByText(/^2 messages moved back/);
  await waitFor(() => expect(faceOf(bulkTrigger())).toBe("live"));
  expect(new Set(Object.values(rowFaces()))).toEqual(new Set(["live"]));
}, 40_000);

it("marks a bulk Undo's messages again when the reader comes back to them", async () => {
  const user = userEvent.setup();
  const { answers, undo, setOpen } = await movedTogether(
    user,
    [waiting(1), waiting(2), waiting(3, { status: "held" })],
    ["Quote 1"],
  );
  await user.click(undo);
  await waitFor(() => expect(answers).toHaveLength(2));
  await user.click(screen.getByRole("button", { name: /^Needs you/ }));
  expect(rowFaces()).toEqual({ "Quote 3": "waiting" });

  setOpen(false);
  setOpen(true);
  await screen.findByText("Quote 1");
  expect(rowFaces()).toEqual({ "Quote 1": "saving", "Quote 2": "waiting" });
}, 40_000);

it("refuses the bulk picker's presets while a bulk Undo runs", async () => {
  const user = userEvent.setup();
  const { answers, calls, undo } = await movedTogether(
    user,
    [waiting(1), waiting(2)],
    ["Quote 1"],
  );
  await user.click(box("Quote 2"));
  await user.click(bulkTrigger());
  const preset = within(
    screen.getByRole("dialog", { name: "Reschedule 1 message" }),
  ).getByRole("button", { name: new RegExp(en["compose.scheduleTomorrow"]) });
  await user.click(undo);
  await waitFor(() => expect(answers).toHaveLength(2));

  await user.click(preset);
  expect(patches(calls)).toHaveLength(2);
  expect(faceOf(preset)).toBe("waiting");

  act(() => answers[1]?.());
  await waitFor(() => expect(faceOf(preset)).toBe("live"));
  await user.click(preset);
  await waitFor(() => expect(patches(calls)).toHaveLength(3));
  expect(patches(calls)[2]?.path).toContain(waiting(2).id);
}, 40_000);

it("marks both a bulk move on its bar and a bulk Undo on its rows while they overlap", async () => {
  const user = userEvent.setup();
  const { answers, undo } = await movedTogether(
    user,
    [waiting(1), waiting(2), waiting(3)],
    ["Quote 1"],
  );
  await user.click(box("Quote 2"));
  await moveTomorrow(user, 1);
  await waitFor(() => expect(answers).toHaveLength(2));
  const moving = {
    "Quote 1": "waiting",
    "Quote 2": "waiting",
    "Quote 3": "waiting",
  };
  expect(rowFaces()).toEqual(moving);
  expect(faceOf(bulkTrigger())).toBe("saving");

  await user.click(undo);
  await waitFor(() => expect(answers).toHaveLength(3));
  expect(rowFaces()).toEqual({ ...moving, "Quote 1": "saving" });
  expect(faceOf(bulkTrigger())).toBe("saving");

  act(() => answers[2]?.());
  await screen.findByText("1 message moved back");
  await waitFor(() => expect(rowFaces()).toEqual(moving));
  expect(faceOf(bulkTrigger())).toBe("saving");
}, 40_000);

it("marks the messages of two bulk Undos until each one's own Undo ends", async () => {
  const user = userEvent.setup();
  const { answers, undo } = await movedTogether(
    user,
    [waiting(1), waiting(2), waiting(3)],
    ["Quote 1"],
  );
  await user.click(box("Quote 2"));
  await moveTomorrow(user, 1);
  await user.click(undo);
  await waitFor(() => expect(answers).toHaveLength(3));
  act(() => answers[1]?.());
  await user.click(await screen.findByRole("button", { name: "Undo" }));
  await waitFor(() => expect(answers).toHaveLength(4));
  expect(rowFaces()).toEqual({
    "Quote 1": "saving",
    "Quote 2": "saving",
    "Quote 3": "waiting",
  });

  act(() => answers[2]?.());
  await waitFor(() =>
    expect(rowFaces()).toEqual({
      "Quote 1": "waiting",
      "Quote 2": "saving",
      "Quote 3": "waiting",
    }),
  );

  act(() => answers[3]?.());
  await waitFor(() =>
    expect(new Set(Object.values(rowFaces()))).toEqual(new Set(["live"])),
  );
}, 40_000);

it("marks a bulk Undo's messages until the list is read again, though none is known to be back", async () => {
  const user = userEvent.setup();
  const rows = [waiting(1), waiting(2), waiting(3), waiting(4)];
  const moves: MoveAnswer = (commit) => Response.json(commit());
  const drop = LOST_ANSWERS["a dropped connection"];
  const movedElsewhere: MoveAnswer = (commit) => {
    rows[2] = { ...commit(), scheduled_at: "2026-09-03T07:00:00Z" };
    return drop();
  };
  let reads = 0;
  let answer: () => void = () => {};
  const reread = new Promise<void>((resolve) => {
    answer = resolve;
  });
  const { calls } = mountQueue(rows, undefined, [], {
    ...keepingMoves(rows, {
      [waiting(1).id]: [moves, refused],
      [waiting(2).id]: [moves, () => drop()],
      [waiting(3).id]: [moves, movedElsewhere],
    }),
    "GET /scheduled-sends": async () => {
      reads += 1;
      if (reads === 3) await reread;
      return Response.json(rows);
    },
  });
  await screen.findByText("Quote 1");
  for (const index of [1, 2, 3]) await user.click(box(`Quote ${index}`));
  await moveTomorrow(user, 3);
  await user.click(await screen.findByRole("button", { name: "Undo" }));
  await waitFor(() => expect(reads).toBe(3));
  expect(patches(calls)).toHaveLength(6);
  expect(rowFaces()).toEqual({
    "Quote 1": "saving",
    "Quote 2": "saving",
    "Quote 3": "saving",
    "Quote 4": "waiting",
  });

  act(answer);
  await screen.findByText(
    "2 messages not moved back · 1 message not confirmed",
  );
  await waitFor(() =>
    expect(new Set(Object.values(rowFaces()))).toEqual(new Set(["live"])),
  );
}, 40_000);

it("keeps a message marked until its own move and the bulk Undo over it both end", async () => {
  const user = userEvent.setup();
  const { answers, undo } = await movedTogether(
    user,
    [waiting(1), waiting(2)],
    ["Quote 1"],
  );
  await user.click(screen.getByRole("button", { name: "Reschedule: Quote 1" }));
  await user.click(
    screen.getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }),
  );
  await user.click(undo);
  await waitFor(() => expect(answers).toHaveLength(3));

  act(() => answers[1]?.());
  await screen.findByText(/^Message moved to /);
  expect(rowFaces()).toEqual({ "Quote 1": "saving", "Quote 2": "waiting" });

  act(() => answers[2]?.());
  await waitFor(() =>
    expect(rowFaces()).toEqual({ "Quote 1": "live", "Quote 2": "live" }),
  );
}, 40_000);

it("says a bulk move only once the list read again holds the new times", async () => {
  const user = userEvent.setup();
  const rows = [waiting(1), waiting(2)];
  let reads = 0;
  let answer: () => void = () => {};
  const reread = new Promise<Response>((resolve) => {
    answer = () => resolve(Response.json(rows));
  });
  mountQueue(rows, undefined, [], {
    "GET /scheduled-sends": () => {
      reads += 1;
      return reads === 1 ? Response.json(rows) : reread;
    },
  });
  await tickAll(user, "Quote 1");
  await moveTomorrow(user, 2);
  await waitFor(() => expect(reads).toBe(2));
  expect(screen.queryByText(/^2 messages moved to /)).toBeNull();
  expect(screen.getByText("2 selected")).toBeTruthy();

  act(answer);
  expect(await screen.findByText(/^2 messages moved to /)).toBeTruthy();
  expect(screen.queryByText(/selected$/)).toBeNull();
});

it("offers a box only on a row that offers Reschedule", async () => {
  const user = userEvent.setup();
  mountQueue([
    waiting(1),
    waiting(2, { channel_provider: "slack", subject: "Channel" }),
    waiting(3, { status: "sent", subject: "Gone" }),
  ]);
  await screen.findByRole("button", { name: "Reschedule: Quote 1" });
  expect(screen.getAllByRole("checkbox")).toEqual([box("Quote 1")]);
  await user.click(screen.getByRole("button", { name: /^History/ }));
  await screen.findByText("Gone");
  expect(screen.queryByRole("checkbox")).toBeNull();
});

it("draws no box and no bar on a tab with nothing to move", async () => {
  const user = userEvent.setup();
  mountQueue([
    waiting(1),
    waiting(2, { status: "held", channel_provider: "slack" }),
  ]);
  await user.click(await screen.findByRole("checkbox"));
  expect(screen.getByText("1 selected")).toBeTruthy();
  await user.click(screen.getByRole("button", { name: /^Needs you/ }));
  await screen.findByText(en["sched.channelReply"]);
  expect(screen.queryByRole("checkbox")).toBeNull();
  expect(screen.queryByText(/selected$/)).toBeNull();
});

function Shortcuts() {
  useShortcutDispatcher();
  return null;
}

function rowOf(subject: string): HTMLElement {
  const row = screen.getByText(subject).closest("li[data-send]");
  if (!(row instanceof HTMLElement)) throw new Error(`no row for ${subject}`);
  return row;
}

it("walks the rows by key, ticks with X and opens the picker with Enter", async () => {
  const user = userEvent.setup();
  render(<Shortcuts />);
  mountQueue([waiting(1), waiting(2), waiting(3)]);
  await screen.findByText("Quote 3");
  await user.keyboard("j");
  expect(rowOf("Quote 1")).toHaveFocus();
  await user.keyboard("{ArrowDown}j");
  expect(rowOf("Quote 3")).toHaveFocus();
  await user.keyboard("k");
  expect(rowOf("Quote 2")).toHaveFocus();
  await user.keyboard("x");
  expect(box("Quote 2")).toBeChecked();
  await user.keyboard("{Enter}");
  const panel = await screen.findByRole("dialog", {
    name: "Reschedule: Quote 2",
  });
  expect(panel.contains(document.activeElement)).toBe(true);
  await user.keyboard("{Escape}");
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(rowOf("Quote 2")).toHaveFocus();
  expect(box("Quote 2")).toBeChecked();
  // With nothing open, Escape clears the ticks.
  await user.keyboard("{Escape}");
  expect(box("Quote 2")).not.toBeChecked();
});

it("leaves the keys to a text field that has focus", async () => {
  const user = userEvent.setup();
  render(<Shortcuts />);
  mountQueue([waiting(1), waiting(2)]);
  await screen.findByText("Quote 2");
  act(() => rowOf("Quote 1").focus());
  await user.keyboard("{Enter}");
  const day = within(
    await screen.findByRole("dialog", { name: "Reschedule: Quote 1" }),
  ).getByRole("textbox", { name: en["compose.scheduleDate"] });
  await user.click(day);
  await user.keyboard("jx{ArrowDown}");
  expect(day).toHaveFocus();
  expect(box("Quote 1")).not.toBeChecked();
  expect(box("Quote 2")).not.toBeChecked();
});

it("hands focus back to the row last worked on when the bar leaves", async () => {
  const user = userEvent.setup();
  mountQueue([waiting(1), waiting(2)]);
  await user.click(await screen.findByRole("checkbox", { name: /Quote 2/ }));
  await user.click(
    screen.getByRole("button", { name: en["bulk.clearSelection"] }),
  );
  expect(screen.queryByText(/selected$/)).toBeNull();
  expect(rowOf("Quote 2")).toHaveFocus();
});

it("hands focus back to a row when Escape clears after Select all", async () => {
  const user = userEvent.setup();
  mountQueue([waiting(1), waiting(2)]);
  await tickAll(user, "Quote 1");
  expect(screen.getByText("2 selected").closest(".lt-bulkbar")).toHaveFocus();
  await user.keyboard("{Escape}");
  expect(screen.queryByText(/selected$/)).toBeNull();
  expect(rowOf("Quote 1")).toHaveFocus();
});

it("hands Escape's focus to the trigger once a key-opened picker has saved", async () => {
  const user = userEvent.setup();
  render(<Shortcuts />);
  mountQueue([waiting(1), waiting(2)]);
  await screen.findByText("Quote 2");
  act(() => rowOf("Quote 1").focus());
  await user.keyboard("{Enter}");
  await user.click(
    within(
      await screen.findByRole("dialog", { name: "Reschedule: Quote 1" }),
    ).getByRole("button", { name: new RegExp(en["compose.scheduleTomorrow"]) }),
  );
  const trigger = screen.getByRole("button", { name: "Reschedule: Quote 1" });
  await screen.findByText(/^Message moved to /);
  await waitFor(() => expect(trigger).not.toHaveAttribute("aria-disabled"));

  await user.click(trigger);
  await screen.findByRole("dialog", { name: "Reschedule: Quote 1" });
  await user.keyboard("{Escape}");
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(trigger).toHaveFocus();
});

it("opens no picker with Enter while another message moves, and forgets the try", async () => {
  const user = userEvent.setup();
  let answer: () => void = () => {};
  mountQueue([waiting(1), waiting(2)], undefined, [], {
    [`PATCH /scheduled-sends/${waiting(1).id}`]: () =>
      new Promise<Response>((resolve) => {
        answer = () => resolve(Response.json({ ...waiting(1), version: 12 }));
      }),
  });
  await user.click(
    await screen.findByRole("button", { name: "Reschedule: Quote 1" }),
  );
  await user.click(
    screen.getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }),
  );
  const trigger = screen.getByRole("button", { name: "Reschedule: Quote 2" });
  await waitFor(() => expect(trigger).toHaveAttribute("aria-disabled", "true"));
  act(() => rowOf("Quote 2").focus());
  await user.keyboard("{Enter}");
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(rowOf("Quote 2")).toHaveFocus();

  act(answer);
  await waitFor(() => expect(trigger).not.toHaveAttribute("aria-disabled"));
  await user.click(trigger);
  await screen.findByRole("dialog", { name: "Reschedule: Quote 2" });
  await user.keyboard("{Escape}");
  // A remembered try would send Escape's focus to the row.
  expect(trigger).toHaveFocus();
});

it("closes the bulk picker when a row is unticked from outside it", async () => {
  const user = userEvent.setup();
  mountQueue([waiting(1), waiting(2), waiting(3)]);
  await tickAll(user, "Quote 1");
  await user.click(
    screen.getByRole("button", { name: "Reschedule 3 messages" }),
  );
  await screen.findByRole("dialog", { name: "Reschedule 3 messages" });

  act(() => box("Quote 2").focus());
  await user.keyboard(" ");

  expect(box("Quote 2")).not.toBeChecked();
  expect(box("Quote 2")).toHaveFocus();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(
    screen.getByRole("button", { name: "Reschedule 2 messages" }),
  ).toBeTruthy();
});

it("keeps focus on the bar's Reschedule after a keyboard save that one row refused", async () => {
  const user = userEvent.setup();
  mountQueue(TEN.slice(0, 3), undefined, [], {
    [`PATCH /scheduled-sends/${TEN[1]?.id}`]: refusal(409),
  });
  await tickAll(user, "Quote 0");
  act(() =>
    screen.getByRole("button", { name: "Reschedule 3 messages" }).focus(),
  );
  await user.keyboard("{Enter}");
  const choice = within(
    await screen.findByRole("dialog", { name: "Reschedule 3 messages" }),
  ).getByRole("button", { name: new RegExp(en["compose.scheduleTomorrow"]) });
  act(() => choice.focus());
  await user.keyboard("{Enter}");

  await screen.findByText(/^2 messages moved to .* · 1 message not moved$/);
  expect(document.activeElement).toBe(
    screen.getByRole("button", { name: "Reschedule 1 message" }),
  );
});

it("keeps the bulk picker open when the list is read again in another order", async () => {
  const user = userEvent.setup();
  const rows = [waiting(1), waiting(2), waiting(3)];
  let reads = 0;
  mountQueue(rows, undefined, [], {
    "GET /scheduled-sends": () => {
      reads += 1;
      // The same ids in another order; a new recipient shows the read landed.
      return Response.json(
        reads === 1
          ? rows
          : [...rows]
              .reverse()
              .map((row) => ({ ...row, to: ["new@acme.example"] })),
      );
    },
  });
  await tickAll(user, "Quote 1");
  await user.click(
    screen.getByRole("button", { name: "Reschedule 3 messages" }),
  );
  await screen.findByRole("dialog", { name: "Reschedule 3 messages" });

  vi.setSystemTime(new Date("2026-08-31T10:05:00Z"));
  act(() => {
    focusManager.setFocused(false);
    focusManager.setFocused(true);
  });
  await waitFor(() => expect(reads).toBe(2));
  expect(await screen.findAllByText(/new@acme\.example/)).toHaveLength(3);
  expect(
    screen.getByRole("dialog", { name: "Reschedule 3 messages" }),
  ).toBeTruthy();
});
