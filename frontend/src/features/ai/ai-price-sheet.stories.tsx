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

type Prices = [input: string, output: string, read: string, write: string];

const price = (
  provider: string,
  model_id: string,
  effective_date: string,
  [input, output, read, write]: Prices,
) => ({
  provider,
  model_id,
  effective_date,
  input_per_mtok: input,
  output_per_mtok: output,
  cache_read_per_mtok: read,
  cache_write_per_mtok: write,
});

const LONG_ID = "google/gemini-3.1-flash-lite-preview-09-2026";
const MODELS = {
  data: [
    price("anthropic", "claude-opus-4-8", "2026-07-23", [
      "5",
      "25",
      "0.5",
      "6.25",
    ]),
    price("gemini", "gemini-3.5-flash", "2026-07-23", [
      "1.5",
      "9",
      "0.15",
      "0",
    ]),
    price("anthropic", "claude-haiku-4-5", "2026-08-01", [
      "1",
      "5",
      "0.1",
      "1.25",
    ]),
    price("openai_compatible", LONG_ID, "2026-07-01", [
      "0.075",
      "0.3",
      "0.0001",
      "0",
    ]),
    price("fake", "", "2026-07-01", ["0", "0", "0", "0"]),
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
