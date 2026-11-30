// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { Button } from "../design-system/atoms";
import { useOpenApproval } from "../lib/openapproval";
import { PENDING_CLOSE_DATE_APPROVAL } from "../testing/approvalhost.fixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
  visibleDialog,
} from "../testing/story-utils";
import { ApprovalHost } from "./approvalhost";

function OpenDecision() {
  const open = useOpenApproval();
  return <Button onClick={() => open?.("ap-1")}>Open pending decision</Button>;
}
const meta: Meta = { title: "Shell/Decision host" };
export default meta;
type Story = StoryObj;
export const OpensFromRecord: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read", "update"] }),
      "GET /approvals/ap-1": () => jsonResponse(PENDING_CLOSE_DATE_APPROVAL),
    });
    return (
      <StoryProviders>
        <ApprovalHost>
          <OpenDecision />
        </ApprovalHost>
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the decision opens only after a press on a record's own control
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: "Open pending decision",
      }),
    );
    const dialog = await visibleDialog();
    await within(dialog).findByText(PENDING_CLOSE_DATE_APPROVAL.summary);
  },
};
export const OpensFromRecordDark: Story = {
  ...OpensFromRecord,
  globals: { theme: "dark" },
};
