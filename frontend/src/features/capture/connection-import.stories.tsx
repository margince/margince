// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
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

// An Outlook mailbox offers the PST item beside the window pick.
export const OutlookOffersTheFileStep: Story = {
  render: () => <Items mail={outlook} />,
};

export const OtherProvidersOfferOnlyTheWindow: Story = {
  render: () => <Items mail={{ ...outlook, provider: "gmail" }} />,
};

export const LiveRunOffersNothing: Story = {
  render: () => <Items mail={{ ...outlook, backfill: { state: "running" } }} />,
};
