// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { GrantSpec } from "../../testing/mefixture";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { AddChannelDialog } from "./connectors.addchannel";
import {
  SIGNUP_DIAL,
  type SignupOutcome,
} from "./connectors.addchannel.address";

const meta: Meta<typeof AddChannelDialog> = {
  title: "Settings/Data/Integrations/Meta signup",
  component: AddChannelDialog,
};
export default meta;
type Story = StoryObj<typeof AddChannelDialog>;

const teams = [
  { id: "018f3a1b-0000-7000-8000-0000000000e1", name: "Sales desk" },
];
const canConnect: GrantSpec = {
  channel_connection: ["read", "create", "update"],
};

// Meta's login returns to the page with its answer in the address, which
// opens the steps on WhatsApp's connect step.
function landing(answer: SignupOutcome, expired = false) {
  stubWithSession(
    {
      "GET /channel-connections/whatsapp/signup/numbers": () =>
        expired
          ? jsonResponse(
              {
                status: 404,
                code: "whatsapp_signup_expired",
                title: "Not Found",
                detail: "No WhatsApp signup is waiting in this browser.",
              },
              404,
            )
          : jsonResponse({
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
      "GET /installation/oauth-apps/meta": () =>
        jsonResponse({
          provider: "meta",
          configured: true,
          redirect_uris: [],
          config_id: "demo-config",
        }),
      "GET /teams": () => jsonResponse({ data: teams, page: {} }),
    },
    canConnect,
  );
  globalThis.location.hash = `#/settings/integrations/telegram?${SIGNUP_DIAL}=${answer}`;
  return (
    <StoryProviders>
      <AddChannelDialog />
    </StoryProviders>
  );
}

/** Meta returned to the steps: the number is picked on the connect step. */
export const PickNumber: Story = { render: () => landing("ready") };
export const PickNumberDark: Story = {
  ...PickNumber,
  globals: { theme: "dark" },
};

/** A cancelled login says so on the connect step, which offers both ways again. */
export const LoginCancelled: Story = { render: () => landing("denied") };
export const LoginCancelledDark: Story = {
  ...LoginCancelled,
  globals: { theme: "dark" },
};

/** A pick reopened after Meta's grant ran out offers Connect with Meta again. */
export const PickNumberExpired: Story = {
  render: () => landing("ready", true),
};

/** A signup whose grant reaches no WhatsApp Business account names that, and
 *  what to choose in Meta's window the next time. */
export const SignupNoAccount: Story = { render: () => landing("no_account") };

/** A signup that could not reach Meta says to try again shortly. */
export const SignupMetaUnreachable: Story = {
  render: () => landing("meta_unreachable"),
};

/** A return after the signed state ran out says to start again, with what to
 *  have ready so Meta's window takes less time. */
export const SignupExpired: Story = { render: () => landing("expired") };

/** A return to a browser that did not start the signup says to finish it in
 *  one browser. */
export const SignupOtherBrowser: Story = {
  render: () => landing("other_browser"),
};

/** Meta refusing the installation's Meta app points to the app's settings,
 *  since starting again fails the same way. */
export const SignupAppRefused: Story = { render: () => landing("app_refused") };
export const SignupAppRefusedDark: Story = {
  ...SignupAppRefused,
  globals: { theme: "dark" },
};
