// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { AuthExperience } from "../../components/auth-core";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ResetForm } from "./auth-reset";

// The card the emailed reset link opens, on its own in the real surface frame.
// A spent link offers a new one only where self-service reset exists; where it
// does not, the reader asks an admin. The surface's other refusals are under
// Signed out/Sign-in surface.

const meta: Meta = {
  title: "Signed out/Reset password card",
  parameters: { layout: "fullscreen" },
};
export default meta;
type Story = StoryObj;

function reset(selfServiceAvailable: boolean) {
  return () => {
    installFetchStub({
      "POST /auth/reset-password": () =>
        jsonResponse({ title: "reset refused" }, 401),
    });
    return (
      <StoryProviders>
        <AuthExperience phase="idle">
          <ResetForm
            token="demo-reset-token"
            onDone={() => undefined}
            onRestart={() => undefined}
            onBack={() => undefined}
            selfServiceAvailable={selfServiceAvailable}
          />
        </AuthExperience>
      </StoryProviders>
    );
  };
}

async function submitNewPassword(canvasElement: HTMLElement) {
  const canvas = within(canvasElement);
  // Twelve characters is the form's minimum.
  await userEvent.type(
    canvas.getByLabelText(en["auth.newPassword"]),
    "a decent new password",
  );
  await userEvent.click(
    canvas.getByRole("button", { name: en["auth.setNewPassword"] }),
  );
}

export const AtRest: Story = { render: reset(true) };

export const SpentWithSelfService: Story = {
  render: reset(true),
  play: async ({ canvasElement }) => {
    // state: the verdict answers only a real submit
    await submitNewPassword(canvasElement);
    await within(canvasElement).findByRole("button", {
      name: en["auth.requestNewLink"],
    });
  },
};

export const SpentWithoutSelfService: Story = {
  render: reset(false),
  play: async ({ canvasElement }) => {
    // state: the verdict answers only a real submit
    await submitNewPassword(canvasElement);
    await within(canvasElement).findByText(en["auth.askAdminForNewLink"]);
  },
};
