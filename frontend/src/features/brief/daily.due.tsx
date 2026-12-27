// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { User } from "../../design-system/icons";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import { dealTaskInstructions, readersOwn } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { titleByMargince } from "../../lib/worklistvoice";
import type { Recommendation } from "./daily.model";
import { attemptWords, type HomeLeadRow, leadWords } from "./homeleadrow";

type WorklistItem = HomeDeals["other_work"][number];

/** Whether an item's title is a task as someone typed it, and not Margince's. */
const typedTask = (item: WorklistItem | undefined, title: string) =>
  item?.source === "task" && !titleByMargince(item, title);

/** Whether the title is the lead's own dated step, and not a review's words. */
function leadStep(lead: HomeLeadRow, t: Translator, locale: Locale) {
  const step = attemptWords(lead.next_attempt)?.said;
  return !!step && step === leadWords(lead, t, locale).said;
}

/** The records behind a recommendation, whether it names them or a queue row does. */
function recordsOf({ deal, lead, item, entry }: Partial<Recommendation>) {
  return {
    deal: deal ?? (entry?.kind === "deal" ? entry.deal : undefined),
    lead: lead ?? (entry?.kind === "lead" ? entry.lead : undefined),
    item: item ?? (entry?.kind === "other" ? entry.item : undefined),
  };
}

/**
 * Whether the words a story shows are the reader's own task. Without a review
 * the server sends the row alone, so the page sets the task's text as it is.
 */
export function useOwnWords() {
  const { locale } = useLocale();
  const t = useT();
  return (rec: Partial<Recommendation>) => {
    if (!rec.live || !rec.title) return false;
    const { deal, lead, item } = recordsOf(rec);
    if (deal && dealTaskInstructions(deal)) return true;
    return lead ? leadStep(lead, t, locale) : typedTask(item, rec.title);
  };
}

/** Whether a deal's sentence is the text of the reader's own task. */
export const ownDealTask = (row: HomeDealRow) =>
  readersOwn(row) && !!dealTaskInstructions(row);

/** Whether a deal's deadline has passed. */
export const dealOverdue = ({ due }: HomeDealRow, now: number) =>
  !!due && due.owner !== "margince" && Date.parse(due.at) < now;

/**
 * When a row is due. A late one says since when, and a row whose words are the
 * reader's own task says so, because every other sentence is Margince's.
 */
export function DueMark({
  text,
  overdue = false,
  urgent = overdue,
  own = false,
}: Readonly<{
  text: string | undefined;
  /** The deadline has passed, so the text names since when. */
  overdue?: boolean;
  urgent?: boolean;
  own?: boolean;
}>) {
  const t = useT();
  const when =
    text && overdue && text !== t("home.due.today")
      ? t("daily.overdueSince", { when: text })
      : text;
  if (own)
    return (
      <span className="daily-yours t-num" data-urgent={urgent || undefined}>
        <User aria-hidden="true" />
        {when ? t("daily.yourTaskDue", { when }) : t("daily.yourTask")}
      </span>
    );
  return when ? (
    <span className="daily-due t-num" data-urgent={urgent || undefined}>
      {when}
    </span>
  ) : null;
}
