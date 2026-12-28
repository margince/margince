// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { DateInput, isoOrBlank } from "../../design-system/dateinput";
import { Field } from "../../design-system/field";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { valueFor } from "../../lib/labelfor";

type Task = components["schemas"]["HomeRepairTask"];
type Label = NonNullable<components["schemas"]["Activity"]["capture_label"]>;

/** The sources whose preview the server refuses without a day to read mail from. */
const SINCE_HINTS: Readonly<Record<string, MessageKey>> = {
  deal: "homeRepair.dealSinceHint",
  reply: "homeRepair.replySinceHint",
  label: "homeRepair.labelSinceHint",
};

const needsSince = (source: string) => Object.hasOwn(SINCE_HINTS, source);

/** The mail bound a review needs: from the chosen day on, else none. */
export function mailScope(source: string, since: string) {
  return needsSince(source) ? { occurred_from: `${since}T00:00:00Z` } : {};
}

/** Whether Preview waits: an activation runs, or the review lacks its day. */
export function previewWaits(source: string, since: string, running: boolean) {
  return running || (needsSince(source) && !since);
}

/** The day the review starts reading mail from, for a source that needs one. */
export function MailSinceField({
  source,
  value,
  disabled,
  onChange,
}: Readonly<{
  source: string;
  value: string;
  disabled?: boolean;
  onChange: (day: string) => void;
}>) {
  const t = useT();
  const hint = valueFor(SINCE_HINTS, source, undefined);
  if (!hint) return null;
  return (
    <Field label={t("homeRepair.mailSince")} hint={t(hint)}>
      {(control) => (
        <DateInput
          {...control}
          value={isoOrBlank(value)}
          disabled={disabled}
          onChange={(event) => onChange(event.target.value)}
        />
      )}
    </Field>
  );
}

const verdictLabels: Record<NonNullable<Task["before_verdict"]>, MessageKey> = {
  asks_us: "homeRepair.asks",
  informs_us: "homeRepair.informs",
};

const replyLabels: Readonly<Record<string, MessageKey>> = {
  positive: "homeRepair.reply.positive",
  negative: "homeRepair.reply.negative",
  neutral: "homeRepair.reply.neutral",
};

const attentionLabels: Record<Label, MessageKey> = {
  commitment: "homeRepair.label.commitment",
  meeting: "homeRepair.label.meeting",
  other: "homeRepair.label.other",
};

type Change = Readonly<{ before: MessageKey; after: MessageKey }>;

function changeIn(
  labels: Readonly<Record<string, MessageKey>>,
  before: string | undefined,
  after: string | undefined,
): Change | undefined {
  if (!before || !after || before === after) return undefined;
  const was = valueFor(labels, before, undefined);
  const next = valueFor(labels, after, undefined);
  return was && next && { before: was, after: next };
}

/** The result a review would change, in words, or undefined when it changes
 *  none or this build has no word for a value. */
export function resultChange(task: Task): Change | undefined {
  return (
    changeIn(verdictLabels, task.before_verdict, task.after_verdict) ??
    changeIn(replyLabels, task.before_reply, task.after_reply) ??
    changeIn(attentionLabels, task.before_label, task.after_label)
  );
}
