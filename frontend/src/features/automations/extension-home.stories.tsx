// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ExtensionDescriptor } from "@composition/extensions";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { UnitHomeChanges } from "./extension-home";

// How a unit's changes to Home read in the "What this unit adds" list of
// Extensions and access: each in words, with the reason its author gave.

const BASE: ExtensionDescriptor = {
  name: "quotes",
  title: "",
  summary: "",
  verbs: [],
  entries: [],
  panels: [],
  secretScope: "",
};

function Changes({ unit }: Readonly<{ unit: ExtensionDescriptor }>) {
  return (
    <StoryProviders>
      <UnitHomeChanges unit={unit} />
    </StoryProviders>
  );
}

const meta: Meta<typeof Changes> = {
  title: "Settings/System/Extensions/Home changes",
  component: Changes,
};
export default meta;
type Story = StoryObj<typeof Changes>;

export const HideMoveAndAdd: Story = {
  args: {
    unit: {
      ...BASE,
      home: {
        changes: [
          { action: "hide", section: "leads", reason: "Accounts only" },
          {
            action: "move",
            section: "other_work",
            after: "meetings",
            reason: "Work comes first",
          },
          {
            action: "add",
            export: "QuoteList",
            object: "ext_quotes_quote",
            reason: "Open quotes belong on the first page",
          },
        ],
      },
    },
  },
};

export const ReplacesHome: Story = {
  args: {
    unit: {
      ...BASE,
      home: {
        replace: {
          export: "QuotesHome",
          object: "ext_quotes_quote",
          reason: "The team starts from its open quotes",
        },
      },
    },
  },
};
