// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { AiStep } from "./installation-setup.ai-step";

// The AI step: one vendor, one key and the two models it will serve. First run
// offers a way past for a reader with no key at hand. Settings asks the same
// form as a titled panel that carries its own verb.

const meta: Meta = {
  title: "Onboarding/First run/AI step",
  parameters: { layout: "padded" },
  beforeEach: () => {
    installFetchStub({
      "GET /me": meRoute({ ai_routing: ["read", "update"] }),
      "GET /ai-model-rates": () => jsonResponse(SEEDED_SHEET),
    });
  },
};
export default meta;
type Story = StoryObj;

// The sheet a fresh installation is seeded with, so the plate shows prices.
function rate(modelId: string, lane: "chat" | "embeddings", input: string) {
  return {
    provider: "gemini",
    model_id: modelId,
    lane,
    input_per_mtok: input,
    output_per_mtok: lane === "chat" ? "0.40" : "0",
    cache_read_per_mtok: "0",
    cache_write_per_mtok: "0",
    effective_date: "2026-08-01",
  };
}
const SEEDED_SHEET = {
  data: [
    rate("gemini-3.1-flash-lite", "chat", "0.10"),
    rate("gemini-embedding-001", "embeddings", "0.15"),
  ],
};

export const FirstRun: Story = {
  render: () => (
    <StoryProviders>
      <AiStep
        onBusy={() => undefined}
        onIgnite={() => undefined}
        onDecline={() => undefined}
      />
    </StoryProviders>
  ),
};

export const SettingsPanel: Story = {
  render: () => (
    <StoryProviders>
      <div className="settings-stack">
        <AiStep
          panel={{ title: en["aiSetup.title"], intro: en["aiSetup.intro"] }}
          verb="aiSetup.connect"
          onBusy={() => undefined}
          onIgnite={() => undefined}
        />
      </div>
    </StoryProviders>
  ),
};
