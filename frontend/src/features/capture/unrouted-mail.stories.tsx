// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { UnroutedMailCard } from "./unrouted-mail";

// Mail in the reader's mailbox that was sent to addresses that are not theirs.
// With no such mail the card draws nothing, so there is no empty state here.
const INFO = "info@colleague.example";
const MAIL = {
  messages: 3,
  more: false,
  data: [
    { address: INFO, messages: 2 },
    { address: "security@colleague.example", messages: 1 },
  ],
};

function story(mail: typeof MAIL, routes: RouteMap = {}) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /capture/unrouted-mail": () => jsonResponse(mail),
      ...routes,
    });
    return (
      <StoryProviders>
        <ToastProvider>
          <UnroutedMailCard />
          <ToastRegion />
        </ToastProvider>
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof UnroutedMailCard> = {
  title: "Settings/You/Connections/Mail for other addresses",
  component: UnroutedMailCard,
};
export default meta;
type Story = StoryObj<typeof UnroutedMailCard>;

async function press(
  canvasElement: HTMLElement,
  verb: "unroutedMail.notMineLabel" | "unroutedMail.receiveLabel",
) {
  const body = within(canvasElement.ownerDocument.body);
  await userEvent.click(
    await body.findByRole("button", {
      name: en[verb].replace("{value}", INFO),
    }),
  );
  return body;
}

export const Populated: Story = { render: story(MAIL) };

export const MoreThanListed: Story = {
  render: story({ ...MAIL, messages: 240, more: true }),
};

export const NotMine: Story = {
  render: story(MAIL, {
    "PUT /capture/unrouted-mail/info%40colleague.example/refusal": () =>
      new Response(null, { status: 204 }),
  }),
  play: async ({ canvasElement }) => {
    // state: the message with Undo follows a press, and no prop opens it
    const body = await press(canvasElement, "unroutedMail.notMineLabel");
    const undo = await body.findByRole("button", { name: en["common.undo"] });
    await waitFor(() => expect(undo).toBeVisible());
  },
};

export const AsksAboutAnAddressOnFile: Story = {
  render: story(MAIL, {
    "POST /capture/owner-identities": () =>
      jsonResponse(
        {
          code: "domain_needs_confirmation",
          title: "Needs confirmation",
          status: 409,
          details: { role: "contact_address", domain: INFO },
        },
        409,
      ),
  }),
  play: async ({ canvasElement }) => {
    // state: the question follows a refused claim, and no prop asks it
    const body = await press(canvasElement, "unroutedMail.receiveLabel");
    await expect(
      await body.findByRole("button", { name: en["captureValue.addAnyway"] }),
    ).toBeVisible();
  },
};
