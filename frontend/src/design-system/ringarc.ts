// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** The reading ring's geometry, in the units of its 120 × 120 viewBox. */
const RING = { size: 120, radius: 52, stroke: 9 } as const;

export const RING_CIRCUMFERENCE = 2 * Math.PI * RING.radius;

/** The dash that draws `fraction` of a ring of `radius` from twelve o'clock;
 *  a fraction outside 0 to 1 is held to the ring. */
export function fillDash(
  fraction: number,
  radius: number = RING.radius,
): string {
  const circumference = 2 * Math.PI * radius;
  const held = Math.min(Math.max(fraction, 0), 1);
  return `${round(held * circumference)} ${round(circumference)}`;
}

function round(length: number): number {
  return Math.round(length * 100) / 100;
}
