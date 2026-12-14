// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor } from "storybook/test";
import { en } from "../../i18n/en";
import {
  PANE_DRAFT,
  PANE_WORDS,
  PaneComposer,
  stubPaneComposer,
} from "../../testing/composepane-story";

// The composer inside its opener's panel: a heading in place of the window's
// bar, the opener's word on Send, and Edit draft beside it.
const meta: Meta = {
  title: "Patterns/Compose mail/In a panel",
  render: () => {
    stubPaneComposer();
    return <PaneComposer />;
  },
};
export default meta;
type Story = StoryObj;

/** The panel as it opens: the model's words for the buyer's question. */
export const Drafted: Story = {
  play: async () => {
    // state: the panel is a region named by its heading, holding the draft
    await screen.findByRole("region", { name: PANE_WORDS.title });
    await screen.findByText(PANE_DRAFT.body, { exact: false });
  },
};

export const DraftedOnPhone: Story = {
  ...Drafted,
  tags: ["uat-phone"],
};

export const DraftedDark: Story = {
  ...Drafted,
  globals: { theme: "dark" },
};

/** Edit draft puts the cursor behind the draft's last word. */
export const EditingTheDraft: Story = {
  play: async () => {
    // browser: editable, the caret lands behind the draft's last word
    await screen.findByText(PANE_DRAFT.body, { exact: false });
    await userEvent.click(
      screen.getByRole("button", { name: en["compose.editDraft"] }),
    );
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole("textbox", { name: "Body" }),
      ),
    );
  },
};
