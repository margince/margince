/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import { bookingProfile } from "../../testing/book.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { AliasChangeConfirm, BookingAliasField } from "./booking-alias";
import { ReplaceAddressConfirm } from "./meeting-link-drawer";

type Profile = components["schemas"]["SchedulingProfile"];

function Controlled({ profile }: Readonly<{ profile: Profile }>) {
  const [value, setValue] = useState(profile.alias ?? "");
  return (
    <BookingAliasField profile={profile} value={value} onChange={setValue} />
  );
}

function mount(profile: Profile) {
  render(
    <StoryProviders>
      <Controlled profile={profile} />
    </StoryProviders>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// The server answers an aliased profile with the alias as its public address.
const withAlias: Profile = {
  ...bookingProfile,
  alias: "ada",
  public_url: "https://crm.example.test/book/ada",
};

const field = () =>
  screen.getByRole("textbox", { name: englishCopy["scheduling.alias.label"] });

it("explains that a short address is easy to guess before anything is saved", () => {
  mount(bookingProfile);
  expect(
    screen.getByText(
      /easy to guess. Anyone who guesses it sees your booking page/,
    ),
  ).toBeTruthy();
});

it("previews the path the server will store, and has no save of its own", async () => {
  const user = userEvent.setup();
  mount(bookingProfile);
  await user.type(field(), " Ada-Sales ");
  // Only the path: the whole address is the server's to give.
  expect(
    screen.getByText("Your link will end in /book/ada-sales"),
  ).toBeTruthy();
  expect(screen.queryByText(/crm\.example\.test\/book\/ada-sales/)).toBeNull();
  expect(screen.queryByRole("button")).toBeNull();
});

it("warns before a change that the old address stops working at once", () => {
  render(
    <StoryProviders>
      <AliasChangeConfirm
        profile={withAlias}
        alias="ada-lovelace"
        pending={false}
        onClose={vi.fn()}
        onConfirm={vi.fn()}
      />
    </StoryProviders>,
  );
  const dialog = screen.getByRole("dialog", {
    name: englishCopy["scheduling.alias.changeTitle"],
  });
  expect(dialog.textContent).toContain(
    "https://crm.example.test/book/ada stops working at once",
  );
  expect(dialog.textContent).toContain("Nobody else can ever take it");
});

it("names the current address by its path when no public address is configured", () => {
  render(
    <StoryProviders>
      <AliasChangeConfirm
        profile={{ ...withAlias, public_url: undefined }}
        alias=""
        pending={false}
        onClose={vi.fn()}
        onConfirm={vi.fn()}
      />
    </StoryProviders>,
  );
  const dialog = screen.getByRole("dialog", {
    name: englishCopy["scheduling.alias.clearTitle"],
  });
  expect(dialog.textContent).toContain("/book/ada stops working at once");
  expect(dialog.textContent).not.toContain("https://");
});

it("says before Replace address that the short address stops working too", async () => {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read", "create"] }),
    "GET /scheduling/profile": () => jsonResponse(withAlias),
  });
  render(
    <StoryProviders>
      <ReplaceAddressConfirm open onClose={vi.fn()} />
    </StoryProviders>,
  );
  expect(
    await screen.findByText(
      "Your short address https://crm.example.test/book/ada stops working too. You can choose it again afterwards.",
    ),
  ).toBeTruthy();
});
