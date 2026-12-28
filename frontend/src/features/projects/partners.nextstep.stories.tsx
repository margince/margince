// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useId } from "react";
import { en } from "../../i18n/en";
import { READS_RECORDS } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { PartnerNextStep } from "./partners.nextstep";
import type { Partner } from "./partners.vocab";

// The partner's next step: the company's open tasks, Add task, and any older text.
const meta: Meta = {
  title: "Records/Partners/Next step",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const partner: Partner = {
  company_id: "o-1",
  partner_role: "hosting",
  cert_status: "certified",
  relationship_stage: "active",
  version: 3,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-06-01T00:00:00Z",
};

const task = {
  id: "a-1",
  kind: "task",
  subject: "Book the partner review",
  due_at: "2026-08-01T23:59:59Z",
  is_done: false,
  version: 1,
  writable: true,
  created_at: "2026-01-01T00:00:00Z",
};

function stub(tasks: (typeof task)[]) {
  installFetchStub({
    "GET /me": meRoute({
      ...READS_RECORDS,
      activity: ["read", "create", "update"],
    }),
    "GET /activities": () =>
      jsonResponse({
        data: tasks,
        page: { has_more: false, next_cursor: null },
      }),
  });
}

export const OpenTaskAndAddTask: Story = {
  render: () => {
    stub([task]);
    return (
      <StoryProviders>
        <PartnerNextStep
          companyId="o-1"
          partner={partner}
          offered
          reasonId={undefined}
        />
      </StoryProviders>
    );
  },
};

export const OldTextOnly: Story = {
  render: () => {
    stub([]);
    return (
      <StoryProviders>
        <PartnerNextStep
          companyId="o-1"
          partner={{
            ...partner,
            next_step: "Renew certification",
            next_step_due_at: "2026-08-01",
          }}
          offered={false}
          reasonId={undefined}
        />
      </StoryProviders>
    );
  },
};

function Archived() {
  const reasonId = useId();
  return (
    <div className="form-stack">
      <PartnerNextStep
        companyId="o-1"
        partner={partner}
        offered
        reasonId={reasonId}
      />
      <p id={reasonId}>{en["record.archivedReadOnly"]}</p>
    </div>
  );
}

export const ArchivedCompany: Story = {
  render: () => {
    stub([]);
    return (
      <StoryProviders>
        <Archived />
      </StoryProviders>
    );
  },
};
