import type { Meta, StoryObj } from "@storybook/react-vite";
import { jsonResponse } from "../../testing/story-utils";
import { MessengerMessages } from "./messenger.messages";
import { MessengerStory } from "./messenger.stories.testkit";
import { messengerContext, messengerScope } from "./messenger.testkit";

const meta = {
  title: "Records/Team chat/Conversation",
  component: MessengerMessages,
  decorators: [
    (Story) => (
      <MessengerStory>
        <Story />
      </MessengerStory>
    ),
  ],
} satisfies Meta<typeof MessengerMessages>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Channel: Story = {
  args: { scope: messengerScope, context: messengerContext, seat: "demo-seat" },
};
export const Direct: Story = {
  args: {
    scope: messengerScope,
    context: {
      ...messengerContext,
      conversation: {
        ...messengerContext.conversation,
        kind: "direct",
        name: "Jordan Lee",
      },
    },
    seat: "demo-seat",
  },
};

// A conversation with no messages yet shows the empty state.
export const EmptyThread: Story = {
  ...Channel,
  decorators: [
    (Story) => (
      <MessengerStory
        routes={{
          [`GET /messenger/slack/deal/${messengerScope.id}/messages`]: () =>
            jsonResponse({ messages: [], next_cursor: "" }),
        }}
      >
        <Story />
      </MessengerStory>
    ),
  ],
};
