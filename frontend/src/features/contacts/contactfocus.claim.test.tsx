// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactFocusCard } from "./contactfocus";
import { populated } from "./contactpage.fixtures";

afterEach(cleanup);

function focus(
  ownerId: string | null,
  routes: Parameters<typeof installFetchStub>[0] = {},
) {
  installFetchStub({
    ...routes,
    "GET /me": meRoute({
      contact: ["read", "update"],
      activity: ["read", "create"],
    }),
  });
  const contact = { ...populated.contact, owner_id: ownerId, version: 3 };
  render(
    <StoryProviders>
      <ContactFocusCard
        view={{ ...populated, contact }}
        onAction={() => undefined}
        onOpenTab={() => undefined}
        statement="View only"
      />
    </StoryProviders>,
  );
  return contact.id;
}

it("offers a contact nobody owns for claiming, in place of the refusal", async () => {
  const claimed = vi.fn(() => jsonResponse({}));
  const path = `POST /records/contact/${populated.contact.id}/claim`;
  focus(null, { [path]: claimed });
  const button = await screen.findByRole("button", {
    name: englishCopy["contact.claim.action"],
  });
  expect(screen.queryByText("View only")).toBeNull();
  fireEvent.click(button);
  await waitFor(() => expect(claimed).toHaveBeenCalledOnce());
});

it("offers no claim on a contact a colleague owns", async () => {
  focus("u-2");
  expect(await screen.findByText("View only")).toBeVisible();
  expect(
    screen.queryByRole("button", { name: englishCopy["contact.claim.action"] }),
  ).toBeNull();
});
