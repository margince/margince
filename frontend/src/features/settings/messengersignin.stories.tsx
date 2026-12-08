// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { MessengerSignIn } from "./messengersignin";

// You → Connections → Messenger: a member's own sign-in to the company's
// messaging service. A member reads only whether the app is ready; the company
// setup is an administrator's shortcut to Integrations.
const meta: Meta<typeof MessengerSignIn> = {
  title: "Settings/You/Connections/Messenger sign-in",
  component: MessengerSignIn,
};
export default meta;
type Story = StoryObj<typeof MessengerSignIn>;

function signInStory(
  appReady: boolean,
  grants: Parameters<typeof meRoute>[0] = {},
  state = "needs_consent",
) {
  return () => {
    installFetchStub({
      "GET /me": meRoute(grants, { seat: "full" }),
      "GET /messenger/service": () =>
        jsonResponse({ providers: ["dispact"], active_provider: "dispact" }),
      "GET /messenger/dispact/identity": () => jsonResponse({ state }),
      "GET /messenger/dispact/setup": () =>
        jsonResponse({
          provider: "dispact",
          configured: appReady,
          participant_scopes: [],
        }),
    });
    return (
      <StoryProviders>
        <MessengerSignIn />
      </StoryProviders>
    );
  };
}

export const MemberAppReady: Story = { render: signInStory(true) };

// The app is not set up yet: the member learns that, and nothing of the setup.
export const MemberAppNotReady: Story = { render: signInStory(false) };

// A member already signed in still reads whether the app is ready, once.
export const MemberConnected: Story = {
  render: signInStory(true, {}, "connected"),
};

// An administrator also gets the shortcut to the company setup.
export const Administrator: Story = {
  render: signInStory(true, {
    channel_connection: ["read", "create", "update", "delete"],
  }),
};

export const MemberAppReadyDark: Story = {
  globals: { theme: "dark" },
  render: signInStory(true),
};
