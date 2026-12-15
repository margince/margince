// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { LibraryType } from "../../lib/filtersaddress";
import { StoryProviders } from "../../testing/story-utils";
import { KeptAsLines, TypeGlyph } from "./librarykinds";

const meta: Meta = {
  title: "Patterns/Filters and views/Library kinds",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

export const ThreeKinds: Story = {
  render: () => (
    <StoryProviders>
      <KeptAsLines listsOn />
    </StoryProviders>
  ),
};

export const ThreeKindsDark: Story = {
  ...ThreeKinds,
  globals: { theme: "dark" },
};

// Lists off: a saved view is the one way a filter is kept.
export const ViewsAlone: Story = {
  render: () => (
    <StoryProviders>
      <KeptAsLines listsOn={false} />
    </StoryProviders>
  ),
};

const TYPES: LibraryType[] = [
  "contacts",
  "companies",
  "deals",
  "leads",
  "projects",
  "ext:ledger:account",
];

export const TypeGlyphs: Story = {
  render: () => (
    <StoryProviders>
      <ul className="library-kinds">
        {TYPES.map((type) => (
          <li key={type}>
            <TypeGlyph type={type} />
            {type}
          </li>
        ))}
      </ul>
    </StoryProviders>
  ),
};
