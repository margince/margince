// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The name a to-do goes by, the way the row in hand names it.

import { subjectChipped } from "../../components/taskmeta";
import type { Locale, Translator } from "../../i18n";
import {
  briefSubjectLabel,
  itemTitle,
  partyName,
  readerTask,
  sentenceTitled,
} from "../../lib/worklistcopy";
import type { WorklistItem } from "../../lib/worklisttypes";

/** The name a card goes by, the way the row in hand names it. */
export function taskName(
  item: WorklistItem,
  viewer: Parameters<typeof readerTask>[1],
  t: Translator,
  locale: Locale,
): string {
  const mail = item.email_summary;
  const sender = partyName(item);
  // A message waiting on the reader is named by the move it asks for.
  // An invitation's subject already names the event it asks about.
  // A later calendar mail is named for its meeting, as the box draws it.
  if (mail?.calendar_change)
    return mail.calendar_change.title ?? mail.subject ?? t("email.noSubject");
  if (mail?.calendar_invitation && mail.subject) return mail.subject;
  if (mail?.move === "needs_reply" && sender && mail.subject)
    return t("brief.task.reply", { name: sender, subject: mail.subject });
  return (
    briefSubjectLabel(item) ??
    itemTitle(
      readerTask(sentenceTitled(item), viewer, t),
      t,
      locale,
      subjectChipped(item),
    )
  );
}
