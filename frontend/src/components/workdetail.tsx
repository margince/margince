// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Disclosure } from "../design-system/disclosure";
import { Heading } from "../design-system/heading";
import { useT } from "../i18n";
import "./workdetail.css";

// The parts of a piece of work beside its list, in the one order every kind of
// work keeps: head, why now, verbs, facts, then one fold with the reasons.

/** The company in a small line, the record's name, and its figure at the end. */
export function WorkDetailHead({
  above,
  title,
  titleId,
  mark,
}: Readonly<{
  above?: ReactNode;
  title: ReactNode;
  titleId?: string;
  /** The deal's amount or the lead's score. */
  mark?: ReactNode;
}>) {
  return (
    <div className="work-detail-head">
      <div className="work-detail-name">
        {above && <div className="work-detail-above t-caption">{above}</div>}
        <Heading size="large" as="h2" id={titleId} tabIndex={-1}>
          {title}
        </Heading>
      </div>
      {mark}
    </div>
  );
}

export type WorkDue = Readonly<{ text: string; late: boolean }>;

/** Why now: the deadline over the words that say what to do. */
export function WorkDetailDue({ due }: Readonly<{ due: WorkDue }>) {
  return (
    <span
      className="work-detail-due t-caption t-num"
      data-late={due.late || undefined}
    >
      {due.text}
    </span>
  );
}

/** The verbs side by side. They wrap where the pane is narrow. */
export function WorkDetailVerbs({
  children,
}: Readonly<{ children: ReactNode }>) {
  return <div className="work-detail-verbs">{children}</div>;
}

/** The facts under a rule. */
export function WorkDetailFacts({
  children,
}: Readonly<{ children: ReactNode }>) {
  return <div className="work-detail-facts">{children}</div>;
}

/** The pane's one fold: why the work is listed and what that rests on, unless it says otherwise. */
export function WorkDetailFold({
  summary,
  open,
  onToggle,
  children,
}: Readonly<{
  summary?: string;
  /** With `onToggle`, for what is read only once the fold opens. */
  open?: boolean;
  onToggle?: (open: boolean) => void;
  children: ReactNode;
}>) {
  const t = useT();
  return (
    <Disclosure
      className="work-detail-fold"
      summary={summary ?? t("home.pane.why")}
      open={open}
      onToggle={onToggle}
    >
      {children}
    </Disclosure>
  );
}
