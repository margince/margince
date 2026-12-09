// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { en } from "../../i18n/en";
import { view } from "../../testing/contactpage.testkit";
import { listsMe } from "../../testing/lists.fixtures";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactRail } from "./contactrail";

afterEach(cleanup);

const editable = {
  ...view,
  contact: { ...view.contact, owner_id: "u-1", writable: true },
};

// An Edit is offered only once /me has been read, so an absence counts after it.
let meRead = false;

function show(seat: NonNullable<Parameters<typeof listsMe>[2]>) {
  meRead = false;
  const me = listsMe(true, [], seat);
  installFetchStub({
    "GET /me": () => {
      meRead = true;
      return me();
    },
    [`GET /records/contact/${view.contact.id}/lists`]: () =>
      jsonResponse({ data: [] }),
  });
  render(
    <StoryProviders>
      <ContactRail
        view={editable}
        consent={{
          guard: undefined,
          loading: false,
          failed: false,
        }}
        writeRefusalId="write-refused"
      />
    </StoryProviders>,
  );
}

it("ends the reach section in Edit for a reader who may change the contact", async () => {
  show({ allow: { contact: ["read", "update"], list: ["read"] } });

  expect(
    await screen.findByRole("button", {
      name: `Edit ${en["record.reach.label"]}`,
    }),
  ).toBeVisible();
});

it("offers a reader who may only read the contact no Edit on reach", async () => {
  show({ allow: { contact: ["read"], list: ["read"] } });

  await waitFor(() => expect(meRead).toBe(true));
  await screen.findByRole("heading", { name: en["record.reach.label"] });
  expect(
    screen.queryByRole("button", { name: `Edit ${en["record.reach.label"]}` }),
  ).toBeNull();
});
