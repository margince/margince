// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { browserZone } from "../../format/timezone";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ScheduledOrigin } from "./scheduledorigin";

// The line under a message that came from the sender's scheduled queue. It lets
// a sender tell two similar messages apart, and a parked delivery says it was
// not sent.
const meta: Meta = {
  title: "Patterns/Scheduled origin line",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const ACTIVITY = "019f7e65-fbf7-7114-b114-40af4af63b00";

const entry = {
  id: "019f7e65-fbf7-7114-b114-40af4af63b01",
  activity_id: ACTIVITY,
  status: "sent",
  scheduled_at: "2026-08-20T09:00:00Z",
  scheduled_tz: browserZone(),
  subject: "The renewal quote",
  to: ["ceo@acme.example"],
  version: 3,
  created_at: "2026-08-19T09:00:00Z",
  updated_at: "2026-08-20T09:00:00Z",
};

function render(rows: unknown[]) {
  installFetchStub({ "GET /scheduled-sends": () => jsonResponse(rows) });
  return (
    <StoryProviders>
      <ScheduledOrigin activityId={ACTIVITY} />
    </StoryProviders>
  );
}

/** A message that went out names the entry it came from. */
export const FromAnEntry: Story = {
  render: () => render([entry]),
};

/** A parked delivery did not leave, so the line says so. */
export const NotSent: Story = {
  render: () =>
    render([{ ...entry, status: "released", delivery_status: "parked" }]),
};

/** The provider never reported the outcome, so the line claims no failure. */
export const NotConfirmed: Story = {
  render: () =>
    render([
      {
        ...entry,
        status: "released",
        delivery_status: "parked",
        delivery_reason_code: "outcome_unknown",
      },
    ]),
};

/** A stopped delivery sent nothing from the queue, so the line says it was stopped. */
export const Stopped: Story = {
  render: () =>
    render([{ ...entry, status: "released", delivery_status: "sent_by_hand" }]),
};
