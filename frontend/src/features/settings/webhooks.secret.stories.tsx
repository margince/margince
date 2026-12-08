// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, fn, userEvent, waitFor, within } from "storybook/test";
import { OverflowMenu } from "../../design-system/atoms";
import { en as englishCopy } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import type { WebhookSubscription } from "./webhooks";
import { RotateSecretAction } from "./webhooks.secret";

const subscription: WebhookSubscription = {
  id: "sub-active",
  owner_id: "u1",
  owner_active: true,
  target_url: "https://hooks.acme.test/margince",
  event_types: ["deal.stage_changed"],
  state: "active",
  custom_headers: [],
  version: 2,
  created_at: "2026-06-01T09:00:00Z",
  updated_at: "2026-07-20T14:32:00Z",
  archived_at: null,
};

const meta = {
  title: "Settings/Data/Integrations/Webhook secret rotation",
  component: RotateSecretAction,
  parameters: { layout: "padded" },
  args: { subscription, onRotated: fn() },
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": () => jsonResponse(meFixture({})) });
      return (
        <StoryProviders>
          <OverflowMenu label="More actions" glyphs="action">
            <Story />
          </OverflowMenu>
        </StoryProviders>
      );
    },
  ],
} satisfies Meta<typeof RotateSecretAction>;
export default meta;

type Story = StoryObj<typeof meta>;

/** The row's menu line: red, led by the key, since the old secret stops at once. */
export const InTheRowsMenu: Story = {
  play: async ({ canvasElement }) => {
    // state: the line mounts on the first press of the menu's trigger
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["record.moreActions"],
      }),
    );
    await waitFor(() =>
      expect(
        document.querySelector(
          '.overflow-menu-items [data-action="rotateSecret"]',
        ),
      ).not.toBeNull(),
    );
  },
};
