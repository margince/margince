// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { Voice } from "../../design-system/voice";
import { formatDateTime } from "../../format/format";
import { type RowWords, whenText } from "../../lib/homedealrow";
import { useRowWords } from "../../lib/rowwords";
import { itemTitle } from "../../lib/worklistcopy";
import { itemDueWhen } from "../../lib/worktime";
import type { Commitment } from "./home.queue";

/** The title and the time of the next commitment. */
export function commitmentWords(
  next: Commitment,
  words: RowWords,
): Readonly<{ title: string; when: string }> {
  const { deal, item, lead } = next;
  if (lead) {
    const attempt = lead.next_attempt;
    return {
      title: lead.name,
      when: attempt?.at ? whenText(attempt.at, attempt.has_time, words) : "",
    };
  }
  if (next.folded) {
    const { next_due_at: due, next_due_has_time: hasTime } = next.folded;
    return {
      title: words.t("home.leads.title"),
      when: due ? whenText(due, hasTime ?? true, words) : "",
    };
  }
  if (deal) {
    const due = deal.due;
    return {
      title: deal.name,
      when: due ? whenText(due.at, due.has_time, words) : "",
    };
  }
  if (!item) return { title: "", when: "" };
  return {
    title: itemTitle(item, words.t, words.locale),
    when: itemDueWhen(item, words),
  };
}

/** "Next: Call Weber, 18 Dec." A German date can end in a dot of its own. */
export function comingSentence(next: Commitment, words: RowWords): string {
  return words
    .t("home.drawer.next", commitmentWords(next, words))
    .replace(/\.{2}$/, ".");
}

/** An empty queue says what comes next, and says "all clear" only when every source answered. */
export function HomeNothingDue({
  next,
  answered,
  failed,
  staleSince,
}: Readonly<{
  failed?: string | undefined;
  /** When the failure was last read, once a later refresh failed. */
  staleSince?: number | undefined;
  next: Commitment | undefined;
  answered: boolean;
}>) {
  const words = useRowWords();
  const { t, locale, zone } = words;
  const coming = next && comingSentence(next, words);
  return (
    <div className="home-focus-empty">
      <Heading size="large" as="h2">
        {answered && !next && !failed
          ? t("home.drawer.allClear")
          : t("home.drawer.nothingNow")}
      </Heading>
      {failed && (
        <div className="home-focus-say">
          <ErrorLine standing>
            {t("home.state.failedDelivery")} · {failed}
            {staleSince !== undefined &&
              ` · ${t("state.staleAsOf", { when: formatDateTime(new Date(staleSince).toISOString(), locale, zone) })}`}
          </ErrorLine>
        </div>
      )}
      {coming && (
        <div className="home-focus-say home-lead-say">
          <Voice kind="update">{coming}</Voice>
        </div>
      )}
      {!answered && (
        <div className="home-focus-say">
          <ErrorLine standing>{t("home.sentence.unread")}</ErrorLine>
        </div>
      )}
    </div>
  );
}
