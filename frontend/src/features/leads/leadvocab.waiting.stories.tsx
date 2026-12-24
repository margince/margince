// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { within } from "storybook/test";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import type { LeadSettings } from "./leadhandling";
import { BackupRow, BusinessHoursRow } from "./leadvocab.waiting";

// The two settings of a waiting lead: whether the clock keeps to working
// hours, and who else hears of an overdue lead that nobody has.

const SETTINGS: LeadSettings = {
  first_response_enabled: true,
  first_response_target_minutes: 240,
  first_response_business_hours: false,
  unassigned_escalation_user_id: null,
};

function Rows({
  settings = {},
  canEdit = true,
}: Readonly<{ settings?: Partial<LeadSettings>; canEdit?: boolean }>) {
  const [held, setHeld] = useState({ ...SETTINGS, ...settings });
  const row = {
    settings: held,
    save: (patch: Partial<LeadSettings>) => setHeld({ ...held, ...patch }),
    saving: false,
    canEdit,
  };
  return (
    <>
      <BusinessHoursRow {...row} />
      <BackupRow {...row} />
    </>
  );
}

const meta = {
  title: "Settings/Sales/Leads/Waiting leads",
  component: Rows,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      installFetchStub({
        "GET /me": meRoute({}),
        "GET /users": () =>
          jsonResponse({
            data: [
              { id: "u-1", email: "lena@x.test", display_name: "Lena Fischer" },
              { id: "u-2", email: "mia@x.test", display_name: "Mia Berg" },
            ],
            page: { next_cursor: null, has_more: false },
          }),
      });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
} satisfies Meta<typeof Rows>;
export default meta;
type Story = StoryObj<typeof meta>;

export const NobodyYet: Story = {};

export const BackupNamed: Story = {
  args: {
    settings: {
      first_response_business_hours: true,
      unassigned_escalation_user_id: "u-2",
    },
  },
  play: async ({ canvasElement }) => {
    // state: the name arrives from the stubbed roster
    await within(canvasElement).findByText("Mia Berg");
  },
};

// Without a target there is nothing to be late for, so both rows wait.
export const TargetOff: Story = {
  args: { settings: { first_response_enabled: false } },
};

export const Reader: Story = { args: { canEdit: false } };
