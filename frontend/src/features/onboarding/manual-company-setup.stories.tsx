// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { takesPress } from "../../design-system/pressable";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ManualCompanySetup } from "./manual-company-setup";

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

async function fillMinimum(canvas: ReturnType<typeof within>) {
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
}

/** The first-run form, empty. */
export const ManualSetupDefault: Story = {
  render: () => <ManualSetup />,
};

/** The minimum filled in, one press from the save that opens Home. */
export const ManualSetupReady: Story = {
  ...ManualSetupDefault,
  play: async ({ canvasElement }) => {
    // state: the form fills from typing, which no prop holds
    const canvas = within(canvasElement);
    await fillMinimum(canvas);
    await waitFor(() =>
      expect(
        takesPress(
          canvas.getByRole("button", {
            name: englishCopy["settings.companyCreateWorkspace"],
          }),
        ),
      ).toBe(true),
    );
  },
};

export const ManualSetupDark: Story = {
  ...ManualSetupDefault,
  globals: { theme: "dark" },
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
    await fillMinimum(canvas);
    await userEvent.click(
      canvas.getByRole("button", { name: /Create company context/ }),
    );
    await canvas.findByText(/already exists for this domain/);
  },
};
