// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent, within } from "storybook/test";
import type { operations } from "../../api/schema";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ResetDataCard } from "./settings.reset";

// The danger zone on Settings, Reset data: the control an armed installation
// offers a seat holding `system_reset:delete`, the typed confirmation, and
// what the reset cleared.

type ResetSummary =
  operations["resetData"]["responses"][200]["content"]["application/json"];

const meta: Meta = {
  title: "Settings/System/Reset data/Danger zone",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const WORKSPACE = "Acme Inc";

const CLEARED: ResetSummary = {
  status: "reset",
  tables_cleared: 84,
  jobs_deleted: 312,
  streams_purged: 9,
  cache_keys_deleted: 1_204,
  objects_deleted: 57,
  drain_timed_out: false,
};

function armed() {
  return () => {
    const me = meFixture({ allow: { system_reset: ["delete"] } });
    installFetchStub({
      "GET /me": () =>
        jsonResponse({
          ...me,
          workspace_name: WORKSPACE,
          data_reset_available: true,
        }),
      "POST /admin/reset-data": () => jsonResponse(CLEARED),
    });
    return (
      <StoryProviders>
        <ResetDataCard />
      </StoryProviders>
    );
  };
}

export const Armed: Story = { render: armed() };

export const ConfirmByName: Story = {
  render: armed(),
  play: async ({ canvasElement }) => {
    // state: the confirmation opens on the press
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: en["settings.resetDataButton"],
      }),
    );
    await screen.findByRole("dialog");
  },
};

export const Cleared: Story = {
  render: armed(),
  play: async ({ canvasElement }) => {
    // state: the summary answers a reset confirmed with the company's name
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: en["settings.resetDataButton"],
      }),
    );
    const dialog = within(await screen.findByRole("dialog"));
    await userEvent.type(dialog.getByRole("textbox"), WORKSPACE);
    await userEvent.click(
      dialog.getByRole("button", {
        name: en["settings.resetDataConfirmButton"],
      }),
    );
    await within(canvasElement).findByText(en["settings.resetDataDone"]);
  },
};
