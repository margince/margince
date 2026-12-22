// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button } from "../design-system/atoms";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import {
  type ActivityDraft,
  draftHoldsWork,
  draftSaysSomething,
} from "../lib/activitybody";

/** The first thing that still stops the save, as the sentence that says so. */
function missingFromLog(
  draft: ActivityDraft,
  noAttendee: boolean,
  noChannel: boolean,
): MessageKey | undefined {
  if (!draftSaysSomething(draft)) return "log.reason.subject";
  if (draft.kind !== "task" && draft.followUp?.subject.trim() === "") {
    return "log.reason.followUp";
  }
  if (noAttendee) return "log.reason.attendee";
  return noChannel ? "log.reason.channel" : undefined;
}

/** Log, or why it is off. The reason waits until the writer has started: an
 *  untouched form is plainly empty. */
export function LogSubmit({
  formId,
  label,
  draft,
  noAttendee,
  noChannel,
  filing,
  pending,
  logged,
}: Readonly<{
  formId: string;
  label: string;
  draft: ActivityDraft;
  noAttendee: boolean;
  noChannel: boolean;
  filing: Readonly<{ blocked: boolean; reason?: string }>;
  pending: boolean;
  logged: boolean;
}>) {
  const t = useT();
  const missing = missingFromLog(draft, noAttendee, noChannel);
  const open = !pending && !logged;
  const missingReason =
    open && missing && draftHoldsWork(draft) ? t(missing) : undefined;
  return (
    <Button
      variant="primary"
      type="submit"
      form={formId}
      disabled={open && (filing.blocked || missing !== undefined)}
      reason={filing.reason ?? missingReason}
      pending={pending}
      busyLabel={t("log.saving")}
    >
      {label}
    </Button>
  );
}
