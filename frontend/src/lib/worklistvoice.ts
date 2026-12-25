// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Whose words a worklist row shows. The bubble is Margince's own voice, so a
// record's name, a typed subject and a quoted message stand beside it, plain.

import type { Translator } from "../i18n";
import type { DealWords } from "./homedealrow";
import { displayedTitle } from "./systemdisplay";
import type { WorklistItem } from "./worklisttypes";

type Kinds = ReadonlySet<WorklistItem["source"]>;

// Served with a subject somebody typed, or with the domain it asks about.
const TITLE_BY_OTHERS: Kinds = new Set([
  "customer_waiting",
  "domain_question",
  "meeting",
  "recipient_suggestion",
  "undelivered",
]);

// Served with a colleague's own request, or with the name of what is concerned.
const DETAIL_BY_OTHERS: Kinds = new Set([
  "ai_work_health",
  "capture_health",
  "introduction_request",
]);

/** Whether `title`, as the row draws it, is Margince's to say. A task always is. */
export function titleByMargince(item: WorklistItem, title: string): boolean {
  if (item.source === "task") return true;
  if (title === item.subject?.label) return false;
  return !(TITLE_BY_OTHERS.has(item.source) && displayedTitle(item)?.trim());
}

/** Whether the row's detail quotes a message word for word. */
export const quotesMessage = (item: WorklistItem): boolean =>
  item.source === "conversation_claim";

/** The row's detail as Margince's words, or as somebody else's beside them. */
export function detailWords(
  item: WorklistItem,
  detail: string,
  t: Translator,
): DealWords {
  if (quotesMessage(item))
    return { quote: t("commitment.quote", { quote: detail }) };
  return DETAIL_BY_OTHERS.has(item.source)
    ? { quote: detail }
    : { said: detail };
}
