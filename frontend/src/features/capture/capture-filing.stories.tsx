// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { FilingLine } from "./capture-filing";

// One line per way a chat hook, a mail hook or core can have filed a message.
const FILINGS: Parameters<typeof FilingLine>[0]["filing"][] = [
  { actor: "core", result: "linked", reason: "project" },
  { actor: "deal-rules", hook: "deal", result: "none", reason: "credit_hold" },
  { actor: "vip-rules", hook: "counterparty", result: "held", reason: "vip" },
  { actor: "vip-rules", hook: "counterparty", result: "link_only" },
  { actor: "vip-rules", hook: "counterparty", result: "renamed" },
  { actor: "vip-rules", hook: "counterparty", result: "labeled" },
  { actor: "vip-rules", hook: "counterparty", result: "failed" },
];

function Lines() {
  return (
    <StoryProviders>
      <ul>
        {FILINGS.map((filing) => (
          <li key={`${filing.actor}-${filing.result}`}>
            <FilingLine filing={filing} />
          </li>
        ))}
      </ul>
    </StoryProviders>
  );
}

const meta: Meta<typeof Lines> = {
  title: "Settings/You/Connections/Filing line",
  component: Lines,
};
export default meta;

export const Results: StoryObj<typeof Lines> = {};
