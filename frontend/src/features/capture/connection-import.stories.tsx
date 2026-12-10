// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { StoryProviders } from "../../testing/story-utils";
import { ImportMenuItems, useImportDialog } from "./connection-import";

const meta: Meta = { title: "Settings/You/Connections/Import menu items" };
export default meta;
type Story = StoryObj;
type Connection = components["schemas"]["CaptureConnection"];

const outlook: Connection = {
  id: "demo-outlook",
  provider: "graph",
  status: "connected",
  scopes: [],
  can_backfill: true,
  last_synced_at: "2026-08-24T12:00:00Z",
  last_success_at: "2026-08-24T12:00:00Z",
  last_sync_error_class: null,
  backfill: { state: "none" },
};

function Items({ mail }: Readonly<{ mail: Connection }>) {
  const importing = useImportDialog();
  return (
    <StoryProviders>
      <ImportMenuItems
        mail={mail}
        onImport={() => importing.set(true)}
        onImportFile={importing.openFile}
      />
      <p>
        {importing.open
          ? importing.file
            ? "file step"
            : "window pick"
          : "closed"}
      </p>
    </StoryProviders>
  );
}

// The PST item opens the dialog on the file step, the other on the window pick.
export const OutlookOffersTheFileStep: Story = {
  render: () => <Items mail={outlook} />,
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: "Import a PST file" }),
    );
    await expect(canvas.getByText("file step")).toBeInTheDocument();
    await userEvent.click(
      canvas.getByRole("button", { name: "Import older email" }),
    );
    await expect(canvas.getByText("window pick")).toBeInTheDocument();
  },
};

export const OtherProvidersOfferOnlyTheWindow: Story = {
  render: () => <Items mail={{ ...outlook, provider: "gmail" }} />,
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(
      await canvas.findByRole("button", { name: "Import older email" }),
    ).toBeInTheDocument();
    await expect(
      canvas.queryByRole("button", { name: "Import a PST file" }),
    ).toBeNull();
  },
};

export const LiveRunOffersNothing: Story = {
  render: () => <Items mail={{ ...outlook, backfill: { state: "running" } }} />,
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).queryAllByRole("button")).toHaveLength(
      0,
    );
  },
};
