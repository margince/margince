// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { MetaAppCheck } from "../lib/oauth-app";
import { StoryProviders } from "../testing/story-utils";
import { MetaAppCheckLines } from "./meta-app-check";

const meta: Meta<typeof MetaAppCheckLines> = {
  title: "Settings/Company/Sign-in and security/Meta app check",
  component: MetaAppCheckLines,
};
export default meta;
type Story = StoryObj<typeof MetaAppCheckLines>;

const AT_SIGNUP = {
  check: "signup_configuration",
  result: "at_first_signup",
} as const;

function lines(check: MetaAppCheck) {
  return (
    <StoryProviders>
      <MetaAppCheckLines check={check} />
    </StoryProviders>
  );
}

// Every line Meta could answer passed; the Configuration ID waits for the
// first signup.
export const Passed: Story = {
  render: () =>
    lines({
      appName: "Front desk messaging",
      lines: [
        { check: "app_secret", result: "passed" },
        { check: "webhook_messages", result: "passed" },
        { check: "webhook_smb_message_echoes", result: "passed" },
        AT_SIGNUP,
      ],
    }),
};

// A missing messages field fails; a missing echoes field only warns.
export const FieldsMissing: Story = {
  render: () =>
    lines({
      appName: "Front desk messaging",
      lines: [
        { check: "app_secret", result: "passed" },
        { check: "webhook_messages", result: "failed" },
        { check: "webhook_smb_message_echoes", result: "warning" },
        AT_SIGNUP,
      ],
    }),
};

export const FieldsMissingDark: Story = {
  ...FieldsMissing,
  globals: { theme: "dark" },
};

// The secret does not belong to the App ID, so nothing after it ran.
export const PairRefused: Story = {
  render: () =>
    lines({
      lines: [
        { check: "app_secret", result: "failed" },
        { check: "webhook_messages", result: "not_run" },
        { check: "webhook_smb_message_echoes", result: "not_run" },
        AT_SIGNUP,
      ],
    }),
};

// Meta stopped answering after the pair passed: the later lines say Not run,
// and the note under them says to check again.
export const NotRun: Story = {
  render: () =>
    lines({
      appName: "Front desk messaging",
      lines: [
        { check: "app_secret", result: "passed" },
        { check: "webhook_messages", result: "not_run" },
        { check: "webhook_smb_message_echoes", result: "not_run" },
        AT_SIGNUP,
      ],
    }),
};
export const NotRunDark: Story = { ...NotRun, globals: { theme: "dark" } };
