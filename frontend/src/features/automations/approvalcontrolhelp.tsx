// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useT } from "../../i18n";
import type { Approval } from "../../lib/approvals.queries";

const HELP_KEYS = [
  "approval.commitment.help.create",
  "approval.commitment.help.reject",
  "approval.commitment.help.edit",
  "approval.commitment.help.detail",
] as const;

/** One line per control of a proposed promise, under its verbs. */
export function CommitmentControlHelp({
  approval,
  decided,
  editing,
}: Readonly<{
  approval: Approval;
  decided?: boolean;
  editing: boolean;
}>) {
  const t = useT();
  const addsRecipients =
    typeof approval.proposed_change?.existing_task_id === "string";
  if (
    decided ||
    editing ||
    approval.kind !== "commitment_task" ||
    addsRecipients
  )
    return null;
  return (
    <ul className="approval-control-help t-caption">
      {HELP_KEYS.map((key) => (
        <li key={key}>{t(key)}</li>
      ))}
    </ul>
  );
}
