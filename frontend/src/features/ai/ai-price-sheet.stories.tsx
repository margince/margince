// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ModelPriceSheet } from "./ai-price-sheet";

// The prices in force: one table per vendor under its name, the figures against
// the end, the test adapter left out.

const MODELS = {
  data: [
    {
      provider: "anthropic",
      model_id: "claude-opus-4-8",
      input_per_mtok: "5",
      output_per_mtok: "25",
      cache_read_per_mtok: "0.5",
      cache_write_per_mtok: "6.25",
      effective_date: "2026-07-23",
    },
    {
      provider: "gemini",
      model_id: "gemini-3.5-flash",
      input_per_mtok: "1.5",
      output_per_mtok: "9",
      cache_read_per_mtok: "0.15",
      cache_write_per_mtok: "0",
      effective_date: "2026-07-23",
    },
    {
      provider: "anthropic",
      model_id: "claude-haiku-4-5",
      input_per_mtok: "1",
      output_per_mtok: "5",
      cache_read_per_mtok: "0.1",
      cache_write_per_mtok: "1.25",
      effective_date: "2026-08-01",
    },
    {
      provider: "openai_compatible",
      model_id: "google/gemini-3.1-flash-lite-preview-09-2026",
      input_per_mtok: "0.075",
      output_per_mtok: "0.3",
      cache_read_per_mtok: "0.0001",
      cache_write_per_mtok: "0",
      effective_date: "2026-07-01",
    },
    {
      provider: "fake",
      model_id: "",
      input_per_mtok: "0",
      output_per_mtok: "0",
      cache_read_per_mtok: "0",
      cache_write_per_mtok: "0",
      effective_date: "2026-07-01",
    },
  ],
};

function story(rates: unknown, shown: (provider: string) => boolean) {
  return () => {
    installFetchStub({ "GET /ai-model-rates": () => jsonResponse(rates) });
    return (
      <StoryProviders>
        <ModelPriceSheet shown={shown} />
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof ModelPriceSheet> = {
  title: "Settings/AI/AI models/Prices in force",
  component: ModelPriceSheet,
};
export default meta;
type Story = StoryObj<typeof ModelPriceSheet>;

export const Populated: Story = { render: story(MODELS, () => true) };
export const PopulatedDark: Story = {
  ...Populated,
  globals: { theme: "dark" },
};
export const PopulatedPhone: Story = {
  ...Populated,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
export const Empty: Story = { render: story({ data: [] }, () => true) };

// A vendor the Providers tab does not list has no fold here.
export const OneVendorShown: Story = {
  render: story(MODELS, (provider) => provider === "gemini"),
};
