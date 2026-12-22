// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { TOOLBAR_CHIPS } from "../testing/listtoolbarchips";
import { FilterDials } from "./listfilterdials";

// The deal board's filter controls: Owner pinned as its own button, Filters
// counting what the drawer holds, and Clear while anything narrows.

function DialsHost({
  initialFilters,
}: Readonly<{ initialFilters: Record<string, string> }>) {
  const [chosen, setChosen] = useState(initialFilters);
  const [stalled, setStalled] = useState(false);
  const [openMenu, setOpenMenu] = useState<string | null>(null);
  return (
    <div className="lt-tools">
      <FilterDials
        chips={TOOLBAR_CHIPS}
        chosen={chosen}
        pinned={["owner"]}
        quick={[
          {
            id: "stalled",
            label: "Stalled",
            pressed: stalled,
            onToggle: () => setStalled(!stalled),
          },
        ]}
        labelFor={() => undefined}
        onPick={(key, value) =>
          setChosen((prev) => ({ ...prev, [key]: value }))
        }
        onDelete={(key) => setChosen((prev) => ({ ...prev, [key]: "" }))}
        openMenu={openMenu}
        setOpenMenu={setOpenMenu}
      />
    </div>
  );
}

const meta = {
  title: "Components/Text and data display/List filter dials",
  component: DialsHost,
  parameters: { layout: "padded" },
  args: { initialFilters: {} },
} satisfies Meta<typeof DialsHost>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Resting: Story = {};

export const OwnerAndStageApplied: Story = {
  args: { initialFilters: { owner: "u1", stage: "proposal" } },
};
