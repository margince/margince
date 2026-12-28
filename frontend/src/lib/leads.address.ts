// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The lead record's own address dials, and what the leads queue opens on.
//
// Its own file for the reason `contactpage.address.ts` is one: a caller that
// builds a link to this screen must not import the screen to learn what the
// address is called, and a parameter spelled twice is a link that works from
// one surface and not the other.

/** The dial naming the verb a caller sent the reader here to perform. */
export const ACTION_PARAM = "action";

/**
 * Arrive with the call composer ready.
 *
 * A call attempt is the ordinary answer to a lead nobody has replied to yet,
 * and it is the one activity kind a rep logs from somewhere else rather than
 * from the record they were already reading.
 */
export const CALL_ACTION = "call";

/**
 * Arrive with the Qualify dialog open, from a surface that found somebody is
 * already a lead and offers to convert them.
 */
export const QUALIFY_ACTION = "qualify";

/**
 * Arrive with the list of colleagues open, from a mail or a notice about a
 * lead or a contact. The reader still picks, so the link itself assigns nothing.
 */
export const ASSIGN_ACTION = "assign";

// Unlike a manual qualification, a stale suggestion must not open the dialog.
export const REVIEW_DEAL_ACTION = "review-deal";

/** Who reads the queue, as far as its opening filter asks. */
type QueueReader = Readonly<{
  user: Readonly<{ id: string }>;
  authorization?: Readonly<{ row_scope?: string }>;
}>;

/**
 * Whether the queue opens on every lead the reader may see. This is the opening
 * filter, not a permission: an absent row scope opens on "mine".
 */
export function leadsOpenOnAll(reader: QueueReader): boolean {
  const scope = reader.authorization?.row_scope;
  return scope === "team" || scope === "all";
}

/** The filters the queue opens on for this reader. */
export function leadsOpeningFilters(
  reader: QueueReader,
): Record<string, string> {
  return leadsOpenOnAll(reader) ? {} : { owner_id: reader.user.id };
}
