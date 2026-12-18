// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { within } from "storybook/test";
import type { MeetingAttendees } from "../lib/activitybody";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { MeetingAttendeeFields } from "./meetingattendees";

// Who was in a meeting logged on a company page: the company's contacts who
// attended, and the colleagues on our side.

const COMPANY_ID = "01a05500-0000-7000-8000-0000000000c0";

const PICKED: MeetingAttendees = {
  contacts: [
    { id: "c-ada", name: "Ada Open" },
    { id: "c-bao", name: "Bao Nguyen" },
  ],
  colleagueIds: ["u-ben"],
};

function Fields() {
  const [value, setValue] = useState(PICKED);
  return (
    <div className="form-stack">
      <MeetingAttendeeFields
        entityType="company"
        entityId={COMPANY_ID}
        value={value}
        onChange={setValue}
      />
    </div>
  );
}

const meta: Meta<typeof MeetingAttendeeFields> = {
  title: "Records/Meeting attendees",
  component: MeetingAttendeeFields,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof MeetingAttendeeFields>;

/** On a company page: two of its contacts and one colleague named, each removable. */
export const OnACompany: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "create"] }),
      "GET /users": () =>
        jsonResponse({
          data: [
            { id: "u-ben", display_name: "Ben Hartmann", is_agent: false },
            { id: "u-cy", display_name: "Cy Newcomer", is_agent: false },
          ],
          page: { next_cursor: null },
        }),
    });
    return (
      <StoryProviders>
        <Fields />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the colleague's name arrives with the roster read
    await within(canvasElement).findByText("Ben Hartmann");
  },
};
