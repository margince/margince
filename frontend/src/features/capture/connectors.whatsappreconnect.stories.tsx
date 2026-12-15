import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { BusinessAccountsPanel } from "./connectors.business";

const meta: Meta<typeof BusinessAccountsPanel> = {
  title: "Settings/Data/Integrations/WhatsApp access renewal",
  component: BusinessAccountsPanel,
};
export default meta;
type Story = StoryObj<typeof BusinessAccountsPanel>;

const DAY = 24 * 60 * 60 * 1000;
const team = "018f3a1b-0000-7000-8000-0000000000e1";

// The row judges Meta's end against the viewer's clock, so the instants are
// set around it to show each state on any day.
function signupNumber(
  id: string,
  phone: string,
  warnsInDays: number,
  endsInDays: number,
) {
  const at = (days: number) => new Date(Date.now() + days * DAY).toISOString();
  return {
    id,
    displayPhoneNumber: phone,
    status: endsInDays < 0 ? "reauth_required" : "connected",
    captureEnabled: true,
    readerTeamId: team,
    mailVisibility: "held",
    lastReceivedAt: at(-1),
    lastProcessedAt: at(-1),
    tokenWarnsAt: at(warnsInDays),
    tokenExpiresAt: at(endsInDays),
  };
}

type Grant = "read" | "create" | "update" | "delete";

function panel(grants: Grant[]) {
  stubWithSession(
    {
      "GET /teams": () =>
        jsonResponse({ data: [{ id: team, name: "Sales desk" }], page: {} }),
      "GET /installation/oauth-apps/meta": () =>
        jsonResponse({
          provider: "meta",
          configured: true,
          redirect_uris: [],
          config_id: "demo-config",
        }),
      "GET /channel-connections/whatsapp": () =>
        jsonResponse({
          data: [
            signupNumber("wa-lasting", "+49 30 1234567", 30, 44),
            signupNumber("wa-ending", "+49 30 7654321", -4, 10),
            signupNumber("wa-ended", "+49 30 5550100", -16, -2),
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
}

// Three numbers connected with Meta: one whose access lasts, one whose access
// ends soon, and one whose access Meta ended. The last two offer Connect with
// Meta again, the ended one as the panel's primary fix.
export const EndingAndEnded: Story = {
  render: () => panel(["read", "create", "update", "delete"]),
};

// A reader who may change the numbers but not connect one gets no button, so
// both rows say to ask an admin.
export const EndingAskAdmin: Story = {
  render: () => panel(["read", "update"]),
};
export const EndingAskAdminDark: Story = {
  ...EndingAskAdmin,
  globals: { theme: "dark" },
};
