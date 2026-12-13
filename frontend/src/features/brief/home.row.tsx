// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Lock, TriangleAlert } from "lucide-react";
import type { ReactNode } from "react";
import { AppLink } from "../../design-system/applink";
import { PanelRow } from "../../design-system/panel";
import { useT } from "../../i18n";
import "./home.css";

/** What colours the row's mark: a deal's state, or Other work. */
export type HomeMark =
  | "act_now"
  | "suggested"
  | "review"
  | "scheduled"
  | "waiting"
  | "other";

export type HomeRowAmount =
  | Readonly<{ kind: "amount"; text: string }>
  | Readonly<{ kind: "masked" }>;

/** A line under the sentence: a colleague's part, or why the action is held. */
export type HomeRowNote = Readonly<{ tone: "info" | "warning"; text: string }>;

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
  /** The one source line: who wrote it and when. */
  source?: string;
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
  /** Changed because of a new signal and not yet opened. */
  fresh?: boolean;
  /** The row a link selected, as the morning email's does. */
  selected?: boolean;
}>;

/** The state word and the "New" mark, kept side by side; they wrap together. */
function RowFlags({
  stateLabel,
  fresh,
}: Readonly<{ stateLabel?: string; fresh?: boolean }>) {
  const t = useT();
  if (!stateLabel && !fresh) return null;
  return (
    <span className="home-row-flags">
      {stateLabel && <span className="home-row-state">{stateLabel}</span>}
      {fresh && <span className="home-row-new">{t("home.row.new")}</span>}
    </span>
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
  selected,
}: HomeRowProps) {
  const t = useT();
  const current = selected ? ({ "aria-current": "true" } as const) : {};
  const name = titleHref ? (
    <AppLink className="home-row-title" href={titleHref} {...current}>
      {title}
    </AppLink>
  ) : onTitle ? (
    <button
      type="button"
      className="home-row-title"
      onClick={onTitle}
      {...current}
    >
      {title}
    </button>
  ) : (
    <span className="home-row-title" {...current}>
      {title}
    </span>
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
      <i className="home-row-mark" data-mark={mark} aria-hidden="true" />
      <div className="home-row-body">
        <div className="home-row-line">
          {name}
          {context && <span className="home-row-context">{context}</span>}
          {sentence && quiet && (
            <span className="home-row-say home-row-say-inline">{sentence}</span>
          )}
          <RowFlags stateLabel={stateLabel} fresh={fresh} />
        </div>
        {sentence && !quiet && <p className="home-row-say">{sentence}</p>}
        {source && <p className="home-row-source">{source}</p>}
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
