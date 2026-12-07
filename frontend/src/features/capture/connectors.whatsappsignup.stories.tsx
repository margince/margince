import type { Meta, StoryObj } from "@storybook/react-vite";
import type { GrantSpec } from "../../testing/mefixture";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import {
  SIGNUP_DIAL,
  WhatsAppSignupLanding,
} from "./connectors.whatsappsignup";

const meta: Meta<typeof WhatsAppSignupLanding> = {
  title: "Settings/Data/Integrations/Meta signup",
  component: WhatsAppSignupLanding,
};
export default meta;
type Story = StoryObj<typeof WhatsAppSignupLanding>;

const teams = [
  { id: "018f3a1b-0000-7000-8000-0000000000e1", name: "Sales desk" },
];
const canConnect: GrantSpec = { channel_connection: ["read", "create"] };

// The landing reads Meta's answer from the page address, so each story sets it
// before the component renders.
function landing(answer: "ready" | "denied") {
  stubWithSession(
    {
      "GET /channel-connections/whatsapp/signup/numbers": () =>
        jsonResponse({
          data: [
            {
              wabaId: "w1",
              number: {
                id: "p1",
                displayPhoneNumber: "+49 30 1234567",
                verifiedName: "Demo GmbH",
              },
            },
          ],
        }),
    },
    canConnect,
  );
  globalThis.location.hash = `#/settings/integrations/whatsapp?${SIGNUP_DIAL}=${answer}`;
  return (
    <StoryProviders>
      <WhatsAppSignupLanding
        provider="whatsapp"
        teams={teams}
        onDone={() => undefined}
      />
    </StoryProviders>
  );
}

export const PickNumber: Story = { render: () => landing("ready") };
export const PickNumberDark: Story = {
  ...PickNumber,
  globals: { theme: "dark" },
};

export const LoginCancelled: Story = { render: () => landing("denied") };
export const LoginCancelledDark: Story = {
  ...LoginCancelled,
  globals: { theme: "dark" },
};
