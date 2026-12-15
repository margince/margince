// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import {
  holdClipboard,
  stubClipboard,
} from "../../design-system/clipboard-testing";
import { Panel, PanelBody } from "../../design-system/panel";
import {
  ToastProvider,
  ToastRegion,
  useToast,
} from "../../design-system/toast";
import { en } from "../../i18n/en";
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

function identitiesStory(
  identities: Identity[],
  list: () => Response | Promise<Response> = () =>
    jsonResponse({ data: identities }),
) {
  return () => {
    installFetchStub({
      "GET /me/chat-identities": list,
      "POST /me/chat-identities/whatsapp": () =>
        jsonResponse({
          network: "whatsapp",
          code: "K7M2QX9A",
          expires_at: "2099-01-01T00:00:00Z",
        }),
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

async function askForCode(canvasElement: HTMLElement) {
  const page = within(canvasElement.ownerDocument.body);
  const [confirm] = await page.findAllByRole("button", {
    name: en["account.chatConfirm"],
  });
  if (!confirm) throw new Error("no row offers Confirm with a code");
  await userEvent.click(confirm);
  await page.findByText("K7M2QX9A");
  return page;
}

// The one-time code with its copy control, after Confirm asks for one.
export const CodeShown: Story = {
  render: identitiesStory([]),
  play: async ({ canvasElement }) => {
    // state: the code exists only in the answer to Confirm, so no arg seeds it
    await askForCode(canvasElement);
  },
};

// The browser has no clipboard, so Copy code says how to copy it by hand.
export const CodeCopyRefused: Story = {
  render: identitiesStory([]),
  play: async ({ canvasElement }) => {
    // state: the refusal shows only after a press the missing clipboard refuses
    const page = await askForCode(canvasElement);
    const browserClipboard = holdClipboard();
    const clipboard = stubClipboard("absent");
    try {
      await userEvent.click(
        page.getByRole("button", { name: en["account.chatCodeCopy"] }),
      );
      await page.findByText(en["account.chatCodeCopyFailed"]);
    } finally {
      clipboard.restore();
      browserClipboard();
    }
  },
};

export const Loading: Story = {
  render: identitiesStory([], () => new Promise<Response>(() => {})),
};

export const LoadFailed: Story = {
  render: identitiesStory([], () =>
    jsonResponse({ title: "Unavailable", status: 503 }, 503),
  ),
};
