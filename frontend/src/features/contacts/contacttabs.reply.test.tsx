// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactTimelineTab } from "./contacttabs";

type Contact360 = components["schemas"]["Contact360"];

afterEach(cleanup);

const CAPTURED = {
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-08-01T08:00:00Z",
} as const;

function viewOf(attachable: boolean): Contact360 {
  return {
    as_of: "2026-08-13T09:00:00Z",
    contact: { id: "p-1", full_name: "Dana Buyer", attachable, ...CAPTURED },
    sections_omitted: [],
    activities: {
      data: [
        {
          id: "a-1",
          kind: "email",
          subject: "Fleet renewal",
          direction: "inbound",
          occurred_at: "2026-08-11T12:00:00Z",
          occurred_precision: "instant",
          offers_email: false,
          is_done: false,
          ...CAPTURED,
        },
      ],
      page: { has_more: false },
    },
  };
}

// A reader who holds activity:create, on a contact they may or may not attach
// to. The client is returned so a test can wait for the session to be read.
function show(attachable: boolean) {
  installFetchStub({ "GET /me": meRoute({ activity: ["read", "create"] }) });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <StoryProviders client={client}>
      <ContactTimelineTab contactId="p-1" view={viewOf(attachable)} />
    </StoryProviders>,
  );
  return client;
}

it("offers Reply on a mail of a contact the reader may attach to", async () => {
  show(true);

  expect(await screen.findByRole("button", { name: "Reply" })).toBeTruthy();
});

it("offers no Reply on a contact the reader may only read", async () => {
  const client = show(false);

  // Only the session read sets this: Reply is withheld by the contact, not by
  // a session that has not arrived.
  await waitFor(() => expect(client.getQueryData(["me"])).toBeDefined());
  expect(screen.queryByRole("button", { name: "Reply" })).toBeNull();
});
