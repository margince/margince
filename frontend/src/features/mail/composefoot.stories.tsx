// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor } from "storybook/test";
import { takesPress } from "../../design-system/pressable";
import { en } from "../../i18n/en";
import {
  PANE_DRAFT,
  PANE_MESSAGE,
  PANE_WORDS,
  PaneComposer,
  stubPaneComposer,
} from "../../testing/composepane-story";
import {
  allowedPreview,
  previewedAddresses,
} from "../../testing/sendpermission.testkit";
import { jsonResponse } from "../../testing/story-utils";

// The composer's foot in its opener's panel, with one Send and no schedule menu.
// The stories also show what it says while a send's fate is unknown.

const PREVIEW = `POST /activities/${PANE_MESSAGE}/send-email:preview`;
const SEND = `POST /activities/${PANE_MESSAGE}/send-email`;

const meta: Meta = {
  title: "Patterns/Compose mail/Foot",
};
export default meta;
type Story = StoryObj;

const sendReply = () => screen.getByRole("button", { name: PANE_WORDS.send });

/** Ready to send: the engine allowed the buyer, so Send reply is open. */
export const ReadyInAPanel: Story = {
  render: () => {
    stubPaneComposer({
      [PREVIEW]: (body) =>
        jsonResponse(allowedPreview(previewedAddresses(body))),
    });
    return <PaneComposer />;
  },
  play: async () => {
    // state: the opener's word is on the one Send, and it is open
    await screen.findByText(PANE_DRAFT.body, { exact: false });
    await waitFor(() => expect(takesPress(sendReply())).toBe(true));
  },
};

/**
 * The first send got no answer, and the second ask is still out. Until the
 * server says, the words are locked and the foot says it is checking.
 */
export const CheckingWhetherSent: Story = {
  render: () => {
    let asked = 0;
    stubPaneComposer({
      [PREVIEW]: (body) =>
        jsonResponse(allowedPreview(previewedAddresses(body))),
      [SEND]: () => {
        asked += 1;
        return asked === 1
          ? Promise.reject(new TypeError("Failed to fetch"))
          : new Promise<Response>(() => {});
      },
    });
    return <PaneComposer />;
  },
  play: async () => {
    // state: the foot asks after the send, and the body takes no more words
    await screen.findByText(PANE_DRAFT.body, { exact: false });
    await waitFor(() => expect(takesPress(sendReply())).toBe(true));
    await userEvent.click(sendReply());
    await screen.findAllByText(en["compose.checkingSent"]);
    await waitFor(() =>
      expect(
        screen
          .getByRole("textbox", { name: "Body" })
          .getAttribute("contenteditable"),
      ).not.toBe("true"),
    );
  },
};

export const CheckingWhetherSentDark: Story = {
  ...CheckingWhetherSent,
  globals: { theme: "dark" },
};
