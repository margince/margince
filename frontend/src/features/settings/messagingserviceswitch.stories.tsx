import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import { messengerServiceInUse } from "../../components/messenger/messenger.service";
import { Button } from "../../design-system/atoms";
import { takesPress } from "../../design-system/pressable";
import { ProviderMark } from "../../design-system/provider-mark";
import { ProviderRow } from "../../design-system/providerrow";
import { en } from "../../i18n/en";
import type { GrantSpec } from "../../testing/mefixture";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { MessagingServiceSwitch } from "./messagingserviceswitch";

type MessengerService = components["schemas"]["MessengerService"];

const ADMIN: GrantSpec = { channel_connection: ["read", "update", "delete"] };
const READER: GrantSpec = { channel_connection: ["read", "update"] };

// The page passes the capture feature's Dispact bot rows in. They offer Set up
// only while Dispact is selected, and this row stands in for them.
const dispactBotRow = (
  <ProviderRow
    mark={<ProviderMark providerKey="dispact" />}
    name="Dispact bot"
    status={{ tone: "default", label: "Not set up" }}
    action={<Button aria-label="Set up Dispact bot">Set up</Button>}
  />
);

function serviceStory(service: MessengerService, allow: GrantSpec = ADMIN) {
  return () => {
    stubWithSession(
      {
        "GET /messenger/service": () => jsonResponse(service),
        "PUT /messenger/service": () => new Response(null, { status: 204 }),
      },
      allow,
      { seat: "full" },
    );
    return (
      <StoryProviders>
        <MessagingServiceSwitch>
          {messengerServiceInUse(service) === "dispact" && dispactBotRow}
        </MessagingServiceSwitch>
      </StoryProviders>
    );
  };
}

const meta = {
  title: "Settings/Data/Integrations/Messaging service",
  component: MessagingServiceSwitch,
} satisfies Meta<typeof MessagingServiceSwitch>;
export default meta;
type Story = StoryObj<typeof meta>;

export const NotChosen: Story = { render: serviceStory({ providers: [] }) };

export const InUse: Story = {
  render: serviceStory({ providers: ["dispact"], active_provider: "dispact" }),
};

export const Conflict: Story = {
  render: serviceStory({
    providers: ["dispact", "slack"],
    active_provider: "dispact",
  }),
};

export const ReaderNotChosen: Story = {
  render: serviceStory({ providers: [] }, READER),
};

export const ReaderInUse: Story = {
  render: serviceStory(
    { providers: ["dispact"], active_provider: "dispact" },
    READER,
  ),
};

export const ChooseSlack: Story = {
  render: serviceStory({ providers: [] }),
  play: async ({ canvasElement }) => {
    // state: the dialog and its Slack question open only from a press, which no arg holds
    const canvas = within(canvasElement);
    const page = within(document.body);
    const choose = await canvas.findByRole("button", {
      name: en["messenger.chooseServiceCta"],
    });
    await waitFor(() => expect(takesPress(choose)).toBe(true));
    await userEvent.click(choose);
    const dialog = await page.findByRole("dialog");
    await userEvent.click(
      within(dialog).getByRole("combobox", {
        name: en["messenger.serviceLabel"],
      }),
    );
    await userEvent.click(await page.findByRole("option", { name: "Slack" }));
    await expect(
      within(dialog).getByRole("combobox", {
        name: en["channelProfile.distribution"],
      }),
    ).toBeVisible();
  },
};

export const ChangeService: Story = {
  render: serviceStory({ providers: ["dispact"], active_provider: "dispact" }),
  play: async ({ canvasElement }) => {
    // state: the change dialog opens only from the row's menu, which no arg holds
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: en["table.rowActions"].replace("{name}", "Dispact"),
      }),
    );
    await userEvent.click(
      await within(document.body).findByRole("button", {
        name: en["messenger.switchService"],
      }),
    );
    await within(document.body).findByRole("dialog");
  },
};

export const Dark: Story = {
  ...InUse,
  globals: { theme: "dark" },
};
