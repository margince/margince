// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor } from "storybook/test";
import { browserZone } from "../../format/timezone";
import { en as englishCopy } from "../../i18n/en";
import { StoryProviders } from "../../testing/story-utils";
import type { ScheduledSend } from "./scheduledqueue";
import { RescheduleMenu } from "./scheduledsends.reschedule";

// A row's Reschedule: the composer's presets, then a day and a time of the
// sender's own. A fixed clock, so the presets never move with the day.
const NOW = new Date("2026-12-17T03:00:00Z");
const readerZone = browserZone();

const waiting: ScheduledSend = {
  id: "019f7e65-fbf7-7114-b114-40af4af63ae8",
  status: "scheduled",
  scheduled_at: "2026-12-18T02:00:00Z",
  scheduled_tz: readerZone,
  subject: "The renewal quote",
  to: ["ceo@acme.example"],
  version: 3,
  created_at: "2026-12-16T09:00:00Z",
  updated_at: "2026-12-16T09:00:00Z",
};

function Menu({ send = waiting }: Readonly<{ send?: ScheduledSend }>) {
  return (
    <StoryProviders>
      <div style={{ display: "flex", justifyContent: "flex-end" }}>
        <RescheduleMenu
          send={send}
          now={NOW}
          pending={false}
          onMove={() => {}}
        />
      </div>
    </StoryProviders>
  );
}

const meta: Meta<typeof RescheduleMenu> = {
  title: "Patterns/Scheduled queue reschedule",
  component: RescheduleMenu,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof RescheduleMenu>;

async function openMenu() {
  const trigger = await screen.findByRole("button", { name: /Reschedule: / });
  await userEvent.click(trigger);
  return trigger;
}

/** Open: focus on the first preset; Escape closes it and hands focus back. */
export const Open: Story = {
  render: () => <Menu />,
  play: async () => {
    // browser: portal-focus, the panel takes focus and Escape returns it
    const trigger = await openMenu();
    const first = await screen.findByRole("button", {
      name: new RegExp(`^${englishCopy["compose.scheduleTomorrow"]}`),
    });
    await waitFor(() => expect(document.activeElement).toBe(first));
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(document.activeElement).toBe(trigger));
  },
};

/** Open on the message's own moment, which the sentence under the fields repeats. */
export const OpenOnItsMoment: Story = {
  render: () => <Menu />,
  play: async () => {
    // state: the panel opens from the row's Reschedule button, which no arg presses
    await openMenu();
    await screen.findByText(/^Will send /);
  },
};

/** A day already past: the save is refused, and says why. */
export const MomentPassed: Story = {
  render: () => <Menu />,
  play: async () => {
    // state: the refusal needs a typed past day, which no arg reaches
    await openMenu();
    const day = await screen.findByRole("textbox", {
      name: englishCopy["compose.scheduleDate"],
    });
    await userEvent.clear(day);
    await userEvent.type(day, "02/09/2026");
    await userEvent.tab();
    await screen.findByText(englishCopy["compose.schedulePast"]);
  },
};
