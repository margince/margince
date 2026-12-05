// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { WhatsAppSetupFacts } from "./connectors.whatsappsetup";

const number = {
  id: "p1",
  displayPhoneNumber: "+49 30 1",
  verifiedName: "Demo GmbH",
};

const meta = {
  title: "Settings/Data/Integrations/Meta setup facts",
  component: WhatsAppSetupFacts,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
} satisfies Meta<typeof WhatsAppSetupFacts>;
export default meta;
type Story = StoryObj<typeof meta>;

export const SubscribedNow: Story = {
  args: { setup: { subscribedNow: true, number } },
};

export const SubscribedAlready: Story = {
  args: { setup: { subscribedNow: false, number } },
};

export const Dark: Story = {
  ...SubscribedNow,
  globals: { theme: "dark" },
};
