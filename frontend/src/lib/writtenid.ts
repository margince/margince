// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** The record a cached mutation writes: its variables, or their `id`. */
export function writtenId(variables: unknown): string | undefined {
  if (typeof variables === "string") return variables;
  if (
    typeof variables === "object" &&
    variables !== null &&
    "id" in variables &&
    typeof variables.id === "string"
  )
    return variables.id;
  return undefined;
}
