// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { useTaskUpdate } from "../../components/taskwrite";
import { WorkGroup } from "../../design-system/workrow";
import { en } from "../../i18n/en";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import type { OpenStep } from "./companytask.groups";
import {
  AS_OF,
  LATE,
  LATER,
  TODAY,
  tabRoutes,
  UNDATED,
} from "./companytask.testkit";
import { CompanyTaskRow } from "./companytaskrows";

const meta: Meta<typeof CompanyTaskRow> = {
  title: "Records/Company 360/Task rows",
  component: CompanyTaskRow,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof CompanyTaskRow>;

function Rows({ steps }: Readonly<{ steps: readonly OpenStep[] }>) {
  installFetchStub(tabRoutes());
  return (
    <StoryProviders>
      <div style={{ maxWidth: 880 }} className="co-task-group">
        <WrittenRows steps={steps} />
      </div>
    </StoryProviders>
  );
}

function WrittenRows({ steps }: Readonly<{ steps: readonly OpenStep[] }>) {
  const update = useTaskUpdate([]);
  return (
    <WorkGroup>
      {steps.map((step) => (
        <CompanyTaskRow
          key={step.activity_id}
          step={step}
          companyId="o-1"
          asOf={AS_OF}
          onOpenTask={() => undefined}
          update={update}
        />
      ))}
    </WorkGroup>
  );
}

export const LateTodayLaterUndated: Story = {
  render: () => <Rows steps={[LATE, TODAY, LATER, UNDATED]} />,
};

export const LateTodayLaterUndatedDark: Story = {
  ...LateTodayLaterUndated,
  globals: { theme: "dark" },
};

export const PromiseKeptByMail: Story = {
  render: () => (
    <Rows
      steps={[
        {
          ...LATE,
          overdue: false,
          may_be_done: {
            contact_id: "p-1",
            email_activity_id: "e-1",
            wrote_at: "2026-12-20T10:00:00Z",
            wrote_precision: "instant",
            claim_key: "moment:may_be_done:t-late",
            evidence_fingerprint: "fp-1",
          },
        },
      ]}
    />
  ),
};

export const PickADate: Story = {
  render: () => <Rows steps={[UNDATED, LATER]} />,
  play: async ({ canvasElement }) => {
    // browser: portal-focus, the date form opens under its row and takes the keyboard
    const user = userEvent.setup();
    const canvas = within(canvasElement);
    const page = within(canvasElement.ownerDocument.body);
    await user.click(canvas.getByRole("button", { name: /^Set date/ }));
    await user.click(
      page.getByRole("button", { name: en["tasks.snoozeTo.pick"] }),
    );
    const day = await canvas.findByLabelText(en["tasks.moveTo"]);
    await expect(day).toHaveFocus();
  },
};

export const HandOver: Story = {
  render: () => <Rows steps={[LATE]} />,
  play: async ({ canvasElement }) => {
    // state: Hand over opens its form under the row
    const user = userEvent.setup();
    const canvas = within(canvasElement);
    const page = within(canvasElement.ownerDocument.body);
    await user.click(
      canvas.getByRole("button", { name: `More actions for ${LATE.subject}` }),
    );
    await user.click(page.getByRole("button", { name: en["tasks.handOver"] }));
    await expect(
      await canvas.findByRole("combobox", {
        name: en["worklist.manager.reassignTo"],
      }),
    ).toHaveFocus();
  },
};
