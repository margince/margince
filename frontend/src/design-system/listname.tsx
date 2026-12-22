// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Avatar } from "./avatar";
import type { AvatarKind } from "./avatarfallback";

/**
 * A record's name in its list's identity cell: the chip of its kind, then the
 * name. `children` are marks after it, which keep their width while it is cut.
 * The chip is not hidden: the name a link reads starts with what it prints (WCAG 2.5.3).
 */
export function ListName({
  kind,
  identity,
  name,
  unnamed,
  logo,
  caption,
  children,
}: Readonly<{
  kind: AvatarKind;
  /** The record's own id, so its chip wears one tone on every surface. */
  identity: string;
  name: string;
  /** The words drawn for a record with no `name`; the chip then draws no letters. */
  unnamed?: string;
  logo?: string | null;
  /** A fact read with the name, such as a contact's title, cut short with it. */
  caption?: ReactNode;
  children?: ReactNode;
}>) {
  const words = name || unnamed;
  const shown = <strong title={words}>{words}</strong>;
  return (
    <span className="avatar-row">
      <Avatar identity={identity} kind={kind} name={name} src={logo} />
      {caption ? (
        <span>
          {shown}
          <span className="t-caption"> · {caption}</span>
        </span>
      ) : (
        shown
      )}
      {children}
    </span>
  );
}
