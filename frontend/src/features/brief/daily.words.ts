// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { shortNameOf } from "../../format/nametitle";
import type { Locale, Translator } from "../../i18n";
import { looksLikeEmail } from "../../lib/emailshape";
import { actionText, dealSentence } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { subjectByMargince } from "../../lib/systemdisplay";
import { itemTitle } from "../../lib/worklistcopy";
import type { QueueEntry } from "./home.queue";
import { leadActionKind, leadSentence } from "./homeleadrow";

/** A line of words and whether Margince wrote them, so the page can set them in its voice. */
export type Said = Readonly<{ text: string; voice: boolean }>;

const writtenAs = (name: string) =>
  looksLikeEmail(name) ? name : shortNameOf(name) || name.trim();

/**
 * What an entry asks, as a headline. A call or a mail is the rule's own
 * sentence ("Write to Daniel"); a row with no such step is named by its
 * record. Other work keeps the voice of whoever wrote its title.
 */
export function entryHeadline(
  entry: QueueEntry,
  t: Translator,
  locale: Locale,
): Said {
  if (entry.kind === "deal") {
    const { deal } = entry;
    const kind = deal.action?.kind;
    const asked =
      entry.reviewAction !== "check" && (kind === "call" || kind === "email")
        ? actionText(deal, t)
        : undefined;
    return asked
      ? { text: asked, voice: true }
      : { text: deal.name, voice: false };
  }
  if (entry.kind === "lead") {
    const { lead } = entry;
    const name = writtenAs(lead.name);
    const kind = leadActionKind(lead);
    if (kind === "email")
      return {
        text: t(
          lead.state === "reply_due"
            ? "home.action.replyLead"
            : "home.action.email",
          { name },
        ),
        voice: true,
      };
    if (kind === "call")
      return { text: t("home.action.call", { name }), voice: true };
    return { text: lead.name, voice: false };
  }
  // The contact goes on the meta line under it, so the step stays one clause.
  return {
    text: itemTitle(entry.item, t, locale, true),
    voice: subjectByMargince(entry.item),
  };
}

/**
 * The sentence under a headline. A deal's is Margince's reading of it; a
 * lead's is the rule's word for its state, unless the next attempt carries a
 * subject someone typed.
 */
export function entrySentence(
  entry: QueueEntry,
  t: Translator,
): Said | undefined {
  if (entry.kind === "deal") return dealSaid(entry.deal, t);
  if (entry.kind === "lead") {
    const typed =
      entry.lead.state === "attempt_due" && !!entry.lead.next_attempt?.subject;
    return {
      text: leadSentence(entry.lead, t),
      voice: !typed && !!entry.lead.assessment_reason?.trim(),
    };
  }
  return undefined;
}

/**
 * A deal's sentence. Margince's own reading is its voice; a task title or the
 * buyer's quoted words, which stand in for it, are not.
 */
export function dealSaid(row: HomeDealRow, t: Translator): Said | undefined {
  const text = dealSentence(row, t);
  if (!text) return undefined;
  return { text, voice: !!row.sentence.text && !row.source.email_excerpt };
}
