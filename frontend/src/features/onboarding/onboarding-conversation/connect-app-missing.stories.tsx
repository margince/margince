// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { AppWaitingPanel } from "./connect-app-missing";

const meta: Meta<typeof AppWaitingPanel> = {
  title: "Onboarding/Conversation/Company app missing",
  component: AppWaitingPanel,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof AppWaitingPanel>;

/** A colleague who may not register the app gets a request to copy and send. */
export const RequestToAnAdministrator: Story = {
  render: () => {
    installFetchStub({ "GET /me": meRoute({}, { roles: ["rep"] }) });
    return (
      <StoryProviders>
        <AppWaitingPanel
          vendor="google"
          wait="app_missing"
          onUseImap={() => {}}
        />
      </StoryProviders>
    );
  },
};

/** An administrator replaces the secret in place. */
export const ForAnAdministrator: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ capture_settings: ["read", "update"] }),
    });
    return (
      <StoryProviders>
        <AppWaitingPanel
          vendor="microsoft"
          wait="app_unusable"
          onUseImap={null}
        />
      </StoryProviders>
    );
  },
};
