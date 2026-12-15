// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, waitFor, within } from "storybook/test";
import { Field, Textarea } from "./atoms";

const meta: Meta<typeof Textarea> = {
  title: "Components/Forms and input/Textarea",
  component: Textarea,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof Textarea>;

const LONG_NOTE = Array.from(
  { length: 40 },
  (_, at) => `Line ${at + 1} of the call notes`,
).join("\n");

// The box a field of `lines` full lines takes: its lines, its insets, its edge.
function linesTall(field: HTMLElement, lines: number): number {
  const style = getComputedStyle(field);
  const px = (value: string) => Number.parseFloat(value);
  return (
    lines * px(style.lineHeight) +
    px(style.paddingTop) +
    px(style.paddingBottom) +
    px(style.borderTopWidth) +
    px(style.borderBottomWidth)
  );
}

export const States: Story = {
  render: () => (
    <div className="form-stack" style={{ maxWidth: "22rem" }}>
      <Field label="Note">
        {(control) => <Textarea {...control} placeholder="What was agreed?" />}
      </Field>
      <Field label="Call summary" hint="Only the deal's followers see this.">
        {(control) => (
          <Textarea
            {...control}
            defaultValue={
              "Renewal terms agreed on the call: 36 months, payment 30 days net.\nLegal review pending."
            }
          />
        )}
      </Field>
      <Field label="Long notes">
        {(control) => <Textarea {...control} defaultValue={LONG_NOTE} />}
      </Field>
      <Field label="Imported note">
        {(control) => (
          <Textarea
            {...control}
            defaultValue="Captured from the old CRM."
            disabled
          />
        )}
      </Field>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, an empty note is three lines tall and a long one stops at fifteen
    const canvas = within(canvasElement);
    const empty = canvas.getByLabelText("Note");
    const long = canvas.getByLabelText("Long notes");
    await waitFor(() => {
      expect(empty.offsetHeight).toBeCloseTo(linesTall(empty, 3), 0);
      expect(long.offsetHeight).toBeCloseTo(linesTall(long, 15), 0);
      expect(long.scrollHeight).toBeGreaterThan(long.clientHeight);
    });
  },
};
