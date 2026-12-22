import type { Meta, StoryObj } from "@storybook/react-vite";
import { KeyCaps } from "./keycaps";

// The caps of one shortcut: keys pressed together stand side by side, keys
// pressed one after another carry the caller's word between them.

const meta: Meta<typeof KeyCaps> = {
  title: "Components/Text and data display/Key caps",
  component: KeyCaps,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof KeyCaps>;

export const Chord: Story = {
  render: () => <KeyCaps caps={["Ctrl", "K"]} sequence={false} then="then" />,
};

export const Sequence: Story = {
  render: () => <KeyCaps caps={["G", "H"]} sequence then="then" />,
};
