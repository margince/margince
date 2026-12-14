// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { PendingBody } from "./atoms";
import { Heading } from "./heading";
import "./listtable.css";

/**
 * A list page while its code loads: its head with the page's name, a toolbar's
 * place and rows. The list then arrives into the shape it will have, not out of
 * a blank card.
 */
export function ListSkeleton({
  title,
  label,
}: Readonly<{
  /** The page's name, printed where the list prints it. */
  title: string;
  /** What a screen reader hears while it waits. */
  label: string;
}>) {
  return (
    <div className="lt">
      <div className="lt-head">
        <Heading size="xlarge" className="lt-title t-display">
          {title}
        </Heading>
      </div>
      <div className="lt-tools">
        <div className="skeleton lt-skeleton-search" />
      </div>
      <div className="lt-emptyline">
        <PendingBody label={label} lines={8} />
      </div>
    </div>
  );
}
