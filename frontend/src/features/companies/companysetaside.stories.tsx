// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { Button } from "../../design-system/atoms";
import { useT } from "../../i18n";
import { en } from "../../i18n/en";
import { ProblemError } from "../../lib/problem";
import {
  installFetchStub,
  permissionDenied,
  StoryProviders,
} from "../../testing/story-utils";
import { DismissFailed, useCompanySetAside } from "./companysetaside";

const refusal = new ProblemError({
  title: "Forbidden",
  status: 403,
  code: "permission_denied",
});

const failureLine = `${en["co.suggest.dismissFailed"]} ${en["common.permissionDenied"]}`;

function NotNow() {
  const t = useT();
  const { deferOf } = useCompanySetAside("o-1");
  const press = deferOf("f-1");
  return (
    <>
      <Button variant="ghost" onClick={press.onDefer} pending={press.pending}>
        {t("record.setAside.verb")}
      </Button>
      {press.failure && <DismissFailed failure={press.failure} />}
    </>
  );
}

const meta: Meta<typeof DismissFailed> = {
  title: "Records/Company 360/Set aside",
  component: DismissFailed,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof DismissFailed>;

export const Failed: Story = {
  render: () => (
    <StoryProviders>
      <DismissFailed failure={refusal} />
    </StoryProviders>
  ),
};

export const TaskAddedStillListed: Story = {
  render: () => (
    <StoryProviders>
      <DismissFailed failure={refusal} taskAdded />
    </StoryProviders>
  ),
};

export const NotNowRefused: Story = {
  render: () => {
    installFetchStub({
      "POST /companies/o-1/suggestions/dismiss": permissionDenied,
    });
    return (
      <StoryProviders>
        <NotNow />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the failure line is drawn only after a refused press
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: en["record.setAside.verb"] }),
    );
    await expect(await canvas.findByRole("alert")).toHaveTextContent(
      failureLine,
    );
  },
};
