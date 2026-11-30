// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ListChip } from "../design-system/listsurface.dials";

export const TOOLBAR_CHIPS: readonly ListChip[] = [
  {
    key: "stage",
    label: "Stage",
    allLabel: "Any stage",
    options: [
      { value: "qualified", label: "Qualified" },
      { value: "proposal", label: "Proposal sent" },
    ],
  },
  {
    key: "owner",
    label: "Owner",
    allLabel: "Any owner",
    options: [{ value: "u1", label: "Lena Brandt" }],
  },
];
