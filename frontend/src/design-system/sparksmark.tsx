// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/// <reference types="vite-plugin-svgr/client" />

// The mark beside words the connected AI wrote or worked over, drawn for 10px.
// voice.css masks the same file, so an inline voice's mark is text that cannot
// wrap away from its first word.
import SparksSvg from "./sparks.svg?react";

export function SparksMark({
  size = 10,
  className,
}: Readonly<{ size?: number; className?: string }>) {
  return (
    <SparksSvg
      width={size}
      height={size}
      fill="currentColor"
      className={className}
      aria-hidden="true"
      role="presentation"
    />
  );
}
