// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId } from "react";
import { Disclosure } from "../design-system/disclosure";
import { FactLine } from "../design-system/factline";
import { Heading } from "../design-system/heading";
import { openingCase } from "../format/collate";
import { formatMoneyWhole } from "../format/format";
import { useLocale, useT } from "../i18n";
import "./workdetail.css";

// The parts of a piece of work beside its list. Every kind of work keeps one
// order: head, why now, verbs, facts, then one fold with the reasons.

/** The company in a small line, the record's name, and its figure at the end. */
export function WorkDetailHead({
  above,
  title,
  titleId,
  mark,
  due,
  said = false,
}: Readonly<{
  above?: ReactNode;
  title: ReactNode;
  titleId?: string;
  /** The deal's amount or the lead's score. */
  mark?: ReactNode;
  /** The deadline at the end of the small line, on Home's paper. */
  due?: WorkDue;
  /** The title is a sentence, so it takes the lead sentence's type. */
  said?: boolean;
}>) {
  const line = above && (
    <div className="work-detail-above t-caption">{above}</div>
  );
  return (
    <div className="work-detail-head" data-due={due ? "" : undefined}>
      {due && (
        <div className="work-detail-topline">
          {line}
          <WorkDetailDue due={due} />
        </div>
      )}
      <div className="work-detail-name" data-said={said ? "" : undefined}>
        {!due && line}
        <Heading size="large" as="h2" id={titleId} tabIndex={-1}>
          {title}
        </Heading>
      </div>
      {mark}
    </div>
  );
}

/** A deal's amount at the end of its head, or nothing without one. */
export function DealAmountMark({
  amount,
}: Readonly<{
  amount?: Readonly<{ amount_minor?: number | null; currency?: string | null }>;
}>) {
  const { locale } = useLocale();
  const { amount_minor: minor, currency } = amount ?? {};
  if (minor == null || !currency) return null;
  return (
    <span className="work-detail-amount t-num">
      {formatMoneyWhole(minor, currency, locale)}
    </span>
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

/** Why now as one line of facts: what happened, for how long, and what else counts. */
export function WorkDetailNow({
  facts,
  late,
}: Readonly<{ facts: readonly string[]; late: boolean }>) {
  const { locale } = useLocale();
  const [first, ...rest] = facts;
  if (!first) return null;
  // A reason is written for the middle of a line, and any fact can open this one.
  return (
    <div
      className="work-detail-due t-caption"
      data-testid="why-now"
      data-late={late || undefined}
    >
      <FactLine facts={[openingCase(first, locale), ...rest]} />
    </div>
  );
}

/** The verbs side by side. They wrap where the pane is narrow. */
export function WorkDetailVerbs({
  children,
}: Readonly<{ children: ReactNode }>) {
  return <div className="work-detail-verbs">{children}</div>;
}

/** Why the work is listed, in sight under its own heading. */
export function WorkDetailWhy({ children }: Readonly<{ children: ReactNode }>) {
  const t = useT();
  const headingId = useId();
  return (
    <section className="work-detail-why" aria-labelledby={headingId}>
      <Heading size="medium" as="h3" id={headingId}>
        {t("home.pane.why")}
      </Heading>
      {children}
    </section>
  );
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
