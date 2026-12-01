// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ManualCompanySetup } from "./company-context";

// The floor below the `onboarding` rollout stage never asks for the rollout's
// capabilities, so these stories route no capability read.
const meta: Meta = {
  title: "Onboarding/Manual company setup",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

function ManualSetup() {
  return (
    <StoryProviders>
      <ManualCompanySetup />
    </StoryProviders>
  );
}

export const ManualSetupDefault: Story = {
  render: () => <ManualSetup />,
};

// The reviewer fills the semantic minimum and submits, but the workspace
// PUT fails server-side (a duplicate domain, a validation the client can't
// see), the one branch that shows the form's own error paragraph rather
// than a disabled button.
export const ManualSetupSaveFailed: Story = {
  render: () => {
    installFetchStub({
      "PUT /company": () =>
        jsonResponse(
          { title: "A workspace already exists for this domain." },
          409,
        ),
    });
    return <ManualSetup />;
  },
  play: async ({ canvasElement }) => {
    // state: the refusal comes back from pressing Create, which no prop does
    const canvas = within(canvasElement);
    await userEvent.type(
      canvas.getByRole("textbox", {
        name: englishCopy["ob.field.display_name"],
      }),
      "Havbris AS",
    );
    await userEvent.type(
      canvas.getByRole("textbox", {
        name: englishCopy["ob.field.offer_summary"],
      }),
      "Coastal ferry maintenance contracts.",
    );
    await userEvent.type(
      canvas.getByRole("textbox", { name: englishCopy["ob.field.icp"] }),
      "Municipal ferry operators.",
    );
    await userEvent.click(
      canvas.getByRole("button", { name: /Create company context/ }),
    );
    await canvas.findByText(/already exists for this domain/);
  },
};
