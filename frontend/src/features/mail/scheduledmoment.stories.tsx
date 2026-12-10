// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { MomentFields, useMomentChoice, ZoneAside } from "./scheduledmoment";
import type { ScheduledSend } from "./scheduledqueue";

// A message scheduled in another zone names that moment beside the reader's time.
// A new moment is picked as a day and a time in the message's zone.
const meta: Meta = {
  title: "Patterns/Scheduled message moment",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const readerZone = "Europe/Berlin";

const scheduled: ScheduledSend = {
  id: "019f7e65-fbf7-7114-b114-40af4af63af4",
  status: "scheduled",
  scheduled_at: "2026-08-20T09:00:00Z",
  scheduled_tz: "Asia/Ho_Chi_Minh",
  subject: "The renewal quote",
  to: ["ceo@acme.example"],
  version: 1,
  created_at: "2026-08-19T09:00:00Z",
  updated_at: "2026-08-19T09:00:00Z",
};

/** A message set in another zone names its moment there too. */
export const OtherZoneAside: Story = {
  render: () => (
    <StoryProviders>
      <ZoneAside send={scheduled} readerZone={readerZone} />
    </StoryProviders>
  ),
};

/** A message set in the reader's own zone adds nothing beside the time. */
export const SameZoneAddsNothing: Story = {
  render: () => (
    <StoryProviders>
      <ZoneAside
        send={{ ...scheduled, scheduled_tz: readerZone }}
        readerZone={readerZone}
      />
    </StoryProviders>
  ),
};

function MomentPicker() {
  const choice = useMomentChoice(
    "Asia/Ho_Chi_Minh",
    new Date("2026-08-19T09:00:00Z"),
  );
  return <MomentFields choice={choice} dayLabel="Day" timeLabel="Time" />;
}

/** A new moment is picked as a day and a time. */
export const PickAMoment: Story = {
  render: () => (
    <StoryProviders>
      <MomentPicker />
    </StoryProviders>
  ),
};
