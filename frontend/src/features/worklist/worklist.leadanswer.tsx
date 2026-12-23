// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AssignButton } from "../../components/assigncolleague";
import { LeadSpam } from "../../components/leadspam";
import { AppLink } from "../../design-system/applink";
import { faceClass } from "../../design-system/button";
import { useT } from "../../i18n";
import type { WorklistItem } from "./worklist.queries";

function waitingLead(item: WorklistItem): string | undefined {
  return item.source === "lead_response" && item.subject?.type === "lead"
    ? item.subject.id
    : undefined;
}

/**
 * A new lead's two answers, in the order its mail gives them: open it, or hand
 * it to a colleague. The first keeps its fill down the queue, because a customer
 * waits behind it.
 */
export function LeadAnswer({
  item,
  title,
  href,
}: Readonly<{ item: WorklistItem; title: string; href?: string }>) {
  const t = useT();
  const lead = waitingLead(item);
  if (!lead) return null;
  return (
    <>
      {href && (
        <AppLink className={`btn ${faceClass("primary")}`} href={href}>
          {t("notifications.action.openLead")}
        </AppLink>
      )}
      <AssignButton type="lead" id={lead} name={title} />
    </>
  );
}

export function spamFor(item: WorklistItem) {
  const lead = waitingLead(item);
  return lead ? <LeadSpam id={lead} /> : null;
}
