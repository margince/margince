// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { Button } from "./atoms";
import { RowLine, RowLineSlot } from "./timelinerowline";

// A row's question to the reader on its own line under the row's words, where
// the row's hover verbs cannot hide it.

function InARow() {
  const [line, setLine] = useState<HTMLElement | null>(null);
  return (
    <ol className="tl">
      <li className="tl-row">
        <div className="tl-body">
          <span className="tl-title">Site walkthrough with Anna Weber</span>
          <div className="tl-line" ref={setLine} />
          <span className="tl-actions">
            <RowLineSlot.Provider value={line}>
              <RowLine>
                <Button variant="ghost">How did it go?</Button>
              </RowLine>
            </RowLineSlot.Provider>
          </span>
        </div>
      </li>
    </ol>
  );
}

const meta = {
  title: "Components/Text and data display/Timeline row line",
  component: RowLine,
  parameters: { layout: "padded" },
} satisfies Meta<typeof RowLine>;
export default meta;
type Story = StoryObj<typeof meta>;

export const UnderARow: Story = {
  args: { children: null },
  render: () => <InARow />,
};

// Outside a row there is no line to draw into, so it stands where it is mounted.
export const OutsideARow: Story = {
  args: { children: <Button variant="ghost">How did it go?</Button> },
};
