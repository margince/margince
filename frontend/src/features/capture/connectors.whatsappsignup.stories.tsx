// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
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
import { WhatsAppSignupStart } from "./connectors.whatsappsignup";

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
type Renewal = "renews" | "entered_by_hand" | "own_app";

function landing(answer: SignupOutcome, expired = false, renewal?: Renewal) {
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
                  ...(renewal ? { connectionId: "wa-ending", renewal } : {}),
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

/** The choice before Meta's login, with nothing chosen: Continue to Meta
 *  waits until the admin says where the number is in use. */
export const ChooseKind: Story = {
  render: () => (
    <StoryProviders>
      <WhatsAppSignupStart onClose={() => undefined} />
    </StoryProviders>
  ),
};
export const ChooseKindDark: Story = {
  ...ChooseKind,
  globals: { theme: "dark" },
};

/** A Cloud API number chosen, with what it costs the phone it is on, and the
 *  handbook's answer on which number is safe. */
export const ChooseCloudApiNumber: Story = {
  render: () => (
    <StoryProviders>
      <WhatsAppSignupStart known="standard" onClose={() => undefined} />
    </StoryProviders>
  ),
};
export const ChooseCloudApiNumberDark: Story = {
  ...ChooseCloudApiNumber,
  globals: { theme: "dark" },
};

/** The WhatsApp Business app number: it keeps working in the app, and its
 *  new chats, private ones too, are filed while it is connected. */
export const ChooseBusinessAppNumber: Story = {
  render: () => (
    <StoryProviders>
      <WhatsAppSignupStart known="coexistence" onClose={() => undefined} />
    </StoryProviders>
  ),
};
export const ChooseBusinessAppNumberDark: Story = {
  ...ChooseBusinessAppNumber,
  globals: { theme: "dark" },
};

/** A login canceled, or stopped by Meta, says so on the connect step, with
 *  the Tech Provider step for an app that may not onboard customers yet. */
export const LoginCancelled: Story = { render: () => landing("denied") };
export const LoginCancelledDark: Story = {
  ...LoginCancelled,
  globals: { theme: "dark" },
};

/** Connect with Meta again came back with a number connected already: it is
 *  marked Connected, and picking it renews it without asking for readers. */
export const PickConnectedNumber: Story = {
  render: () => landing("ready", false, "renews"),
  play: async () => {
    // state: the renewal line replaces the team picker only once the number is picked
    await userEvent.click(
      await within(document.body).findByRole("radio", { name: /\+49 30/ }),
    );
  },
};
export const PickConnectedNumberDark: Story = {
  ...PickConnectedNumber,
  globals: { theme: "dark" },
};

/** A connected number whose token was entered by hand: the pick refuses it and
 *  says Replace credentials changes the token. */
export const PickEnteredByHandNumber: Story = {
  render: () => landing("ready", false, "entered_by_hand"),
};
export const PickEnteredByHandNumberDark: Story = {
  ...PickEnteredByHandNumber,
  globals: { theme: "dark" },
};

/** A connected number another Meta app's signup holds: the pick refuses it. */
export const PickOwnAppNumber: Story = {
  render: () => landing("ready", false, "own_app"),
};
export const PickOwnAppNumberDark: Story = {
  ...PickOwnAppNumber,
  globals: { theme: "dark" },
};

/** A pick reopened after Meta's grant ran out offers Connect with Meta again. */
export const PickNumberExpired: Story = {
  render: () => landing("ready", true),
};

/** A signup whose grant reaches no WhatsApp Business account names that, and
 *  Edit Settings on Meta's "previously linked" screen for the next time. */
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
