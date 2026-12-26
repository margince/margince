// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, within } from "storybook/test";
import { Badge, TextInput } from "./atoms";
import { DataTable } from "./datatable";
import { ErrorLine } from "./errorline";
import { Panel } from "./panel";

// A generic component takes no `component` here: Storybook would have to infer
// `Row` from nothing to derive the args table.
const meta: Meta = {
  title: "Components/Text and data display/Data table row note",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

type DemoStage = Readonly<{ id: string; name: string; refusal?: string }>;
const REFUSAL =
  "Win odds must be higher than those of the stage before it, so this change was not saved. Enter more than 25%.";
const STAGES: readonly DemoStage[] = [
  { id: "d", name: "Discovery" },
  { id: "p", name: "Proposal", refusal: REFUSAL },
  { id: "n", name: "Negotiation" },
];
const FIGURES = ["Win odds", "Days allowed", "Open deals", "Won deals"];

function StageTable({
  fold,
  detail,
}: Readonly<{ fold?: boolean; detail?: boolean }>) {
  const [stages, setStages] = useState(STAGES);
  return (
    <Panel title="Stages">
      <DataTable<DemoStage>
        bleed
        fold={fold}
        label="Stages"
        rows={[...stages]}
        rowKey={(stage) => stage.id}
        rowTestId={(stage) => `stage-${stage.id}`}
        rowNote={(stage) =>
          stage.refusal && <ErrorLine>{stage.refusal}</ErrorLine>
        }
        columns={[
          { key: "name", header: "Stage", render: (stage) => stage.name },
          ...(fold
            ? [
                {
                  key: "state",
                  header: "State",
                  fold: "end" as const,
                  render: () => <Badge job="status">Open</Badge>,
                },
              ]
            : FIGURES.map((figure) => ({
                key: figure,
                header: figure,
                render: (stage: DemoStage) => (
                  <TextInput
                    aria-label={`${figure}, ${stage.name}`}
                    defaultValue="25"
                  />
                ),
              }))),
        ]}
        detail={
          detail
            ? {
                header: "Exit criteria",
                toggleLabel: (stage) => `Show exit criteria for ${stage.name}`,
                expanded: new Set(["p"]),
                onToggle: () => undefined,
                render: (stage) => (
                  <p>{`Leave ${stage.name} once the buyer agrees.`}</p>
                ),
              }
            : undefined
        }
        reorder={{
          header: "Order",
          labels: {
            handle: (stage, position, count) =>
              `Move ${stage.name}, step ${position} of ${count}`,
            moved: (stage, position, count) =>
              `${stage.name} is now step ${position} of ${count}`,
          },
          onReorder: (keys) =>
            setStages(
              keys.flatMap((key) => STAGES.filter((s) => s.id === key)),
            ),
        }}
      />
    </Panel>
  );
}

// The note starts under the row's text. Scrolled sideways, it stays in the box.
export const RowNote: Story = {
  render: () => (
    <div style={{ maxInlineSize: "22rem" }}>
      <StageTable />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the note keeps inside the scroller at both ends of the scroll
    const canvas = within(canvasElement);
    const note = await canvas.findByText(REFUSAL);
    const box = note.closest<HTMLElement>(".table-scroll");
    if (box === null) throw new Error("the table drew no scroller");
    await expect(box.scrollWidth).toBeGreaterThan(box.clientWidth);
    for (const end of [box.scrollWidth, 0]) {
      box.scrollLeft = end;
      const shown = box.getBoundingClientRect();
      const line = note.getBoundingClientRect();
      await expect(line.left).toBeGreaterThanOrEqual(shown.left);
      await expect(line.right).toBeLessThanOrEqual(shown.right);
    }
    const name = document.createRange();
    name.selectNodeContents(canvas.getByText("Proposal"));
    await expect(note.getBoundingClientRect().left).toBeCloseTo(
      name.getBoundingClientRect().left,
      0,
    );
  },
};
export const RowNoteDark: Story = {
  ...RowNote,
  globals: { theme: "dark" },
};
// The note comes before the detail its row opens.
export const RowNoteAboveADetail: Story = {
  render: () => <StageTable fold detail />,
};
export const RowNotePhone: Story = {
  ...RowNoteAboveADetail,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
