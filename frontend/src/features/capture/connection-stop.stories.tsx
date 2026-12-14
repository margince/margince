// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import {
  accountsOf,
  MEETING_NOTES_PROVIDER,
} from "../../format/connectorprovider";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import { NotesStopConfirm, StopConfirm } from "./connection-stop";

// The one confirm before a disconnect: the whole account, one of its services,
// or Google's meeting notes alone. Each names what stops and where the grant at
// the vendor is revoked.

type CaptureConnection = components["schemas"]["CaptureConnection"];

const gmail: CaptureConnection = {
  id: "018f3a1b-0000-7000-8000-0000000000c1",
  provider: "gmail",
  can_backfill: true,
  status: "connected",
  account_label: "admin@demo.test",
  scopes: ["https://www.googleapis.com/auth/gmail.readonly"],
  last_synced_at: "2026-07-23T09:52:00Z",
  last_success_at: "2026-07-23T09:52:00Z",
  created_at: "2026-07-23T08:38:00Z",
};

const gcal: CaptureConnection = {
  ...gmail,
  id: "018f3a1b-0000-7000-8000-0000000000ca",
  provider: "gcal",
  can_backfill: false,
  scopes: ["https://www.googleapis.com/auth/calendar.events.owned"],
};

const notes: CaptureConnection = {
  ...gmail,
  id: "018f3a1b-0000-7000-8000-0000000000cb",
  provider: MEETING_NOTES_PROVIDER,
  can_backfill: false,
  scopes: [],
};

const meta: Meta = {
  title: "Settings/You/Connections/Stop",
  // The confirm writes only on Disconnect, which no frame presses.
  beforeEach: () => installFetchStub({}),
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj;

function stopStory(services: ("mail" | "calendar")[]): Story["render"] {
  return () => (
    <>
      {accountsOf([gmail, gcal]).map((account) => (
        <StopConfirm
          key={account.id}
          account={account}
          title="admin@demo.test"
          stop={{ services, afterwards: null }}
          onClose={() => undefined}
          onStopped={() => undefined}
        />
      ))}
    </>
  );
}

export const WholeAccount: Story = { render: stopStory(["mail", "calendar"]) };

export const WholeAccountDark: Story = {
  ...WholeAccount,
  globals: { theme: "dark" },
};

export const CalendarOnly: Story = { render: stopStory(["calendar"]) };

export const MeetingNotes: Story = {
  render: () => (
    <NotesStopConfirm notes={notes} open onClose={() => undefined} />
  ),
};
