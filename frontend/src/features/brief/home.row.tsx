// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Lock, TriangleAlert } from "lucide-react";
import type { ReactNode } from "react";
import { AppLink } from "../../design-system/applink";
import { PanelRow } from "../../design-system/panel";
import { StateDot } from "../../design-system/statedot";
import { useT } from "../../i18n";
import type {
  HomeMark,
  HomeRowAmount,
  HomeRowNote,
} from "../../lib/homedealrow";
import "./home.css";

export type { HomeMark, HomeRowAmount, HomeRowNote };

export type HomeRowProps = Readonly<{
  mark: HomeMark;
  /** The state as a word, so it reads without colour. */
  stateLabel?: string;
  title: string;
  /** The title opens this record. */
  titleHref?: string;
  /** The title opens a detail; used by a one-line row. */
  onTitle?: () => void;
  /** The company, or the kind of work, beside the title. */
  context?: string;
  /** The sentence Margince wrote: set in the serif. */
  sentence?: string;
  source?: ReactNode;
  notes?: readonly HomeRowNote[];
  /** The labelled due time: "Mira asked: before 11:00". */
  due?: string;
  urgent?: boolean;
  amount?: HomeRowAmount;
  /** Quiet verbs in the amount column, for work that has no amount. */
  aside?: ReactNode;
  /** The one main action. Absent on a one-line row or a held row. */
  action?: ReactNode;
  /** Why the action is held, set beside the button. */
  held?: string;
  /** A one-line row: next date, no button. */
  quiet?: boolean;
  /** A string replaces the "New" word. */
  fresh?: boolean | string;
  /** A word that sits beside the state and the "New" mark, such as "Unassigned". */
  flag?: string;
  /** The row a link selected, as the morning email's does. */
  selected?: boolean;
}>;

function RowFlags({
  mark,
  stateLabel,
  fresh,
  flag,
}: Readonly<{
  mark: HomeMark;
  stateLabel?: string;
  fresh?: boolean | string;
  flag?: string;
}>) {
  const t = useT();
  if (!stateLabel && !fresh && !flag) return null;
  return (
    <span className="home-row-flags">
      {stateLabel && (
        <span className="home-row-state">
          <StateDot mark={mark} />
          {stateLabel}
        </span>
      )}
      {flag && <span className="home-row-new">{flag}</span>}
      {fresh && (
        <span className="home-row-new">
          {typeof fresh === "string" ? fresh : t("home.row.new")}
        </span>
      )}
    </span>
  );
}

function RowTitle({
  title,
  titleHref,
  onTitle,
  selected,
}: Readonly<{
  title: string;
  titleHref?: string;
  onTitle?: () => void;
  selected?: boolean;
}>) {
  const current = selected ? ({ "aria-current": "true" } as const) : {};
  if (titleHref) {
    return (
      <AppLink className="home-row-title" href={titleHref} {...current}>
        {title}
      </AppLink>
    );
  }
  if (onTitle) {
    return (
      <button
        type="button"
        className="home-row-title"
        onClick={onTitle}
        {...current}
      >
        {title}
      </button>
    );
  }
  return (
    <span className="home-row-title" {...current}>
      {title}
    </span>
  );
}

/** A line that stands for several briefs on the sheet, and the verb that prints them. */
export function HomeFoldLine({
  text,
  onShow,
}: Readonly<{ text: string; onShow: () => void }>) {
  const t = useT();
  return (
    <p className="home-fold">
      <span className="home-fold-text">{text}</span>
      <button
        type="button"
        className="quiet-link"
        aria-expanded={false}
        aria-label={t("home.fold.showNamed", { what: text })}
        onClick={onShow}
      >
        {t("home.fold.show")}
      </button>
    </p>
  );
}

/**
 * The one row of Home's three sections. It holds the contact and deal, one
 * reason, one labelled due time, one source and one action, with the amount
 * where there is one. It stands on `PanelRow`, so it takes the panel's
 * hairlines and hover.
 * The name that tells two rows apart wraps and is never cut.
 */
export function HomeRow({
  mark,
  stateLabel,
  title,
  titleHref,
  onTitle,
  context,
  sentence,
  source,
  notes,
  due,
  urgent,
  amount,
  aside,
  action,
  held,
  quiet,
  fresh,
  flag,
  selected,
}: HomeRowProps) {
  const t = useT();
  const flags = (
    <RowFlags mark={mark} stateLabel={stateLabel} fresh={fresh} flag={flag} />
  );
  const name = (
    <RowTitle
      title={title}
      titleHref={titleHref}
      onTitle={onTitle}
      selected={selected}
    />
  );
  return (
    <PanelRow
      record
      label={title}
      className={[
        "home-row",
        quiet ? "home-row-quiet" : "",
        selected ? "home-row-selected" : "",
      ]
        .filter(Boolean)
        .join(" ")}
    >
      <div className="home-row-body">
        <div className="home-row-line">
          {quiet && flags}
          {name}
          {context && <span className="home-row-context">{context}</span>}
          {sentence && quiet && (
            <span className="home-row-say home-row-say-inline">{sentence}</span>
          )}
        </div>
        {sentence && !quiet && <p className="home-row-say">{sentence}</p>}
        {!quiet && (stateLabel || fresh || flag || source) && (
          <p className="home-row-source">
            {flags}
            {source && <span>{source}</span>}
          </p>
        )}
        {notes?.map((note) => (
          <p key={note.text} className="home-row-note" data-tone={note.tone}>
            {note.text}
          </p>
        ))}
      </div>
      <div className="home-row-due" data-urgent={urgent ? "" : undefined}>
        {due}
      </div>
      <div className="home-row-amount t-num">
        {amount?.kind === "amount" && amount.text}
        {amount?.kind === "masked" && (
          <span className="home-row-masked">
            <Lock size={12} aria-hidden="true" />
            {t("home.amount.masked")}
          </span>
        )}
        {amount === undefined && aside}
      </div>
      <div className="home-row-action">
        {action}
        {held && (
          <p className="home-row-held">
            <TriangleAlert size={12} aria-hidden="true" />
            {held}
          </p>
        )}
      </div>
    </PanelRow>
  );
}
