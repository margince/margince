// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { stubWithSession } from "../../testing/story-utils";
import { ContactTimelineTab } from "./contacttabs";

type Contact360 = components["schemas"]["Contact360"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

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

function show(attachable: boolean) {
  stubWithSession({}, { activity: ["read", "create"] });
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <ContactTimelineTab contactId="p-1" view={viewOf(attachable)} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

it("offers Reply on a mail of a contact the reader may attach to", async () => {
  show(true);

  expect(await screen.findByRole("button", { name: "Reply" })).toBeTruthy();
});

it("offers no Reply on a contact the reader may only read", async () => {
  show(false);

  await screen.findByRole("button", { name: "Threads" });
  expect(screen.queryByRole("button", { name: "Reply" })).toBeNull();
});
