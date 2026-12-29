/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { focusManager } from "@tanstack/react-query";
import {
  act,
  cleanup,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { useConnectivity } from "../../lib/connectivity";
import { problemResponse } from "../../testing/compose.testkit";
import {
  type Call,
  keepingMoves,
  LOST_ANSWERS,
  type MoveAnswer,
  mountQueue,
  picker,
  readerZone,
  refused,
  type Send,
  WAITING,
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
  vi.restoreAllMocks();
  vi.useRealTimers();
  focusManager.setFocused(undefined);
});

const NOT_MOVED = "Message not moved. Try again.";
const NOT_CONFIRMED =
  "New time not confirmed. Check the time shown here before you try again.";
const TOMORROW_8 = "01/09/2026, 08:00";
const ELSEWHERE = "2026-09-05T12:00:00Z";

const drop = LOST_ANSWERS["a dropped connection"];
const landedThen =
  (answer: () => Response | Promise<Response>): MoveAnswer =>
  (commit) => {
    commit();
    return answer();
  };
const neverLanded: MoveAnswer = () => drop();
/** The server's own fault, which names no outcome but does name its request. */
const fault = () =>
  problemResponse({ title: "Internal", status: 500, request_id: "req-7" }, 500);
const landed = landedThen(drop);

/** A message due a day after tomorrow's preset, so a move changes its day. */
const quote = (index: number) =>
  waiting(index, {
    scheduled_at: new Date(Date.UTC(2026, 8, 2, 7, index)).toISOString(),
  });

/** Another screen moves `rows[index]` to a time of its own. */
function moveElsewhere(rows: Send[], index: number) {
  const row = rows[index];
  if (!row) throw new Error(`no row ${index}`);
  rows[index] = {
    ...row,
    scheduled_at: ELSEWHERE,
    version: row.version + 1,
  };
}

const patches = (calls: readonly Call[]) =>
  calls.filter((call) => call.method === "PATCH");
const listReads = (calls: readonly Call[]) =>
  calls.filter(
    (call) => call.method === "GET" && call.path.endsWith("/scheduled-sends"),
  );
/** What an Undo sends to put `send` back after one move. */
const wayBack = (send: Send) => ({
  id: send.id,
  ifMatch: String(send.version + 1),
  body: { scheduled_at: send.scheduled_at, scheduled_tz: readerZone },
});
const sent = ({ path, ifMatch, body }: Call) => ({
  id: path.split("/").at(-1),
  ifMatch,
  body,
});

/** The list as the server has it, until `breaks` says reads fail. */
function list(rows: Send[], breaks: () => boolean) {
  return {
    "GET /scheduled-sends": () =>
      breaks()
        ? Response.json({ title: "Internal", status: 500 }, { status: 500 })
        : Response.json(rows),
  };
}

const tomorrow = { name: new RegExp(en["compose.scheduleTomorrow"]) };

async function moveRow(user: UserEvent, { subject }: Send) {
  await user.click(
    await screen.findByRole("button", { name: `Reschedule: ${subject}` }),
  );
  await user.click(picker(subject).getByRole("button", tomorrow));
}

async function moveAll(user: UserEvent, count: number) {
  await user.click(await screen.findByRole("checkbox", { name: /Quote 0$/ }));
  await user.click(screen.getByRole("button", { name: en["bulk.selectAll"] }));
  const name = `Reschedule ${count} messages`;
  await user.click(screen.getByRole("button", { name }));
  await user.click(
    within(screen.getByRole("dialog", { name })).getByRole("button", tomorrow),
  );
}

const undoButton = () => screen.queryByRole("button", { name: "Undo" });
const ticked = () =>
  screen
    .getAllByRole("checkbox", { name: /Quote \d$/, checked: true })
    .map((box) => box.closest("li")?.querySelector("strong")?.textContent);

describe("a row's move whose answer was lost", () => {
  it.each(Object.entries(LOST_ANSWERS))(
    "reads as a normal move after %s when the list shows it landed",
    async (_, answer) => {
      const user = userEvent.setup();
      const before = quote(0);
      const rows = [before];
      const { calls } = mountQueue(
        rows,
        undefined,
        [],
        keepingMoves(rows, { [before.id]: [landedThen(answer)] }),
      );
      await moveRow(user, before);
      expect(
        await screen.findByText(`Message moved to ${TOMORROW_8}`),
      ).toBeTruthy();
      expect(screen.queryByRole("alert")).toBeNull();

      await user.click(screen.getByRole("button", { name: "Undo" }));
      await waitFor(() => expect(patches(calls)).toHaveLength(2));
      expect(patches(calls).slice(1).map(sent)).toEqual([wayBack(before)]);
    },
  );

  it("does so under the shell's connectivity watcher too", async () => {
    const user = userEvent.setup();
    renderHook(() => useConnectivity());
    const before = quote(0);
    const rows = [before];
    mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, { [before.id]: [landed] }),
    );
    await moveRow(user, before);
    expect(
      await screen.findByText(`Message moved to ${TOMORROW_8}`),
    ).toBeTruthy();
    expect(undoButton()).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("says under the row that it did not move, until another tab drops it", async () => {
    const user = userEvent.setup();
    const before = quote(0);
    const rows = [before, quote(1)];
    const { calls } = mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, { [before.id]: [neverLanded] }),
    );
    await moveRow(user, before);
    const line = await screen.findByText(NOT_MOVED);
    expect(line.closest("li")?.textContent).toContain("Quote 0");
    expect(listReads(calls)).toHaveLength(2);
    expect(undoButton()).toBeNull();

    await user.click(screen.getByRole("button", { name: /^History/ }));
    await user.click(screen.getByRole("button", { name: /^Upcoming/ }));
    expect(screen.queryByText(NOT_MOVED)).toBeNull();
  });

  it("claims nothing when another screen moved the message since", async () => {
    const user = userEvent.setup();
    const before = quote(0);
    const rows = [before];
    mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, {
        [before.id]: [
          landedThen(() => {
            moveElsewhere(rows, 0);
            return drop();
          }),
        ],
      }),
    );
    await moveRow(user, before);
    // The line sends the reader to the time beside it, so that time is the new one.
    const line = await screen.findByText(NOT_CONFIRMED);
    expect(line.closest("li")?.querySelector("time")).toHaveAttribute(
      "datetime",
      ELSEWHERE,
    );
    expect(undoButton()).toBeNull();
  });

  it("claims nothing when the list cannot be read again", async () => {
    const user = userEvent.setup();
    const before = quote(0);
    const rows = [before];
    let broken = false;
    mountQueue(rows, undefined, [], {
      ...list(rows, () => broken),
      ...keepingMoves(rows, {
        [before.id]: [
          () => {
            broken = true;
            return drop();
          },
        ],
      }),
    });
    await moveRow(user, before);
    expect(await screen.findByText(NOT_CONFIRMED)).toBeTruthy();
    expect(undoButton()).toBeNull();
  });

  it("does not say the change was not saved when the message left the tab", async () => {
    const user = userEvent.setup();
    const before = quote(0);
    const rows = [before, quote(1)];
    mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, {
        [before.id]: [
          () => {
            rows[0] = { ...before, status: "held", version: 11 };
            return drop();
          },
        ],
      }),
    );
    await moveRow(user, before);
    expect(await screen.findByText(en["sched.writeUnconfirmed"])).toBeTruthy();
    expect(screen.getByText(en["sched.writeUnconfirmedHow"])).toBeTruthy();
    expect(screen.queryByText(NOT_CONFIRMED)).toBeNull();
    expect(screen.queryByText(en["sched.writeFailed"])).toBeNull();
  });

  it("drops the line once a later read shows the message moved after all", async () => {
    const user = userEvent.setup();
    const before = quote(0);
    const rows = [before];
    let commitLate: () => void = () => {};
    mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, {
        [before.id]: [
          (commit) => {
            commitLate = commit;
            return drop();
          },
        ],
      }),
    );
    await moveRow(user, before);
    expect(await screen.findByText(NOT_MOVED)).toBeTruthy();

    commitLate();
    vi.setSystemTime(new Date("2026-08-31T10:05:00Z"));
    act(() => {
      focusManager.setFocused(false);
      focusManager.setFocused(true);
    });
    await waitFor(() => expect(screen.queryByText(NOT_MOVED)).toBeNull());
    expect(screen.queryByText(en["sched.writeFailed"])).toBeNull();
  });

  it("drops the line once a later read shows the message has left the queue", async () => {
    const user = userEvent.setup();
    const before = quote(0);
    const rows = [before, quote(1)];
    mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, { [before.id]: [neverLanded] }),
    );
    await moveRow(user, before);
    expect(await screen.findByText(NOT_MOVED)).toBeTruthy();

    rows[0] = { ...before, status: "sent" };
    vi.setSystemTime(new Date("2026-08-31T10:05:00Z"));
    act(() => {
      focusManager.setFocused(false);
      focusManager.setFocused(true);
    });
    await waitFor(() => expect(screen.queryByText("Quote 0")).toBeNull());
    expect(screen.queryByText(NOT_MOVED)).toBeNull();
    expect(screen.queryByText(en["sched.writeFailed"])).toBeNull();
  });

  it.each([
    ["did not move", NOT_MOVED, false],
    ["may have moved", NOT_CONFIRMED, true],
  ])(
    "names the server's reference when the message %s",
    async (_, said, elsewhere) => {
      const user = userEvent.setup();
      const before = quote(0);
      const rows = [before];
      mountQueue(
        rows,
        undefined,
        [],
        keepingMoves(rows, {
          [before.id]: [
            () => {
              if (elsewhere) moveElsewhere(rows, 0);
              return fault();
            },
          ],
        }),
      );
      await moveRow(user, before);
      expect(await screen.findByText(`${said} Reference: req-7`)).toBeTruthy();
    },
  );

  it("claims no move of its own when the server rolled it back for another's", async () => {
    const user = userEvent.setup();
    const before = quote(0);
    const rows = [before];
    const detail = "This write met another one and was rolled back.";
    mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, {
        [before.id]: [
          (commit) => {
            // Another screen's move to the same time is what this one met.
            commit();
            return problemResponse(
              { status: 503, code: "write_contention", detail },
              503,
            );
          },
        ],
      }),
    );
    await moveRow(user, before);
    expect(await screen.findByText(detail)).toBeTruthy();
    expect(undoButton()).toBeNull();
  });

  it("reports the lost answer to the console, for the bug it may be", async () => {
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    const user = userEvent.setup();
    const before = quote(0);
    const rows = [before];
    mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, { [before.id]: [landed] }),
    );
    await moveRow(user, before);
    await screen.findByText(`Message moved to ${TOMORROW_8}`);
    expect(logged).toHaveBeenCalledWith(expect.any(TypeError));
  });

  it("keeps the offline wording for a move that never left the device", async () => {
    const user = userEvent.setup();
    renderHook(() => useConnectivity());
    const before = quote(0);
    const rows = [before];
    mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, { [before.id]: [neverLanded] }),
    );
    await screen.findByText("Quote 0");
    vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);
    await moveRow(user, before);
    expect(
      await screen.findByText(en["connectivity.unsaved.offline"]),
    ).toBeTruthy();
  });
});

it("says a row's refusal at once, without reading the list again", async () => {
  const user = userEvent.setup();
  const before = quote(0);
  const rows = [before];
  const { calls } = mountQueue(
    rows,
    undefined,
    [],
    keepingMoves(rows, { [before.id]: [refused] }),
  );
  await moveRow(user, before);
  expect(await screen.findByRole("alert")).toBeTruthy();
  expect(listReads(calls)).toHaveLength(1);
});

it("keeps the delete dialog open and reads the list again when a gateway answers with nothing", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([WAITING], undefined, [], {
    [`POST /scheduled-sends/${WAITING.id}/cancel`]:
      LOST_ANSWERS["a gateway's empty 504"],
  });
  await user.click(
    await screen.findByRole("button", {
      name: en["table.rowActions"].replace("{name}", WAITING.subject),
    }),
  );
  await user.click(
    await screen.findByRole("button", {
      name: en["sched.deleteFor"].replace("{subject}", WAITING.subject),
    }),
  );
  await user.click(
    await screen.findByRole("button", { name: en["sched.deleteConfirm"] }),
  );
  expect(
    await within(screen.getByRole("dialog")).findByText(
      en["common.errorNoCause"],
    ),
  ).toBeTruthy();
  await waitFor(() => expect(listReads(calls)).toHaveLength(2));
});

describe("a row's Undo", () => {
  it("puts the message back without a complaint when only its answer was lost", async () => {
    const user = userEvent.setup();
    const before = quote(0);
    const rows = [before];
    const { calls } = mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, {
        [before.id]: [(commit) => Response.json(commit()), landed],
      }),
    );
    await moveRow(user, before);
    await user.click(await screen.findByRole("button", { name: "Undo" }));
    await waitFor(() => expect(listReads(calls)).toHaveLength(3));
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: "Reschedule: Quote 0" }),
      ).not.toHaveAttribute("aria-disabled"),
    );
    expect(rows[0]).toMatchObject({ scheduled_at: before.scheduled_at });
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("says so when it was lost before it landed", async () => {
    const user = userEvent.setup();
    const before = quote(0);
    const rows = [before];
    mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, {
        [before.id]: [(commit) => Response.json(commit()), neverLanded],
      }),
    );
    await moveRow(user, before);
    await user.click(await screen.findByRole("button", { name: "Undo" }));
    expect(await screen.findByText(NOT_MOVED)).toBeTruthy();
  });

  it("is refused, and says it, when another screen moved the message since", async () => {
    const user = userEvent.setup();
    const before = quote(0);
    const rows = [before];
    mountQueue(rows, undefined, [], keepingMoves(rows));
    await moveRow(user, before);
    const undo = await screen.findByRole("button", { name: "Undo" });
    moveElsewhere(rows, 0);
    await user.click(undo);
    expect(await screen.findByText(en["sched.skewTitle"])).toBeTruthy();
    expect(rows[0]).toMatchObject({ scheduled_at: ELSEWHERE });
  });
});

describe("a bulk move with lost answers", () => {
  it("counts, unticks and undoes a message the list shows moved", async () => {
    const user = userEvent.setup();
    const before = [quote(0), quote(1)];
    const rows = [...before];
    const { calls } = mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, { [quote(1).id]: [landed] }),
    );
    await moveAll(user, 2);
    expect(
      await screen.findByText(`2 messages moved to ${TOMORROW_8}`),
    ).toBeTruthy();
    expect(screen.queryByText(/selected$/)).toBeNull();

    await user.click(screen.getByRole("button", { name: "Undo" }));
    expect(await screen.findByText("2 messages moved back")).toBeTruthy();
    expect(patches(calls).slice(2).map(sent)).toEqual(before.map(wayBack));
  });

  it("names moved, refused and unconfirmed messages, and undoes only the moved", async () => {
    const user = userEvent.setup();
    const before = Array.from({ length: 10 }, (_, index) => quote(index));
    const rows = [...before];
    const { calls } = mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, {
        [quote(3).id]: [refused],
        [quote(7).id]: [
          landedThen(() => {
            moveElsewhere(rows, 7);
            return drop();
          }),
        ],
      }),
    );
    await moveAll(user, 10);
    expect(
      await screen.findByText(
        `8 messages moved to ${TOMORROW_8} · 1 message not moved · 1 message not confirmed`,
      ),
    ).toBeTruthy();
    expect(ticked()).toEqual(["Quote 3", "Quote 7"]);
    expect(listReads(calls)).toHaveLength(2);

    await user.click(screen.getByRole("button", { name: "Undo" }));
    expect(await screen.findByText("8 messages moved back")).toBeTruthy();
    expect(patches(calls).slice(10).map(sent)).toEqual(
      before
        .filter(({ subject }) => !["Quote 3", "Quote 7"].includes(subject))
        .map(wayBack),
    );
    expect(rows[7]).toMatchObject({ scheduled_at: ELSEWHERE });
  });

  it("keeps a message that did not move ticked, among the not moved", async () => {
    const user = userEvent.setup();
    const rows = [quote(0), quote(1)];
    mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, { [quote(1).id]: [neverLanded] }),
    );
    await moveAll(user, 2);
    expect(
      await screen.findByText(
        `1 message moved to ${TOMORROW_8} · 1 message not moved`,
      ),
    ).toBeTruthy();
    expect(ticked()).toEqual(["Quote 1"]);
  });

  it("confirms no lost move when the list cannot be read again", async () => {
    const user = userEvent.setup();
    const rows = [quote(0), quote(1)];
    let broken = false;
    const breaks: MoveAnswer = () => {
      broken = true;
      return drop();
    };
    mountQueue(rows, undefined, [], {
      ...list(rows, () => broken),
      ...keepingMoves(rows, {
        [quote(0).id]: [breaks],
        [quote(1).id]: [breaks],
      }),
    });
    await moveAll(user, 2);
    expect(await screen.findByText("2 messages not confirmed")).toBeTruthy();
    expect(ticked()).toEqual(["Quote 0", "Quote 1"]);
    expect(undoButton()).toBeNull();
  });

  it("reports a lost answer to the console too", async () => {
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    const user = userEvent.setup();
    const rows = [quote(0), quote(1)];
    mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, { [quote(1).id]: [landed] }),
    );
    await moveAll(user, 2);
    await screen.findByText(`2 messages moved to ${TOMORROW_8}`);
    expect(logged).toHaveBeenCalledWith(expect.any(TypeError));
  });

  it("reports a client's own error to the console, once", async () => {
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    const user = userEvent.setup();
    const rows = [quote(0), quote(1)];
    const bug = new Error("a bug of the client's");
    mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, { [quote(1).id]: [() => Promise.reject(bug)] }),
    );
    await moveAll(user, 2);
    await screen.findByText(
      `1 message moved to ${TOMORROW_8} · 1 message not moved`,
    );
    expect(logged.mock.calls.filter(([error]) => error === bug)).toHaveLength(
      1,
    );
  });

  it("counts a lost Undo by what the list shows", async () => {
    const user = userEvent.setup();
    const rows = [quote(0), quote(1), quote(2)];
    const moves: MoveAnswer = (commit) => Response.json(commit());
    mountQueue(
      rows,
      undefined,
      [],
      keepingMoves(rows, {
        [quote(0).id]: [moves, landed],
        [quote(1).id]: [moves, neverLanded],
        [quote(2).id]: [
          moves,
          landedThen(() => {
            moveElsewhere(rows, 2);
            return drop();
          }),
        ],
      }),
    );
    await moveAll(user, 3);
    await user.click(await screen.findByRole("button", { name: "Undo" }));
    expect(
      await screen.findByText(
        "1 message moved back · 1 message not moved back · 1 message not confirmed",
      ),
    ).toBeTruthy();
  });

  it("leaves a message another screen moved since where that screen put it", async () => {
    const user = userEvent.setup();
    const rows = [quote(0), quote(1)];
    mountQueue(rows, undefined, [], keepingMoves(rows));
    await moveAll(user, 2);
    const undo = await screen.findByRole("button", { name: "Undo" });
    moveElsewhere(rows, 1);
    await user.click(undo);
    expect(
      await screen.findByText(
        "1 message moved back · 1 message not moved back",
      ),
    ).toBeTruthy();
    expect(rows[1]).toMatchObject({ scheduled_at: ELSEWHERE });
  });
});
