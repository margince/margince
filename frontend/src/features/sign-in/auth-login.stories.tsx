// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { AuthExperience } from "../../components/auth-core";
import { en } from "../../i18n/en";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import { ForgotForm, LoginForm, Notice } from "./auth-login";

// The sign-in card, the forgot-password card and the notice that follows a
// sent link, each mounted on its own in the real surface frame. The whole
// surface, with its server reads, is under Signed out/Sign-in surface.

const meta: Meta = {
  title: "Signed out/Sign-in cards",
  parameters: { layout: "fullscreen" },
  // No card reads the server until it is submitted.
  beforeEach: () => {
    installFetchStub({});
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <AuthExperience phase="idle">
          <Story />
        </AuthExperience>
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj;

const NO_PROVIDER = new Set<string>();

function login(resetAvailable: boolean) {
  return () => (
    <LoginForm
      onAuthed={() => undefined}
      onPhase={() => undefined}
      resetAvailable={resetAvailable}
      providers={[]}
      providersSynthesized={false}
      unavailableProviders={NO_PROVIDER}
      onForgot={() => undefined}
      onChallenge={() => undefined}
    />
  );
}

export const SignIn: Story = { render: login(true) };

// No outbound mail: the reader asks an admin for a reset link.
export const SignInWithoutSelfServiceReset: Story = { render: login(false) };

export const SignInFieldsMissing: Story = {
  render: login(true),
  play: async ({ canvasElement }) => {
    // state: the form names a missing field only after a press
    await userEvent.click(
      within(canvasElement).getByRole("button", { name: en["auth.signIn"] }),
    );
    await within(canvasElement).findByText(en["auth.emailMissing"]);
  },
};

export const Forgot: Story = {
  render: () => (
    <ForgotForm onSent={() => undefined} onBack={() => undefined} />
  ),
};

export const LinkSent: Story = {
  render: () => (
    <Notice
      title={en["auth.forgotSentTitle"]}
      body={en["auth.forgotSentBody"]}
      action={en["auth.backToLogin"]}
      onAction={() => undefined}
    />
  ),
};
