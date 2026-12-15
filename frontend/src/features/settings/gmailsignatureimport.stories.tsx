// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { GmailSignatureImport } from "./gmailsignatureimport";

// "Use my Gmail signature" in the signature editor, and what it says when
// Gmail gives nothing to take.

type GmailSignature = components["schemas"]["GmailSignatureImport"];

const meta: Meta = {
  title: "Settings/You/Account/Signature import",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

function gmail(answer: GmailSignature, disabled = false) {
  return () => {
    installFetchStub({
      "GET /me/email-signature/gmail": () => jsonResponse(answer),
    });
    return (
      <StoryProviders>
        <GmailSignatureImport
          disabled={disabled}
          onImported={() => undefined}
        />
      </StoryProviders>
    );
  };
}

async function press(canvasElement: HTMLElement) {
  await userEvent.click(
    within(canvasElement).getByRole("button", {
      name: en["settings.signatureUseGmail"],
    }),
  );
}

export const Ready: Story = {
  render: gmail({
    state: "ready",
    address: "sam@northwind.example",
    html: "<p>Sam Keller<br>Northwind Energy</p>",
    text: "Sam Keller\nNorthwind Energy",
  }),
};

export const WhileEditingElsewhere: Story = {
  render: gmail({ state: "empty" }, true),
};

export const GmailHasNone: Story = {
  render: gmail({ state: "empty" }),
  play: async ({ canvasElement }) => {
    // state: the answer arrives after the press
    await press(canvasElement);
    await within(canvasElement).findByText(en["settings.signatureGmailEmpty"]);
  },
};

export const MailboxNeedsReconnect: Story = {
  render: gmail({ state: "needs_reconnect" }),
  play: async ({ canvasElement }) => {
    // state: the answer arrives after the press
    await press(canvasElement);
    await within(canvasElement).findByText(
      en["settings.signatureGmailReconnect"],
    );
  },
};
