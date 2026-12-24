/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeAll, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { view } from "../../testing/contactpage.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { loadComposeWindow } from "../mail/compose";
import { ContactMailDrawer } from "./contactpage.drawers";

beforeAll(async () => {
  await loadComposeWindow();
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const drawer = (open: boolean) => (
  <StoryProviders>
    <ContactMailDrawer
      contactId="p-1"
      view={view}
      open={open}
      intent=""
      onClose={() => {}}
    />
  </StoryProviders>
);

it("reads nothing until it is opened, and keeps its words once it shuts", async () => {
  const user = userEvent.setup();
  const readDraft = vi.fn(() => new Response(null, { status: 204 }));
  installFetchStub({
    "GET /me": meRoute({ activity: ["read", "create", "update"] }),
    "GET /contacts/p-1": () => jsonResponse(view.contact),
    "GET /contacts/p-1/360": () => jsonResponse(view),
    "GET /mail-drafts": readDraft,
  });
  const { rerender } = render(drawer(false));
  expect(readDraft).not.toHaveBeenCalled();
  rerender(drawer(true));
  await user.type(
    await screen.findByLabelText(en["compose.subject"]),
    "Fleet retrofit",
  );

  rerender(drawer(false));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  rerender(drawer(true));

  expect(await screen.findByDisplayValue("Fleet retrofit")).toBeTruthy();
});
