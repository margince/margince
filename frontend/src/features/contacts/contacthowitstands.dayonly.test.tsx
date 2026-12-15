// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import { pretendReaderZone } from "../../testing/readerzone.testkit";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactFocusCard } from "./contactfocus";
import { meetingPrepMoment, populated } from "./contactpage.fixtures";

type Contact360 = components["schemas"]["Contact360"];

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function show(view: Contact360) {
  installFetchStub({ "GET /me": meRoute({ activity: ["read"] }) });
  render(
    <StoryProviders>
      <ContactFocusCard
        view={view}
        onAction={() => undefined}
        onOpenTab={() => undefined}
      />
    </StoryProviders>,
  );
}

// Fourteen hours ahead of UTC, so the stored noon is already the next day for
// this reader. A day entry still reads its own date.
it("names a visit logged by its day without a clock", async () => {
  pretendReaderZone("Pacific/Kiritimati");
  show({
    ...populated,
    activities: {
      ...populated.activities,
      data: [
        ...(populated.activities?.data ?? []),
        {
          id: "a-visit",
          kind: "note",
          subject: "Site visit",
          occurred_at: "2026-08-13T12:00:00Z",
          occurred_precision: "day",
          offers_email: false,
          source: "manual",
          captured_by: "human:u1",
          created_at: "2026-08-13T15:00:00Z",
          updated_at: "2026-08-13T15:00:00Z",
          is_done: true,
        },
      ],
      page: { has_more: false, next_cursor: null },
    },
  });

  await userEvent.click(
    await screen.findByRole("button", { name: "Note, 13 Aug" }),
  );
  const row = (await screen.findAllByText("Site visit"))
    .map((subject) => subject.closest("li"))
    .find((item) => item !== null);
  expect(row?.textContent).toMatch(/13 Aug/);
  expect(row?.textContent).not.toMatch(/\d{1,2}:\d{2}/);
});

it("does not print a band move that points the other way from the heading", async () => {
  show({
    ...populated,
    moment: { ...meetingPrepMoment, rule: "gone_quiet" },
    strength: {
      score: 54,
      bucket: "moderate",
      factors: { recency: 0, frequency: 0, reciprocity: 0, direction: 0 },
      inbound_90d: 4,
      outbound_90d: 6,
    },
    relationship_changes: [
      {
        kind: "warmed",
        at: "2026-08-10T09:00:00Z",
        from_bucket: "weak",
        to_bucket: "moderate",
      },
    ],
  });

  await screen.findByText(en["contact.moment.rule.gone_quiet"]);
  expect(
    screen.queryByText("The relationship moved from weak to moderate."),
  ).toBeNull();
});
