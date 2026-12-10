// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { en } from "../../i18n/en";
import { view } from "../../testing/contactpage.testkit";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { type Contact360, ContactRail } from "./contactrail";

afterEach(cleanup);

const CONFIRMED: NonNullable<Contact360["privacy_confirmed_source"]> = {
  case_id: "case-source",
  source_kind: "in_person_permission",
  source_obtained_at: "2026-11-15T12:00:00Z",
  confirmed_at: "2026-11-16T12:00:00Z",
  confirmed_by: {
    actor_type: "human",
    actor_id: "human:u-admin",
    actor_name: "Demo Admin",
  },
};

function serve(contact: Contact360) {
  installFetchStub({ "GET /me": meRoute({ contact: ["read"] }) });
  render(
    <StoryProviders>
      <ContactRail
        view={contact}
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

// The Added by row's value cell, where the source review sits as its note.
async function addedByValue(): Promise<HTMLElement> {
  const term = await screen.findByText(en["trust.addedBy"]);
  const value = term.nextElementSibling;
  if (!(value instanceof HTMLElement)) {
    throw new Error("the Added by row has no value");
  }
  return value;
}

describe("the contact's source under Added by", () => {
  it("states the confirmed source as the Added by row's note", async () => {
    serve({
      ...view,
      privacy_source_reviews: [],
      privacy_confirmed_source: CONFIRMED,
    });

    const value = within(await addedByValue());
    expect(value.getByText("Met face to face on 15/11/2026")).toBeTruthy();
    expect(
      value.getByText("Confirmed by Demo Admin on 16/11/2026"),
    ).toBeTruthy();
  });

  it("says nothing while no source was confirmed and none waits for review", async () => {
    serve({
      ...view,
      privacy_source_reviews: [],
      privacy_confirmed_source: undefined,
    });

    const value = await addedByValue();
    expect(value.querySelector(".factlist-note")).toBeNull();
    expect(
      screen.queryByText(en["notice.source.needsConfirmation"]),
    ).toBeNull();
  });
});
