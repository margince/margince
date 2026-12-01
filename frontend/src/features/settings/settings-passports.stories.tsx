// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import { busyUsage } from "../../testing/agentallowances.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { PassportCard } from "./settings-passports";

// Three passports: one in use and stopped on a used-up allowance, and one
// never used with every permission. The third is revoked: it waits behind the
// toggle and shows struck, with no verb left to offer.
const PASSPORTS = [
  {
    id: "pp-1",
    label: "Claude Code on my laptop",
    scopes: ["read", "draft"],
    areas: { mode: "custom", areas: ["business", "own_account"] },
    created_at: "2026-07-01T08:00:00Z",
    last_used_at: "2026-09-28T14:10:00Z",
    expires_at: "2026-10-31T08:00:00Z",
    revoked_at: null,
    usage: busyUsage,
  },
  {
    id: "pp-2",
    label: "Nightly enrichment script with a name long enough to truncate",
    scopes: ["read", "draft", "write", "send", "enrich"],
    areas: { mode: "all", areas: [] },
    created_at: "2026-08-01T08:00:00Z",
    last_used_at: null,
    expires_at: null,
    revoked_at: null,
  },
  {
    id: "pp-3",
    label: "Old runner",
    scopes: ["read"],
    areas: { mode: "all", areas: [] },
    created_at: "2026-06-01T08:00:00Z",
    last_used_at: "2026-06-20T09:00:00Z",
    expires_at: "2026-07-01T08:00:00Z",
    revoked_at: "2026-06-21T08:00:00Z",
  },
];

// What an admin's role reaches; a sales rep reaches Sales work alone.
const ADMIN_AREAS = [
  "business",
  "compliance",
  "capture",
  "workspace_settings",
  "admin_settings",
  "own_account",
];

function story(
  passports: readonly Record<string, unknown>[],
  reachable: readonly string[] = ADMIN_AREAS,
) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /passports": () =>
        jsonResponse({
          data: passports,
          api_base_url: "https://crm.example.com/v1",
          reachable_areas: reachable,
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <PassportCard />
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof PassportCard> = {
  title: "Settings/You/AI assistants/Passports",
  component: PassportCard,
};
export default meta;
type Story = StoryObj<typeof PassportCard>;

export const Passports: Story = { render: story(PASSPORTS) };

export const PassportsDark: Story = {
  globals: { theme: "dark" },
  render: story(PASSPORTS),
};

// At 390px each row folds: the name over its dates, the permissions under it,
// and the menu at the end of the first line.
export const PassportsPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: story(PASSPORTS),
};

export const NoPassports: Story = { render: story([]) };

export const RevokeConfirm: Story = {
  render: story(PASSPORTS),
  play: async ({ canvasElement }) => {
    // state: the revoke confirm opens only through the row menu.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: "Actions for Claude Code on my laptop",
      }),
    );
    const body = within(canvasElement.ownerDocument.body);
    await userEvent.click(
      await body.findByRole("button", {
        name: "Revoke Claude Code on my laptop",
      }),
    );
    await body.findByRole("dialog");
  },
};

export const RevokedShown: Story = {
  render: story(PASSPORTS),
  play: async ({ canvasElement }) => {
    // state: the revoked row shows only once its toggle is pressed.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: "Show 1 revoked passport" }),
    );
    await canvas.findByText("Old runner");
  },
};

// A row opened onto all four allowances of this window.
export const UsageOpen: Story = {
  render: story(PASSPORTS),
  play: async ({ canvasElement }) => {
    // state: the usage meters show only once the row is opened.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: "Show this window’s usage for Claude Code on my laptop",
      }),
    );
    await canvas.findByRole("meter", { name: "Sends" });
  },
};

// A role that reaches one area has no Areas column and no Change areas verb.
export const OneAreaRole: Story = { render: story(PASSPORTS, ["business"]) };

// The drawer with Admin settings ticked off a passport that had all areas. It
// says what the passport loses and what an agent is told there.
export const ChangeAreas: Story = {
  render: story(PASSPORTS),
  play: async ({ canvasElement }) => {
    // state: the drawer needs a row menu, an area choice and a ticked box.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: "Actions for Nightly enrichment script with a name long enough to truncate",
      }),
    );
    const body = within(canvasElement.ownerDocument.body);
    await userEvent.click(
      await body.findByRole("button", {
        name: "Change areas for Nightly enrichment script with a name long enough to truncate",
      }),
    );
    await userEvent.click(
      await body.findByRole("radio", { name: /Choose areas/ }),
    );
    await userEvent.click(
      await body.findByRole("checkbox", { name: /Admin settings/ }),
    );
    await body.findByText(/It will no longer work in: Admin settings/);
  },
};

export const NewPassportWithAreas: Story = {
  render: story(PASSPORTS),
  play: async ({ canvasElement }) => {
    // state: the mint drawer opens through its button, then the area choice.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: englishCopy["settings.mintOpen"],
      }),
    );
    const body = within(canvasElement.ownerDocument.body);
    await userEvent.click(
      await body.findByRole("radio", { name: /Choose areas/ }),
    );
    // A card's description is part of its radio's name.
    await body.findByRole("radio", {
      name: new RegExp(`^${englishCopy["workArea.mode.custom"]}`),
      checked: true,
    });
  },
};
