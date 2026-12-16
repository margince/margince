/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { StaleThreadNotice } from "./compose.notices";

afterEach(cleanup);

function shown(node: React.ReactNode) {
  installFetchStub({ "GET /me": meRoute({}) });
  render(<StoryProviders>{node}</StoryProviders>);
}

// The composer fell back to an older chat on a contact with no address. The
// notice names it instead of claiming a new email was opened.
it("names the chat a stale opening fell back to", () => {
  shown(
    <StaleThreadNotice
      stale
      openedOn={{ id: "telegram", label: "Telegram", anchorId: "tg-older" }}
    />,
  );
  expect(
    screen.getByText(
      en["compose.threadGoneChat"].replace("{transport}", "Telegram"),
    ),
  ).toBeTruthy();
  expect(screen.queryByText(en["compose.threadGone"])).toBeNull();
});

it.each([
  ["mail", { id: "email", label: "Email" }],
  ["no transport", undefined],
])("keeps the new-email notice when it fell back to %s", (_, openedOn) => {
  shown(<StaleThreadNotice stale openedOn={openedOn} />);
  expect(screen.getByText(en["compose.threadGone"])).toBeTruthy();
});

it("says nothing about an opening that was not stale", () => {
  shown(<StaleThreadNotice stale={false} openedOn={undefined} />);
  expect(screen.queryByText(en["compose.threadGoneTitle"])).toBeNull();
});
