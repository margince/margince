// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";
import { EmptyState } from "./atoms";
import { Panel, type PanelTone } from "./panel";
import "./overviewcard.css";

/**
 * One card under a record's Focus card: a title with one link at its
 * end, then rows parted by hairlines. No band under the title, no count and
 * no chevron. The link names the tab that holds the whole list. It is a
 * `Panel` with a flat head. `empty` stands in for the rows when there are
 * none, with `emptyAction` as its verb. With `glyph`, the card's subject, it
 * is `EmptyState`'s one line. A card holding only that line folds to the
 * height of its title and sentence. `foot` is one closing line about the
 * whole card, in warning ink with `footTone="warn"`.
 */
export function OverviewCard({
  title,
  action,
  glyph,
  empty,
  emptyAction,
  foot,
  footTone,
  children,
  className,
  tone,
}: Readonly<{
  title: ReactNode;
  action?: ReactNode;
  glyph?: LucideIcon;
  empty?: ReactNode;
  emptyAction?: ReactNode;
  foot?: ReactNode;
  footTone?: "warn";
  children?: ReactNode;
  className?: string;
  /** The panel's tone, for a card whose finding is the news. */
  tone?: PanelTone;
}>) {
  const hasBody =
    children !== undefined && children !== null && children !== false;
  // A card with nothing to say draws no body, so no padding is left under
  // its head.
  let body: ReactNode = null;
  if (hasBody) {
    body = children;
  } else if (glyph && empty) {
    body = (
      <EmptyState glyph={glyph} action={emptyAction}>
        {empty}
      </EmptyState>
    );
  } else if (empty || emptyAction) {
    body = (
      <div className="overviewcard-empty">
        {empty && <p className="overviewcard-empty-words">{empty}</p>}
        {emptyAction}
      </div>
    );
  }
  return (
    <Panel
      flatHead
      title={title}
      titleAction={action}
      className={className}
      tone={tone}
    >
      {(body || foot) && (
        <div className="overviewcard-body">
          {body}
          {/* A div, because a caller's foot may be a paragraph of its own. */}
          {foot && (
            <div
              className={
                footTone === "warn"
                  ? "overviewcard-foot overviewcard-foot-warn"
                  : "overviewcard-foot"
              }
            >
              {foot}
            </div>
          )}
        </div>
      )}
    </Panel>
  );
}

/** The rows of an `OverviewCard`, as one list. */
export function OverviewList({ children }: Readonly<{ children: ReactNode }>) {
  return <ul className="overviewlist">{children}</ul>;
}

/**
 * One row: an optional `lead` (a tick box), the `title` over its `sub`, and
 * a `right` slot for a `Badge` or a short value, or a pill beside one verb.
 * `figure` draws the value in ink with tabular digits, for an amount;
 * otherwise it is quiet. `voiced` is for a title that is a `Voice`: the row
 * then keeps a bubble's distances to its second line and to the rules.
 */
export function OverviewRow({
  id,
  lead,
  title,
  sub,
  right,
  figure,
  voiced,
}: Readonly<{
  // The row's address, for a reading elsewhere on the page that leads to it.
  // An addressed row takes focus when it is led to.
  id?: string;
  lead?: ReactNode;
  title: ReactNode;
  sub?: ReactNode;
  right?: ReactNode;
  figure?: boolean;
  voiced?: boolean;
}>) {
  return (
    <li
      className="overviewrow"
      id={id}
      tabIndex={id ? -1 : undefined}
      data-voiced={voiced || undefined}
    >
      {lead && <span className="overviewrow-lead">{lead}</span>}
      <span className="overviewrow-body">
        <span className="overviewrow-title">{title}</span>
        {sub && <span className="overviewrow-sub">{sub}</span>}
      </span>
      {right && (
        <span
          className={
            figure
              ? "overviewrow-right overviewrow-figure"
              : "overviewrow-right"
          }
        >
          {right}
        </span>
      )}
    </li>
  );
}

/** A card whose body is one paragraph (what the deal is, what they asked). */
export function OverviewText({ children }: Readonly<{ children: ReactNode }>) {
  return <p className="overviewtext">{children}</p>;
}
