// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { InternalMailHistoryScope } from "./internalmailhistoryscope";

const meta = {
  title: "Settings/Data/Mail capture/History scope",
  component: InternalMailHistoryScope,
} satisfies Meta<typeof InternalMailHistoryScope>;
export default meta;
type Story = StoryObj<typeof meta>;
function Editable(args: Parameters<typeof InternalMailHistoryScope>[0]) {
  const [value, setValue] = useState(args.value);
  return (
    <InternalMailHistoryScope {...args} value={value} onChange={setValue} />
  );
}
export const NotAuthorized: Story = {
  args: { value: undefined, disabled: false, onChange: () => {} },
  render: (args) => <Editable {...args} />,
};
export const Authorized: Story = {
  ...NotAuthorized,
  args: { ...NotAuthorized.args, value: "2026-01-01" },
};
export const ReadOnly: Story = {
  ...Authorized,
  args: { ...Authorized.args, disabled: true },
};
export const AuthorizedDark: Story = {
  ...Authorized,
  globals: { theme: "dark" },
};
