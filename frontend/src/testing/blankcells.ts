// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { BLANK_CELL_REPORT } from "../design-system/listgrid.report";

/**
 * Fails a test case whose list drew a blank cell. ListTable names one only in
 * the browser log, which a passing run never shows.
 */
export function blankCellGate() {
  const heard: string[] = [];
  return {
    /** Takes one `console.error` call; a report is any string that names a blank. */
    hear(args: readonly unknown[]): void {
      const said = args
        .map((arg) => (typeof arg === "string" ? arg : ""))
        .join(" ");
      if (said.includes(BLANK_CELL_REPORT)) {
        heard.push(said);
      }
    },
    /** Throws every report heard since the last call, and forgets them. */
    settle(): void {
      const drawn = heard.splice(0);
      if (drawn.length > 0) {
        throw new Error(drawn.join("\n"));
      }
    },
  };
}
