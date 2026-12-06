// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { WhatsAppConnectChoice } from "./connectors.addchannel.whatsapp";

const meta: Meta<typeof WhatsAppConnectChoice> = {
  title: "Settings/Data/Integrations/WhatsApp connect choice",
  component: WhatsAppConnectChoice,
};
export default meta;
type Story = StoryObj<typeof WhatsAppConnectChoice>;

function choiceStory(metaApp: boolean) {
  return () => {
    stubWithSession(
      {
        "GET /installation/oauth-apps/meta": () =>
          jsonResponse({
            provider: "meta",
            configured: metaApp,
            redirect_uris: [],
            ...(metaApp ? { config_id: "demo-config" } : {}),
          }),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <div className="form-stack">
          <WhatsAppConnectChoice onManual={() => undefined} />
        </div>
      </StoryProviders>
    );
  };
}

/** No Meta app on this installation: the steps by hand are the only way. */
export const ByHand: Story = { render: choiceStory(false) };

/** Connect with Meta first; the steps by hand stay folded. */
export const WithConnectWithMeta: Story = { render: choiceStory(true) };
