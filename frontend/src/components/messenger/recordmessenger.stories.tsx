import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import { MessengerStory } from "./messenger.stories.testkit";
import { messengerScope } from "./messenger.testkit";
import { RecordMessenger } from "./recordmessenger";

const meta = {
  title: "Records/Team chat/Messenger",
  component: RecordMessenger,
  decorators: [
    (Story, context) => (
      <MessengerStory
        linked
        provider={context.name === "Account Consent" ? "dispact" : "slack"}
      >
        <Story />
      </MessengerStory>
    ),
  ],
} satisfies Meta<typeof RecordMessenger>;
export default meta;
type Story = StoryObj<typeof meta>;
export const RecordAction: Story = {
  args: {
    recordType: "deal",
    recordId: messengerScope.id,
    name: "Pilot rollout",
  },
};
export const AccountConsent: Story = {
  ...RecordAction,
  play: async ({ canvasElement }) => {
    // state: the consent text appears only after the Messenger verb is pressed
    await userEvent.click(
      within(canvasElement).getByRole("button", { name: "Messenger" }),
    );
    await within(document.body).findByText(
      englishCopy["messenger.dispactConsent"],
    );
  },
};

export const LinkedChannel: Story = {
  ...RecordAction,
  play: async ({ canvasElement }) => {
    // browser: layout
    const page = within(document.body);
    await userEvent.click(
      within(canvasElement).getByRole("button", { name: "Messenger" }),
    );
    await expect(
      page.findByRole("textbox", { name: "Message Pilot rollout" }),
    ).resolves.toBeVisible();
    const dock = page.getByRole("dialog", { name: "Pilot rollout" });
    const transcript = await waitFor(() => {
      const transcript = dock.querySelector(".messenger-transcript");
      if (!transcript) throw new Error("Missing transcript");
      return transcript;
    });
    expect(transcript.getBoundingClientRect().height).toBeGreaterThan(
      dock.getBoundingClientRect().height / 2,
    );
  },
};

export const LinkedChannelPhone: Story = {
  ...LinkedChannel,
  tags: ["uat-phone"],
};
