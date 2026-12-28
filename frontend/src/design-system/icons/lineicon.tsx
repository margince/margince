// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ComponentProps, FunctionComponent } from "react";

/** One line of a drawing, or a group of lines that move as one. */
export type IconPart = Readonly<{
  d?: string;
  parts?: readonly IconPart[];
  /** The class motion.gen.css moves it by. */
  move?: string;
  /** Its length counts as 1, so a stroke can be drawn by share. */
  measured?: true;
}>;

export type LineIconProps = Omit<ComponentProps<"svg">, "children"> &
  Readonly<{ size?: number | string }>;

/** An icon of this folder, or one that takes the same props. */
export type LineIcon = FunctionComponent<LineIconProps>;

const namesIt = (prop: string) =>
  prop.startsWith("aria-") || prop === "role" || prop === "title";

function draw(parts: readonly IconPart[]) {
  // A drawing never changes, so a part's place is its identity.
  return parts.map((part, at) =>
    part.parts ? (
      // biome-ignore lint/suspicious/noArrayIndexKey: a fixed list
      <g key={at} className={part.move}>
        {draw(part.parts)}
      </g>
    ) : (
      <path
        // biome-ignore lint/suspicious/noArrayIndexKey: a fixed list
        key={at}
        className={part.move}
        pathLength={part.measured && 1}
        d={part.d}
      />
    ),
  );
}

/**
 * The component of one drawing. `data-icon` holds the file's name, for a test
 * or a style that looks for one icon.
 */
export function lineIcon(
  name: string,
  parts: readonly IconPart[],
): FunctionComponent<LineIconProps> {
  const drawing = draw(parts);
  // biome-ignore lint/correctness/noComponentHookFactories: made once per file, never in a render
  function Icon({ size = 24, className, ...props }: LineIconProps) {
    return (
      // biome-ignore lint/a11y/noSvgWithoutTitle: hidden, or named by the caller's props
      <svg
        xmlns="http://www.w3.org/2000/svg"
        width={size}
        height={size}
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth={2}
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-hidden={Object.keys(props).some(namesIt) ? undefined : "true"}
        {...props}
        data-icon={name}
        className={className ? `line-icon ${className}` : "line-icon"}
      >
        {drawing}
      </svg>
    );
  }
  Icon.displayName = `LineIcon(${name})`;
  return Icon;
}
