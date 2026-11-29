// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { Panel, PanelBody } from "../../design-system/panel";
import {
  ToastProvider,
  ToastRegion,
  useToast,
} from "../../design-system/toast";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ChatIdentityRows } from "./chatidentities";

type Identity = components["schemas"]["ChatIdentity"];

const meta: Meta<typeof ChatIdentityRows> = {
  title: "Settings/You/Account/Chat accounts",
  component: ChatIdentityRows,
};
export default meta;
type Story = StoryObj<typeof ChatIdentityRows>;

function Rows() {
  const toast = useToast();
  return <ChatIdentityRows toast={toast} />;
}

function identitiesStory(identities: Identity[]) {
  return () => {
    installFetchStub({
      "GET /me/chat-identities": () => jsonResponse({ data: identities }),
    });
    return (
      <StoryProviders>
        <ToastProvider>
          <Panel title="Chat accounts">
            <PanelBody>
              <Rows />
            </PanelBody>
          </Panel>
          <ToastRegion />
        </ToastProvider>
      </StoryProviders>
    );
  };
}

export const Unconfirmed: Story = { render: identitiesStory([]) };
export const Confirmed: Story = {
  render: identitiesStory([
    { network: "whatsapp", account_hint: "+49 ••• 4567" },
    { network: "telegram", account_hint: "••• 5001" },
    { network: "zalo", account_hint: "••• 7001" },
  ]),
};
export const WaitingForCode: Story = {
  render: identitiesStory([
    { network: "whatsapp", expires_at: "2099-01-01T00:00:00Z" },
    { network: "telegram", expires_at: "2099-01-01T00:00:00Z" },
    { network: "zalo", expires_at: "2099-01-01T00:00:00Z" },
  ]),
};
