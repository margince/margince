import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import type { GrantSpec } from "../../testing/mefixture";
import { openedMenuLines } from "../../testing/overflowmenu.play";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { BusinessAccountsPanel } from "./connectors.business";

const meta: Meta<typeof BusinessAccountsPanel> = {
  title: "Settings/Data/Integrations/Business accounts",
  component: BusinessAccountsPanel,
};
export default meta;
type Story = StoryObj<typeof BusinessAccountsPanel>;
export const Accounts: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /teams": () =>
          jsonResponse({
            data: [
              {
                id: "018f3a1b-0000-7000-8000-0000000000e1",
                name: "Sales desk",
              },
            ],
            page: {},
          }),
        "GET /channel-connections/whatsapp": () =>
          jsonResponse({
            data: [
              {
                id: "wa-demo",
                displayPhoneNumber: "+49 170 1234567",
                status: "connected",
                captureEnabled: false,
                readerTeamId: "018f3a1b-0000-7000-8000-0000000000e1",
                mailVisibility: "held",
              },
            ],
          }),
        "GET /channel-connections/zalo-oa": () =>
          jsonResponse({
            data: [
              {
                id: "oa-demo",
                displayName: "Customer desk",
                status: "reauth_required",
                captureEnabled: true,
                mailVisibility: "held",
              },
            ],
          }),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
        <BusinessAccountsPanel provider="zalo-oa" />
      </StoryProviders>
    );
  },
};
export const Empty: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /teams": () => jsonResponse({ data: [], page: {} }),
        "GET /channel-connections/whatsapp": () => jsonResponse({ data: [] }),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
      </StoryProviders>
    );
  },
};

export const NewerServerStatus: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /teams": () => jsonResponse({ data: [], page: {} }),
        "GET /channel-connections/whatsapp": () =>
          jsonResponse({
            data: [
              {
                id: "wa-future",
                displayPhoneNumber: "+49 170 1234567",
                status: "awaiting_review",
                mailVisibility: "held",
              },
            ],
          }),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
      </StoryProviders>
    );
  },
};

function connectedWhatsapp(grants: GrantSpec["channel_connection"]) {
  return () => {
    stubWithSession(
      {
        "GET /teams": () => jsonResponse({ data: [], page: {} }),
        "GET /channel-connections/whatsapp": () =>
          jsonResponse({
            data: [
              {
                id: "wa-demo",
                displayPhoneNumber: "+49 170 1234567",
                status: "connected",
                captureEnabled: true,
                mailVisibility: "held",
              },
            ],
          }),
      },
      { channel_connection: grants },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
      </StoryProviders>
    );
  };
}

const accountMenu = async (canvasElement: HTMLElement) =>
  openedMenuLines(
    await within(canvasElement).findByRole("button", {
      name: /^Actions for /,
    }),
  );

// What the account does, then Disconnect alone below a separator.
export const AccountMenu: Story = {
  render: connectedWhatsapp(["read", "create", "update", "delete"]),
  play: async ({ canvasElement }) => {
    // browser: css-visibility, Disconnect stands in a group of its own
    const lines = await accountMenu(canvasElement);
    await expect(lines.slice(-2)).toEqual(["|", "Disconnect"]);
    await expect(lines.filter((line) => line === "|")).toHaveLength(1);
  },
};

// A seat that may not disconnect: the emptied group takes its separator along.
export const AccountMenuWithoutDisconnect: Story = {
  render: connectedWhatsapp(["read", "create", "update"]),
  play: async ({ canvasElement }) => {
    // browser: css-visibility, an emptied group draws neither itself nor its separator
    const lines = await accountMenu(canvasElement);
    await expect(lines).not.toContain("|");
    await expect(lines).not.toContain("Disconnect");
  },
};
