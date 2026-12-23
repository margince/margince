// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Compact rows share their title, dates and actions with the full worklist.
// Details expose supporting evidence; sorting diagnostics stay off the agenda.

import type { ReactNode } from "react";
import { SaidLine } from "../../components/saidline";
import { Badge } from "../../design-system/atoms";
import { Popover } from "../../design-system/popover";
import { useTruncationTooltip } from "../../design-system/tooltip";
import { useT } from "../../i18n";
import { isUnprepared } from "../../lib/meetingreadiness";
import { detailByModel } from "../../lib/worklistreader";
import { PinnedMark } from "./worklist.pinmark";
import type { WorklistItem } from "./worklist.queries";
import { RowName } from "./worklist.rowname";
import { VerdictLine } from "./worklist.verdict";
import "./worklist.row.compact.css";

/**
 * Everything the row has already read off its item, in the order a column says
 * it.
 *
 * ONE object, handed to whichever column the surface asked for, so the two
 * densities cannot come to say different things about one piece of work.
 *
 * Strings rather than the item. `when` is written against the
 * reader's clock and the record's zone, `facts` against the reader's currency.
 * The reasons are phrased by `lib/worklistcopy.ts`. A column that took the
 * item and re-derived any of them would be a second author of the row's words.
 */
export type RowReadings = Readonly<{
  item: WorklistItem;
  /** The row's name, and where pressing it goes — no `href`, not a link. */
  title: string;
  /** A framed brief names its record first and keeps the source sentence below. */
  heading?: boolean;
  supportingTitle?: string;
  href?: string;
  /** Opens what the row is about in place, for a subject with no page. */
  open?: () => void;
  sourceUnavailable?: boolean;
  /** The clock this row is racing, and what it is worth. */
  when: string | null;
  facts: string | null;
  /** Concrete reasons, visible at every density. */
  said: readonly string[];
  /** The supporting sentence, from every source that sends prose. */
  detail?: string | null;
  /** A grouped row's named members. */
  sample: readonly string[];
  /** Whether the row shows the reader's pin. The Brief's rows withhold it. */
  pinned: boolean;
  /** The zone a verdict's timestamps are read in. */
  zone: string;
  /** The record the row is about, linked, where the row does not link it,
   *  with the account a meeting's contact works for. */
  about?: Readonly<{
    href: string;
    label: string;
    company?: Readonly<{ href: string; label: string }>;
  }>;
  /** Who hosted the meeting the row is about. */
  host?: string | null;
  /** When the contact last wrote and when we did, in the row's own words. */
  touch: readonly { term: string; value: string }[];
}>;

/** The linked title opens the record; optional details contain its evidence. */
export function CompactRowLine({
  readings,
  named,
}: Readonly<{
  readings: RowReadings;
  /**
   * Whether this line draws the NAME.
   *
   * False where the message above already named the row: a waiting email names
   * itself with the canonical reading of a message (`EmailEntry`, whose whole
   * contract is that it has no compact form), so the line would print the
   * subject a second time. It still carries the day's states and the
   * fragments, which that reading does not answer.
   */
  named: boolean;
}>) {
  const { item, title, href, said, zone } = readings;
  const t = useT();
  // ONE STRING, so there is ONE truncation and one tip over it. Drawn as
  // separate fragments the line would clip whichever happened to be last and
  // leave a reader no way to see what went.
  const inline = [
    readings.when,
    item.move?.action === "draft_reply" ? t("brief.reply.owed") : null,
    readings.facts,
  ]
    .filter((part): part is string => part !== null && part !== "")
    .join(" · ");
  const tip = useTruncationTooltip<HTMLSpanElement>(inline);
  const rest: ReactNode[] = [];
  if (readings.detail && item.source !== "notice") {
    rest.push(
      <SaidLine
        key="detail"
        said={{ text: readings.detail, voice: detailByModel(item) }}
        className="t-caption"
        inline
      />,
    );
  }
  if (readings.sample.length > 0) {
    rest.push(
      <p className="t-caption" key="sample">
        {readings.sample.join(" · ")}
      </p>,
    );
  }

  return (
    <div className="worklist-row-line">
      <p className="t-body worklist-row-title">
        {named && (
          <RowName
            item={item}
            title={title}
            href={href}
            open={readings.open}
            unavailable={readings.sourceUnavailable}
          />
        )}
        {/* The day's states ride the name at both densities: a rep scanning for
            the row to open before it starts has to see them without reading
            anything beside them. */}
        {item.overdue && <Badge tone="danger">{t("worklist.overdue")}</Badge>}
        {isUnprepared(item) && (
          <Badge tone="warning">{t("worklist.needsPrep")}</Badge>
        )}
        {readings.pinned && <PinnedMark />}
      </p>
      {said.length > 0 && (
        <p className="worklist-row-because">{said.join(" · ")}</p>
      )}
      {inline && (
        <span
          className="t-caption worklist-row-inline"
          ref={tip.ref}
          {...tip.trigger}
        >
          {inline}
          {tip.tip}
        </span>
      )}
      {item.source === "notice" && readings.detail && (
        <SaidLine
          said={{ text: readings.detail, voice: detailByModel(item) }}
          className="t-caption"
          inline
        />
      )}
      <VerdictLine verdict={item.verdict} zone={zone} />
      {rest.length > 0 && (
        <Popover
          // NO `variant`: the catalog's own direction for a trigger that reads
          // as words in the line it sits in rather than as a control — the
          // shape the tags strip's "+N" already wears. A ghost Button here drew
          // a 44px filled chip beside a 19px line.
          className="t-caption worklist-row-why"
          label={t("brief.row.details")}
        >
          {rest}
        </Popover>
      )}
    </div>
  );
}
