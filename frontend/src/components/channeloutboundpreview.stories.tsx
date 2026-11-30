import type { Meta, StoryObj } from "@storybook/react-vite";
import { fn } from "storybook/test";
import {
  CHANNEL as channel,
  PREVIEW as preview,
  RECORD as record,
} from "../testing/channelpreviewfixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { ChannelOutboundPreview } from "./channeloutboundpreview";

const meta = {
  title: "Records/Team chat/Outbound preview",
  component: ChannelOutboundPreview,
  decorators: [
    (Story) => {
      installFetchStub({
        "GET /me": meRoute({ deal: ["read"] }),
        [`GET /channel-links/deal/${record}/delivery-preview`]: () =>
          jsonResponse(preview),
        [`GET /messenger/slack/deal/${record}/team`]: () =>
          jsonResponse({
            members: [
              {
                crm_id: record,
                kind: "user",
                name: "Jordan Lee",
                member_id: "U_JORDAN",
                state: "matched",
              },
            ],
          }),
      });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
  args: {
    channel,
    recordType: "deal",
    recordId: record,
    busy: false,
    error: null,
    onClose: fn(),
    onConfirm: fn(),
  },
} satisfies Meta<typeof ChannelOutboundPreview>;
export default meta;
type Story = StoryObj<typeof meta>;
export const FullOutcomeAndAudience: Story = {};
export const FullOutcomeAndAudienceDark: Story = {
  ...FullOutcomeAndAudience,
  globals: { theme: "dark" },
};
