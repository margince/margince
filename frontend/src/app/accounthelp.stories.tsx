// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { within } from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import {
  AccountMenuFrame,
  openHelpFlyout,
  stubSession,
} from "../testing/accountmenu-story";
import { HelpSubmenu } from "./accounthelp";

// The places off the app come first, then the rows that open a dialog.
const meta: Meta<typeof HelpSubmenu> = {
  title: "Shell/Account help and feedback",
  component: HelpSubmenu,
  parameters: { layout: "fullscreen" },
  play: async (context) => {
    // state: the flyout opens only by a press on its row inside the open menu
    await openHelpFlyout(context);
    await within(document.body).findByRole("menu", {
      name: englishCopy["shell.helpMenu"],
    });
  },
  render: () => {
    stubSession();
    return <AccountMenuFrame />;
  },
};
export default meta;
type Story = StoryObj<typeof HelpSubmenu>;

export const Open: Story = {};

export const OpenDark: Story = {
  name: "Open (dark)",
  globals: { theme: "dark" },
};

/** At phone width the flyout folds into the menu as an indented group. */
export const OpenPhone: Story = {
  name: "Open (phone)",
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
