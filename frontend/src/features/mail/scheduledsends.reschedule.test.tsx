/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import {
  mountMoving,
  mountQueue,
  mountRefusing,
  picker,
  readerZone,
  WAITING,
  waiting,
} from "../../testing/scheduledsends.testkit";
import { useMomentChoice } from "./scheduledmoment";
import type { ScheduledSend } from "./scheduledqueue";
import {
  MomentPanel,
  type Move,
  RescheduleMenu,
} from "./scheduledsends.reschedule";

// Only the clock's date is faked: the fixtures sit on 1 September, and "today",
// "tomorrow" and the presets are read against now. Timers stay real so the
// queries settle on their own.
beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"], now: new Date("2026-08-31T10:00:00Z") });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

it("pins a move to the version the row was drawn from", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  const day = picker().getByRole("textbox", {
    name: en["compose.scheduleDate"],
  });
  const time = picker().getByRole("textbox", {
    name: en["compose.scheduleTime"],
  });
  // Seeded from the send's own moment, so a rep who opens the control and saves
  // without touching it does not move the message.
  expect(day).toHaveProperty(
    "value",
    expect.stringMatching(/^\d{2}\/\d{2}\/\d{4}$/),
  );
  expect(time).toHaveProperty("value", expect.stringMatching(/^\d{2}:\d{2}$/));
  await user.clear(day);
  await user.type(day, "02/09/2026");
  await user.clear(time);
  await user.type(time, "08:30");
  await user.tab();
  await user.click(screen.getByRole("button", { name: en["sched.moveSave"] }));
  const patch = calls.find((call) => call.method === "PATCH");
  expect(patch?.ifMatch).toBe("3");
  expect(patch?.body).toEqual({
    scheduled_at: new Date("2026-09-02T08:30").toISOString(),
    scheduled_tz: readerZone,
    scheduled_intent: { wall_clock: "2026-09-02T08:30", timezone: readerZone },
  });
});

// Undo is a second write. It carries the version the move returned, so it
// cannot overwrite a move another surface made in between.
it("undoes a move against the version the move returned", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  await user.click(
    screen.getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }),
  );
  await user.click(await screen.findByRole("button", { name: "Undo" }));
  const patches = calls.filter((call) => call.method === "PATCH");
  expect(patches).toHaveLength(2);
  expect(patches[1]?.ifMatch).toBe("4");
  expect(patches[1]?.body).toEqual({
    scheduled_at: WAITING.scheduled_at,
    scheduled_tz: WAITING.scheduled_tz,
  });
});

// Another tab drops what the page said about a row, never the move in flight.
it("keeps a move in flight across a tab switch and confirms it on return", async () => {
  const user = userEvent.setup();
  let answer: (response: Response) => void = () => {};
  const answered = new Promise<Response>((resolve) => {
    answer = resolve;
  });
  mountQueue([WAITING], undefined, [], {
    [`PATCH /scheduled-sends/${WAITING.id}`]: () => answered,
  });
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  await user.click(
    screen.getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }),
  );
  await user.click(screen.getByRole("button", { name: /^Needs you/ }));
  await user.click(screen.getByRole("button", { name: /^Upcoming/ }));
  expect(
    await screen.findByRole("button", { name: /Reschedule: / }),
  ).toHaveAttribute("aria-busy", "true");
  answer(
    new Response(JSON.stringify({ ...WAITING, version: 4 }), {
      headers: { "Content-Type": "application/json" },
    }),
  );
  expect(await screen.findByRole("button", { name: "Undo" })).toBeTruthy();
});

async function moveTomorrow(
  user: ReturnType<typeof userEvent.setup>,
  subject: string,
) {
  await user.click(
    await screen.findByRole("button", { name: `Reschedule: ${subject}` }),
  );
  await user.click(
    picker(subject).getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }),
  );
}

it("confirms a move still running when an Undo of an earlier move lands", async () => {
  const user = userEvent.setup();
  const second = {
    ...WAITING,
    id: "019f7e65-fbf7-7114-b114-40af4af63ae9",
    subject: "Second quote",
  };
  let answer: () => void = () => {};
  const answered = new Promise<Response>((resolve) => {
    answer = () => resolve(Response.json({ ...second, version: 4 }));
  });
  const { calls } = mountQueue([WAITING, second], undefined, [], {
    [`PATCH /scheduled-sends/${second.id}`]: () => answered,
  });
  await moveTomorrow(user, WAITING.subject);
  const undo = await screen.findByRole("button", { name: "Undo" });
  await moveTomorrow(user, second.subject);

  await user.click(undo);
  await waitFor(() =>
    expect(calls.filter((call) => call.method === "PATCH")).toHaveLength(3),
  );
  await waitFor(() =>
    expect(screen.queryByText(/^Message moved to /)).toBeNull(),
  );
  act(answer);

  expect(await screen.findByRole("button", { name: "Undo" })).toBeTruthy();
  expect(screen.getByText(/^Message moved to /)).toBeTruthy();
});

const reschedule = (subject: string) =>
  screen.getByRole("button", { name: `Reschedule: ${subject}` });

function expectSaving(trigger: HTMLElement) {
  expect(trigger).toHaveAttribute("aria-busy", "true");
  expect(trigger).toHaveAttribute("aria-disabled", "true");
  expect(trigger).not.toHaveAttribute("disabled");
}

function expectWaiting(trigger: HTMLElement) {
  expect(trigger).not.toHaveAttribute("aria-busy");
  expect(trigger).toHaveAttribute("aria-disabled", "true");
  expect(trigger).not.toHaveAttribute("disabled");
}

it("marks the moving message's Reschedule as saving and holds every other one, through its Undo too", async () => {
  const user = userEvent.setup();
  const second = {
    ...WAITING,
    id: "019f7e65-fbf7-7114-b114-40af4af63ae9",
    subject: "Second quote",
  };
  const answers: Array<() => void> = [];
  mountQueue([WAITING, second], undefined, [], {
    [`PATCH /scheduled-sends/${WAITING.id}`]: () =>
      new Promise<Response>((resolve) => {
        answers.push(() =>
          resolve(Response.json({ ...WAITING, version: 3 + answers.length })),
        );
      }),
  });
  await user.click(
    await screen.findByRole("checkbox", { name: /Second quote/ }),
  );
  const bulk = screen.getByRole("button", { name: "Reschedule 1 message" });
  await moveTomorrow(user, WAITING.subject);
  await waitFor(() => expectSaving(reschedule(WAITING.subject)));
  expectWaiting(reschedule(second.subject));
  expectWaiting(bulk);

  act(() => answers[0]?.());
  await user.click(await screen.findByRole("button", { name: "Undo" }));
  await waitFor(() => expect(answers).toHaveLength(2));
  await waitFor(() => expectSaving(reschedule(WAITING.subject)));
  expectWaiting(reschedule(second.subject));

  act(() => answers[1]?.());
  await waitFor(() =>
    expect(reschedule(second.subject)).not.toHaveAttribute("aria-disabled"),
  );
  expect(reschedule(WAITING.subject)).not.toHaveAttribute("aria-disabled");
  expect(bulk).not.toHaveAttribute("aria-disabled");
});

it("refuses the presets of an open picker while the Undo of another message runs", async () => {
  const user = userEvent.setup();
  const { answers, calls } = mountMoving([waiting(1), waiting(2)]);
  const writes = () => calls.filter((call) => call.method === "PATCH");
  await moveTomorrow(user, "Quote 1");
  await waitFor(() => expect(answers).toHaveLength(1));
  act(() => answers[0]?.());
  const undo = await screen.findByRole("button", { name: "Undo" });
  await waitFor(() =>
    expect(reschedule("Quote 2")).not.toHaveAttribute("aria-disabled"),
  );
  await user.click(reschedule("Quote 2"));
  const preset = picker("Quote 2").getByRole("button", {
    name: new RegExp(en["compose.scheduleTomorrow"]),
  });
  act(() => undo.focus());
  await user.keyboard("{Enter}");
  await waitFor(() => expect(answers).toHaveLength(2));

  await user.click(preset);
  expect(writes()).toHaveLength(2);
  expectWaiting(preset);
  expect(preset).toHaveFocus();

  act(() => answers[1]?.());
  await waitFor(() => expect(preset).not.toHaveAttribute("aria-disabled"));
  await user.click(preset);
  await waitFor(() => expect(writes()).toHaveLength(3));
  expect(writes()[2]?.path).toContain(waiting(2).id);
}, 40_000);

it("refuses the presets of a panel whose own save is running", async () => {
  const user = userEvent.setup();
  const onChoose = vi.fn();
  function SavingPanel() {
    const now = new Date();
    return (
      <MomentPanel
        now={now}
        zone={readerZone}
        choice={useMomentChoice(readerZone, now)}
        pending
        waiting={false}
        onChoose={onChoose}
      />
    );
  }
  render(
    <LocaleProvider initial="en">
      <SavingPanel />
    </LocaleProvider>,
  );
  const preset = screen.getByRole("button", {
    name: new RegExp(en["compose.scheduleTomorrow"]),
  });
  await user.click(preset);
  expect(onChoose).not.toHaveBeenCalled();
  expectWaiting(preset);
});

it("offers no Undo for a held message, since the move released it", async () => {
  const user = userEvent.setup();
  mountQueue([{ ...WAITING, status: "held" }]);
  await user.click(await screen.findByRole("button", { name: /^Needs you/ }));
  await moveTomorrow(user, WAITING.subject);
  expect(await screen.findByText(/^Message moved to /)).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
});

it("confirms a move only once the list read again holds its new time", async () => {
  const user = userEvent.setup();
  let reads = 0;
  let answer: () => void = () => {};
  const reread = new Promise<Response>((resolve) => {
    answer = () =>
      resolve(
        Response.json([
          { ...WAITING, scheduled_at: "2026-09-01T06:00:00Z", version: 4 },
        ]),
      );
  });
  mountQueue([WAITING], undefined, [], {
    "GET /scheduled-sends": () => {
      reads += 1;
      return reads === 1 ? Response.json([WAITING]) : reread;
    },
  });
  await moveTomorrow(user, WAITING.subject);
  await waitFor(() => expect(reads).toBe(2));
  expect(screen.queryByText(/^Message moved to /)).toBeNull();

  act(answer);
  expect(await screen.findByText(/^Message moved to /)).toBeTruthy();
});

it("moves nothing back once the old time has passed, and says so", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([WAITING]);
  await moveTomorrow(user, WAITING.subject);
  const undo = await screen.findByRole("button", { name: "Undo" });
  vi.setSystemTime(new Date("2026-09-01T08:00:00Z"));

  await user.click(undo);
  expect(await screen.findByText("1 message not moved back")).toBeTruthy();
  expect(calls.filter((call) => call.method === "PATCH")).toHaveLength(1);
});

it("refuses to move a message to nowhere", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  await user.clear(picker().getByLabelText(en["compose.scheduleTime"]));
  await user.tab();
  expect(
    screen
      .getByRole("button", { name: en["sched.moveSave"] })
      .hasAttribute("disabled"),
  ).toBe(true);
  expect(calls.some((call) => call.method === "PATCH")).toBe(false);
});

it("refuses to move a message to a moment already past", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  const day = picker().getByRole("textbox", {
    name: en["compose.scheduleDate"],
  });
  await user.clear(day);
  await user.type(day, "02/09/2020");
  await user.tab();
  const save = screen.getByRole("button", { name: en["sched.moveSave"] });
  expect(
    save.hasAttribute("disabled") ||
      save.getAttribute("aria-disabled") === "true",
  ).toBe(true);
  await user.click(save);
  expect(calls.some((call) => call.method === "PATCH")).toBe(false);
  expect(screen.getByText(en["compose.schedulePast"])).toBeTruthy();
});

it("tells the reader to read the list again when the row is not the row on the server", async () => {
  const user = userEvent.setup();
  mountRefusing([WAITING], "PATCH");
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  await user.click(screen.getByRole("button", { name: en["sched.moveSave"] }));
  expect(await screen.findByText(en["sched.skewTitle"])).toBeTruthy();
  expect(screen.getByRole("button", { name: "Reload" })).toBeTruthy();
  // The raw server detail names a row version, which says nothing about what
  // to do next, so it never reaches the reader.
  expect(screen.queryByText(/is not the current version/)).toBeNull();
});

const pad = (part: number) => String(part).padStart(2, "0");

// The three moments a rep most often wants are one press, and each is written
// as the instant it names in the reader's own zone.
it("moves a message to tomorrow morning in one press", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  await user.click(
    screen.getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }),
  );
  const patch = calls.find((call) => call.method === "PATCH");
  const expected = new Date("2026-08-31T10:00:00Z");
  expected.setDate(expected.getDate() + 1);
  expected.setHours(8, 0, 0, 0);
  expect(patch?.ifMatch).toBe("3");
  expect(patch?.body).toEqual({
    scheduled_at: expected.toISOString(),
    scheduled_tz: readerZone,
    scheduled_intent: {
      wall_clock: `${expected.getFullYear()}-${pad(expected.getMonth() + 1)}-${pad(expected.getDate())}T08:00`,
      timezone: readerZone,
    },
  });
});

it("starts an overdue message's picker empty, ready for a new choice", async () => {
  const user = userEvent.setup();
  mountQueue([{ ...WAITING, scheduled_at: "2026-08-30T07:00:00Z" }]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  expect(
    picker().getByRole("textbox", { name: en["compose.scheduleDate"] }),
  ).toHaveProperty("value", "");
  expect(
    picker().getByRole("textbox", { name: en["compose.scheduleTime"] }),
  ).toHaveProperty("value", "");
});

// A save moves the row the sender saw. A version that changed while the picker
// was open is the server's to refuse, not the picker's to adopt.
it("moves the version the row had when the picker opened", async () => {
  const user = userEvent.setup();
  const moves: Move[] = [];
  const send: ScheduledSend = {
    id: WAITING.id,
    status: "scheduled",
    scheduled_at: WAITING.scheduled_at,
    scheduled_tz: WAITING.scheduled_tz,
    subject: WAITING.subject,
    to: WAITING.to,
    version: 3,
    created_at: WAITING.created_at,
    updated_at: WAITING.updated_at,
  };
  const menu = (version: number) => (
    <LocaleProvider initial="en">
      <RescheduleMenu
        send={{ ...send, version }}
        now={new Date()}
        pending={false}
        onMove={(move) => moves.push(move)}
      />
    </LocaleProvider>
  );
  const { rerender } = render(menu(3));
  await user.click(screen.getByRole("button", { name: /Reschedule: / }));
  rerender(menu(4));
  await user.click(
    screen.getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }),
  );
  expect(moves).toEqual([
    expect.objectContaining({ id: WAITING.id, version: 3 }),
  ]);
});

// The night of 24 to 25 October ends summer time in Berlin, so tomorrow's preset
// keeps an offset today's does not. The caption names the zone and no offset.
it("names the zone without an offset a preset across a clock change would contradict", async () => {
  vi.setSystemTime(new Date("2026-10-24T10:00:00Z"));
  const user = userEvent.setup();
  mountQueue([
    {
      ...WAITING,
      scheduled_at: "2026-10-30T09:00:00Z",
      scheduled_tz: "Europe/Berlin",
    },
  ]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  const panel = picker();
  expect(panel.getByText("Central European Time").textContent).not.toMatch(
    /UTC/,
  );
  expect(
    panel.getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }).textContent,
  ).toContain("08:00");
});
