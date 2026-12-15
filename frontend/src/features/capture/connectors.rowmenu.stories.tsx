import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import { StoryProviders } from "../../testing/story-utils";
import { MessagingRowMenu } from "./connectors.rowmenu";

const label = "Actions for Customer desk";
const none = () => undefined;

const meta: Meta<typeof MessagingRowMenu> = {
  title: "Settings/Data/Integrations/Messaging row menu",
  component: MessagingRowMenu,
  parameters: { layout: "padded" },
  args: { label, pending: false },
  decorators: [
    (Story) => (
      <StoryProviders>
        <div
          style={{
            display: "flex",
            justifyContent: "flex-end",
            minHeight: "22rem",
          }}
        >
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof MessagingRowMenu>;

const openMenu: Story["play"] = async ({ canvasElement }) => {
  // state: the items mount on the first press of the trigger, no arg opens it
  await userEvent.click(
    await within(canvasElement).findByRole("button", { name: label }),
  );
  await screen.findByRole("button", { name: en["connectors.business.setup"] });
};

/** A WhatsApp number an admin manages, with failed work to retry. */
export const EveryItem: Story = {
  args: {
    onReaders: none,
    onPlan: none,
    onCredentials: none,
    check: { label: "connectors.whatsapp.checkSetup", open: none },
    onSetup: none,
    onRetry: none,
    onDisconnect: none,
  },
  play: openMenu,
};

/** A reader who may only look: the setup guide alone. */
export const SetupGuideOnly: Story = {
  args: { onSetup: none },
  play: openMenu,
};
