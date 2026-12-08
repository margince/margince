// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { ListTable } from "../design-system/listtable";
import { READS_DESTINATIONS } from "../testing/mefixture";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { SeedInstallation, SHELL_ROUTES, ShellExample } from "./shell.storykit";

// An applied filter at the content's left edge, beside the navigation. Its "⋮"
// menu opens toward the navigation and is drawn in front of it, whole.

const meta: Meta = {
  title: "Shell/Filter menu beside the navigation",
  parameters: { layout: "fullscreen" },
};
export default meta;
type Story = StoryObj;

type Lead = Readonly<{ id: string; name: string }>;

function OwnerFilterList() {
  return (
    <ListTable<Lead>
      rows={[]}
      columns={[{ key: "name", header: "Name", cell: (lead) => lead.name }]}
      rowKey={(lead) => lead.id}
      unit="leads"
      chips={[
        {
          key: "owner",
          label: "Owner",
          allLabel: "Any owner",
          options: [{ value: "me", label: "You" }],
        },
      ]}
      chosen={{ owner: "me" }}
    />
  );
}

export const OpenAtTheLeftEdge: Story = {
  render: () => {
    installFetchStub({
      ...SHELL_ROUTES,
      "GET /me": meRoute(READS_DESTINATIONS),
    });
    return (
      <StoryProviders>
        <SeedInstallation>
          <ShellExample at="#/leads">
            <OwnerFilterList />
          </ShellExample>
        </SeedInstallation>
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // browser: layout, the whole menu stands inside the window, over the rail
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: "More actions for the Owner filter",
      }),
    );
    const menu = document.querySelector<HTMLElement>(".lt-menu.open");
    const box = menu?.getBoundingClientRect();
    await expect(box?.left).toBeGreaterThanOrEqual(0);
    const covering =
      box && document.elementFromPoint(box.left + 8, box.top + 8);
    await expect(menu?.contains(covering ?? null)).toBe(true);
  },
};
