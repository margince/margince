// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Drawn here and not in an SVG file: `Button` reaches this module, and the
// Playwright suite loads what a button is built from in plain Node.
const SPARKS =
  "m31.117 10.817-5 10.8-.8 1.4-.8 1.5-1.5.8-1.4.8-10.8 5-10.8 5 .3 4.2.3 4.2 11.4 5.2 11.3 5.2 1 1 1 1 5.2 11.3 5.2 11.4h8.8l5.2-11.5 5.2-11.5 12.6-6.2 12.6-6.2v-8.2l-12.6-6.2-12.6-6.2-5.2-11.5-5.2-11.5-4.2-.3-4.2-.3zM81.517 71.317l-2.9 7.3-7.3 2.9-7.2 2.8v7.6l7.2 2.8 7.3 2.9 2.9 7.3 2.8 7.2h7.6l2.8-7.2 2.9-7.2 7.3-2.9 7.2-2.9v-7.6l-7.2-2.9-7.3-2.9-2.9-7.2-2.8-7.2h-7.6z";

type SparksProps = Readonly<{
  size?: number;
  className?: string;
  /** Names the mark where no words beside it say who wrote them. */
  label?: string;
}>;

const EDGE_TO_EDGE = "0 0 112.117 112.117";
// The same drawing on a box a third larger: 12px of mark in a 16px slot.
const IN_A_SLOT = "-18.686 -18.686 149.489 149.489";

function drawn(
  viewBox: string,
  size: number,
  { className, label }: SparksProps,
) {
  return (
    <svg
      viewBox={viewBox}
      width={size}
      height={size}
      fill="currentColor"
      className={className ? `sparks-mark ${className}` : "sparks-mark"}
      aria-hidden={label === undefined ? "true" : undefined}
      aria-label={label}
      role={label === undefined ? "presentation" : "img"}
    >
      <path d={SPARKS} />
    </svg>
  );
}

/** The mark of the connected AI, drawn to the edge of its box. A button and
 *  the `Voice` set its size. */
export function SparksMark({ size = 10, ...rest }: SparksProps) {
  return drawn(EDGE_TO_EDGE, size, rest);
}

/** The same mark for a slot a line icon also fills. It keeps the slot's box, so
 *  rows stay aligned, and weighs what its neighbours do. */
export function SparksGlyph({ size = 16, ...rest }: SparksProps) {
  return drawn(IN_A_SLOT, size, rest);
}
