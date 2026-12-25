// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { LineIcon } from "../../design-system/icons";

/** One quiet caption with its glyph: a note on the row, never louder than the subject. */
export function RowNote({
  icon: Icon,
  tone,
  children,
}: Readonly<{
  icon: LineIcon;
  tone?: "warning";
  children: ReactNode;
}>) {
  // A div, not a p: a note can hold a popover's panel.
  return (
    <div className="scheduledsends-note t-caption" data-tone={tone}>
      <Icon aria-hidden="true" />
      <span>{children}</span>
    </div>
  );
}

/** A verb's word on screen and its name with the row's subject for a screen reader. */
export function Named({
  word,
  name,
}: Readonly<{ word: string; name: string }>) {
  return (
    <>
      <span aria-hidden>{word}</span>
      <span className="sr-only">{name}</span>
    </>
  );
}
