// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/**
 * Splits `costs` into `count` slices, heaviest first, each onto the slice
 * with the least cost so far. Ties fall to the name and the lower slice, so
 * every process given the same names computes the same split.
 */
export function partition(
  costs: ReadonlyMap<string, number>,
  count: number,
): string[][] {
  if (!Number.isInteger(count) || count < 1) {
    throw new Error(
      `partition: slice count must be a positive integer, got ${count}`,
    );
  }
  const slices = Array.from(
    { length: count },
    (): { load: number; names: string[] } => ({ load: 0, names: [] }),
  );
  const heaviestFirst = [...costs].sort(
    ([nameA, costA], [nameB, costB]) =>
      costB - costA || (nameA < nameB ? -1 : nameA > nameB ? 1 : 0),
  );
  for (const [name, cost] of heaviestFirst) {
    const lightest = slices.reduce((best, slice) =>
      slice.load < best.load ? slice : best,
    );
    lightest.load += cost;
    lightest.names.push(name);
  }
  return slices.map((slice) => slice.names);
}
