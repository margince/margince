// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { HomeMark } from "../lib/homedealrow";
import "./statedot.css";

/** The dot before a work item's state word, coloured by Home's state rules. */
export function StateDot({ mark }: Readonly<{ mark: HomeMark }>) {
  return <i className="state-dot" data-mark={mark} aria-hidden="true" />;
}
