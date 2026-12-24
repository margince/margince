// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";

/**
 * Which message a record page's drawer is showing.
 *
 * One drawer per record page, owned by the page: the timeline's rows and the
 * rail's citations open into the same one, and the record stays legible behind
 * it because that is what the reader is working on.
 *
 * It needs no reset when the record changes. `identityOfAddress` keys the
 * routed subtree by the record id (lib/routeidentity.ts's IDENTITY_DEPTH, depth 2 for
 * a contact, an account, a deal). Moving from one record to the next throws the
 * page away and this state with it. App.tabkey.test.tsx's "still throws the
 * page away when the record itself changes" is the proof. A tab change does
 * not remount, and does not need to: the same reader is still on the same
 * record.
 *
 * `initial` is for a page ROUTED to a message — the search results reached from
 * the palette, where the reader picked the email rather than the page. It is an
 * initial value and not a controlled one on purpose: closing the drawer has to
 * stay closed, and a prop read on every render would reopen it on the next one
 * while the address still names the message.
 */
export function useOpenEmail(initial?: string) {
  const [opened, setOpened] = useState<Opened | null>(
    initial === undefined ? null : { id: initial },
  );
  const open = (activityId: string | null, focus?: EmailFocus) =>
    setOpened(activityId === null ? null : { id: activityId, focus });
  return [opened?.id ?? null, open, opened?.focus] as const;
}

/**
 * The part of a message's drawer the reader asked for. A row's "Commitment to
 * review" opens it on the withheld commitments, not at its top.
 */
export type EmailFocus = "commitments";

/** Opens one message in the page's drawer, at `focus` when given. */
export type OpenEmail = (activityId: string, focus?: EmailFocus) => void;

type Opened = { id: string; focus?: EmailFocus };

/**
 * Attaches the openers to the email rows of a timeline, leaving every other
 * kind untouched.
 *
 * The screens that build their entries through `useRecordChronology` get this
 * from the hook; the two that call `activityTimeline` directly — the deal and
 * the lead — spell it here rather than each writing the same conditional.
 */
export function withEmailOpener<
  T extends { id: string; emailSummary?: unknown; mailHidden?: boolean },
>(entries: T[], onOpen: OpenEmail): T[] {
  return entries.map((entry) => withEmailOpeners(entry, onOpen));
}

/** One row's openers: the message, and the message at its commitments. The
 *  server answers no single read of hidden mail, so such a row gets none. */
export function withEmailOpeners<
  T extends { id: string; emailSummary?: unknown; mailHidden?: boolean },
>(entry: T, onOpen: OpenEmail): T {
  return entry.emailSummary && !entry.mailHidden
    ? {
        ...entry,
        onOpenEmail: () => onOpen(entry.id),
        onOpenCommitments: () => onOpen(entry.id, "commitments"),
      }
    : entry;
}
