// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import {
  footerFinding,
  messagingFinding,
  overdueFinding,
  zoneFinding,
} from "./systemhealth.fixtures";
import { FindingPanel } from "./systemhealthfinding";

const meta = {
  title: "Settings/System/System health/Finding",
  component: FindingPanel,
  args: { finding: overdueFinding },
  render: (args) => {
    installFetchStub({ "GET /me": meRoute({ job_health: ["read"] }) });
    return (
      <StoryProviders>
        <FindingPanel {...args} />
      </StoryProviders>
    );
  },
} satisfies Meta<typeof FindingPanel>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Overdue: Story = {};
export const ZoneUnresolved: Story = { args: { finding: zoneFinding } };
export const FooterIncomplete: Story = { args: { finding: footerFinding } };
export const MessagingTokenRefused: Story = {
  args: { finding: messagingFinding },
};
export const MessagingTokenExpiring: Story = {
  args: {
    finding: {
      ...messagingFinding,
      id: "capture:messaging_token_expiring",
      code: "messaging_token_expiring",
    },
  },
};
export const MessagingFilingFailed: Story = {
  args: {
    finding: {
      ...messagingFinding,
      id: "capture:messaging_filing_failed",
      code: "messaging_filing_failed",
    },
  },
};
export const MessagingPermissionMissing: Story = {
  args: {
    finding: {
      ...messagingFinding,
      id: "capture:messaging_permission_missing",
      code: "messaging_permission_missing",
    },
  },
};
export const Dark: Story = { globals: { theme: "dark" } };
