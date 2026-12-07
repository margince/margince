import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent, within } from "storybook/test";
import { StoryProviders } from "../../testing/story-utils";
import {
  ApproveBusinessDialog,
  BusinessVisibilityDialog,
} from "./connectors.telegrambusiness.dialogs";

const meta: Meta<typeof BusinessVisibilityDialog> = {
  title: "Settings/Data/Integrations/Business account readers",
  component: BusinessVisibilityDialog,
};
export default meta;
type Story = StoryObj<typeof BusinessVisibilityDialog>;
export const Held: Story = {
  render: () => (
    <StoryProviders>
      <BusinessVisibilityDialog
        owner="Sales desk"
        mailVisibility="held"
        patch={async () => undefined}
        onClose={() => undefined}
        onDone={() => undefined}
      />
    </StoryProviders>
  ),
};
export const Shared: Story = {
  render: () => (
    <StoryProviders>
      <BusinessVisibilityDialog
        owner="Sales desk"
        mailVisibility="shared"
        patch={async () => undefined}
        onClose={() => undefined}
        onDone={() => undefined}
      />
    </StoryProviders>
  ),
};
export const Approval: Story = {
  render: () => (
    <StoryProviders>
      <ApproveBusinessDialog
        connection={{
          id: "018f3a1b-0000-7000-8000-0000000000b1",
          accountId: "demo-account",
          ownerLabel: "Sales desk",
          status: "pending_approval",
          captureEnabled: true,
          connectedAt: "2026-03-02T10:00:00Z",
        }}
        teams={[
          { id: "018f3a1b-0000-7000-8000-0000000000e1", name: "Sales desk" },
        ]}
        onClose={() => undefined}
        onDone={() => undefined}
        onSwitchedOff={() => undefined}
      />
    </StoryProviders>
  ),
};
export const ApprovalHeldForPickedTeam: Story = {
  render: Approval.render,
  play: async () => {
    // state: the Held line names a team only once one is picked
    const user = userEvent.setup();
    const dialog = within(await screen.findByRole("dialog"));
    await user.click(dialog.getByRole("combobox"));
    await user.click(await screen.findByRole("option", { name: "Sales desk" }));
  },
};
export const ApprovalWithEarlierTeam: Story = {
  render: () => (
    <StoryProviders>
      <ApproveBusinessDialog
        connection={{
          id: "018f3a1b-0000-7000-8000-0000000000b1",
          accountId: "demo-account",
          ownerLabel: "Sales desk",
          status: "pending_approval",
          captureEnabled: true,
          connectedAt: "2026-03-02T10:00:00Z",
          readerTeamId: "018f3a1b-0000-7000-8000-0000000000e2",
        }}
        teams={[
          { id: "018f3a1b-0000-7000-8000-0000000000e1", name: "Sales desk" },
          { id: "018f3a1b-0000-7000-8000-0000000000e2", name: "Support" },
        ]}
        onClose={() => undefined}
        onDone={() => undefined}
        onSwitchedOff={() => undefined}
      />
    </StoryProviders>
  ),
};
