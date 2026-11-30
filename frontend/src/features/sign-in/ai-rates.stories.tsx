// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { en } from "../../i18n/en";
import { ModelRatePlate } from "./ai-rates";

// The three states worth looking at are the three answers the price sheet can
// give: it knows both models, it knows one, it knows neither. The last is the
// one that matters — a reader who typed an id the sheet has never seen must not
// be shown a price, and must not be shown a zero.
const meta: Meta<typeof ModelRatePlate> = {
  title: "Onboarding/Model price plate",
  component: ModelRatePlate,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof ModelRatePlate>;

const SHEET = [
  {
    provider: "gemini",
    model_id: "gemini-2.5-flash",
    lane: "chat" as const,
    input_per_mtok: "0.30",
    output_per_mtok: "2.50",
    cache_read_per_mtok: "0.075",
    cache_write_per_mtok: "0.3833",
    effective_date: "2026-08-01",
    source: "seed" as const,
  },
  {
    provider: "gemini",
    model_id: "text-embedding-004",
    lane: "embeddings" as const,
    input_per_mtok: "0.15",
    output_per_mtok: "0",
    cache_read_per_mtok: "0",
    cache_write_per_mtok: "0",
    effective_date: "2026-08-01",
    source: "seed" as const,
  },
];

// Both lanes priced: the row read across is what one call costs here.
export const BothPriced: Story = {
  args: {
    catalogue: SHEET,
    provider: "gemini",
    chatModel: "gemini-2.5-flash",
    embedModel: "text-embedding-004",
    locale: "en",
  },
};

// A chat id the sheet has never seen. The binding is legitimate — the server
// accepts any id the vendor serves — so the slot says what that costs the
// reader later rather than refusing the choice.
export const ChatModelNotOnSheet: Story = {
  args: {
    catalogue: SHEET,
    provider: "gemini",
    chatModel: "gemini-3.0-preview",
    embedModel: "text-embedding-004",
    locale: "en",
  },
};

// Nothing priced, which is what an installation whose sheet failed to load
// looks like. Two warned slots, no figure invented for either, and each saying
// on its second line what an unpriced call costs a reader later.
export const NothingPriced: Story = {
  args: {
    catalogue: [],
    provider: "openrouter",
    chatModel: "anthropic/claude-sonnet-4.5",
    embedModel: "openai/text-embedding-3-small",
    locale: "en",
  },
};

// The vendor's live catalogue, as it is actually shaped: chat models only, so
// only the chat lane can ever be answered from it.
const VENDOR = {
  rankedBy: "Artificial Analysis intelligence index",
  unavailable: false,
  models: [
    {
      id: "anthropic/claude-opus-5",
      display_name: "Anthropic: Claude Opus 5",
      input_per_mtok: "5",
      output_per_mtok: "25",
      rank_score: "63.1",
    },
  ],
};

// THE ONE TO LOOK AT. The chat id is not on the sheet, but the vendor is
// serving it and published a price, so the slot shows that price marked as the
// vendor's rather than warning. The embed lane beside it is the same screen's
// other half and stays warned, because no vendor with a public catalogue
// publishes embedding models and a figure there would be invented.
//
// The two slots side by side ARE the provenance rule: indigo says a machine
// went and read this, and the unmarked slot beside it would be a number this
// installation had agreed to. Worth flipping the Theme control, since the whole
// distinction is carried by `--aiText`.
export const ProposedByTheVendor: Story = {
  args: {
    catalogue: [],
    vendor: VENDOR,
    provider: "openai_compatible",
    chatModel: "anthropic/claude-opus-5",
    embedModel: "openai/text-embedding-3-small",
    locale: "en",
  },
};

// The sheet wins wherever it has a row. Same vendor list, but this chat model
// is priced on the sheet, so the recorded price is what shows and the vendor's
// asking price is not offered as an alternative: two prices for one model is a
// question the reader cannot answer.
export const RecordedOutranksProposed: Story = {
  args: {
    catalogue: SHEET,
    vendor: {
      ...VENDOR,
      models: [{ ...VENDOR.models[0], id: "gemini-2.5-flash" }],
    },
    provider: "gemini",
    chatModel: "gemini-2.5-flash",
    embedModel: "text-embedding-004",
    locale: "en",
  },
};

// The repair, which is not on the card. A caption holds two lines and the
// consequence takes both, so where a rate is actually entered folds into the
// reading's own receipt — this story opens it, because a panel that only exists
// on hover is a state a still render never shows.
export const UnpricedReceipt: Story = {
  args: {
    catalogue: [],
    provider: "openrouter",
    chatModel: "anthropic/claude-sonnet-4.5",
    embedModel: "openai/text-embedding-3-small",
    locale: "en",
  },
  play: async ({ canvasElement }) => {
    // state: the receipt opens only on a press of Evidence, so no arg reaches it
    const canvas = within(canvasElement);
    const receipts = await canvas.findAllByRole("button", { name: "Evidence" });
    const [receipt] = receipts;
    if (!receipt) throw new Error("no rate shows its evidence");
    await userEvent.click(receipt);
    const page = within(canvasElement.ownerDocument.body);
    await waitFor(() =>
      expect(page.getByText(en["aiRates.unpricedBasis"])).toBeVisible(),
    );
  },
};

// At 390px. The strip folds to full-width ROWS — every slot declares
// `narrow="row"` — because two slots abreast on a phone clip the label AND
// ellipsize the figure, and a clipped number is a different number. The
// hairline between rows is the plate's; the tiles lose their boxes.
export const BothPricedPhone: Story = {
  ...BothPriced,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
