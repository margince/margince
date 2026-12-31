/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { participantsKey, roomBriefKey } from "../../lib/dealroom.keys";
import { jsonResponse, stubWithSession } from "../../testing/story-utils";
import { ContactDealRooms } from "./contactdealrooms";

const EMAIL = "dana@buyer.example";
const ROOM = "11111111-1111-4111-8111-111111111111";
const SEAT = "44444444-4444-4444-8444-444444444444";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("reads everything that names the seat again once it is revoked", async () => {
  const user = userEvent.setup();
  const listed = vi.fn(() =>
    jsonResponse({
      data: [
        { id: ROOM, deal_id: "d-1", title: "Acme expansion", state: "live" },
      ],
      page: { next_cursor: null, has_more: false },
    }),
  );
  const revoked = vi.fn(() => jsonResponse({}));
  stubWithSession(
    {
      "GET /deal-rooms": listed,
      [`GET /deal-rooms/${ROOM}/participants`]: () =>
        jsonResponse({ data: [{ id: SEAT, email: EMAIL }] }),
      [`POST /deal-rooms/${ROOM}/participants/${SEAT}/revoke`]: revoked,
    },
    { deal_room: ["read", "update"] },
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(roomBriefKey(ROOM), { sentences: [] });
  client.setQueryData(participantsKey(ROOM), { data: [] });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ContactDealRooms emails={[EMAIL]} />
      </LocaleProvider>
    </QueryClientProvider>,
  );

  await user.click(
    await screen.findByRole("button", { name: en["access.revoke"] }),
  );
  await user.click(
    within(screen.getByRole("dialog")).getByRole("button", {
      name: en["access.revoke"],
    }),
  );

  await waitFor(() => expect(revoked).toHaveBeenCalledOnce());
  await waitFor(() =>
    expect(client.getQueryState(roomBriefKey(ROOM))?.isInvalidated).toBe(true),
  );
  expect(client.getQueryState(participantsKey(ROOM))?.isInvalidated).toBe(true);
  await waitFor(() => expect(listed).toHaveBeenCalledTimes(2));
});
