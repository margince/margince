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
});
