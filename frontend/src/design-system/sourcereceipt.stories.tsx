// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { LocaleProvider } from "../i18n";
import { SourceReceipt } from "./sourcereceipt";

// Where one value came from, as the content of a panel: the evidence mark's own,
// or a `Popover` a chip opens. These stories draw it at a panel's width.
const meta: Meta<typeof SourceReceipt> = {
  title: "Components/AI and provenance/Source receipt",
  component: SourceReceipt,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <div style={{ maxWidth: "18rem" }}>
          <Story />
        </div>
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof SourceReceipt>;

export const ReadFromAPage: Story = {
  args: {
    source: {
      provenance: { kind: "agent", job: "site_read" },
      confidence: "high",
      snippet: "HydraCore 400 valve block, tested to 400 bar",
      sourceUrl: "https://www.nordwerk.example/products",
      at: "22 Dec 2026",
    },
    onOpenHistory: () => {},
  },
};

// The text it was read from holds only the value, so no quote is drawn.
export const QuoteRepeatsTheValue: Story = {
  args: {
    source: {
      provenance: { kind: "agent", job: "site_read" },
      confidence: "high",
      value: "HydraCore 400 valve block",
      snippet: "… HydraCore 400 valve block …",
      sourceUrl: "https://www.nordwerk.example/products",
      at: "22 Dec 2026",
    },
  },
};

// The address is cut at the panel's edge; the link and its tooltip keep it whole.
export const LongAddress: Story = {
  args: {
    source: {
      provenance: { kind: "agent", job: "site_read" },
      confidence: "low",
      snippet: "from small firms to large enterprises",
      sourceUrl:
        "https://nordwerk.example/en/company/customers/large-enterprises-and-suppliers?lang=en",
      at: "22 Dec 2026",
    },
  },
};

export const FromAMeeting: Story = {
  args: {
    source: {
      provenance: { kind: "agent", job: "document_extractor" },
      confidence: "med",
      origin: "From a meeting on 12 Nov 2026",
      openOrigin: () => {},
    },
  },
};

// Nobody read this value anywhere, so its date stands alone.
export const FromAProvider: Story = {
  args: {
    source: {
      provenance: { kind: "connector", connector: "gmail" },
      at: "10 Jul 2026",
    },
  },
};
