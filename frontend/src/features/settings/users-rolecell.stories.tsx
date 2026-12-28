// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useMutation } from "@tanstack/react-query";
import { useEffect } from "react";
import { expect, userEvent, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import { SEEDED_ASSIGNABLE_ROLES } from "../../testing/roles.testkit";
import { StoryProviders } from "../../testing/story-utils";
import { memberMutationKey } from "./users-members";
import { MemberRole, type RoleRefusal } from "./users-rolecell";

// The member row's role alone. Plain words at rest, a dialog only on press,
// and a refusal that says its reason under the role.

const FIELD_SALES = {
  key: "custom_field_sales",
  name: "Field sales DACH",
  is_system: false,
};
const ROLES = [...SEEDED_ASSIGNABLE_ROLES, FIELD_SALES];

function member(roles: string[]): components["schemas"]["User"] {
  return {
    id: "u-1",
    email: "dana@brandt.example",
    display_name: "Dana Kessler",
    timezone: "",
    status: "active",
    is_agent: false,
    roles,
  };
}

function cell(roles: string[], refusal: RoleRefusal | null = null) {
  return () => (
    <StoryProviders>
      <MemberRole member={member(roles)} roles={ROLES} refusal={refusal} />
    </StoryProviders>
  );
}

// The pill opens the role dialog; its chooser lists the options.
async function openChooser(canvasElement: HTMLElement) {
  const user = userEvent.setup();
  const roleOf = /Dana Kessler’s role/;
  await user.click(
    await within(canvasElement).findByRole("button", { name: roleOf }),
  );
  const body = within(canvasElement.ownerDocument.body);
  const dialog = await body.findByRole("dialog", { name: roleOf });
  await user.click(within(dialog).getByRole("combobox", { name: roleOf }));
  return body;
}

const meta = {
  title: "Settings/People/Members/Role picker",
  component: MemberRole,
  args: { member: member(["rep"]), roles: ROLES, refusal: null },
} satisfies Meta<typeof MemberRole>;
export default meta;
type Story = StoryObj<typeof meta>;

export const SeededRole: Story = {
  render: cell(["rep"]),
  play: async ({ canvasElement }) => {
    // state: the list opens only after the pill and chooser are pressed.
    const body = await openChooser(canvasElement);
    await body.findByRole("option", { name: "User" });
  },
};

export const CustomRole: Story = { render: cell([FIELD_SALES.key]) };

// At rest the names, and a line saying a pick replaces them. Open, the held set
// comes first.
export const SeveralRoles: Story = {
  render: cell(["manager", FIELD_SALES.key]),
};

export const SeveralRolesChooser: Story = {
  render: cell(["manager", FIELD_SALES.key]),
  play: async ({ canvasElement }) => {
    // state: the list opens only after the pill and chooser are pressed.
    const body = await openChooser(canvasElement);
    await body.findByRole("option", { name: "Team lead, Field sales DACH" });
  },
};

export const SeveralRolesPhone: Story = {
  ...SeveralRolesChooser,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const NoRole: Story = { render: cell([]) };

function EditInFlight() {
  const { mutate } = useMutation({
    mutationKey: memberMutationKey("u-1", "edit"),
    mutationFn: () => new Promise<never>(() => {}),
  });
  useEffect(() => mutate(), [mutate]);
  return null;
}

// Another verb on the member saves: the role keeps its box, without the button.
export const PausedByAnotherVerb: Story = {
  render: () => (
    <StoryProviders>
      <EditInFlight />
      <MemberRole member={member(["rep"])} roles={ROLES} refusal={null} />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: the pause starts only once the other verb is in flight.
    const canvas = within(canvasElement);
    await waitFor(() =>
      expect(canvas.queryByRole("button")).not.toBeInTheDocument(),
    );
    await expect(canvas.getByText("User")).toBeVisible();
  },
};

// The last admin: plain words, and the reason under them on every screen.
export const RefusedWithReason: Story = {
  render: cell(["admin"], {
    reason: "This is the only admin. Assign another admin first.",
  }),
};

export const RefusedWithReasonPhone: Story = {
  ...RefusedWithReason,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
