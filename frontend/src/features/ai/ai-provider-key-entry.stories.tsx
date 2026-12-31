// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { en } from "../../i18n/en";
import type { CredentialKind } from "../../lib/ai-provider-key-hooks";
import { StoryProviders } from "../../testing/story-utils";
import { KeyEntry } from "./ai-provider-key-entry";

// The field a vendor's credential is typed into, by the kind it takes.
const meta: Meta = {
  title: "Settings/AI/AI models/Key entry",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

function entry(
  kind: CredentialKind,
  envVar: string,
  refusal?: "record.fieldRequired",
) {
  return () => (
    <StoryProviders>
      <KeyEntry
        kind={kind}
        configured={false}
        value=""
        disabled={false}
        hint={en["aiProviderKeys.absentHint"].replace("{envVar}", envVar)}
        refusal={refusal}
        onChange={() => undefined}
      />
    </StoryProviders>
  );
}

export const ApiKey: Story = { render: entry("api_key", "GEMINI_API_KEY") };

export const ApiKeyRefused: Story = {
  render: entry("api_key", "GEMINI_API_KEY", "record.fieldRequired"),
};

export const ServiceAccount: Story = {
  render: entry("service_account", "GEMINI_VERTEX_SA_JSON"),
};

export const ApiKeyRefusedDark: Story = {
  ...ApiKeyRefused,
  globals: { theme: "dark" },
};
