// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { Chapter, Chapters } from "../../design-system/chapter";
import { useT } from "../../i18n";
import { en } from "../../i18n/en";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import { NarrativeColumns, NarrativeMissing } from "./companynarrative";
import {
  profiledCompany,
  profileFields,
  profileRoutes,
} from "./companyprofilechapter.fixtures";
import { narrativeFields } from "./companyprofiletab";

const meta: Meta = {
  title: "Records/Company 360/Profile narrative",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

function Narrative({ canEdit }: Readonly<{ canEdit: boolean }>) {
  const t = useT();
  const fields = narrativeFields(profiledCompany, profileFields, t);
  return (
    <Chapters>
      <Chapter id="co-profile" title="Profile">
        <NarrativeColumns
          companyId={profiledCompany.id}
          fields={fields.filter((field) => field.value !== "")}
          canEdit={canEdit}
          onEdit={() => undefined}
        />
        <NarrativeMissing
          fields={fields.filter((field) => field.value === "")}
          lead="co.profile.notOnSite"
          canEdit={canEdit}
          onEdit={() => undefined}
        />
      </Chapter>
    </Chapters>
  );
}

function narrative(canEdit: boolean) {
  installFetchStub(profileRoutes());
  return (
    <StoryProviders>
      <Narrative canEdit={canEdit} />
    </StoryProviders>
  );
}

export const Editable: Story = { render: () => narrative(true) };
export const ReadOnly: Story = { render: () => narrative(false) };

export const LongTextOpened: Story = {
  render: () => narrative(true),
  play: async ({ canvasElement }) => {
    // browser: layout, a clamp is measured from the laid-out lines
    const more = await within(canvasElement).findByRole("button", {
      name: `${en["timeline.textMore"]}, ${en["co.profileField.offer_summary"]}`,
    });
    await userEvent.click(more);
    await waitFor(() => expect(more).toHaveAttribute("aria-expanded", "true"));
  },
};
