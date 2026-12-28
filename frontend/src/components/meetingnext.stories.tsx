// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Button } from "../design-system/atoms";
import { Panel } from "../design-system/panel";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { NextMeetingCard } from "./meetingnext";

const meta: Meta<typeof NextMeetingCard> = {
  title: "Records/Contact 360/Next meeting",
  component: NextMeetingCard,
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({ activity: ["read"] }) });
      return (
        <StoryProviders>
          <Panel title="Upcoming">
            <Story />
          </Panel>
        </StoryProviders>
      );
    },
  ],
  args: {
    next: {
      activity_id: "0198f011-cccc-7000-8000-000000000001",
      starts_at: "2026-09-25T08:00:00Z",
      occurred_precision: "instant",
      subject: "Retrofit scope walkthrough",
      participants: [
        { contact_id: "contact-1", full_name: "Dana Buyer" },
        { contact_id: "contact-2", full_name: "Ben Ito" },
      ],
    },
    asOf: "2026-09-24T08:00:00Z",
    verbs: <Button variant="aiQuiet">Prepare brief</Button>,
  },
};
export default meta;
type Story = StoryObj<typeof NextMeetingCard>;

/** The next meeting on the pane, with Margince's own row about it. */
export const WithAgentNote: Story = {
  args: {
    note: {
      by: "Margince",
      whyNow: "Dana asked for the revised floor plans before this call.",
    },
  },
};

export const WithAgentNoteDark: Story = {
  ...WithAgentNote,
  globals: { theme: "dark" },
};

export const WithAgentNotePhone: Story = {
  ...WithAgentNote,
  tags: ["uat-phone"],
};

/** Nobody named and no note: the date, the title and the verb. */
export const Bare: Story = {
  args: {
    next: {
      activity_id: "0198f011-cccc-7000-8000-000000000002",
      starts_at: "2026-09-30T00:00:00Z",
      occurred_precision: "day",
      subject: "Contract signing",
    },
  },
};
