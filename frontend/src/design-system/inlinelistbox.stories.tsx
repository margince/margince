// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { useT } from "../i18n";
import { SearchField } from "./atoms";
import { ResultStatus, useInlineListbox } from "./inlinelistbox";
import { SuggestOption } from "./suggestlist";

/**
 * A search box over a listbox drawn under it, the thinnest host of
 * `useInlineListbox` and `ResultStatus`. A real surface reaches for
 * `ListPopover` or `RecordPicker`.
 */
const meta = {
  title: "Components/Forms and input/Inline listbox",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

const COLLEAGUES = [
  { id: "u-1", name: "Anna Weber", disabled: false },
  { id: "u-2", name: "Otto Fischer", disabled: true },
  { id: "u-3", name: "Lena Brandt", disabled: false },
  { id: "u-4", name: "Jonas Keller", disabled: false },
];

function Host({ initialTerm = "" }: Readonly<{ initialTerm?: string }>) {
  const t = useT();
  const [term, setTerm] = useState(initialTerm);
  const [picked, setPicked] = useState<string | null>(null);
  const rows = COLLEAGUES.filter((row) =>
    row.name.toLowerCase().includes(term.trim().toLowerCase()),
  );
  const listbox = useInlineListbox({
    rows,
    onPick: (row) => setPicked(row.name),
  });
  return (
    <div style={{ display: "grid", gap: "var(--space-2)", maxWidth: "20rem" }}>
      <SearchField
        {...listbox.fieldAria}
        type="search"
        aria-label="Search colleagues"
        placeholder="Search colleagues"
        value={term}
        onChange={(event) => {
          setTerm(event.target.value);
          listbox.setActive(-1);
        }}
        onKeyDown={listbox.onKeyDown}
      />
      <ResultStatus
        status={rows.length === 0 ? t("picker.noMatch") : null}
        count={rows.length}
      />
      <div role="listbox" id={listbox.listboxId} aria-label="Colleagues">
        {rows.map((row, index) => (
          <SuggestOption
            key={row.id}
            id={listbox.optionDomId(index)}
            active={index === listbox.active}
            selected={row.name === picked}
            disabled={row.disabled}
            onPick={() => setPicked(row.name)}
            onHover={() => listbox.setActive(index)}
          >
            {row.name}
          </SuggestOption>
        ))}
      </div>
      {picked && <p>Picked: {picked}</p>}
    </div>
  );
}

export const KeyboardPicked: Story = {
  render: () => <Host />,
  play: async ({ canvasElement }) => {
    // browser: keys, ArrowDown passes a disabled row and Enter picks the active one
    const canvas = within(canvasElement);
    const field = canvas.getByRole("combobox");
    await userEvent.click(field);
    await userEvent.keyboard("{ArrowDown}{ArrowDown}");
    await waitFor(() =>
      expect(field).toHaveAttribute(
        "aria-activedescendant",
        canvas.getByRole("option", { name: "Lena Brandt" }).id,
      ),
    );
    await userEvent.keyboard("{Enter}");
    await canvas.findByText("Picked: Lena Brandt");
    await expect(field).toHaveFocus();
  },
};

export const KeyboardPickedDark: Story = {
  ...KeyboardPicked,
  globals: { theme: "dark" },
};

/** Nothing matches: the status says so in words and the box controls no list. */
export const NoMatch: Story = { render: () => <Host initialTerm="zzz" /> };
