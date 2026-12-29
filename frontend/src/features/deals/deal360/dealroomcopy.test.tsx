// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../../api/schema";
import { takesPress } from "../../../design-system/pressable";
import { LocaleProvider, translate } from "../../../i18n";
import { en as englishCopy } from "../../../i18n/en";
import { jsonResponse, stubWithSession } from "../../../testing/story-utils";
import { DealRoomTab } from "./dealroomtab";

// Opening a Deal Room as a copy of another deal's room: the picker, and the
// welcome the rep reviews before the room exists.

type DealRoom = components["schemas"]["DealRoom"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function withProviders(node: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(node, {
    wrapper: ({ children }) => (
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">{children}</LocaleProvider>
      </QueryClientProvider>
    ),
  });
}

function room(over: Partial<DealRoom> = {}): DealRoom {
  return {
    id: "room-1",
    deal_id: "deal-1",
    title: "Acme Expansion — Deal Room",
    state: "live",
    writable: true,
    source: "manual",
    version: 1,
    created_at: "2026-08-22T09:00:00Z",
    updated_at: "2026-08-22T09:00:00Z",
    ...over,
  } as DealRoom;
}

const TWO_ROOMS = {
  data: [
    { type: "deal_room", id: "room-a", title: "Kit A", deal_id: "deal-9" },
    { type: "deal_room", id: "room-b", title: "Kit B", deal_id: "deal-8" },
  ],
  page: {},
};

// openDialogAndPick opens the dialog and picks the room named name.
async function openDialogAndPick(
  user: ReturnType<typeof userEvent.setup>,
  name: string,
) {
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["room.create.open"],
    }),
  );
  const dialog = await screen.findByRole("dialog");
  const picker = within(dialog).getByLabelText(
    englishCopy["room.create.copyLabel"],
  );
  await user.type(picker, "Kit");
  await user.click(await within(dialog).findByRole("option", { name }));
  return { dialog, picker };
}

describe("copying a Deal Room", () => {
  it("copies the picked room of another deal with the welcome the rep reviewed, and lets an empty title take the copied room's", async () => {
    const create = vi.fn((_body: unknown) => jsonResponse(room(), 201));
    stubWithSession(
      {
        "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }),
        "GET /search": () =>
          jsonResponse({
            data: [
              {
                type: "deal_room",
                id: "room-own",
                title: "Partner kit",
                deal_id: "deal-1",
              },
              {
                type: "deal_room",
                id: "room-master",
                title: "Partner kit",
                deal_id: "deal-9",
              },
            ],
            page: {},
          }),
        "GET /deal-rooms/room-master": () =>
          jsonResponse(
            room({
              id: "room-master",
              deal_id: "deal-9",
              welcome_message: "Welcome, Laura from Globex.",
            }),
          ),
        "POST /deal-rooms": create,
      },
      { deal_room: ["read", "create"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["room.create.open"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.type(
      within(dialog).getByLabelText(englishCopy["room.create.copyLabel"]),
      "Partner",
    );
    // The room on this same deal is not offered.
    const offered = await within(dialog).findAllByRole("option", {
      name: "Partner kit",
    });
    expect(offered).toHaveLength(1);
    await user.click(
      within(dialog).getByRole("option", { name: "Partner kit" }),
    );
    expect(within(dialog).getByLabelText(/Room title/)).toHaveValue("");
    // The copied welcome is shown before the room exists, and the rep's change
    // is what the new room takes.
    const welcome = await within(dialog).findByLabelText(
      englishCopy["roompage.text.welcomeLabel"],
    );
    expect(welcome).toHaveValue("Welcome, Laura from Globex.");
    await user.clear(welcome);
    await user.type(welcome, "Welcome to Acme.");
    await user.click(
      within(dialog).getByRole("button", {
        name: translate("en", "room.create.confirm"),
      }),
    );

    await waitFor(() =>
      expect(create).toHaveBeenCalledWith(
        {
          deal_id: "deal-1",
          source: "manual",
          source_room_id: "room-master",
          welcome_message: "Welcome to Acme.",
        },
        expect.anything(),
      ),
    );
  });

  // The search cannot leave this deal out. A page of its own rooms must not
  // hide the rooms of other deals on the next page.
  it("reads on past pages of this deal's own rooms, carrying each cursor", async () => {
    // Six pages hold only this deal's rooms; the seventh holds another deal's.
    const cursors: (string | null)[] = [];
    stubWithSession(
      {
        "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }),
        "GET /search": (_body, url) => {
          const cursor = url.searchParams.get("cursor");
          cursors.push(cursor);
          const page = cursor === null ? 1 : Number(cursor.slice(1)) + 1;
          return page < 7
            ? jsonResponse({
                data: [
                  {
                    type: "deal_room",
                    id: `room-own-${page}`,
                    title: "Partner kit",
                    deal_id: "deal-1",
                  },
                ],
                page: { has_more: true, next_cursor: `p${page}` },
              })
            : jsonResponse({
                data: [
                  {
                    type: "deal_room",
                    id: "room-master",
                    title: "Partner kit 2",
                    deal_id: "deal-9",
                  },
                ],
                page: { has_more: false, next_cursor: null },
              });
        },
      },
      { deal_room: ["read", "create"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["room.create.open"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.type(
      within(dialog).getByLabelText(englishCopy["room.create.copyLabel"]),
      "Partner",
    );

    expect(
      await within(dialog).findByRole("option", { name: "Partner kit 2" }),
    ).toBeVisible();
    expect(cursors.slice(-7)).toEqual([
      null,
      "p1",
      "p2",
      "p3",
      "p4",
      "p5",
      "p6",
    ]);
  });

  // The copy waits for the welcome the rep has to see; a failed read offers to
  // read it again instead of copying text nobody reviewed.
  it("holds Open until the copied welcome was read, and offers to read it again", async () => {
    const create = vi.fn((_body: unknown) => jsonResponse(room(), 201));
    stubWithSession(
      {
        "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }),
        "GET /search": () => jsonResponse(TWO_ROOMS),
        "GET /deal-rooms/room-a": () => new Promise<Response>(() => {}),
        "GET /deal-rooms/room-b": () =>
          jsonResponse({ title: "Server error", status: 500 }, 500),
        "POST /deal-rooms": create,
      },
      { deal_room: ["read", "create"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    const { dialog } = await openDialogAndPick(user, "Kit A");
    const open = within(dialog).getByRole("button", {
      name: translate("en", "room.create.confirm"),
    });
    expect(open).toHaveAttribute("aria-disabled", "true");
    expect(
      within(dialog).getByText(englishCopy["room.create.copyWelcomeReading"]),
    ).toBeVisible();

    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["room.create.copyClear"],
      }),
    );
    await user.type(
      within(dialog).getByLabelText(englishCopy["room.create.copyLabel"]),
      "Kit",
    );
    await user.click(
      await within(dialog).findByRole("option", { name: "Kit B" }),
    );
    expect(
      await within(dialog).findByRole("button", {
        name: englishCopy["room.create.copyWelcomeRetry"],
      }),
    ).toBeVisible();
    expect(
      within(dialog).getByRole("button", {
        name: translate("en", "room.create.confirm"),
      }),
    ).toHaveAttribute("aria-disabled", "true");
    expect(create).not.toHaveBeenCalled();
  });

  // A read that answers after another room was picked is dropped, so the copy
  // never sends one room's welcome with another room as its source.
  it("drops a welcome read that answers for a room no longer picked", async () => {
    const create = vi.fn((_body: unknown) => jsonResponse(room(), 201));
    let answerA: (response: Response) => void = () => {};
    stubWithSession(
      {
        "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }),
        "GET /search": () => jsonResponse(TWO_ROOMS),
        "GET /deal-rooms/room-a": () =>
          new Promise<Response>((resolve) => {
            answerA = resolve;
          }),
        "GET /deal-rooms/room-b": () =>
          jsonResponse(
            room({
              id: "room-b",
              deal_id: "deal-8",
              welcome_message: "Welcome, Initech.",
            }),
          ),
        "POST /deal-rooms": create,
      },
      { deal_room: ["read", "create"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    const { dialog } = await openDialogAndPick(user, "Kit A");
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["room.create.copyClear"],
      }),
    );
    await user.type(
      within(dialog).getByLabelText(englishCopy["room.create.copyLabel"]),
      "Kit",
    );
    await user.click(
      await within(dialog).findByRole("option", { name: "Kit B" }),
    );
    const welcome = await within(dialog).findByLabelText(
      englishCopy["roompage.text.welcomeLabel"],
    );
    answerA(
      jsonResponse(
        room({
          id: "room-a",
          deal_id: "deal-9",
          welcome_message: "Welcome, Globex.",
        }),
      ),
    );
    await user.click(
      within(dialog).getByRole("button", {
        name: translate("en", "room.create.confirm"),
      }),
    );

    await waitFor(() =>
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          source_room_id: "room-b",
          welcome_message: "Welcome, Initech.",
        }),
        expect.anything(),
      ),
    );
    expect(welcome).toHaveValue("Welcome, Initech.");
  });

  // Two reads of one room overlap: picked, cleared and picked again. Only the
  // newer read settles, so the older one never overwrites the rep's edit.
  it("lets only the newest welcome read settle, for the same room too", async () => {
    const create = vi.fn((_body: unknown) => jsonResponse(room(), 201));
    const reads: ((response: Response) => void)[] = [];
    stubWithSession(
      {
        "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }),
        "GET /search": () => jsonResponse(TWO_ROOMS),
        "GET /deal-rooms/room-a": () =>
          reads.length === 0
            ? new Promise<Response>((resolve) => reads.push(resolve))
            : jsonResponse(
                room({ id: "room-a", welcome_message: "Welcome, newer." }),
              ),
        "POST /deal-rooms": create,
      },
      { deal_room: ["read", "create"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    const { dialog, picker } = await openDialogAndPick(user, "Kit A");
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["room.create.copyClear"],
      }),
    );
    await user.type(picker, "Kit");
    await user.click(
      await within(dialog).findByRole("option", { name: "Kit A" }),
    );
    const welcome = await within(dialog).findByLabelText(
      englishCopy["roompage.text.welcomeLabel"],
    );
    await user.clear(welcome);
    await user.type(welcome, "Edited.");
    reads[0]?.(
      jsonResponse(room({ id: "room-a", welcome_message: "Welcome, older." })),
    );
    // The click lets the older read settle first; what the copy sends shows
    // whether it overwrote the edit.
    await user.click(
      within(dialog).getByRole("button", {
        name: translate("en", "room.create.confirm"),
      }),
    );

    await waitFor(() =>
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          source_room_id: "room-a",
          welcome_message: "Edited.",
        }),
        expect.anything(),
      ),
    );
  });

  // A new deal starts the open-room card fresh: no copied room, and the title
  // is the new deal's name.
  it("starts the title again as the new deal's name when the deal changes", async () => {
    stubWithSession(
      {
        "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }),
        "GET /search": () => jsonResponse(TWO_ROOMS),
        "GET /deal-rooms/room-a": () => jsonResponse(room({ id: "room-a" })),
      },
      { deal_room: ["read", "create"] },
    );
    const user = userEvent.setup();
    const view = withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );
    await openDialogAndPick(user, "Kit A");

    view.rerender(
      <DealRoomTab dealWritable dealId="deal-2" dealName="Initech Rollout" />,
    );
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["room.create.open"],
      }),
    );
    const dialog = await screen.findByRole("dialog");

    expect(within(dialog).getByLabelText(/Room title/)).toHaveValue(
      "Initech Rollout",
    );
    expect(
      within(dialog).queryByRole("button", {
        name: englishCopy["room.create.copyClear"],
      }),
    ).toBeNull();
  });

  // A retry of one create sends the same idempotency key, so a room a lost
  // answer already opened is replayed. A changed request is a new attempt.
  it("sends one idempotency key per create attempt and a new one once the request changes", async () => {
    let fail = true;
    const create = vi.fn((_body: unknown) =>
      fail
        ? jsonResponse({ title: "Server error", status: 500 }, 500)
        : jsonResponse(room(), 201),
    );
    stubWithSession(
      {
        "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }),
        "POST /deal-rooms": create,
      },
      { deal_room: ["read", "create"] },
    );
    const keys: (string | null)[] = [];
    const served = globalThis.fetch;
    vi.stubGlobal("fetch", (input: RequestInfo | URL, init?: RequestInit) => {
      if (input instanceof Request && input.method === "POST") {
        keys.push(input.headers.get("Idempotency-Key"));
      }
      return served(input, init);
    });
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["room.create.open"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    const open = within(dialog).getByRole("button", {
      name: translate("en", "room.create.confirm"),
    });
    await user.click(open);
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(takesPress(open)).toBe(true));
    await user.click(open);
    await waitFor(() => expect(create).toHaveBeenCalledTimes(2));
    fail = false;
    await waitFor(() => expect(takesPress(open)).toBe(true));
    await user.type(within(dialog).getByLabelText(/Room title/), " Room");
    await user.click(open);
    await waitFor(() => expect(create).toHaveBeenCalledTimes(3));

    expect(keys[0]).toBeTruthy();
    expect(keys[1]).toBe(keys[0]);
    expect(keys[2]).not.toBe(keys[0]);
  });

  // A failed create is not shown again once the dialog was closed and opened.
  it("forgets a failed create when the dialog is closed", async () => {
    stubWithSession(
      {
        "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }),
        "POST /deal-rooms": () =>
          jsonResponse(
            {
              title: "Server error",
              status: 500,
              detail: "The room could not be opened.",
            },
            500,
          ),
      },
      { deal_room: ["read", "create"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );
    const openCard = await screen.findByRole("button", {
      name: englishCopy["room.create.open"],
    });
    await user.click(openCard);
    let dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("button", {
        name: translate("en", "room.create.confirm"),
      }),
    );
    expect(await within(dialog).findByRole("alert")).toBeVisible();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

    await user.click(openCard);
    dialog = await screen.findByRole("dialog");
    expect(within(dialog).queryByRole("alert")).toBeNull();
  });

  // An answer that spent the key starts a new attempt; a first attempt still
  // running keeps it, so the retry receives that attempt's result.
  it("renews the key after an answer that spent it, and keeps it while the first attempt runs", async () => {
    const answers = [
      () =>
        jsonResponse(
          { status: 409, code: "idempotency_key_failed", title: "Conflict" },
          409,
        ),
      () =>
        jsonResponse(
          {
            status: 409,
            code: "idempotency_key_in_progress",
            title: "Conflict",
          },
          409,
        ),
      () => jsonResponse(room(), 201),
    ];
    const create = vi.fn((_body: unknown) =>
      (answers[create.mock.calls.length - 1] ?? answers[2])(),
    );
    stubWithSession(
      {
        "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }),
        "POST /deal-rooms": create,
      },
      { deal_room: ["read", "create"] },
    );
    const keys: (string | null)[] = [];
    const served = globalThis.fetch;
    vi.stubGlobal("fetch", (input: RequestInfo | URL, init?: RequestInit) => {
      if (input instanceof Request && input.method === "POST") {
        keys.push(input.headers.get("Idempotency-Key"));
      }
      return served(input, init);
    });
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["room.create.open"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    const open = within(dialog).getByRole("button", {
      name: translate("en", "room.create.confirm"),
    });
    for (const calls of [1, 2, 3]) {
      // Open is disabled while a create runs; the next press waits for it.
      await waitFor(() => expect(takesPress(open)).toBe(true));
      await user.click(open);
      await waitFor(() => expect(create).toHaveBeenCalledTimes(calls));
    }

    expect(keys[1]).not.toBe(keys[0]);
    expect(keys[2]).toBe(keys[1]);
  });

  // While a create is on its way, the request's fields are locked. A retry
  // after a lost answer then still sends the submitted key.
  it("locks the request's fields while the create is sent", async () => {
    stubWithSession(
      {
        "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }),
        "POST /deal-rooms": () => new Promise<Response>(() => {}),
      },
      { deal_room: ["read", "create"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["room.create.open"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("button", {
        name: translate("en", "room.create.confirm"),
      }),
    );

    await waitFor(() =>
      expect(within(dialog).getByLabelText(/Room title/)).toBeDisabled(),
    );
    expect(
      within(dialog).getByLabelText(englishCopy["room.create.copyLabel"]),
    ).toBeDisabled();
  });
});
