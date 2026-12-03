// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { CONNECTED_ROSTER } from "../../testing/mailroster.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ComposeWindow } from "./composewindow";

// ComposeQuestions reads the window's own fields and send state, so it is drawn inside one.
function firstMessage(recordAddress?: string) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ contact: ["read", "update"] }),
      "GET /connectors": () => jsonResponse(CONNECTED_ROSTER),
      "GET /contacts/p-1": () =>
        jsonResponse({
          id: "p-1",
          full_name: "Anna Weber",
          primary_email: recordAddress,
          writable: true,
        }),
    });
    return (
      <StoryProviders>
        <ComposeWindow
          entityType="contact"
          entityId="p-1"
          contactId="p-1"
          recordAddress={recordAddress}
          open
          onClose={() => {}}
        />
      </StoryProviders>
    );
  };
}

const meta: Meta = { title: "Patterns/Compose mail/Questions" };
export default meta;
type Story = StoryObj;

/** No thread to read the reason from, so the strip asks why. */
export const WhyAsked: Story = { render: firstMessage() };

/** Written to the contact's own address, so To starts filled with it. */
export const ToTheContactAlone: Story = {
  render: firstMessage("anna@weber.example"),
};

export const WhyAskedDark: Story = {
  ...WhyAsked,
  globals: { theme: "dark" },
};
