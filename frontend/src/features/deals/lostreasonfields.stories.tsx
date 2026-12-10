// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import type { LossReason } from "../../lib/lossreasons.queries";
import { StoryProviders } from "../../testing/story-utils";
import { LostReasonFields } from "./lostreasonfields";

// Why a deal was lost: the reason from the list, and the note for this deal.

const REASONS: LossReason[] = [
  { key: "price", label: "Price" },
  { key: "competitor", label: "Chose a competitor" },
].map(({ key, label }) => ({
  id: `reason-${key}`,
  key,
  label,
  sort_order: 10,
  active: true,
  system: true,
  deal_count: 0,
  version: 1,
  created_at: "2026-10-01T08:00:00Z",
  updated_at: "2026-10-01T08:00:00Z",
}));

function LostDemo() {
  const [code, setCode] = useState("price");
  const [note, setNote] = useState(
    "Their buyer took the cheaper offer. Revisit in spring, once the new budget is set.",
  );
  return (
    <StoryProviders>
      <div className="form-stack" style={{ maxWidth: "28rem" }}>
        <LostReasonFields
          reasons={REASONS}
          code={code}
          note={note}
          onCode={setCode}
          onNote={setNote}
        />
      </div>
    </StoryProviders>
  );
}

const meta = {
  title: "Records/Deal/Lost reason fields",
  component: LostDemo,
} satisfies Meta<typeof LostDemo>;
export default meta;
type Story = StoryObj<typeof meta>;

export const WithNote: Story = {};
