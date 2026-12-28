// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { useTaskUpdate } from "../../components/taskactions";
import { useT } from "../../i18n";
import { taskWriteKeys } from "../../lib/activitykeys";
import {
  company,
  company360,
  scanRoutes,
} from "../../testing/company.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanyRecordBody } from "./companies.body";
import { useCitedReceipt } from "./companies.chronology";

export default {
  title: "Records/Company 360/Record body",
  component: CompanyRecordBody,
} satisfies Meta<typeof CompanyRecordBody>;

type Story = StoryObj;

function OverviewBody() {
  const t = useT();
  const receipt = useCitedReceipt();
  const [openTaskId, setOpenTaskId] = useState<string | null>(null);
  const update = useTaskUpdate(taskWriteKeys("company", company.id));
  return (
    <CompanyRecordBody
      company={company}
      view={company360}
      loading={false}
      failed={false}
      tab="overview"
      onTab={() => {}}
      t={t}
      receipt={receipt}
      composing={null}
      onCompose={() => {}}
      onDraftTo={() => {}}
      onPerform={() => {}}
      openTaskId={openTaskId}
      onOpenTask={setOpenTaskId}
      onOpenTaskFromToday={setOpenTaskId}
      onLogActivity={() => {}}
      taskUpdate={update}
      onOpenHistory={() => {}}
    />
  );
}

export const Overview: Story = {
  render() {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "update"] }),
      ...scanRoutes(company360),
    });
    return (
      <StoryProviders>
        <OverviewBody />
      </StoryProviders>
    );
  },
};
