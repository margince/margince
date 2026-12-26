// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Button } from "../../design-system/atoms";
import { OnboardingStage } from "../../design-system/onboarding-stage";
import { StoryProviders } from "../../testing/story-utils";
import { OnboardingAccount } from "./onboarding-account";

const meta: Meta<typeof OnboardingAccount> = {
  title: "Onboarding/Account doors",
  component: OnboardingAccount,
  parameters: { layout: "fullscreen" },
};
export default meta;
type Story = StoryObj<typeof OnboardingAccount>;

/** The account page and Sign out, in the band of an unfinished setup. */
export const InTheBand: Story = {
  render: () => (
    <StoryProviders>
      <OnboardingStage
        flow="Setup"
        lit
        account={<OnboardingAccount />}
        progress={{ steps: ["Company", "Mail", "Team"], at: 0 }}
        eyebrow="Step 1 of 3"
        title="Tell us about your company"
        actions={<Button variant="primary">Continue</Button>}
      >
        {null}
      </OnboardingStage>
    </StoryProviders>
  ),
};
