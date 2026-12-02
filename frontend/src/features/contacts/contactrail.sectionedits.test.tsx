// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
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

// Lists are on, so the rail's Lists region is drawn only once /me has been
// read: waiting for it is waiting for the grants.
function show(seat: NonNullable<Parameters<typeof listsMe>[2]>) {
  installFetchStub({
    "GET /me": listsMe(true, [], seat),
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
    await screen.findByRole("button", { name: `Edit ${en["record.reach.label"]}` }),
  ).toBeVisible();
});

it("offers a reader who may only read the contact no Edit on reach", async () => {
  show({ allow: { contact: ["read"], list: ["read"] } });

  await screen.findByRole("region", { name: "Lists" });
  expect(
    screen.queryByRole("button", { name: `Edit ${en["record.reach.label"]}` }),
  ).toBeNull();
});
