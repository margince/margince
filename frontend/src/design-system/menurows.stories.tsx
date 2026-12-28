// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Button } from "./atoms";
import { MenuRows } from "./menurows";

// The rows of a menu without its panel: what a `Button` draws as one.
// `OverflowMenu` is the menu itself.
const meta: Meta<typeof MenuRows> = {
  title: "Components/Overlays and layering/Menu rows",
  component: MenuRows,
  parameters: { layout: "padded" },
  render: (args) => (
    <MenuRows {...args}>
      <div className="overflow-menu-items" style={{ position: "static" }}>
        <Button action="writeEmail">Email everyone on this account</Button>
        <Button action="share" reason="An archived account takes no writes.">
          Share
        </Button>
        <Button action="merge" pending>
          Merge with…
        </Button>
      </div>
    </MenuRows>
  ),
};
export default meta;

type Story = StoryObj<typeof MenuRows>;

// Each row leads with its verb's glyph. The refused one keeps its glyph and
// prints its reason, and the one at work gives its lead to the turning mark.
export const WithGlyphs: Story = { args: { glyphs: "action" } };

// A pick list: no row leads with a glyph.
export const WithoutGlyphs: Story = { args: { glyphs: "none" } };
