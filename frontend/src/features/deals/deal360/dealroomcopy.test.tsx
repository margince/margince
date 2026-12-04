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
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{node}</LocaleProvider>
    </QueryClientProvider>,
  );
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
  await user.click(await within(dialog).findByRole("button", { name }));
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
    const offered = await within(dialog).findAllByRole("button", {
      name: "Partner kit",
    });
    expect(offered).toHaveLength(1);
    await user.click(
      within(dialog).getByRole("button", { name: "Partner kit" }),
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
  it("reads on past a page of this deal's own rooms", async () => {
    let page = 0;
    stubWithSession(
      {
        "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }),
        "GET /search": () => {
          page += 1;
          return page === 1
            ? jsonResponse({
                data: [
                  {
                    type: "deal_room",
                    id: "room-own",
                    title: "Partner kit",
                    deal_id: "deal-1",
                  },
                ],
                page: { has_more: true, next_cursor: "next" },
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
      await within(dialog).findByRole("button", { name: "Partner kit 2" }),
    ).toBeVisible();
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
    expect(open).toBeDisabled();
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
      await within(dialog).findByRole("button", { name: "Kit B" }),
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
    ).toBeDisabled();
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
      await within(dialog).findByRole("button", { name: "Kit B" }),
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
});
