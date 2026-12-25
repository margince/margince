// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { WorkGroup } from "../../design-system/workrow";
import {
  NOTICE_DUTY,
  NOTICE_DUTY_GRANTS,
  noticeDutyRoutes,
} from "../../testing/noticeduty.fixtures";
import { StoryProviders, stubWithSession } from "../../testing/story-utils";
import type { useRowSource } from "./worklist.noticesource";
import type { WorklistItem } from "./worklist.queries";
import { WorklistRow } from "./worklist.row";
import "./worklist.css";

// What a row of the full Worklist opens over the list.

const meta: Meta<typeof useRowSource> = {
  title: "Records/Worklist/Row drawer",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

/** A privacy duty opens what it rests on, its deadline and how to discharge it. */
export const APrivacyDuty: Story = {
  render: () => {
    stubWithSession(noticeDutyRoutes, NOTICE_DUTY_GRANTS);
    return (
      <StoryProviders>
        <div className="worklist">
          <WorkGroup heading="Now">
            <WorklistRow item={NOTICE_DUTY} owner="" />
          </WorkGroup>
        </div>
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the drawer opens only on a press of the row.
    await userEvent.click(
      await within(canvasElement).findByRole("button", { name: "Ana Kessler" }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("dialog");
  },
};

const QUIET: WorklistItem = {
  id: "c1",
  source: "relationship_decay",
  category: "relationships",
  level: 4,
  consequence: "none",
  because: [{ kind: "quiet_days", value: { kind: "days", days: 41 } }],
  actions: ["dismiss"],
  occurred_precision: "instant",
  occurred_at: "2026-01-20T09:00:00Z",
  subject: { type: "contact", id: "c1", label: "Ana Kessler" },
  contact: {
    id: "c1",
    label: "Ana Kessler",
    employer: { company_id: "co1", company_name: "Kessler Maschinenbau" },
    touch: {
      last_inbound_at: "2026-01-20T09:00:00Z",
      last_outbound_at: "2026-01-12T09:00:00Z",
    },
  },
};

/** A quiet contact opens why it is listed, the last contact each way and the way to the record. */
export const AQuietContact: Story = {
  ...APrivacyDuty,
  render: () => {
    stubWithSession(noticeDutyRoutes, NOTICE_DUTY_GRANTS);
    return (
      <StoryProviders>
        <div className="worklist">
          <WorkGroup heading="Keep momentum">
            <WorklistRow item={QUIET} owner="" />
          </WorkGroup>
        </div>
      </StoryProviders>
    );
  },
};

export const AQuietContactPhone: Story = {
  ...AQuietContact,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const APrivacyDutyPhone: Story = {
  ...APrivacyDuty,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
