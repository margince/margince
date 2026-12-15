// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { useCanAddSuggestedContacts } from "../../components/conversationsuggestions";
import { AppLink } from "../../design-system/applink";
import { useT } from "../../i18n";
import { useRecordHref } from "../../lib/recordhref";
import { useViewerZone } from "../../lib/viewerzone";
import {
  briefSubjectLabel,
  contactHref,
  employerOf,
  subjectHref,
} from "../../lib/worklistcopy";
import type { HeldTouch } from "./worklist.lasttouch";
import type { WorklistItem } from "./worklist.queries";
import { RowProposal } from "./worklist.row.answer";
import type { RowReadings } from "./worklist.row.compact";
import { VerdictReason } from "./worklist.verdict";
import { askSentence, saysOpen } from "./worklistask";
import { cardLine, useHappenedClock } from "./worklisthappened";

// The frame already carries the date; the row retains its evidence and figures.
export function shapedReadings(
  framed: boolean,
  readings: RowReadings,
): RowReadings {
  if (!framed) return readings;
  return {
    ...readings,
    when: null,
    facts: briefSubjectLabel(readings.item) ? readings.facts : null,
  };
}

/** How a row links an address inside a Worklist: carrying that list's way back. */
export function useListed(): (href: string) => string {
  return useRecordHref();
}

/**
 * Whom a row is about, linked — where the row does not already say so.
 *
 * A message names its sender as text and draws no title line, so it links the
 * contact behind it here; a thread filed under a deal still came from one,
 * and the reply goes to them. Every other title names and links its own record
 * (`itemTitle`, `rowHref`), so the line repeats nothing — unless the server
 * put a contact on the row that the record is not: a task about a deal, with
 * the contact it is owed to beside it.
 */
export function aboutRecord(
  item: WorklistItem,
  named: boolean,
  listed: (href: string) => string,
): RowReadings["about"] {
  const contact = item.contact;
  if (contact?.label && (named || contact.id !== item.subject?.id)) {
    const employer = employerOf(contact);
    return {
      href: listed(contactHref(contact)),
      label: contact.label,
      company: employer && {
        ...employer,
        href: listed(employer.href),
      },
    };
  }
  if (!named) return undefined;
  const label = item.subject?.label;
  const href = subjectHref(item);
  return label && href ? { href: listed(href), label } : undefined;
}

/**
 * How the silence runs both ways with whoever the row is about. A contact on
 * the row outranks its account, since the pair belongs to whoever a reply would
 * go to; the account's shows only on a row naming no one. Keyed on which
 * record is present rather than on which pair is, so a contact whose moments
 * were withheld never borrows the account's.
 */
export function rowTouch(item: WorklistItem): HeldTouch {
  return item.contact
    ? { holder: "contact", moments: item.contact.touch }
    : { holder: "company", moments: item.company?.touch };
}

/**
 * The pair as the queue's row prints it. The triage shape names them under
 * the row itself (brief.feed.tsx) and withholds this, as it withholds the
 * about line.
 */
export function touchOf(
  item: WorklistItem,
  framed: boolean,
): HeldTouch | undefined {
  return framed ? undefined : rowTouch(item);
}

export function RowCaptions({
  about,
  host,
  touch,
  when,
  facts,
  said,
  chips,
}: Readonly<{
  about?: RowReadings["about"];
  host?: string | null;
  touch: RowReadings["touch"];
  when: string | null;
  facts: string | null;
  said: readonly string[];
  chips?: ReactNode;
}>) {
  return (
    <>
      {said.length > 0 && (
        <p className="worklist-row-because">{said.join(" · ")}</p>
      )}
      {chips}
      {/* When it starts, or when it is due, FIRST — it is the fact the reasons
          beside it are about: "starting shortly" explains a rank, and this says
          what time. */}
      <div className="worklist-row-facts-line">
        {/* WHO it is with, first: a rep answering a row asks whose row it is
            before how long it has waited. */}
        {about && (
          <p className="t-caption worklist-row-about">
            <AppLink className="entity-link" href={about.href}>
              {about.label}
            </AppLink>
          </p>
        )}
        {about?.company && (
          <p className="t-caption worklist-row-about">
            <AppLink className="entity-link" href={about.company.href}>
              {about.company.label}
            </AppLink>
          </p>
        )}
        {host && <p className="t-caption worklist-row-host">{host}</p>}
        {when && <p className="t-caption worklist-row-when">{when}</p>}
        {facts && <p className="t-caption worklist-row-facts">{facts}</p>}
      </div>
      {/* Which side wrote last, on a line of its own under the fragments: two
          dated facts read as one statement about the relationship, and the
          question a rep answers a waiting row with. */}
      {touch.length > 0 && (
        <p className="t-caption worklist-row-touch">
          {touch.map((fact) => (
            <span key={fact.term} className="worklist-row-touch-fact">
              <span>{fact.term}</span>{" "}
              <span className="t-num">{fact.value}</span>
            </span>
          ))}
        </p>
      )}
    </>
  );
}

/** The card's line, and whether it is the stock ask rather than an event. */
export type AskLine = Readonly<{ text: string | null; stock: boolean }>;

// The card is read on its own, so it says what happened and what to do about
// it. A queue row leaves that to the details its reader opens.
export function useAskLine(item: WorklistItem, framed: boolean): AskLine {
  const t = useT();
  const clock = useHappenedClock();
  const reader = { canAddContacts: useCanAddSuggestedContacts() };
  if (!framed) return { text: null, stock: false };
  // A saved assessment names the concrete fact, so it is the card's reason.
  if (item.verdict) return { text: item.verdict.line, stock: false };
  // A reminder Margince cannot check says so in place of its event. A row
  // asking whether it may be done has its question below, not the stock ask.
  const event = item.request_check ? null : cardLine(item, t, clock);
  if (event) return { text: event, stock: false };
  const ask = saysOpen(item) ? askSentence(item, t, reader) : null;
  return { text: ask, stock: ask !== null };
}

/** Whether the card drew the stock ask, which a caller's own reason replaces. */
export function askDrawn(
  framed: boolean,
  askLine: AskLine,
  reason: ReactNode,
): boolean {
  return framed && askLine.stock && reason === undefined;
}

export function cardTold(
  framed: boolean,
  reason: ReactNode,
  line: string | null,
): boolean {
  return framed && (reason === undefined ? line !== null : Boolean(reason));
}

/** A reason as the row may say it, and whether it says the row is read-only. */
export type RowReason = Readonly<{ text: string; readOnly: boolean }>;

// The row says its one current reason; the rest are facts its Details lists.
// A card that told its event still says it may only be read, since the event
// does not say why no verb is drawn.
export function saidReason(
  reasons: readonly RowReason[],
  told: boolean,
  shown: readonly (string | undefined)[],
): string[] {
  const sayable = reasons.filter((reason) => !told || reason.readOnly);
  return [...new Set(sayable.map((reason) => reason.text))]
    .filter((text) => !shown.includes(text))
    .slice(0, 1);
}

// A null reason is the card withholding its stock line.
export function RowAsk({
  item,
  framed,
  line,
  reason,
}: Readonly<{
  item: WorklistItem;
  framed: boolean;
  line: string | null;
  reason?: ReactNode;
}>) {
  const zone = useViewerZone();
  if (!framed) return null;
  const verdict = item.verdict;
  return (
    <>
      {reason !== undefined ? (
        reason
      ) : verdict && line === verdict.line ? (
        <VerdictReason verdict={verdict} zone={zone} />
      ) : (
        line && <p className="t-body worklist-row-ask">{line}</p>
      )}
      <RowProposal item={item} />
    </>
  );
}
