// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { browserZone } from "../../format/timezone";
import { StoryProviders } from "../../testing/story-utils";
import type { ScheduledSend } from "./scheduledqueue";
import { RowVerbs } from "./scheduledsends.verbs";

// A waiting row's verbs: Reschedule in view, Edit and Delete in the row's menu.
const meta: Meta = {
  title: "Patterns/Scheduled queue row verbs",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const NOW = new Date("2026-08-31T10:00:00Z");

const waiting: ScheduledSend = {
  id: "019f7e65-fbf7-7114-b114-40af4af63ae8",
  status: "scheduled",
  scheduled_at: "2026-09-01T07:00:00Z",
  scheduled_tz: browserZone(),
  subject: "The renewal quote",
  to: ["ceo@acme.example"],
  version: 3,
  created_at: "2026-08-20T09:00:00Z",
  updated_at: "2026-08-20T09:00:00Z",
  links: [{ entity_type: "company", entity_id: "company-1" }],
};

function Verbs({ send }: Readonly<{ send: ScheduledSend }>) {
  return (
    <StoryProviders>
      <RowVerbs
        send={send}
        now={NOW}
        movePending={false}
        onMove={() => {}}
        onEdit={() => {}}
        onDelete={() => {}}
      />
    </StoryProviders>
  );
}

export const Waiting: Story = {
  render: () => <Verbs send={waiting} />,
};

/** The menu open: Edit first, Delete last and in the danger colour. */
export const MenuOpen: Story = {
  render: () => <Verbs send={waiting} />,
  play: async ({ canvasElement }) => {
    // state: the menu opens on a press, which no arg makes
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: `Actions for ${waiting.subject}`,
      }),
    );
    await within(document.body).findByRole("button", {
      name: `Delete: ${waiting.subject}`,
    });
  },
};

/** A hold a new time can lift keeps Reschedule. */
export const HeldTimeCanLift: Story = {
  render: () => (
    <Verbs
      send={{ ...waiting, status: "held", held_reason: "missed_window" }}
    />
  ),
};

/** A hold a new time cannot lift refuses Reschedule and says why. */
export const HeldTimeCannotLift: Story = {
  render: () => (
    <Verbs
      send={{ ...waiting, status: "held", held_reason: "consent_withdrawn" }}
    />
  ),
};

/** A channel reply has no moment of its own to move, so only the menu stays. */
export const ChannelReply: Story = {
  render: () => (
    <Verbs
      send={{
        ...waiting,
        status: "held",
        held_reason: "send_refused",
        subject: "",
        to: [],
        channel_provider: "telegram",
      }}
    />
  ),
};
