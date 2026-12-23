// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { SaidLine } from "../../components/saidline";
import { TaskMeta } from "../../components/taskmeta";
import { Badge } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { isUnprepared } from "../../lib/meetingreadiness";
import { detailByModel } from "../../lib/worklistreader";
import { PinnedMark } from "./worklist.pinmark";
import { RowCaptions, useListed } from "./worklist.row.captions";
import type { RowReadings } from "./worklist.row.compact";
import { RowName } from "./worklist.rowname";
import { VerdictLine } from "./worklist.verdict";

// Whether the row's name links its record: a message row names itself instead.
export function titleLinks(
  opener: unknown,
  href?: string,
  sourceOpener?: () => void,
): boolean {
  return (
    opener === undefined && sourceOpener === undefined && href !== undefined
  );
}

/**
 * The row's text column at the default density: the name, the prose under it,
 * and the captions under that.
 *
 * Its own component because the row draws one of two columns, with the same
 * readings in both. `WorklistRow` reads the item once and hands the answers to
 * the column the surface asked for. This is the row's own anatomy, and the
 * compact line is its variant.
 */
export function RowText({
  readings,
  emailOpener,
  badged,
  titleEnd,
  underTitle,
  chipped = false,
  marks = true,
  dueTold = false,
  verdictTold = false,
}: Readonly<{
  readings: RowReadings;
  /** Opens a waiting message. Its presence is what names the row. */
  emailOpener: ((activityId: string) => void) | undefined;
  /** Whether the title line has a mark to show: overdue, not confirmed ready,
   *  or pinned. */
  badged: boolean;
  /** Drawn at the end of the title line, such as the card's way on. */
  titleEnd?: ReactNode;
  /** Drawn under the title's own lines, such as the card's chips. */
  underTitle?: ReactNode;
  /** Whether the row says when and with whom in Home's chip line. */
  chipped?: boolean;
  /** Whether the title line draws its marks after the name. */
  marks?: boolean;
  /** The chip line already says the task is late, so the title does not. */
  dueTold?: boolean;
  /** The card's reason already states the assessment, with its date. */
  verdictTold?: boolean;
}>) {
  const {
    item,
    title,
    href,
    when,
    facts,
    said,

    detail,
    sample,
    zone,
  } = readings;
  const t = useT();
  const listed = useListed();
  const name = (
    <>
      {emailOpener ? null : (
        <RowName
          item={item}
          title={title}
          href={href}
          open={readings.open}
          unavailable={readings.sourceUnavailable}
        />
      )}
    </>
  );
  const badges = (
    <>
      {item.overdue && !dueTold && (
        <Badge tone="danger">{t("worklist.overdue")}</Badge>
      )}
      {/* A state of the meeting, not a reason among reasons: a rep
              scanning for the one to open before it starts has to see it
              without reading the line under the title. Warn, not danger: an
              unprepared meeting is work to do, not a deadline already missed. */}
      {isUnprepared(item) && (
        <Badge tone="warning">{t("worklist.needsPrep")}</Badge>
      )}
      {readings.pinned && <PinnedMark />}
    </>
  );
  return (
    <>
      {(!emailOpener || badged) &&
        (readings.heading ? (
          <div className="worklist-row-title">
            <Heading size="large" as="h3">
              {name}
            </Heading>
            {badges}
            {titleEnd}
          </div>
        ) : (
          <p className="t-body worklist-row-title">
            {name}
            {marks && badges}
            {titleEnd}
          </p>
        ))}
      {readings.supportingTitle && (
        <p className="t-body worklist-row-context">
          {readings.supportingTitle}
        </p>
      )}
      {/* The supporting line, from every source that sends prose: which
          mailbox stopped, why a message bounced or a send was held, what an
          AI task was about, which rule failed and how. On most of these rows
          it is the line that decides. Typed values travel in other fields. */}
      {detail && (
        <SaidLine
          said={{ text: detail, voice: detailByModel(item) }}
          className="t-caption worklist-row-detail"
          inline
        />
      )}
      {sample.length > 0 && (
        // A group nobody can see into is a group nobody trusts, and an
        // untrusted group is worse than the pile it replaced.
        <p className="t-caption worklist-row-sample">{sample.join(" · ")}</p>
      )}
      {/* How the deal is standing, above the captions, not among them. It is
            a reading and they are facts. A reader who cannot tell those apart
            cannot tell what to trust; worklist.verdict.tsx says more. */}
      {!verdictTold && <VerdictLine verdict={item.verdict} zone={zone} />}
      {underTitle}
      <RowCaptions
        about={readings.about}
        host={readings.host}
        touch={readings.touch}
        when={when}
        facts={facts}
        said={said}
        chips={chipped && <TaskMeta item={item} link={listed} />}
      />
    </>
  );
}

// The rank, with the row's selection checkbox before it where the list offers
// one. Without a checkbox, the lead is the rank alone.
export function RowLead({
  pick,
  children,
}: Readonly<{ pick?: ReactNode; children: ReactNode }>) {
  if (!pick) {
    return <>{children}</>;
  }
  return (
    <span className="worklist-row-lead">
      {pick}
      {children}
    </span>
  );
}

/**
 * The rank, and the way into the pane where there is one.
 *
 * A button on the rank, not a pressable row. The row already holds links and
 * verbs, and a control wrapping controls is a press whose target is a guess.
 *
 * Without `onSelect` it is a plain number. The Brief draws these rows with no
 * second column, so a button there would open nothing. A reader who presses a
 * dead control once learns the page lies about what is pressable.
 */
export function Rank({
  position,
  title,
  selected,
  onSelect,
}: Readonly<{
  position: number;
  title: string;
  selected?: boolean;
  onSelect?: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  // The rank is the page's central claim, so it is readable, not decorative.
  // The list element carries the order for a screen reader; the number states
  // it for everybody else.
  const digit = (
    <span className="worklist-rank">{formatNumber(position, locale)}</span>
  );
  if (!onSelect) {
    return digit;
  }
  return (
    <button
      type="button"
      className="worklist-rank-select"
      aria-pressed={selected ?? false}
      // Names the row, not the verb. One shared label would make the rank
      // buttons alike to anybody navigating by name. It would also override
      // the visible digit, which is what tells them apart on screen.
      aria-label={t("worklist.pane.openRow", {
        position: formatNumber(position, locale),
        title,
      })}
      onClick={onSelect}
    >
      {digit}
    </button>
  );
}
