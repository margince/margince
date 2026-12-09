// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { SetupCheckDialog } from "./connectors.setupcheck";

const meta: Meta<typeof SetupCheckDialog> = {
  title: "Settings/Data/Integrations/Setup check dialog",
  component: SetupCheckDialog,
};
export default meta;
type Story = StoryObj<typeof SetupCheckDialog>;

function dialog(run: () => Promise<string>) {
  return (
    <StoryProviders>
      <SetupCheckDialog
        name="Customer desk"
        checking="Checking with the provider…"
        queryKey={["setup-check-story"]}
        run={run}
        facts={(answer) => <p>{answer}</p>}
        onClose={() => undefined}
      />
    </StoryProviders>
  );
}

// The provider has not answered yet: the line that names who is asked.
export const Checking: Story = {
  render: () => dialog(() => new Promise<string>(() => undefined)),
};

export const CheckingDark: Story = {
  ...Checking,
  globals: { theme: "dark" },
};
