// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { functionCall } from "./css-rules";

/** A compound with every `:name(…)` call of the given names taken out. */
export function withoutCalls(
  compound: string,
  names: readonly string[],
): string {
  let out = "";
  for (let at = 0; at < compound.length; ) {
    const call =
      compound[at] === ":" ? functionCall(compound.slice(at + 1)) : undefined;
    if (call && names.includes(call.name.toLowerCase())) {
      at += 1 + call.end;
    } else {
      out += compound[at];
      at += 1;
    }
  }
  return out;
}
