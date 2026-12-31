// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ComponentProps } from "react";
import type { Cited } from "../../components/citations";
import { StoryProviders } from "../../testing/story-utils";
import { EvidenceSources } from "./evidencesources";

const meta: Meta = {
  title: "Records/Record 360/Evidence sources",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const basis: Cited[] = [
  {
    entity_type: "activity",
    entity_id: "a-1",
    email_summary: {
      activity_id: "a-1",
      occurred_at: "2026-07-11T14:17:00Z",
      occurred_precision: "instant",
      version: 1,
      subject: "Re: Pilot slots before the review",
      preview: "Two slots next week would work on our side.",
      counterparty: "Dana Buyer",
      direction: "inbound",
      display_status: "team",
      move: "needs_reply",
      attachment_count: 0,
    },
  },
  {
    entity_type: "deal",
    entity_id: "d-1",
    name: "Fleet renewal 2027",
    at: "2026-06-30T09:00:00Z",
    origin: "Open deal, last worked",
  },
  { entity_type: "fact", entity_id: "f-1", name: "Headcount" },
];

const noop = () => undefined;

function sources(
  props: Partial<ComponentProps<typeof EvidenceSources>> = {},
): Story {
  return {
    render: () => (
      <StoryProviders>
        <EvidenceSources
          evidence={basis}
          said="Offer Dana two pilot slots"
          now={new Date("2026-08-01T09:00:00Z")}
          onOpenEmail={noop}
          onOpenRecord={noop}
          onOpenReceipt={noop}
          {...props}
        />
      </StoryProviders>
    ),
  };
}

export const EveryDoor: Story = sources();

export const EveryDoorDark: Story = {
  ...EveryDoor,
  globals: { theme: "dark" },
};

/** The words above name the deal, so its line says what the date is of. */
export const NamedAbove: Story = sources({
  said: "Move stalled deal “Fleet renewal 2027”",
});

/** With no way to open a record, its words still show on hover and focus. */
export const NoDoors: Story = sources({
  onOpenEmail: undefined,
  onOpenRecord: undefined,
  onOpenReceipt: undefined,
});
