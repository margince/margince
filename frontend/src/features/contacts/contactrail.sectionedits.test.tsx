// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { view } from "../../testing/contactpage.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactRail } from "./contactrail";

afterEach(cleanup);

const editable = {
  ...view,
  contact: { ...view.contact, owner_id: "u-1", writable: true },
};

function show(me: () => Response) {
  installFetchStub({
    "GET /me": me,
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
          onRetry: () => undefined,
        }}
        writeRefusalId="write-refused"
      />
    </StoryProviders>,
  );
}

it("ends each section that holds a changeable field in Edit", async () => {
  show(meRoute({ contact: ["read", "update"] }));

  for (const name of [
    "Edit About",
    "Edit Address",
    "Edit Ownership",
    "Edit Consent and channels",
  ]) {
    expect(await screen.findByRole("button", { name })).toBeVisible();
  }
});

it("keeps the address out of the About dialog", async () => {
  show(meRoute({ contact: ["read", "update"] }));

  await userEvent.click(
    await screen.findByRole("button", { name: "Edit About" }),
  );
  const dialog = await screen.findByRole("dialog", { name: "About" });

  expect(within(dialog).queryByRole("textbox", { name: "City" })).toBeNull();
});

it("offers a reader without the write grant no Edit", async () => {
  show(meRoute({ contact: ["read"] }));

  await screen.findByRole("region", { name: "Lists" }).catch(() => undefined);
  expect(screen.queryByRole("button", { name: /^Edit / })).toBeNull();
});
