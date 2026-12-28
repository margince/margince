// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { ListOption } from "./listoption";
import "./suggestlist.css";

/**
 * The option row of a listbox a text box drives: plain, selected and disabled.
 * It has no face of its own, so these wear the suggestion row's classes.
 */
const meta = {
  title: "Components/Forms and input/List option",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

const STAGES = [
  { id: "qualified", name: "Qualified", disabled: false },
  { id: "proposal", name: "Proposal", disabled: false },
  { id: "won", name: "Won", disabled: true },
];

function Rows() {
  const [selected, setSelected] = useState("proposal");
  return (
    <div role="listbox" aria-label="Stage" style={{ maxWidth: "20rem" }}>
      {STAGES.map((stage) => (
        <ListOption
          key={stage.id}
          id={`stage-option-${stage.id}`}
          selected={stage.id === selected}
          disabled={stage.disabled}
          className={
            stage.disabled ? "suggest-option is-disabled" : "suggest-option"
          }
          onPick={() => setSelected(stage.id)}
        >
          {stage.name}
        </ListOption>
      ))}
    </div>
  );
}

export const Default: Story = { render: () => <Rows /> };

export const Dark: Story = { ...Default, globals: { theme: "dark" } };
