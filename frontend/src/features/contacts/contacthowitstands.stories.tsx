// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactFocusCard } from "./contactfocus";
import { meetingPrepMoment, populated } from "./contactpage.fixtures";
import "./contact360.css";

// The contact's Focus card with its Breakdown open: the strength band and the
// three readings as rows. The dated timeline under them is always shown.
const meta = {
  title: "Records/Contact 360/Focus details",
  parameters: { layout: "padded" },
  play: async ({ canvasElement }) => {
    // state: the measures open only on a press of their toggle
    await userEvent.click(
      await within(canvasElement).findByText(en["focus.measures"]),
    );
  },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;
type Contact360 = components["schemas"]["Contact360"];

function render(view: Contact360) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "create"] }),
    });
    return (
      <StoryProviders>
        <ContactFocusCard
          view={view}
          onAction={() => undefined}
          onOpenTab={() => undefined}
        />
      </StoryProviders>
    );
  };
}

export const Standing: Story = { render: render(populated) };

// The status line the newest mail wrote, in place of the page's own reading.
export const WithStatusLine: Story = {
  render: render({
    ...populated,
    standing_line: {
      text: "In her mail on 24 November, Anna Weber confirmed the rollout plan and asked for the contract draft by Friday.",
      activity_ids: ["a-1", "a-2"],
      written_at: "2026-11-24T10:00:00Z",
    },
  }),
};

// A visit logged by its day alone, on the day the page was read. It has
// begun by the morning read, and its mark names the day without a clock.
const visitedToday: Contact360 = {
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
};

export const DayOnlyVisit: Story = {
  render: render(visitedToday),
};

// Gone quiet after the band moved up. The band move is true and points the
// other way from the heading, so it is not printed anywhere on the card.
const quietAfterWarming: Contact360 = {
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
};

export const GoneQuietAfterWarming: Story = {
  render: render(quietAfterWarming),
};
