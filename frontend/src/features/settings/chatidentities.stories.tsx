// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import {
  holdClipboard,
  stubClipboard,
} from "../../design-system/clipboard-testing";
import {
  ToastProvider,
  ToastRegion,
  useToast,
} from "../../design-system/toast";
import { type Locale, translate } from "../../i18n";
import { en } from "../../i18n/en";
import type { GrantSpec } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ChatIdentitiesPanel } from "./chatidentities";

type Identity = components["schemas"]["ChatIdentity"];
type CompanyAccount = components["schemas"]["ChatCompanyAccount"];

const LIVE = "2099-01-01T14:32:00Z";
const PASSED = "2020-01-01T14:32:00Z";
const OPENS_INTEGRATIONS: GrantSpec = {
  channel_connection: ["read", "create", "update", "delete"],
};

const COMPANY: CompanyAccount[] = [
  { network: "whatsapp", label: "+49 30 1234567" },
  { network: "telegram", label: "@acme_bot" },
  { network: "zalo", label: "Acme Vietnam" },
];

const meta: Meta<typeof ChatIdentitiesPanel> = {
  title: "Settings/You/Account/Chat accounts",
  component: ChatIdentitiesPanel,
};
export default meta;
type Story = StoryObj<typeof ChatIdentitiesPanel>;

function Card() {
  return <ChatIdentitiesPanel toast={useToast()} />;
}

function cardStory({
  identities = [],
  accounts = COMPANY,
  list = () => jsonResponse({ data: identities, company_accounts: accounts }),
  start,
  grants = OPENS_INTEGRATIONS,
  locale,
}: Readonly<{
  identities?: Identity[];
  accounts?: CompanyAccount[];
  list?: () => Response | Promise<Response>;
  start?: () => Response;
  grants?: GrantSpec;
  locale?: Locale;
}> = {}) {
  return () => {
    let served = identities;
    installFetchStub({
      "GET /me": meRoute(grants),
      "GET /me/chat-identities": () =>
        served === identities
          ? list()
          : jsonResponse({ data: served, company_accounts: accounts }),
      "POST /me/chat-identities/whatsapp":
        start ??
        (() => {
          served = [...identities, { network: "whatsapp", expires_at: LIVE }];
          return jsonResponse({
            network: "whatsapp",
            code: "K7M2QX9A",
            expires_at: LIVE,
          });
        }),
    });
    return (
      <StoryProviders locale={locale}>
        <ToastProvider>
          <Card />
          <ToastRegion />
        </ToastProvider>
      </StoryProviders>
    );
  };
}

const MIXED: Identity[] = [
  { network: "telegram", expires_at: LIVE },
  { network: "zalo", account_hint: "…7001" },
];

export const Unconfirmed: Story = { render: cardStory() };

/** A member who may not open Integrations sees no link to it. */
export const Member: Story = { render: cardStory({ grants: {} }) };

/** The company has no account on two networks, so no code is offered there. */
export const NoCompanyAccount: Story = {
  render: cardStory({ accounts: COMPANY.slice(0, 1), grants: {} }),
};

/** Two numbers take the code, and each is named. */
export const SeveralCompanyAccounts: Story = {
  render: cardStory({
    accounts: [...COMPANY, { network: "whatsapp", label: "+49 89 7654321" }],
  }),
};

export const Confirmed: Story = {
  render: cardStory({
    identities: [
      { network: "whatsapp", account_hint: "…4567" },
      { network: "telegram", account_hint: "…5001" },
      { network: "zalo", account_hint: "…7001" },
    ],
  }),
};

/** A code asked for before the page was loaded again: it is shown once. */
export const WaitingForCode: Story = {
  render: cardStory({
    identities: [{ network: "whatsapp", expires_at: LIVE }],
  }),
};

export const Expired: Story = {
  render: cardStory({
    identities: [{ network: "whatsapp", expires_at: PASSED }],
  }),
};

async function getCode(canvasElement: HTMLElement, locale: Locale = "en") {
  const page = within(canvasElement.ownerDocument.body);
  await userEvent.click(
    await page.findByRole("button", {
      name: translate(locale, "table.rowVerb", {
        verb: translate(locale, "account.chatGetCode"),
        name: en["account.chatWhatsapp"],
      }),
    }),
  );
  return page;
}

export const CodeShown: Story = {
  render: cardStory(),
  play: async ({ canvasElement }) => {
    // state: the code exists only in the answer to Get code, so no arg seeds it
    const page = await getCode(canvasElement);
    await page.findByText("K7M2QX9A");
  },
};

/** German runs longest: the line and the two buttons beside the code. */
export const CodeShownGerman: Story = {
  render: cardStory({ locale: "de" }),
  play: async ({ canvasElement }) => {
    // state: the code exists only in the answer to Get code, so no arg seeds it
    const page = await getCode(canvasElement, "de");
    await page.findByText("K7M2QX9A");
  },
};

/** One network in each step, with the code on a phone. */
export const Phone: Story = {
  tags: ["uat-phone"],
  render: cardStory({ identities: MIXED }),
  play: async ({ canvasElement }) => {
    // state: the code exists only in the answer to Get code, so no arg seeds it
    const page = await getCode(canvasElement);
    await page.findByText("K7M2QX9A");
  },
};

export const StartFailed: Story = {
  render: cardStory({ start: () => jsonResponse({ status: 500 }, 500) }),
  play: async ({ canvasElement }) => {
    // state: the refusal shows only after a press the server refuses
    const page = await getCode(canvasElement);
    await page.findByText(en["account.chatFailed"]);
  },
};

/** The browser has no clipboard, so Copy code says how to copy it by hand. */
export const CodeCopyRefused: Story = {
  render: cardStory(),
  play: async ({ canvasElement }) => {
    // state: the refusal shows only after a press the missing clipboard refuses
    const page = await getCode(canvasElement);
    await page.findByText("K7M2QX9A");
    const browserClipboard = holdClipboard();
    const clipboard = stubClipboard("absent");
    try {
      await userEvent.click(page.getByText(en["account.chatCodeCopy"]));
      await page.findByText(en["account.chatCodeCopyFailed"]);
    } finally {
      clipboard.restore();
      browserClipboard();
    }
  },
};

export const Loading: Story = {
  render: cardStory({ list: () => new Promise<Response>(() => {}) }),
};

export const LoadFailed: Story = {
  render: cardStory({
    list: () => jsonResponse({ title: "Unavailable", status: 503 }, 503),
  }),
};
