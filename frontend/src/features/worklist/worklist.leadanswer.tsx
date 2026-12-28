// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AssignButton } from "../../components/assigncolleague";
import { LeadSpam } from "../../components/leadspam";
import type { WorklistItem } from "./worklist.queries";

/** The lead that waits for a first answer, on the row that names one. */
export function waitingLead(item: WorklistItem): string | undefined {
  return item.source === "lead_response" && item.subject?.type === "lead"
    ? item.subject.id
    : undefined;
}

/** A new lead's answers beside opening it: hand it to a colleague, or call it spam. */
export function LeadMenu({
  item,
  title,
}: Readonly<{ item: WorklistItem; title: string }>) {
  const lead = waitingLead(item);
  if (!lead) return null;
  return (
    <>
      <AssignButton type="lead" id={lead} name={title} />
      <LeadSpam id={lead} name={item.title} />
    </>
  );
}
