// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import type { components } from "../../api/schema";
import { StoryProviders } from "../../testing/story-utils";
import { AnswerView } from "./corpusanswer";

// An answer from Ask Margince: the paragraph Margince wrote reads in its voice,
// the cited passages under it in the sans.

type Answer = components["schemas"]["KnowledgeAnswer"];

const ANSWERED: Answer = {
  outcome: "answered",
  generated_by: "model",
  summary: "Captured messages are kept for 400 days. [1]",
  corpus: {
    id: "00000000-0000-4000-8000-0000000000a1",
    name: "How we operate",
    topic_statement: "How this product is operated, day to day.",
    shipped: false,
  },
  coverage: {
    documents_total: 12,
    chunks_total: 1_180,
    chunks_embedded: 1_180,
    embed_state: "complete",
  },
  claims: [
    {
      chunk_id: "00000000-0000-4000-8000-0000000000c1",
      document_id: "00000000-0000-4000-8000-0000000000b1",
      document_name: "operating.md",
      line: 14,
      column: 3,
      text: "Captured messages are kept for 400 days.",
      quote: "kept for 400 days from the day they arrive",
    },
  ],
};

function Answered() {
  const [open, setOpen] = useState<number | null>(null);
  return <AnswerView answer={ANSWERED} openCite={open} onOpenCite={setOpen} />;
}

const meta: Meta = {
  title: "Patterns/Ask Margince answer",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

export const Written: Story = {
  render: () => (
    <StoryProviders>
      <Answered />
    </StoryProviders>
  ),
};
