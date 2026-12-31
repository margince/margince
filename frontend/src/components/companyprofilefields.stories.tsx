// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { StoryProviders } from "../testing/story-utils";
import {
  CompanyFieldInput,
  type CompanyInput,
  REQUIRED_FIELDS,
} from "./companyprofilefields";

// The company profile's fields: one line for a name, a text area for a statement.

const meta: Meta = {
  title: "Onboarding/Company profile fields",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const PROFILE: CompanyInput = {
  display_name: "Havbris AS",
  website: "havbris.example",
  offer_summary: "Coastal ferry maintenance contracts.",
  icp: "Municipal ferry operators.",
};

function Fields({
  start,
  refused,
}: Readonly<{ start: CompanyInput; refused?: string }>) {
  const [form, setForm] = useState(start);
  return (
    <StoryProviders>
      <div className="form-stack">
        {(["website", ...REQUIRED_FIELDS] as const).map((field) => (
          <CompanyFieldInput
            key={field}
            field={field}
            form={form}
            faults={{
              of: (name) => (name === "display_name" ? refused : undefined),
              edited: () => undefined,
            }}
            onChange={setForm}
          />
        ))}
      </div>
    </StoryProviders>
  );
}

export const Filled: Story = { render: () => <Fields start={PROFILE} /> };

export const NameRefused: Story = {
  render: () => (
    <Fields
      start={{ ...PROFILE, display_name: "" }}
      refused="Enter the company's name."
    />
  ),
};
