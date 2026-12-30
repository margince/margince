/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  defaultScheduler,
  focusManager,
  notifyManager,
  type QueryClient,
} from "@tanstack/react-query";
import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { en } from "../i18n/en";
import { createQueryClient } from "../lib/queryclient";
import { checksAnswer, historyAnswer } from "../testing/scheduledsends.answers";
import {
  type Call,
  keepingMoves,
  mountQueue,
  type Send,
  WAITING,
  waiting,
} from "../testing/scheduledsends.testkit";
import {
  allowedPreview,
  refusedPreview,
} from "../testing/sendpermission.testkit";

// When the page asks History and its one send check again, under the app's own
// query client. Also what a row says of each check.

const REFUSED = en["sendPermission.refused"];
const UNANSWERED = en["sendPermission.unanswered"];
const CONTACT = "019f7e65-fbf7-7114-b114-40af4af64abc";

let client: QueryClient;

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"], now: new Date("2026-08-31T10:00:00Z") });
  // A query's news renders in the same turn, so `quiet` leaves none behind.
  notifyManager.setScheduler(queueMicrotask);
  client = createQueryClient();
});

afterEach(() => {
  cleanup();
  client.clear();
  focusManager.setFocused(undefined);
  notifyManager.setScheduler(defaultScheduler);
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

const count = (calls: readonly Call[], path: string) =>
  calls.filter((call) => call.path.endsWith(path)).length;
const checks = (calls: readonly Call[]) => count(calls, "/send-checks");

const refuseAll = (addresses: readonly string[]) => ({
  ...allowedPreview(addresses),
  allowed: false,
  recipients: addresses.flatMap(
    (address) =>
      refusedPreview(address, {
        reason_code: "marketing_objection",
        decided_by: "subject",
      }).recipients,
  ),
});

function rowOf(subject: string) {
  const row = screen.getByText(subject).closest("li");
  if (!row) throw new Error(`no row ${subject}`);
  return within(row);
}

/** A route that answers only when released, as a real network answers after a render. */
function heldRoute(answer: (call: Call) => Response | Promise<Response>) {
  const waitingCalls: Array<() => void> = [];
  return {
    route: (call: Call) =>
      new Promise<Response>((resolve) => {
        waitingCalls.push(() => resolve(answer(call)));
      }),
    release: async () => {
      await waitFor(() => expect(waitingCalls).not.toHaveLength(0));
      await quiet();
      act(() => waitingCalls.shift()?.());
      await quiet();
    },
  };
}

/** Lets everything already answered reach the page. */
const quiet = () => act(() => new Promise((done) => setImmediate(done)));

it("asks once for the whole list and says each refusal on its row", async () => {
  const { calls } = mountQueue(
    [
      waiting(1, { cc: ["cfo@acme.test"], bcc: ["CEO@acme.test"] }),
      waiting(2),
      waiting(3, { status: "held" }),
      waiting(4, { channel_provider: "telegram" }),
    ],
    (addresses) =>
      addresses.length === 1
        ? allowedPreview(addresses)
        : refuseAll([...new Set(addresses.map((a) => a.toLowerCase()))]),
    [],
    {},
    client,
  );
  await screen.findByRole("button", { name: REFUSED });
  expect(rowOf("Quote 1").getByRole("button", { name: REFUSED })).toBeTruthy();
  expect(rowOf("Quote 2").queryByRole("button", { name: REFUSED })).toBeNull();
  expect(screen.queryByText(UNANSWERED)).toBeNull();
  await quiet();
  expect(checks(calls)).toBe(1);
});

it("says nothing on a row until its answer is in", async () => {
  let answer: () => void = () => {};
  mountQueue([WAITING], undefined, [], {
    "GET /scheduled-sends/send-checks": () =>
      new Promise<Response>((resolve) => {
        answer = () => resolve(Response.json({ data: [{ id: WAITING.id }] }));
      }),
  });
  await screen.findByText(WAITING.subject);
  await quiet();
  expect(screen.queryByText(UNANSWERED)).toBeNull();
  act(answer);
  expect(await screen.findByText(UNANSWERED)).toBeTruthy();
});

const preview = allowedPreview(WAITING.to);
it.each<[string, unknown, number]>([
  ["names no such message", { data: [] }, 200],
  ["lists the message unchecked", { data: [{ id: WAITING.id }] }, 200],
  [
    "is about an older version",
    { data: [{ id: WAITING.id, version: WAITING.version - 1, preview }] },
    200,
  ],
  [
    "leaves out a recipient",
    {
      data: [
        {
          id: WAITING.id,
          version: WAITING.version,
          preview: allowedPreview([]),
        },
      ],
    },
    200,
  ],
  ["is not a list", {}, 200],
  ["is a refusal", { title: "Forbidden", status: 403 }, 403],
])("says it could not check when the answer %s", async (_, body, status) => {
  vi.spyOn(console, "error").mockImplementation(() => undefined);
  mountQueue(
    [WAITING],
    undefined,
    [],
    {
      "GET /scheduled-sends/send-checks": () => Response.json(body, { status }),
    },
    client,
  );
  expect(await screen.findByText(UNANSWERED)).toBeTruthy();
});

it("asks again when the page regains focus, and not when the list is read again unchanged", async () => {
  const { calls } = mountQueue([WAITING], undefined, [], {}, client);
  await waitFor(() => expect(checks(calls)).toBe(1));
  await quiet();
  await act(() =>
    client.refetchQueries({ queryKey: ["scheduled-sends"], exact: true }),
  );
  await quiet();
  expect(count(calls, "/scheduled-sends")).toBe(2);
  expect(checks(calls)).toBe(1);

  act(() => {
    focusManager.setFocused(false);
    focusManager.setFocused(true);
  });
  await waitFor(() => expect(checks(calls)).toBe(2));
});

/** One 60 s poll of the list. */
const poll = async () => {
  await act(() =>
    client.refetchQueries({ queryKey: ["scheduled-sends"], exact: true }),
  );
  await quiet();
};

const returnToPage = () =>
  act(() => {
    focusManager.setFocused(false);
    focusManager.setFocused(true);
  });

it("asks a failed check again on focus or a write, never on a poll, and keeps its note", async () => {
  vi.spyOn(console, "error").mockImplementation(() => undefined);
  const user = userEvent.setup();
  const rows: Send[] = [waiting(1), waiting(2)];
  const list = heldRoute(() => Response.json(rows));
  const { calls } = mountQueue(
    rows,
    undefined,
    [],
    {
      ...keepingMoves(rows),
      "GET /scheduled-sends": list.route,
      "GET /scheduled-sends/send-checks": () =>
        Response.json({ title: "Forbidden", status: 403 }, { status: 403 }),
    },
    client,
  );
  await list.release();
  expect(await screen.findAllByText(UNANSWERED)).toHaveLength(2);

  for (let polls = 0; polls < 3; polls += 1) {
    const read = client.refetchQueries({
      queryKey: ["scheduled-sends"],
      exact: true,
    });
    await quiet();
    expect(screen.getAllByText(UNANSWERED)).toHaveLength(2);
    await list.release();
    await read;
    await quiet();
    expect(screen.getAllByText(UNANSWERED)).toHaveLength(2);
  }
  expect(checks(calls)).toBe(1);

  returnToPage();
  expect(screen.getAllByText(UNANSWERED)).toHaveLength(2);
  await waitFor(() => expect(checks(calls)).toBe(2));
  await quiet();

  await user.click(screen.getByRole("button", { name: "Reschedule: Quote 1" }));
  await user.click(
    screen.getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }),
  );
  await list.release();
  await screen.findByText(/^Message moved to /);
  await waitFor(() => expect(checks(calls)).toBeGreaterThan(2));
});

it("keeps the note while a check that failed after a changed queue is asked again", async () => {
  vi.spyOn(console, "error").mockImplementation(() => undefined);
  const rows: Send[] = [waiting(1)];
  let fails = false;
  const check = heldRoute(() =>
    fails
      ? Response.json({ title: "Forbidden", status: 403 }, { status: 403 })
      : Response.json(checksAnswer(rows, refuseAll)),
  );
  mountQueue(
    rows,
    undefined,
    [],
    { "GET /scheduled-sends/send-checks": check.route },
    client,
  );
  await check.release();
  await screen.findByRole("button", { name: REFUSED });

  fails = true;
  rows.push(waiting(2));
  await poll();
  await check.release();
  expect(await screen.findAllByText(UNANSWERED)).toHaveLength(2);

  returnToPage();
  await quiet();
  expect(screen.getAllByText(UNANSWERED)).toHaveLength(2);
  expect(screen.queryByRole("button", { name: REFUSED })).toBeNull();
});

it("makes one request in a poll of an unchanged queue, with History open", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue(
    [WAITING, { ...WAITING, id: "closed", subject: "Closed", status: "sent" }],
    undefined,
    [],
    {},
    client,
  );
  await user.click(await screen.findByRole("button", { name: /^History/ }));
  await screen.findByText("Closed");
  await quiet();
  const before = calls.length;
  await poll();
  await poll();
  expect(calls.slice(before).map(({ path }) => path)).toEqual([
    "/v1/scheduled-sends",
    "/v1/scheduled-sends",
  ]);
});

it("reads the open History again when a poll shows a message has closed", async () => {
  const user = userEvent.setup();
  const rows: Send[] = [waiting(1), waiting(2)];
  const { calls } = mountQueue(rows, undefined, [], {}, client);
  await user.click(await screen.findByRole("button", { name: /^History/ }));
  await screen.findByText(en["sched.empty.history"]);
  rows[0] = waiting(1, { status: "sent" });
  await poll();
  expect(await screen.findByText("Quote 1")).toBeTruthy();
  expect(count(calls, "/history")).toBe(2);
});

it("keeps the tabs when a poll shows the last open message closed and History was empty", async () => {
  const user = userEvent.setup();
  const rows: Send[] = [WAITING];
  const closed = heldRoute(({ query }) =>
    Response.json(historyAnswer(rows, query)),
  );
  mountQueue(
    rows,
    undefined,
    [],
    { "GET /scheduled-sends/history": closed.route },
    client,
  );
  await user.click(await screen.findByRole("button", { name: /^History/ }));
  await closed.release();
  await screen.findByText(en["sched.empty.history"]);

  rows[0] = { ...WAITING, status: "sent" };
  await poll();
  expect(screen.queryByText(en["sched.empty"])).toBeNull();
  await closed.release();
  expect(await screen.findByText(WAITING.subject)).toBeTruthy();
});

it("finishes a Load more pressed before a message closed, then reads History again", async () => {
  const user = userEvent.setup();
  const closed = Array.from({ length: 60 }, (_, n) =>
    waiting(n + 10, { status: "sent" }),
  );
  const rows: Send[] = [waiting(1), waiting(2), ...closed];
  const next = heldRoute(({ query }) =>
    Response.json(historyAnswer(rows, query)),
  );
  let pages = 0;
  mountQueue(
    rows,
    undefined,
    [],
    {
      "GET /scheduled-sends/history": (call) => {
        pages += 1;
        return pages === 2
          ? next.route(call)
          : Response.json(historyAnswer(rows, call.query));
      },
    },
    client,
  );
  await user.click(await screen.findByRole("button", { name: /^History/ }));
  await user.click(
    await screen.findByRole("button", { name: en["list.loadMore"] }),
  );
  await waitFor(() => expect(pages).toBe(2));
  rows[0] = waiting(1, { status: "sent" });
  await poll();
  await next.release();
  expect(await screen.findByText("Quote 1")).toBeTruthy();
  await waitFor(() =>
    expect(document.querySelectorAll("li[data-send]")).toHaveLength(61),
  );
});

it("reads the open History again when the reader returns to the page", async () => {
  const user = userEvent.setup();
  const rows: Send[] = [WAITING];
  mountQueue(rows, undefined, [], {}, client);
  await user.click(await screen.findByRole("button", { name: /^History/ }));
  await screen.findByText(en["sched.empty.history"]);
  await quiet();
  rows.push(waiting(2, { status: "sent" }));
  returnToPage();
  expect(await screen.findByText("Quote 2")).toBeTruthy();
});

it("asks nothing with no message waiting", async () => {
  const { calls } = mountQueue(
    [{ ...WAITING, status: "held" }],
    undefined,
    [],
    {},
    client,
  );
  await screen.findByRole("button", { name: /^Needs you/ });
  await quiet();
  expect(checks(calls)).toBe(0);
});

it("asks once after a move, and keeps the other rows' answers meanwhile", async () => {
  const user = userEvent.setup();
  const rows: Send[] = [waiting(1), waiting(2)];
  const patch = `PATCH /scheduled-sends/${waiting(1).id}`;
  const move = heldRoute(keepingMoves(rows)[patch] ?? (() => Response.error()));
  const list = heldRoute(() => Response.json(rows));
  const { calls } = mountQueue(
    rows,
    refuseAll,
    [],
    { [patch]: move.route, "GET /scheduled-sends": list.route },
    client,
  );
  await list.release();
  expect(await screen.findAllByRole("button", { name: REFUSED })).toHaveLength(
    2,
  );
  await user.click(screen.getByRole("button", { name: "Reschedule: Quote 1" }));
  await user.click(
    screen.getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }),
  );
  await move.release();
  await list.release();
  await screen.findByText(/^Message moved to /);
  expect(rowOf("Quote 2").getByRole("button", { name: REFUSED })).toBeTruthy();
  await waitFor(() =>
    expect(
      rowOf("Quote 1").getByRole("button", { name: REFUSED }),
    ).toBeTruthy(),
  );
  await quiet();
  expect(checks(calls)).toBe(2);
});

it("asks once after a delete", async () => {
  const user = userEvent.setup();
  const rows: Send[] = [waiting(1), waiting(2)];
  const cancel = `POST /scheduled-sends/${waiting(1).id}/cancel`;
  const remove = heldRoute(() => {
    rows.shift();
    return new Response(null, { status: 204 });
  });
  const list = heldRoute(() => Response.json(rows));
  const { calls } = mountQueue(
    rows,
    undefined,
    [],
    { [cancel]: remove.route, "GET /scheduled-sends": list.route },
    client,
  );
  await list.release();
  await waitFor(() => expect(checks(calls)).toBe(1));
  await user.click(
    await screen.findByRole("button", { name: "Actions for Quote 1" }),
  );
  await user.click(await screen.findByRole("button", { name: /^Delete: / }));
  await user.click(
    screen.getByRole("button", { name: en["sched.deleteConfirm"] }),
  );
  await remove.release();
  await list.release();
  await waitFor(() => expect(screen.queryByText("Quote 1")).toBeNull());
  await waitFor(() => expect(checks(calls)).toBe(2));
  await quiet();
  expect(checks(calls)).toBe(2);
});

it("asks again once the country a refusal asked for is saved", async () => {
  const user = userEvent.setup();
  let country: string | undefined;
  mountQueue(
    [WAITING],
    (addresses) =>
      country
        ? allowedPreview(addresses)
        : refusedPreview(addresses[0] ?? "", {
            reason_code: "marketing_permission_required",
            decided_by: "machine",
            can_be_overruled: true,
            ask_country: true,
            evidence_subject: { entity_type: "contact", entity_id: CONTACT },
          }),
    [],
    {
      [`GET /contacts/${CONTACT}`]: () =>
        Response.json({ id: CONTACT, version: 2, address: null }),
      [`PATCH /contacts/${CONTACT}`]: () => {
        country = "DE";
        return Response.json({ id: CONTACT, version: 3 });
      },
    },
    client,
  );
  await user.click(
    await screen.findByRole("button", { name: en["sendPermission.unproven"] }),
  );
  await user.click(await screen.findByRole("combobox"));
  await user.click(await screen.findByRole("option", { name: /Germany/ }));
  await user.click(
    screen.getByRole("button", { name: en["countryQuestion.save"] }),
  );
  await waitFor(() =>
    expect(
      screen.queryByRole("button", { name: en["sendPermission.unproven"] }),
    ).toBeNull(),
  );
  expect(screen.queryByText(UNANSWERED)).toBeNull();
});
