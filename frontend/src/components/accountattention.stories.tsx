// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { AccountAttention, useAccountAttention } from "./accountattention";

function Account() {
  const id = useAccountAttention("Sales", true, () => Promise.resolve());
  return (
    <div id={id} tabIndex={-1}>
      Sales
    </div>
  );
}
const meta: Meta = { title: "Settings/Data/Integrations/Account attention" };
export default meta;
export const Default: StoryObj<typeof meta> = {
  render: () => {
    return (
      <StoryProviders>
        <AccountAttention>
          <Account />
        </AccountAttention>
      </StoryProviders>
    );
  },
};
