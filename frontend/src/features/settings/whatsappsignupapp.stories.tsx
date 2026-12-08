// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { Panel, PanelBody } from "../../design-system/panel";
import { ProviderList } from "../../design-system/providerrow";
import { en } from "../../i18n/en";
import type { GrantSpec } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { WhatsAppSignupAppRow } from "./whatsappsignupapp";

// The Meta app row in the WhatsApp card's list, where the page places it.

const meta: Meta<typeof WhatsAppSignupAppRow> = {
  title: "Settings/Data/Integrations/WhatsApp signup app",
  component: WhatsAppSignupAppRow,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof WhatsAppSignupAppRow>;

type ConnectorApp = components["schemas"]["ConnectorApp"];

const ABSENT: ConnectorApp = {
  provider: "meta",
  configured: false,
  client_id: "",
  source: "none",
  redirect_uris: [],
};

const STORED: ConnectorApp = {
  provider: "meta",
  configured: true,
  client_id: "1290447318826153",
  source: "stored",
  redirect_uris: [],
};

const MANAGER: GrantSpec = { capture_settings: ["read", "update"] };

function inWhatsAppCard(app: ConnectorApp, allow: GrantSpec) {
  return () => {
    installFetchStub({
      "GET /installation/oauth-apps/meta": () => jsonResponse(app),
      "GET /me": meRoute(allow, { seat: "full" }),
    });
    return (
      <StoryProviders>
        <Panel title={en["connectors.business.whatsapp"]}>
          <PanelBody>
            <ProviderList headingLevel="h4">
              <WhatsAppSignupAppRow />
            </ProviderList>
          </PanelBody>
        </Panel>
      </StoryProviders>
    );
  };
}

/** No Meta app yet: a manager is offered Set up. */
export const NotSetUp: Story = { render: inWhatsAppCard(ABSENT, MANAGER) };

/** A stored app: its client and its verbs, in the row's menu. */
export const SetUp: Story = { render: inWhatsAppCard(STORED, MANAGER) };

/** A reader without the settings grant: Set up is refused, and the line under
 *  the row says why. */
export const ReadOnly: Story = {
  render: inWhatsAppCard(ABSENT, { capture_settings: ["read"] }),
};

export const ReadOnlyDark: Story = {
  ...ReadOnly,
  globals: { theme: "dark" },
};

/** A reader without the settings read: the app is withheld, and never read. */
export const Withheld: Story = {
  render: inWhatsAppCard(ABSENT, { channel_connection: ["read"] }),
};
