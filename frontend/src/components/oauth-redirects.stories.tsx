// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { Panel, PanelBody } from "../design-system/panel";
import { en as englishCopy } from "../i18n/en";
import {
  expectFoldedRowsUnderSummary,
  StoryProviders,
} from "../testing/story-utils";
import { RedirectUriGroup, RedirectUris } from "./oauth-redirects";

// The callback addresses on their own, two ways. In a vendor's panel they fold
// behind a summary with their count, open until the vendor has an app. Bare,
// they render as the first-run step draws them.

const SUB =
  "Register every URI below on the OAuth client in the Google console.";

const URIS = [
  {
    purpose: "sign_in",
    url: "https://api.brandt.example/v1/auth/oidc/google/callback",
  },
  {
    purpose: "mailbox_connect",
    url: "https://crm.brandt-automotive-holding-international.example:8443/eu-central-1/v1/connectors/gmail/callback",
  },
  {
    purpose: "calendar_connect",
    url: "https://api.brandt.example/v1/connectors/gcal/callback",
  },
];

const meta: Meta<typeof RedirectUriGroup> = {
  title: "Settings/Company/Sign-in and security/Redirect addresses",
  component: RedirectUriGroup,
};
export default meta;
type Story = StoryObj<typeof RedirectUriGroup>;

export const InAPanel: Story = {
  render: () => (
    <StoryProviders>
      <Panel title="Google app">
        <PanelBody>
          <RedirectUriGroup uris={URIS} sub={SUB} open={false} />
        </PanelBody>
      </Panel>
    </StoryProviders>
  ),
};

export const InAPanelNoApp: Story = {
  render: () => (
    <StoryProviders>
      <Panel title="Google app">
        <PanelBody>
          <RedirectUriGroup uris={URIS} sub={SUB} open />
        </PanelBody>
      </Panel>
    </StoryProviders>
  ),
};

export const InAPanelNoAppPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: InAPanelNoApp.render,
};

const openFold = async ({
  canvasElement,
}: Readonly<{ canvasElement: HTMLElement }>) => {
  // state: the fold opens only on a press of its summary
  const summary = (
    await within(canvasElement).findByText(
      englishCopy["oauthApp.redirectTitle"],
    )
  ).closest("summary");
  if (!summary) throw new Error("the redirect group has no summary to press");
  await userEvent.click(summary);
  await waitFor(() => expect(summary).toHaveAttribute("aria-expanded", "true"));
};

export const InAPanelOpen: Story = {
  render: InAPanel.render,
  play: openFold,
};

// Folded, each address row starts where the summary above it starts.
export const InAPanelPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: InAPanel.render,
  play: async (context) => {
    // browser: layout, each folded address row starts where its summary starts
    await openFold(context);
    await expectFoldedRowsUnderSummary(context.canvasElement);
  },
};

export const Bare: Story = {
  render: () => (
    <StoryProviders>
      <RedirectUris uris={URIS} sub={SUB} />
    </StoryProviders>
  ),
};
