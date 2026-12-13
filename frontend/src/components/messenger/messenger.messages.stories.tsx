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

// An edited message and one whose content arrived only in part carry their
// caption notes under the text.
export const AnnotatedMessages: Story = {
  ...Channel,
  decorators: [
    (Story) => (
      <MessengerStory
        routes={{
          [`GET /messenger/slack/deal/${messengerScope.id}/messages`]: () =>
            jsonResponse({
              messages: [
                {
                  id: "1",
                  root_id: "",
                  author: "U_JORDAN",
                  text: "Legal signed the agreement this morning.",
                  at: "2026-06-01T10:00:00Z",
                  edited: true,
                  deleted: false,
                },
                {
                  id: "2",
                  root_id: "",
                  author: "U_JORDAN",
                  text: "Here is the pilot plan.",
                  at: "2026-06-01T10:02:00Z",
                  edited: false,
                  deleted: false,
                  content_incomplete: true,
                },
              ],
              next_cursor: "",
            }),
        }}
      >
        <Story />
      </MessengerStory>
    ),
  ],
};
