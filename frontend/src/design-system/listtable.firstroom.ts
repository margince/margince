// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

type GrowsFirst = Readonly<{ key: string; min: number; first: number }>;

/**
 * Splits the room past every other column's minimum among the columns that
 * grow first. Each keeps its minimum and takes an even part of the rest, up to
 * its `first`. Room a capped column cannot take goes to the others, so a wide
 * minimum is no reason to stop growing.
 */
export function splitFirstRoom(
  columns: readonly GrowsFirst[],
  room: number,
): Map<string, number> {
  const settled = new Map<string, number>();
  let left = columns.reduce((rest, column) => rest - column.min, room);
  let pending = columns;
  while (pending.length > 0) {
    const even = Math.max(0, left) / pending.length;
    const capped = pending.filter((column) => column.first - column.min < even);
    if (capped.length === 0) {
      for (const column of pending) {
        settled.set(column.key, column.min + even);
      }
      break;
    }
    for (const column of capped) {
      settled.set(column.key, column.first);
      left -= column.first - column.min;
    }
    pending = pending.filter((column) => !settled.has(column.key));
  }
  return settled;
}
