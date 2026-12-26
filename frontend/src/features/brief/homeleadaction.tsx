// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AssignButton } from "../../components/assigncolleague";
import { LeadDealReview } from "../../components/leaddealreview";
import { Button } from "../../design-system/atoms";
import { Mail, Phone } from "../../design-system/icons";
import { useT } from "../../i18n";
import { labelFor } from "../../lib/labelfor";
import { ACTION_PARAM, CALL_ACTION } from "../../lib/leads.address";
import { navigate } from "../../lib/router";
import { useWriteTo } from "../../lib/writeto";
import { type HomeLeadRow, leadActionKind } from "./homeleadrow";

/** Opens the composer filed under the lead, or the lead when nothing hosts one. */
function useReply(id: string): () => void {
  const writeTo = useWriteTo();
  return () => {
    if (writeTo) writeTo({ entityType: "lead", entityId: id });
    else navigate({ screen: "leads", id });
  };
}

const OWN_VERBS = {
  email: "home.lead.verb.reply",
  call: "home.lead.verb.call",
  open_lead: "home.lead.verb.open",
} as const;

const callLead = (id: string) =>
  navigate({ screen: "leads", id }, new Map([[ACTION_PARAM, CALL_ACTION]]));

/**
 * The lead's one main action, as its Home row draws it. An owned lead opens the
 * composer or the call. A lead nobody owns opens on its own page, where it is
 * kept, and the list of colleagues to hand it to stands beside that. A card in
 * a list takes it `quiet`, so several cards do not stack loud buttons.
 */
export function LeadAction({
  row,
  className,
  quiet = false,
}: Readonly<{ row: HomeLeadRow; className?: string; quiet?: boolean }>) {
  const t = useT();
  const reply = useReply(row.id);
  const kind = row.unassigned ? "open_lead" : leadActionKind(row);
  const label = row.unassigned
    ? t("notifications.action.openLead")
    : t(labelFor(OWN_VERBS, kind));
  const Icon = kind === "email" ? Mail : kind === "call" ? Phone : null;
  const go = () => {
    if (kind === "call") callLead(row.id);
    else if (kind === "open_lead") navigate({ screen: "leads", id: row.id });
    else reply();
  };
  return (
    <>
      <Button
        variant={quiet ? "ghost" : "primary"}
        className={className}
        aria-label={t("home.row.verbFor", { verb: label, title: row.name })}
        onClick={go}
      >
        {Icon && <Icon aria-hidden="true" />}
        {label}
      </Button>
      {row.unassigned && (
        <AssignButton type="lead" id={row.id} name={row.name} />
      )}
      {row.suggest_deal && (
        <LeadDealReview lead={row} className="link-button" />
      )}
    </>
  );
}
