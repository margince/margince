// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { SuggestRoles, useCommitteeWrites } from "./summary.writes";

// A hook's return cannot be an arg, so the story calls the real useCommitteeWrites here.
function Verb({
  dealId,
  settling,
}: Readonly<{ dealId: string | null; settling?: boolean }>) {
  const writes = useCommitteeWrites("o-1", dealId);
  return <SuggestRoles writes={writes} dealId={dealId} settling={settling} />;
}

const meta: Meta<typeof Verb> = {
  title: "Records/Company 360/Contacts/Suggest roles",
  component: Verb,
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({ deal: ["update"] }) });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof Verb>;

export const Ready: Story = { args: { dealId: "d-1" } };

/** The deal has changed and the board is still reading its committee: waiting, with no mark and no sentence. */
export const Settling: Story = { args: { dealId: "d-1", settling: true } };

/** No open deal to record a role on: inert, and the reason says what to do. */
export const NoOpenDeal: Story = { args: { dealId: null } };

export const ReadyDark: Story = { ...Ready, globals: { theme: "dark" } };
