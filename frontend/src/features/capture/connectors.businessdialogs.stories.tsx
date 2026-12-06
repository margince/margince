import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import { StoryProviders } from "../../testing/story-utils";
import {
  BusinessCredentialsDialog,
  BusinessReadersDialog,
  ConnectBusinessDialog,
} from "./connectors.businessdialogs";

const meta: Meta<typeof ConnectBusinessDialog> = {
  title: "Settings/Data/Integrations/Business account setup",
  component: ConnectBusinessDialog,
};
export default meta;
type Story = StoryObj<typeof ConnectBusinessDialog>;
const readerTeam = {
  id: "018f3a1b-0000-7000-8000-0000000000e1",
  name: "Sales desk",
};
const teams = [readerTeam];

// The values easy to mix up name where each comes from.
async function expectHint(
  canvasElement: HTMLElement,
  label: string,
  hint: string,
) {
  const field = await within(canvasElement.ownerDocument.body).findByLabelText(
    label,
    { exact: false },
  );
  await expect(field).toHaveAccessibleDescription(hint);
}
export const WhatsApp: Story = {
  render: () => (
    <StoryProviders>
      <ConnectBusinessDialog
        provider="whatsapp"
        teams={teams}
        onClose={() => undefined}
        onCreated={() => undefined}
      />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: the app secret says where it is in the Meta dashboard
    await expectHint(
      canvasElement,
      englishCopy["connectors.business.appSecret"],
      englishCopy["connectors.business.metaAppSecretHint"],
    );
  },
};
export const Zalo: Story = {
  render: () => (
    <StoryProviders>
      <ConnectBusinessDialog
        provider="zalo-oa"
        teams={teams}
        onClose={() => undefined}
        onCreated={() => undefined}
      />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: the OA ID and App ID each say where they come from
    await expectHint(
      canvasElement,
      englishCopy["connectors.business.oaId"],
      englishCopy["connectors.business.oaIdHint"],
    );
    await expectHint(
      canvasElement,
      englishCopy["connectors.business.appId"],
      englishCopy["connectors.business.zaloAppIdHint"],
    );
  },
};
export const Readers: Story = {
  render: () => (
    <StoryProviders>
      <BusinessReadersDialog
        teams={teams}
        provider="whatsapp"
        account={{
          id: "wa-demo",
          name: "Sales desk",
          status: "connected",
          captureEnabled: true,
          readerTeamId: readerTeam.id,
          mailVisibility: "held",
        }}
        onClose={() => undefined}
        onDone={() => undefined}
      />
    </StoryProviders>
  ),
};

export const ReplaceCredentials: Story = {
  render: () => (
    <StoryProviders>
      <BusinessCredentialsDialog
        provider="whatsapp"
        account={{
          id: "wa-demo",
          name: "Sales desk",
          status: "reauth_required",
          captureEnabled: true,
        }}
        onClose={() => undefined}
        onDone={() => undefined}
      />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: the replacement app secret says where it is too
    await expectHint(
      canvasElement,
      englishCopy["connectors.business.appSecret"],
      englishCopy["connectors.business.metaAppSecretHint"],
    );
  },
};

export const ReplaceZaloCredentials: Story = {
  render: () => (
    <StoryProviders>
      <BusinessCredentialsDialog
        provider="zalo-oa"
        account={{
          id: "oa-demo",
          name: "Demo OA",
          status: "reauth_required",
          captureEnabled: true,
        }}
        onClose={() => undefined}
        onDone={() => undefined}
      />
    </StoryProviders>
  ),
};
