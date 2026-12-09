import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import { ProviderMark } from "../../design-system/provider-mark";
import { ProviderRow } from "../../design-system/providerrow";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ChannelInstallations } from "./channelinstallations";
import { MessagingProvidersPanel } from "./messagingproviders";
import { UNUSED_INSTALLATION_ROUTES } from "./settingspages.fixtures";

type MessengerService = components["schemas"]["MessengerService"];

function stubService(service: MessengerService) {
  installFetchStub({
    ...UNUSED_INSTALLATION_ROUTES,
    "GET /messenger/service": () => jsonResponse(service),
    "GET /me": meRoute(
      {
        capture_settings: ["read", "update"],
        channel_connection: ["read", "create", "update", "delete"],
      },
      { seat: "full" },
    ),
  });
}

// The page passes the capture feature's Dispact bot rows in; this row stands in
// for them so the story stays inside the settings feature. No story holds a
// bot, so the rows draw only the Set up row, and only while Dispact is chosen.
function dispactBot(setUpFacts?: string) {
  if (setUpFacts === undefined) return null;
  return (
    <ProviderRow
      mark={<ProviderMark providerKey="dispact" />}
      name="Dispact bot"
      status={{ tone: "default", label: "Not set up" }}
      action={<Button aria-label="Set up Dispact bot">Set up</Button>}
    />
  );
}

const meta = {
  title: "Settings/Data/Integrations/Messaging providers",
  component: MessagingProvidersPanel,
  args: { dispactBot },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
} satisfies Meta<typeof MessagingProvidersPanel>;
export default meta;
type Story = StoryObj<typeof meta>;

export const SetupNeeded: Story = {
  render: (args) => {
    stubService({ providers: [] });
    return <MessagingProvidersPanel {...args} />;
  },
};

export const DispactInUse: Story = {
  render: (args) => {
    stubService({ providers: ["dispact"], active_provider: "dispact" });
    return <MessagingProvidersPanel {...args} />;
  },
};

export const SlackInUse: Story = {
  render: (args) => {
    stubService({ providers: ["slack"], active_provider: "slack" });
    return <MessagingProvidersPanel {...args} />;
  },
};

export const SharedChannelSetup: Story = {
  render: () => {
    stubService({ providers: [] });
    return <ChannelInstallations />;
  },
};
