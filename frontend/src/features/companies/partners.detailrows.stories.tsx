// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { FIXTURE_TIMEZONE } from "../../testing/mefixture";
import { StoryProviders } from "../../testing/story-utils";
import { ActivationNote, MarginTierRow } from "./partners.detailrows";
import type { Partner } from "./partners.vocab";

const partner: Partner = {
  company_id: "o-1",
  partner_role: "hosting",
  cert_status: "certified",
  margin_tier: "tier2_20",
  relationship_stage: "active",
  activated_at: "2026-08-01T09:00:00Z",
  version: 3,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-08-01T09:00:00Z",
};

function Rows({ shown }: Readonly<{ shown: Partner }>) {
  return (
    <>
      <dl>
        <MarginTierRow partner={shown} />
      </dl>
      <ActivationNote partner={shown} locale="en" zone={FIXTURE_TIMEZONE} />
    </>
  );
}

/** The margin tier of a partner, and when the partner was activated. */
const meta: Meta<typeof Rows> = {
  title: "Records/Partner detail rows",
  component: Rows,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof Rows>;

export const Activated: Story = { args: { shown: partner } };
/** A reader who may not see the commercial terms is told so. */
export const TierWithheld: Story = {
  args: {
    shown: { ...partner, margin_tier: null, masked_fields: ["margin_tier"] },
  },
};
/** Active before the stages existed, so there is no date to show. */
export const ActivatedBefore: Story = {
  args: {
    shown: {
      ...partner,
      activated_at: null,
      activation_basis: "recorded_before_ladder",
    },
  },
};
