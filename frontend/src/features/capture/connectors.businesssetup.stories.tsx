import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import {
  BusinessSetupDialog,
  BusinessSetupInstructions,
  TelegramOwnerGuide,
} from "./connectors.businesssetup";

const meta: Meta<typeof BusinessSetupInstructions> = {
  title: "Settings/Data/Integrations/Business setup instructions",
  component: BusinessSetupInstructions,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof BusinessSetupInstructions>;

export const WhatsApp: Story = {
  args: {
    provider: "whatsapp",
    verifyToken: "demo-verification-token",
    webhookUrl: "https://crm.example/v1/channel-events/whatsapp",
  },
};
export const Zalo: Story = {
  args: {
    provider: "zalo-oa",
    webhookUrl: "https://crm.example/v1/channel-events/zalo-oa",
  },
};
export const PublicAddressMissing: Story = {
  args: { provider: "whatsapp" },
};

export const SavedAccount: Story = {
  render: () => (
    <BusinessSetupDialog
      provider="whatsapp"
      account={{
        id: "demo",
        name: "Customer desk",
        status: "connected",
        captureEnabled: true,
        webhookUrl: "https://crm.example/v1/channel-events/whatsapp",
      }}
      onClose={() => undefined}
    />
  ),
};

// What a reader who may not create connections sees from a Telegram Business row.
export const TelegramOwnerSetup: Story = {
  render: () => (
    <TelegramOwnerGuide username="crm_demo_bot" onClose={() => undefined} />
  ),
};
