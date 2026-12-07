// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { render, screen } from "@testing-library/react";
import type { SelectOption, SelectProps } from "./select";
import { Select } from "./select";

export const STAGES: readonly SelectOption[] = [
  { value: "qualify", label: "Qualify" },
  { value: "proposal", label: "Proposal" },
  { value: "won", label: "Won" },
];

export function renderSelect(props: Partial<SelectProps> = {}) {
  const changes: string[] = [];
  const merged: SelectProps = {
    "aria-label": "Stage",
    options: STAGES,
    value: "",
    onChange: (next: string) => {
      changes.push(next);
    },
    ...props,
  };
  render(<Select {...merged} />);
  return {
    changes,
    trigger: screen.getByRole("combobox", { name: "Stage" }),
  };
}
