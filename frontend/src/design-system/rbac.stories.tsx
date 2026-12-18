// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { CSSProperties } from "react";
import { LocaleProvider } from "../i18n";
import { FieldGuard, RoleBadge } from "./rbac";

const meta: Meta<typeof RoleBadge> = {
  title: "Components/Labels/Role badge and field guard",
  component: RoleBadge,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof RoleBadge>;

const ROW: CSSProperties = {
  display: "flex",
  flexWrap: "wrap",
  gap: "var(--space-2)",
  alignItems: "center",
};

/**
 * The six seeded system roles. Each is a translated name, so this is the row a
 * reader compares when they are deciding which of two contacts can do a thing.
 */
export const SeededRoles: Story = {
  render: () => (
    <span style={ROW}>
      {["admin", "management", "manager", "rep", "read_only", "ops"].map(
        (role) => (
          <RoleBadge key={role} roleKey={role} />
        ),
      )}
    </span>
  ),
};

/**
 * A workspace-defined role outside the seeded set shows the name its admin gave
 * it, which `/me` sends as `role_names`. With no name it renders as its RAW KEY
 * rather than an invented label: a prettified guess would read as a name
 * somebody chose.
 */
export const WorkspaceDefinedRole: Story = {
  render: () => (
    <span style={ROW}>
      <RoleBadge roleKey="admin" />
      <RoleBadge roleKey="custom_sales_assistant" name="Sales assistant" />
      <RoleBadge roleKey="regional_lead" />
    </span>
  ),
};

/**
 * `FieldGuard` tells "withheld" from "absent", which a blank space cannot. A
 * missing node reads as no data, and the reader then blames the record instead
 * of their own permissions. The masked arm draws `WithheldMark`, the eye of a
 * withheld list cell, which a screen reader hears as "Hidden for your role".
 */
export const VisibleAndMasked: Story = {
  render: () => (
    <span style={ROW}>
      <FieldGuard mode="visible">+49 30 901820</FieldGuard>
      <FieldGuard mode="masked" />
    </span>
  ),
};
