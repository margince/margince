import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import { jsonResponse } from "../../testing/story-utils";
import { MessengerComposer } from "./messenger.composer";
import { MessengerStory } from "./messenger.stories.testkit";
import { messengerContext, messengerScope } from "./messenger.testkit";

const meta = {
  title: "Records/Team chat/Message composer",
  component: MessengerComposer,
  decorators: [
    (Story) => (
      <MessengerStory>
        <Story />
      </MessengerStory>
    ),
  ],
} satisfies Meta<typeof MessengerComposer>;
export default meta;
type Story = StoryObj<typeof meta>;
export const ChannelReply: Story = {
  args: {
    scope: messengerScope,
    context: messengerContext,
    root: "",
    draftKey: "story-channel",
    onSent: () => {},
  },
};

export const ReopenedUnknownDelivery: Story = {
  ...ChannelReply,
  args: {
    ...ChannelReply.args,
    draftKey: "story-reopened-unknown",
    context: {
      ...messengerContext,
      grant_version: 2,
      unresolved_attempt: {
        id: "018f3a1b-0000-7000-8000-00000000a009",
        request_id: "018f3a1b-0000-7000-8000-00000000a009",
        conversation_id: messengerContext.conversation.id,
        provider_message_id: "",
        state: "unknown",
        updated_at: "2026-06-01T10:00:00Z",
      },
    },
  },
};

// The service took the message and then refused it: the danger outcome
// callout names the reason.
export const SendRefused: Story = {
  ...ChannelReply,
  args: { ...ChannelReply.args, draftKey: "story-send-refused" },
  decorators: [
    (Story) => (
      <MessengerStory
        routes={{
          [`POST /messenger/slack/deal/${messengerScope.id}/messages`]: (
            body,
          ) =>
            jsonResponse({
              id: "018f3a1b-0000-7000-8000-00000000a002",
              request_id:
                typeof body === "object" &&
                body !== null &&
                "request_id" in body
                  ? body.request_id
                  : "",
              conversation_id: messengerContext.conversation.id,
              provider_message_id: "",
              state: "failed",
              failure_code: "review_access",
              updated_at: "2026-06-01T10:06:00Z",
            }),
        }}
      >
        <Story />
      </MessengerStory>
    ),
  ],
  play: async ({ canvasElement }) => {
    // state: a refused delivery exists only after a send, which no arg holds
    const canvas = within(canvasElement);
    await userEvent.type(await canvas.findByRole("textbox"), "Checking in");
    await userEvent.click(
      canvas.getByRole("button", { name: en["messenger.send"] }),
    );
    await canvas.findByText(en["messenger.failureAccess"]);
  },
};

// The send request itself failed, so the composer cannot say whether the
// message went out: the problem callout says so.
export const SendRequestFailed: Story = {
  ...ChannelReply,
  args: { ...ChannelReply.args, draftKey: "story-send-request-failed" },
  decorators: [
    (Story) => (
      <MessengerStory
        routes={{
          [`POST /messenger/slack/deal/${messengerScope.id}/messages`]: () =>
            jsonResponse({ title: "Unavailable", status: 503 }, 503),
        }}
      >
        <Story />
      </MessengerStory>
    ),
  ],
  play: async ({ canvasElement }) => {
    // state: the request error exists only after a send, which no arg holds
    const canvas = within(canvasElement);
    await userEvent.type(await canvas.findByRole("textbox"), "Checking in");
    await userEvent.click(
      canvas.getByRole("button", { name: en["messenger.send"] }),
    );
    await canvas.findByText(en["messenger.sendProblem"]);
  },
};
