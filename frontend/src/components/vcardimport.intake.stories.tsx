// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { cardPhotoFile } from "../testing/cardphoto.fixture";
import { StoryProviders } from "../testing/story-utils";
import { VCardIntake, VCardReading } from "./vcardimport.intake";

const meta: Meta<typeof VCardIntake> = {
  title: "Patterns/vCard import intake",
  component: VCardIntake,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof VCardIntake>;

function frame(children: React.ReactNode) {
  return (
    <StoryProviders>
      <div style={{ maxWidth: "35rem" }}>{children}</div>
    </StoryProviders>
  );
}

export const Idle: Story = {
  render: () => frame(<VCardIntake companyId={undefined} onPick={() => {}} />),
};

// A company's import says before the pick that a photo files under no company.
export const IdleForACompany: Story = {
  render: () => frame(<VCardIntake companyId="co-acme" onPick={() => {}} />),
};

export const IdleDark: Story = { ...Idle, globals: { theme: "dark" } };

export const ReadingAPhoto: Story = {
  render: () => frame(<VCardReading file={cardPhotoFile()} />),
};

export const ReadingAVCard: Story = {
  render: () =>
    frame(
      <VCardReading
        file={
          new File(["BEGIN:VCARD"], "messe-2026.vcf", { type: "text/vcard" })
        }
      />,
    ),
};

export const ReadingAPhotoPhone: Story = {
  ...ReadingAPhoto,
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
